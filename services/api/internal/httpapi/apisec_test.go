package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/testdb"
)

// memNonces is an in-memory NonceStore; fail simulates Redis being down.
type memNonces struct {
	mu   sync.Mutex
	seen map[string]bool
	fail bool
}

func (m *memNonces) Reserve(_ context.Context, keyID, nonce string, _ time.Duration) (bool, error) {
	if m.fail {
		return false, errors.New("redis down")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil {
		m.seen = map[string]bool{}
	}
	if m.seen[keyID+nonce] {
		return false, nil
	}
	m.seen[keyID+nonce] = true
	return true, nil
}

func trustedLoopback() []netip.Prefix { return []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")} }

func TestStringToSignIsStable(t *testing.T) {
	q := url.Values{"b": {"2", "1"}, "a": {"x y"}}
	got := StringToSign("post", "/v1/payments", q, "1700000000", "nonce-0001", []byte(`{"a":1}`))
	if want := "HMAC-SHA256\nPOST\n/v1/payments\na=x+y&b=1&b=2\n1700000000\nnonce-0001\n"; !strings.HasPrefix(got, want) || len(got) != len(want)+64 {
		t.Fatalf("got %q", got)
	}
	if empty := StringToSign("GET", "/v1/x", nil, "1", "nonce-0001", nil); !strings.HasSuffix(empty, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855") {
		t.Fatalf("empty body hash: %q", empty)
	}
}

func TestRateLimiterWindow(t *testing.T) {
	l := NewRateLimiter(2, 0)
	now := time.Unix(1_700_000_010, 0)
	for i := 0; i < 2; i++ {
		if ok, _ := l.allow("key", "k1", 2, now); !ok {
			t.Fatalf("request %d should pass", i)
		}
	}
	if ok, retry := l.allow("key", "k1", 2, now); ok || retry < 1 || retry > 60 {
		t.Fatalf("third request: ok=%v retry=%d", ok, retry)
	}
	if ok, _ := l.allow("key", "k2", 2, now); !ok {
		t.Fatal("another key has its own budget")
	}
	if ok, _ := l.allow("key", "k1", 2, now.Add(time.Minute)); !ok {
		t.Fatal("next window resets")
	}
	var off *RateLimiter
	if ok, _ := off.allow("key", "k1", 0, now); !ok {
		t.Fatal("nil limiter never limits")
	}
}

func TestClientIPHeader(t *testing.T) {
	d := Deps{TrustedProxies: trustedLoopback(), ClientIPHeader: "CF-Connecting-IP"}
	for _, c := range []struct{ name, remote, hdr, xff, want string }{
		{"trusted peer uses header", "127.0.0.1:1", "203.0.113.7", "10.0.0.1", "203.0.113.7"},
		{"untrusted peer cannot spoof header", "10.9.9.9:1", "203.0.113.7", "", "10.9.9.9"},
		{"bad header falls back to XFF", "127.0.0.1:1", "junk", "198.51.100.2", "198.51.100.2"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		r.Header.Set("CF-Connecting-IP", c.hdr)
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := d.clientIP(r); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

// Fase 1: with split doors the ARUS routes exist only on the internal router.
func TestARUSRoutesOnlyOnInternalDoor(t *testing.T) {
	const tok = "a-server-side-token-long-enough-for-tests"
	d := Deps{ARUSProvisionToken: tok, SplitDoors: true, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	path := "/v1/integrations/arus/tenants/11111111-1111-4111-8111-111111111111"
	call := func(h http.Handler, token string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	pub, in := NewRouter(d), NewInternalRouter(d)
	if got := call(pub, tok); got != http.StatusNotFound {
		t.Fatalf("public door with valid token: %d, want 404", got)
	}
	if got := call(in, ""); got != http.StatusUnauthorized {
		t.Fatalf("internal door without token: %d", got)
	}
	if got := call(in, "wrong"); got != http.StatusUnauthorized {
		t.Fatalf("internal door wrong token: %d", got)
	}
	if got := call(in, tok); got != http.StatusServiceUnavailable { // no DB in this unit test: the token passed
		t.Fatalf("internal door valid token: %d", got)
	}
	// Without split doors (default) the legacy behaviour stays: public door serves ARUS.
	d.SplitDoors = false
	if got := call(NewRouter(d), tok); got != http.StatusServiceUnavailable {
		t.Fatalf("legacy public door: %d", got)
	}
}

// --- integration (PostgreSQL) ---

type signed struct{ ref, secret string }

func (s signed) do(t *testing.T, w *world, method, path, body string, ts time.Time, nonce string, extra map[string]string) *http.Response {
	t.Helper()
	u, _ := url.Parse(path)
	tsv := strconv.FormatInt(ts.Unix(), 10)
	sig := Sign(s.secret, StringToSign(method, u.EscapedPath(), u.Query(), tsv, nonce, []byte(body)))
	h := map[string]string{"X-Api-Key": s.ref, "X-Api-Timestamp": tsv, "X-Api-Nonce": nonce, "X-Api-Signature": sig}
	for k, v := range extra {
		h[k] = v
	}
	return w.do(t, &http.Client{}, method, path, body, h)
}

func hmacWorld(t *testing.T) (*world, *memNonces) {
	nonces := &memNonces{}
	w := setupWith(t, func(d *Deps) {
		d.Nonces = nonces
		d.APIKeys.SetBox(testBox(t))
	})
	return w, nonces
}

// newSignedKey creates a payment key and gives it an HMAC secret.
func newSignedKey(t *testing.T, w *world, owner *http.Client) (id, bearerSecret string, s signed) {
	t.Helper()
	_, k := createKey(t, w, owner, `{"name":"hmac","scopes":["payment:create","payment:read"]}`)
	id, bearerSecret = k["id"].(string), k["secret"].(string)
	r := w.do(t, owner, "POST", "/v1/api-keys/"+id+"/hmac-secret", `{}`, nil)
	out := decode(t, r)
	if r.StatusCode != 201 || !strings.HasPrefix(out["hmac_secret"].(string), "eps_") || !strings.HasPrefix(out["key_ref"].(string), "epk_sbx_") {
		t.Fatalf("hmac secret: %d %v", r.StatusCode, out)
	}
	return id, bearerSecret, signed{ref: out["key_ref"].(string), secret: out["hmac_secret"].(string)}
}

func setMode(t *testing.T, w *world, owner *http.Client, id, mode string, want int) {
	t.Helper()
	if r := w.do(t, owner, "PUT", "/v1/api-keys/"+id+"/hmac-mode", `{"mode":"`+mode+`"}`, nil); r.StatusCode != want {
		t.Fatalf("mode %s: %d want %d", mode, r.StatusCode, want)
	}
}

func problemCode(t *testing.T, r *http.Response) string {
	t.Helper()
	c, _ := decode(t, r)["code"].(string)
	return c
}

func TestHMACModes(t *testing.T) {
	w, _ := hmacWorld(t)
	owner := w.client(t, "owner@a.test")
	id, bsec, s := newSignedKey(t, w, owner)
	now := time.Now()
	self := "/v1/api-keys/self"

	// Default after deploy: bearer only. A signed request is refused, Bearer keeps working.
	if r := s.do(t, w, "GET", self, "", now, "nonce-bearer-1", nil); r.StatusCode != 401 || problemCode(t, r) != "HMAC_DISABLED" {
		t.Fatalf("signed on bearer-mode key: %d", r.StatusCode)
	}
	if r := w.do(t, &http.Client{}, "GET", self, "", bearer(bsec)); r.StatusCode != 200 {
		t.Fatalf("bearer on bearer-mode key: %d", r.StatusCode)
	}

	setMode(t, w, owner, id, "hmac_optional", 200)
	if r := s.do(t, w, "GET", self, "", now, "nonce-opt-0001", nil); r.StatusCode != 200 {
		t.Fatalf("signed: %d", r.StatusCode)
	}
	if r := w.do(t, &http.Client{}, "GET", self, "", bearer(bsec)); r.StatusCode != 200 {
		t.Fatalf("bearer on optional: %d", r.StatusCode)
	}

	setMode(t, w, owner, id, "hmac_required", 200)
	if r := w.do(t, &http.Client{}, "GET", self, "", bearer(bsec)); r.StatusCode != 401 {
		t.Fatalf("bearer on required: %d", r.StatusCode)
	}
	if r := s.do(t, w, "GET", self, "", now, "nonce-req-0001", nil); r.StatusCode != 200 {
		t.Fatalf("signed on required: %d", r.StatusCode)
	}

	// Signature failures.
	if r := s.do(t, w, "GET", self, "", now, "nonce-req-0001", nil); r.StatusCode != 401 || problemCode(t, r) != "NONCE_REPLAY" {
		t.Fatalf("replay: %d", r.StatusCode)
	}
	bad := signed{ref: s.ref, secret: "eps_wrong"}
	if r := bad.do(t, w, "GET", self, "", now, "nonce-bad-0001", nil); r.StatusCode != 401 || problemCode(t, r) != "INVALID_SIGNATURE" {
		t.Fatalf("wrong secret: %d", r.StatusCode)
	}
	// A rejected signature must not burn the nonce for the real client.
	if r := s.do(t, w, "GET", self, "", now, "nonce-bad-0001", nil); r.StatusCode != 200 {
		t.Fatalf("nonce burned by forged request: %d", r.StatusCode)
	}
	// Tampered body: the signature covers the body hash.
	tsv := strconv.FormatInt(now.Unix(), 10)
	r := w.do(t, &http.Client{}, "GET", self, "tampered", map[string]string{"X-Api-Key": s.ref, "X-Api-Timestamp": tsv,
		"X-Api-Nonce": "nonce-tamper-1", "X-Api-Signature": Sign(s.secret, StringToSign("GET", self, nil, tsv, "nonce-tamper-1", nil))})
	if r.StatusCode != 401 {
		t.Fatalf("tampered body: %d", r.StatusCode)
	}
	// Clock: +-5 minutes is the limit; exactly one hour (a WIB/UTC mix-up) is named as a skew.
	if r := s.do(t, w, "GET", self, "", now.Add(-time.Hour), "nonce-skew-0001", nil); r.StatusCode != 401 || problemCode(t, r) != "TIMESTAMP_SKEW" {
		t.Fatalf("skew: %d", r.StatusCode)
	}
	if r := s.do(t, w, "GET", self, "", now.Add(-4*time.Minute), "nonce-skew-0002", nil); r.StatusCode != 200 {
		t.Fatalf("4 min skew should pass: %d", r.StatusCode)
	}
	// Query string is part of the signature.
	if r := s.do(t, w, "GET", "/v1/payments?limit=5&status=pending", "", now, "nonce-query-001", nil); r.StatusCode != 200 {
		t.Fatalf("signed query: %d", r.StatusCode)
	}
	// HMAC cannot be required without a secret.
	_, k := createKey(t, w, owner, `{"name":"nosecret","scopes":["payment:read"]}`)
	setMode(t, w, owner, k["id"].(string), "hmac_required", 409)
}

// AGENTS.md: idempotency + concurrency for the financial path.
func TestHMACIdempotencyAndConcurrency(t *testing.T) {
	w, _ := hmacWorld(t)
	owner := w.client(t, "owner@a.test")
	id, _, s := newSignedKey(t, w, owner)
	setMode(t, w, owner, id, "hmac_required", 200)
	now := time.Now()

	// Same Idempotency-Key + same body, different nonces: the first result is returned, one gateway call.
	idem := map[string]string{"Idempotency-Key": "idem-hmac-0001"}
	r1 := s.do(t, w, "POST", "/v1/payments", goodBody, now, "nonce-pay-0001", idem)
	p1 := decode(t, r1)
	r2 := s.do(t, w, "POST", "/v1/payments", goodBody, now, "nonce-pay-0002", idem)
	p2 := decode(t, r2)
	if r1.StatusCode != 201 || r2.StatusCode != 200 || p1["id"] != p2["id"] || w.gw.calls.Load() != 1 {
		t.Fatalf("idempotency: %d/%d %v %v calls=%d", r1.StatusCode, r2.StatusCode, p1["id"], p2["id"], w.gw.calls.Load())
	}

	// The same signed request fired concurrently: exactly one passes the nonce check.
	const n = 12
	var wg sync.WaitGroup
	codes := make(chan int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- s.do(t, w, "GET", "/v1/api-keys/self", "", now, "nonce-race-0001", nil).StatusCode
		}()
	}
	wg.Wait()
	close(codes)
	ok := 0
	for c := range codes {
		if c == 200 {
			ok++
		} else if c != 401 {
			t.Fatalf("unexpected status %d", c)
		}
	}
	if ok != 1 {
		t.Fatalf("%d of %d concurrent identical requests passed, want exactly 1", ok, n)
	}
}

func TestHMACFailsClosedWhenNonceStoreDown(t *testing.T) {
	w, nonces := hmacWorld(t)
	owner := w.client(t, "owner@a.test")
	id, bsec, s := newSignedKey(t, w, owner)
	setMode(t, w, owner, id, "hmac_optional", 200)
	nonces.fail = true
	if r := s.do(t, w, "GET", "/v1/api-keys/self", "", time.Now(), "nonce-down-001", nil); r.StatusCode != 503 || problemCode(t, r) != "HMAC_UNAVAILABLE" {
		t.Fatalf("signed with redis down: %d", r.StatusCode)
	}
	if r := w.do(t, &http.Client{}, "GET", "/v1/api-keys/self", "", bearer(bsec)); r.StatusCode != 200 {
		t.Fatalf("bearer must not depend on redis: %d", r.StatusCode)
	}
}

func TestKeyIPAllowlist(t *testing.T) {
	w := setup(t)
	owner := w.client(t, "owner@a.test")
	_, k := createKey(t, w, owner, `{"name":"ip","scopes":["payment:read"]}`)
	id, auth := k["id"].(string), bearer(k["secret"].(string))
	put := func(body string) int {
		return w.do(t, owner, "PUT", "/v1/api-keys/"+id+"/ip-allowlist", body, nil).StatusCode
	}
	for _, bad := range []string{`{"cidrs":["0.0.0.0/0"]}`, `{"cidrs":["nope"]}`, `{"cidrs":["::/0"]}`} {
		if got := put(bad); got != 400 {
			t.Fatalf("%s: %d want 400", bad, got)
		}
	}
	if got := put(`{"cidrs":["203.0.113.0/24"]}`); got != 200 {
		t.Fatalf("set: %d", got)
	}
	if r := w.do(t, &http.Client{}, "GET", "/v1/api-keys/self", "", auth); r.StatusCode != 403 || problemCode(t, r) != "IP_NOT_ALLOWED" {
		t.Fatalf("outside allowlist: %d", r.StatusCode)
	}
	// X-Forwarded-For from an untrusted peer must not satisfy the allowlist.
	spoof := bearer(k["secret"].(string))
	spoof["X-Forwarded-For"] = "203.0.113.5"
	if r := w.do(t, &http.Client{}, "GET", "/v1/api-keys/self", "", spoof); r.StatusCode != 403 {
		t.Fatalf("spoofed XFF: %d", r.StatusCode)
	}
	if got := put(`{"cidrs":["127.0.0.1"]}`); got != 200 { // bare IP accepted, stored as /32
		t.Fatalf("set own ip: %d", got)
	}
	if r := w.do(t, &http.Client{}, "GET", "/v1/api-keys/self", "", auth); r.StatusCode != 200 {
		t.Fatalf("inside allowlist: %d", r.StatusCode)
	}
	// Rotation keeps the allowlist (rotating must never loosen the key).
	nk := decode(t, w.do(t, owner, "POST", "/v1/api-keys/"+id+"/rotate", `{}`, nil))
	if r := w.do(t, &http.Client{}, "GET", "/v1/api-keys/self", "", bearer(nk["secret"].(string))); r.StatusCode != 200 {
		t.Fatalf("rotated key from allowed ip: %d", r.StatusCode)
	}
	if got := w.countRows(t, `SELECT count(*) FROM api_keys WHERE id = '`+nk["id"].(string)+`' AND ip_allowlist = '{127.0.0.1/32}'`); got != 1 {
		t.Fatalf("rotated key lost its allowlist")
	}
	if got := w.countRows(t, `SELECT count(*) FROM audit_logs WHERE action = 'api_key.ip_allowlist_changed'`); got < 2 {
		t.Fatalf("allowlist changes not audited: %d", got)
	}
	if got := w.countRows(t, `SELECT count(*) FROM audit_logs WHERE action = 'api_key.new_ip'`); got < 1 {
		t.Fatalf("new client ip not audited")
	}
	// Another tenant cannot touch the key.
	if r := w.do(t, w.client(t, "owner@b.test"), "PUT", "/v1/api-keys/"+id+"/ip-allowlist", `{"cidrs":[]}`, nil); r.StatusCode != 404 {
		t.Fatalf("foreign tenant: %d", r.StatusCode)
	}
}

func TestKeyRateLimit(t *testing.T) {
	w := setupWith(t, func(d *Deps) { d.RateLimiter = NewRateLimiter(3, 0) })
	_, k := createKey(t, w, w.client(t, "owner@a.test"), `{"name":"rl","scopes":["payment:read"]}`)
	auth := bearer(k["secret"].(string))
	var got []int
	for i := 0; i < 5; i++ {
		got = append(got, w.do(t, &http.Client{}, "GET", "/v1/api-keys/self", "", auth).StatusCode)
	}
	if got[0] != 200 || got[2] != 200 || got[3] != 429 || got[4] != 429 {
		t.Fatalf("statuses %v, want 3x200 then 429", got)
	}
}

// Ecosystem relaxes hmac_required only on the internal door; changing the type needs two different admins.
func TestEcosystemKeyTypeAndInternalDoor(t *testing.T) {
	w, _ := hmacWorld(t)
	owner := w.client(t, "owner@a.test")
	id, bsec, s := newSignedKey(t, w, owner)
	setMode(t, w, owner, id, "hmac_required", 200)
	svc := w.deps.APIKeys
	ctx := t.Context()

	root := w.userID(t, "root@erapay.test")
	other, err := w.svc.CreateUser(ctx, "second-admin@erapay.test", itPW)
	if err != nil {
		t.Fatal(err)
	}
	testdb.AddPlatformRole(t, w.db, other, "super_admin")
	if err := svc.RequestKeyType(ctx, id, "ecosystem", root, "r1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ApproveKeyType(ctx, id, root, "r2"); err == nil || !strings.Contains(err.Error(), "differ") {
		t.Fatalf("maker approved own request: %v", err)
	}
	internal := httptest.NewServer(NewInternalRouter(w.deps))
	t.Cleanup(internal.Close)
	viaInternal := func() int {
		req, _ := http.NewRequest("GET", internal.URL+"/v1/api-keys/self", nil)
		req.Header.Set("Authorization", "Bearer "+bsec)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	// Still external until a second admin approves: flipping the flag alone gives no relief.
	if got := viaInternal(); got != 401 {
		t.Fatalf("pending ecosystem on internal door: %d want 401", got)
	}
	if err := svc.ApproveKeyType(ctx, id, other, "r3"); err != nil {
		t.Fatal(err)
	}
	if got := viaInternal(); got != 200 {
		t.Fatalf("ecosystem bearer on internal door: %d want 200", got)
	}
	if r := w.do(t, &http.Client{}, "GET", "/v1/api-keys/self", "", bearer(bsec)); r.StatusCode != 401 {
		t.Fatalf("ecosystem bearer on public door: %d want 401", r.StatusCode)
	}
	if r := s.do(t, w, "GET", "/v1/api-keys/self", "", time.Now(), "nonce-eco-00001", nil); r.StatusCode != 200 {
		t.Fatalf("ecosystem signed on public door: %d", r.StatusCode)
	}
	// Ecosystem keys never carry scopes beyond payment:create / payment:read.
	_, k := createKey(t, w, owner, `{"name":"rep","scopes":["report:read"]}`)
	if err := svc.RequestKeyType(ctx, k["id"].(string), "ecosystem", root, "r4"); err == nil {
		t.Fatal("report:read key must not become ecosystem")
	}
}

func (w *world) userID(t *testing.T, email string) string {
	t.Helper()
	var id string
	if err := w.db.QueryRow(t.Context(), `SELECT id::text FROM users WHERE lower(email) = lower($1)`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
