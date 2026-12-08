package httpapi

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/apikey"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/onboarding"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/outbound"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/platformsetting"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/qrisgate"
)

func arusRequest(t *testing.T, server *httptest.Server, token, method, path, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestARUSProvisioningLinksExistingAndCreatesIdempotently(t *testing.T) {
	w := setup(t)
	if _, err := w.db.Exec(t.Context(), `UPDATE merchants SET legal_name = 'Legacy Toko', display_name = 'Legacy Toko' WHERE id = $1`, w.midA); err != nil {
		t.Fatal(err)
	}
	const token = "arus-provision-test-token-that-is-long-enough"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := onboarding.NewService(w.db, w.acct, onboarding.Config{Log: log})
	server := httptest.NewServer(NewRouter(Deps{Log: log, Onboarding: service, ARUSProvisionToken: token}))
	t.Cleanup(server.Close)

	legacyTenant := uuid.New()
	legacyBody := fmt.Sprintf(`{"tenant_id":%q,"business_name":"Legacy Toko","owner_name":"Pemilik Toko","owner_email":"owner@a.test","accepted_terms":true}`, legacyTenant.String())
	first := arusRequest(t, server, token, http.MethodPost, "/v1/integrations/arus/tenants", legacyBody)
	linked := decode(t, first)
	if first.StatusCode != http.StatusOK || linked["merchant_id"] != w.midA || linked["created"] == true || linked["owner_role"] != "merchant_owner" {
		t.Fatalf("legacy link: %d %v", first.StatusCode, linked)
	}
	second := arusRequest(t, server, token, http.MethodPost, "/v1/integrations/arus/tenants", legacyBody)
	linkedAgain := decode(t, second)
	if second.StatusCode != http.StatusOK || linkedAgain["merchant_id"] != w.midA {
		t.Fatalf("legacy retry: %d %v", second.StatusCode, linkedAgain)
	}

	newTenant := uuid.New()
	newBody := fmt.Sprintf(`{"tenant_id":%q,"business_name":"Toko Baru","owner_name":"Pemilik Baru","owner_email":"pemilik-baru@toko.test","owner_phone":"+6281234567890","accepted_terms":true}`, newTenant.String())
	created := arusRequest(t, server, token, http.MethodPost, "/v1/integrations/arus/tenants", newBody)
	createdResult := decode(t, created)
	if created.StatusCode != http.StatusOK || createdResult["created"] != true || createdResult["owner_role"] != "merchant_owner" {
		t.Fatalf("create: %d %v", created.StatusCode, createdResult)
	}
	merchantID := createdResult["merchant_id"]
	retry := arusRequest(t, server, token, http.MethodPost, "/v1/integrations/arus/tenants", newBody)
	retriedResult := decode(t, retry)
	if retry.StatusCode != http.StatusOK || retriedResult["merchant_id"] != merchantID || retriedResult["created"] == true {
		t.Fatalf("create retry: %d %v", retry.StatusCode, retriedResult)
	}
	if token := mailLink(t, w, "pemilik-baru@toko.test", "/reset-password"); token == "" {
		t.Fatal("owner setup email was not sent")
	}
}

func TestARUSSSOCodeIsSingleUse(t *testing.T) {
	w := setup(t)
	if _, err := w.db.Exec(t.Context(), `UPDATE merchants SET legal_name = 'Legacy Toko', display_name = 'Legacy Toko' WHERE id = $1`, w.midA); err != nil {
		t.Fatal(err)
	}
	const token = "arus-provision-test-token-that-is-long-enough"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewRouter(Deps{Log: log, Auth: w.svc, Onboarding: onboarding.NewService(w.db, w.acct, onboarding.Config{Log: log}),
		ARUSProvisionToken: token, WebURL: "https://pay.test"}))
	t.Cleanup(server.Close)

	tenant := uuid.New()
	link := arusRequest(t, server, token, http.MethodPost, "/v1/integrations/arus/tenants",
		fmt.Sprintf(`{"tenant_id":%q,"business_name":"Legacy Toko","owner_name":"Pemilik Toko","owner_email":"owner@a.test","accepted_terms":true}`, tenant))
	if link.StatusCode != http.StatusOK {
		t.Fatalf("link: %d", link.StatusCode)
	}
	if r := arusRequest(t, server, token, http.MethodPost, "/v1/integrations/arus/tenants/"+uuid.NewString()+"/sso", ""); r.StatusCode != http.StatusNotFound {
		t.Fatalf("unlinked tenant sso: %d", r.StatusCode)
	}
	issued := decode(t, arusRequest(t, server, token, http.MethodPost, "/v1/integrations/arus/tenants/"+tenant.String()+"/sso", ""))
	url, _ := issued["url"].(string)
	code := strings.TrimPrefix(url, "https://pay.test/sso?code=")
	if code == "" || code == url {
		t.Fatalf("sso url: %v", issued)
	}
	exchange := func() *http.Response {
		resp, err := http.Post(server.URL+"/v1/auth/sso/exchange", "application/json", strings.NewReader(fmt.Sprintf(`{"code":%q}`, code)))
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	first := exchange()
	if first.StatusCode != http.StatusOK || readCookie(first, sessionCookie) == "" {
		t.Fatalf("first exchange: %d", first.StatusCode)
	}
	if again := exchange(); again.StatusCode != http.StatusUnauthorized {
		t.Fatalf("replayed code: %d", again.StatusCode)
	}
}

// Token key terpisah: token provisioning TIDAK boleh menerbitkan key, dan rute mati bila token key kosong.
func TestARUSKeyRouteNeedsItsOwnToken(t *testing.T) {
	const provision, keyTok = "arus-provision-test-token-that-is-long-enough", "arus-key-test-token-that-is-long-enough-xx"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	path := "/v1/integrations/arus/tenants/" + uuid.NewString() + "/api-key"
	srv := httptest.NewServer(NewRouter(Deps{Log: log, ARUSProvisionToken: provision, ARUSKeyToken: keyTok}))
	t.Cleanup(srv.Close)
	if r := arusRequest(t, srv, provision, http.MethodPost, path, ""); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("provision token must not issue keys: %d", r.StatusCode)
	}
	if r := arusRequest(t, srv, "salah", http.MethodPost, path, ""); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", r.StatusCode)
	}
	if r := arusRequest(t, srv, keyTok, http.MethodPost, path, ""); r.StatusCode != http.StatusBadRequest { // lolos auth; layanan belum dipasang
		t.Fatalf("key token passes auth: %d", r.StatusCode)
	}
	off := httptest.NewServer(NewRouter(Deps{Log: log, ARUSProvisionToken: provision}))
	t.Cleanup(off.Close)
	if r := arusRequest(t, off, keyTok, http.MethodPost, path, ""); r.StatusCode == http.StatusCreated || r.StatusCode == http.StatusBadRequest {
		t.Fatalf("route must be off without key token: %d", r.StatusCode)
	}
}

func TestARUSIssueKeyRequiresApprovedMerchantAndIsSingle(t *testing.T) {
	w := setup(t)
	if _, err := w.db.Exec(t.Context(), `UPDATE merchants SET legal_name = 'Legacy Toko', display_name = 'Legacy Toko' WHERE id = $1`, w.midA); err != nil {
		t.Fatal(err)
	}
	const provision, keyTok = "arus-provision-test-token-that-is-long-enough", "arus-key-test-token-that-is-long-enough-xx"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewRouter(Deps{Log: log, Onboarding: onboarding.NewService(w.db, w.acct, onboarding.Config{Log: log}),
		APIKeys: apikey.NewService(w.db, "sandbox"), ARUSProvisionToken: provision, ARUSKeyToken: keyTok}))
	t.Cleanup(server.Close)
	tenant := uuid.New()
	if r := arusRequest(t, server, keyTok, http.MethodPost, "/v1/integrations/arus/tenants/"+tenant.String()+"/api-key", ""); r.StatusCode != http.StatusNotFound {
		t.Fatalf("unlinked: %d", r.StatusCode)
	}
	link := arusRequest(t, server, provision, http.MethodPost, "/v1/integrations/arus/tenants",
		fmt.Sprintf(`{"tenant_id":%q,"business_name":"Legacy Toko","owner_name":"Pemilik Toko","owner_email":"owner@a.test","accepted_terms":true}`, tenant))
	if link.StatusCode != http.StatusOK {
		t.Fatalf("link: %d", link.StatusCode)
	}
	url := "/v1/integrations/arus/tenants/" + tenant.String() + "/api-key"
	if _, err := w.db.Exec(t.Context(), `UPDATE merchants SET onboarding_status = 'submitted' WHERE id = $1`, w.midA); err != nil {
		t.Fatal(err)
	}
	if r := arusRequest(t, server, keyTok, http.MethodPost, url, ""); r.StatusCode != http.StatusConflict {
		t.Fatalf("unapproved merchant: %d", r.StatusCode)
	}
	if _, err := w.db.Exec(t.Context(), `UPDATE merchants SET onboarding_status = 'approved' WHERE id = $1`, w.midA); err != nil {
		t.Fatal(err)
	}
	first := arusRequest(t, server, keyTok, http.MethodPost, url, "")
	issued := decode(t, first)
	secret, _ := issued["secret"].(string)
	scopes := fmt.Sprint(issued["scopes"])
	if first.StatusCode != http.StatusCreated || !strings.HasPrefix(secret, "epk_") || scopes != "[payment:create payment:read]" {
		t.Fatalf("issue: %d %v", first.StatusCode, issued)
	}
	if r := arusRequest(t, server, keyTok, http.MethodPost, url, ""); r.StatusCode != http.StatusConflict {
		t.Fatalf("second key must be refused: %d", r.StatusCode)
	}
}

func TestARUSListenerSetupReusesSecretAndNeedsKeyToken(t *testing.T) {
	w := setup(t)
	if _, err := w.db.Exec(t.Context(), `UPDATE merchants SET legal_name = 'Legacy Toko', display_name = 'Legacy Toko' WHERE id = $1`, w.midA); err != nil {
		t.Fatal(err)
	}
	const provision, keyTok = "arus-provision-test-token-that-is-long-enough", "arus-key-test-token-that-is-long-enough-xx"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	qg := qrisgate.NewService(w.db, platformsetting.NewService(w.db), nil)
	qg.SetBox(testBox(t))
	server := httptest.NewServer(NewRouter(Deps{Log: log, Onboarding: onboarding.NewService(w.db, w.acct, onboarding.Config{Log: log}),
		QRISGate: qg, PublicAPIURL: "https://api.test", ARUSProvisionToken: provision, ARUSKeyToken: keyTok}))
	t.Cleanup(server.Close)
	tenant := uuid.New()
	path := "/v1/integrations/arus/tenants/" + tenant.String() + "/listener-setup"
	if r := arusRequest(t, server, provision, http.MethodPost, path, ""); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("provision token must not read the secret: %d", r.StatusCode)
	}
	if r := arusRequest(t, server, keyTok, http.MethodPost, path, ""); r.StatusCode != http.StatusNotFound {
		t.Fatalf("unlinked: %d", r.StatusCode)
	}
	if r := arusRequest(t, server, provision, http.MethodPost, "/v1/integrations/arus/tenants",
		fmt.Sprintf(`{"tenant_id":%q,"business_name":"Legacy Toko","owner_name":"Pemilik Toko","owner_email":"owner@a.test","accepted_terms":true}`, tenant)); r.StatusCode != http.StatusOK {
		t.Fatalf("link: %d", r.StatusCode)
	}
	first := arusRequest(t, server, keyTok, http.MethodPost, path, "")
	a := decode(t, first)
	l1, _ := a["link"].(string)
	if first.StatusCode != http.StatusOK || !strings.HasPrefix(l1, "erapaylistener://setup?") ||
		!strings.Contains(l1, "url=https%3A%2F%2Fapi.test%2Fwebhooks%2Fqrisgate%2F") || !strings.Contains(l1, "secret=qls_") {
		t.Fatalf("first: %d %v", first.StatusCode, a)
	}
	if b, _ := decode(t, arusRequest(t, server, keyTok, http.MethodPost, path, ""))["link"].(string); b != l1 {
		t.Fatalf("secret must be reused: %q vs %q", b, l1)
	}

	// Info kartu QRIS toko memuat kapan Listener terakhir terlihat: null sampai ada heartbeat, lalu stempel RFC3339 UTC.
	info := "/v1/integrations/arus/tenants/" + tenant.String() + "/qrisgate"
	got := decode(t, arusRequest(t, server, keyTok, http.MethodGet, info, ""))
	if v, present := got["listener_seen_at"]; !present || v != nil {
		t.Fatalf("before any heartbeat: %v", got)
	}
	mid := regexp.MustCompile(`qrisgate%2F([0-9a-f-]{36})`).FindStringSubmatch(l1)[1]
	if err := qg.Seen(t.Context(), mid); err != nil {
		t.Fatal(err)
	}
	got = decode(t, arusRequest(t, server, keyTok, http.MethodGet, info, ""))
	seen, _ := got["listener_seen_at"].(string)
	if ts, err := time.Parse(time.RFC3339, seen); err != nil || time.Since(ts) > time.Minute || !strings.HasSuffix(seen, "Z") {
		t.Fatalf("after heartbeat: %v", got)
	}
	if err := qg.Seen(t.Context(), mid); err != nil { // dalam 30 detik: tidak menulis ulang
		t.Fatal(err)
	}
	if again, _ := decode(t, arusRequest(t, server, keyTok, http.MethodGet, info, ""))["listener_seen_at"].(string); again != seen {
		t.Fatalf("a heartbeat inside 30s must not rewrite the stamp: %q vs %q", again, seen)
	}
}

func TestARUSWebhookEndpointCreatesThenRotates(t *testing.T) {
	w := setup(t)
	const provision, keyTok = "arus-provision-test-token-that-is-long-enough", "arus-key-test-token-that-is-long-enough-xx"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewRouter(Deps{Log: log, Onboarding: onboarding.NewService(w.db, w.acct, onboarding.Config{Log: log}),
		Outbound: outbound.NewService(w.db, testBox(t), log), ARUSProvisionToken: provision, ARUSKeyToken: keyTok}))
	t.Cleanup(server.Close)
	tenant := uuid.New()
	path := "/v1/integrations/arus/tenants/" + tenant.String() + "/webhook-endpoint"
	const hook = `{"url":"https://93.184.216.34/webhooks/erapay/x"}`
	if r := arusRequest(t, server, provision, http.MethodPost, path, hook); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("provision token must not register webhooks: %d", r.StatusCode)
	}
	if r := arusRequest(t, server, keyTok, http.MethodPost, path, hook); r.StatusCode != http.StatusNotFound {
		t.Fatalf("unlinked: %d", r.StatusCode)
	}
	if r := arusRequest(t, server, provision, http.MethodPost, "/v1/integrations/arus/tenants",
		fmt.Sprintf(`{"tenant_id":%q,"business_name":"Toko A","owner_name":"Pemilik","owner_email":"owner@a.test","accepted_terms":true}`, tenant)); r.StatusCode != http.StatusOK {
		t.Fatalf("link: %d", r.StatusCode)
	}
	if r := arusRequest(t, server, keyTok, http.MethodPost, path, `{"url":"http://127.0.0.1/x"}`); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("private url must be rejected: %d", r.StatusCode)
	}
	first := arusRequest(t, server, keyTok, http.MethodPost, path, hook)
	a := decode(t, first)
	s1, _ := a["secret"].(string)
	if first.StatusCode != http.StatusOK || !strings.HasPrefix(s1, "whsec_") || first.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("create: %d %v", first.StatusCode, a)
	}
	b := decode(t, arusRequest(t, server, keyTok, http.MethodPost, path, hook))
	if s2, _ := b["secret"].(string); !strings.HasPrefix(s2, "whsec_") || s2 == s1 || b["id"] != a["id"] {
		t.Fatalf("second call must rotate the same endpoint: %v vs %v", a, b)
	}
}

func TestARUSFeesFollowApprovedPlan(t *testing.T) {
	w := setup(t)
	const provision, keyTok = "arus-provision-test-token-that-is-long-enough", "arus-key-test-token-that-is-long-enough-xx"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	out := outbound.NewService(w.db, testBox(t), log)
	server := httptest.NewServer(NewRouter(Deps{Log: log, Onboarding: onboarding.NewService(w.db, w.acct, onboarding.Config{Log: log, Outbound: out}),
		Outbound: out, QRISGate: qrisgate.NewService(w.db, platformsetting.NewService(w.db), nil), ARUSProvisionToken: provision, ARUSKeyToken: keyTok}))
	t.Cleanup(server.Close)
	tenant := uuid.New()
	path := "/v1/integrations/arus/tenants/" + tenant.String() + "/fees"
	if r := arusRequest(t, server, provision, http.MethodGet, path, ""); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("provision token must not read fees: %d", r.StatusCode)
	}
	if r := arusRequest(t, server, keyTok, http.MethodGet, path, ""); r.StatusCode != http.StatusNotFound {
		t.Fatalf("unlinked: %d", r.StatusCode)
	}
	if r := arusRequest(t, server, provision, http.MethodPost, "/v1/integrations/arus/tenants",
		fmt.Sprintf(`{"tenant_id":%q,"business_name":"Legacy Toko","owner_name":"Pemilik Toko","owner_email":"owner@a.test","accepted_terms":true}`, tenant)); r.StatusCode != http.StatusOK {
		t.Fatalf("link: %d", r.StatusCode)
	}
	if r := arusRequest(t, server, keyTok, http.MethodGet, path, ""); r.StatusCode != http.StatusNotFound {
		t.Fatalf("no pricing plan yet: %d", r.StatusCode)
	}
	if _, err := w.db.Exec(t.Context(), `UPDATE merchants SET onboarding_status = 'submitted' WHERE id = $1`, w.midA); err != nil {
		t.Fatal(err)
	}
	if r := arusRequest(t, server, keyTok, http.MethodPost, "/v1/integrations/arus/tenants/"+tenant.String()+"/approve",
		`{"mdr_bps":70,"mdr_fixed":100,"mdr_flat_up_to":100000,"mdr_flat_fee":500,"admin":"uji"}`); r.StatusCode != http.StatusOK {
		t.Fatalf("approve: %d", r.StatusCode)
	}
	r := arusRequest(t, server, keyTok, http.MethodGet, path, "")
	got := decode(t, r)
	if r.StatusCode != http.StatusOK || fmt.Sprint(got["mdr_bps"], got["mdr_fixed"], got["mdr_flat_up_to"], got["mdr_flat_fee"]) != "70 100 100000 500" {
		t.Fatalf("fees: %d %v", r.StatusCode, got)
	}

	// Approve juga mengantre event "merchant.fees_updated" (ARUS tidak perlu menunggu halaman dibuka untuk melihat tarif baru);
	// assignPlans (dipakai Approve dan ChangePricing) adalah satu-satunya tempat event ini diantre.
	var n int
	var data string
	if err := w.db.QueryRow(t.Context(), `SELECT count(*), max(data::text) FROM webhook_events WHERE type = 'merchant.fees_updated'`).Scan(&n, &data); err != nil {
		t.Fatal(err)
	}
	if n != 1 || !strings.Contains(data, `"mdr_bps":70`) {
		t.Fatalf("event fees_updated setelah approve: n=%d data=%s", n, data)
	}
}
