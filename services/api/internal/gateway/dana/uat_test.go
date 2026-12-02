//go:build danauat

// UAT runner for "Skenario Functional Test - QRIS MPM" against the DANA sandbox, core mode (docs/integrations/dana.md, UAT).
// It is not part of `go test ./...`; it calls the real sandbox.
//
// Credentials: the dana/sandbox row of the LOCAL database, opened with ERAPAY_DATABASE_URL and ERAPAY_ENCRYPTION_KEY
// from the repo .env. Run from services/api:
//
//	go test -tags danauat -run TestUAT -v -count=1 -timeout 30m ./internal/gateway/dana/
//
// DANA_UAT_PAY=1 adds the paid scenarios (18.17, 18.21, 18.22): the runner prints a QR string, waits up to 10 minutes
// for a manual payment, then refunds it. Evidence (URL, request, response per scenario, for the xlsx columns E-H) is
// written to DANA_UAT_OUT, default a new temp dir; its path is printed at the end. The private key is never written.
package dana

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/gateway"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/gwcred"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/secretbox"
)

const (
	uatAmount  = 1000 // rupiah
	pathCancel = "/v1.0/debit/cancel.htm"
	pathRefund = "/v1.0/debit/refund.htm"
)

// recorder applies a scenario's header tampering after signing and keeps the last exchange as evidence.
type recorder struct {
	mutate          func(http.Header)
	url, reqH, reqB string
	status          int
	respB           string
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	if r.mutate != nil {
		r.mutate(req.Header)
	}
	body, _ := io.ReadAll(req.Body)
	req.Body = io.NopCloser(bytes.NewReader(body))
	r.url, r.reqB, r.reqH, r.status, r.respB = req.URL.String(), string(body), dumpHeader(req.Header), 0, ""
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	r.status, r.respB = resp.StatusCode, string(raw)
	return resp, nil
}

func dumpHeader(h http.Header) string {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s: %s\n", k, strings.Join(h[k], ","))
	}
	return b.String()
}

type uat struct {
	t   *testing.T
	a   *Adapter
	rec *recorder
	out *os.File
}

// record writes the last exchange under the scenario number and reports PASS when got equals want.
func (u *uat) record(no, name, want, got string) {
	verdict := "PASS"
	if got != want {
		verdict = "FAIL"
	}
	u.t.Logf("%s %-40s want %s got %s  %s", no, name, want, got, verdict)
	fmt.Fprintf(u.out, "## %s %s\n\nExpected: `%s`, got: `%s` → **%s**\n\nURL: `%s`\n\nRequest headers:\n```\n%s```\nRequest body:\n```json\n%s\n```\nResponse (HTTP %d):\n```json\n%s\n```\n\n",
		no, name, want, got, verdict, u.rec.url, u.rec.reqH, u.rec.reqB, u.rec.status, u.rec.respB)
}

// call sends one signed POST through the adapter (same signing as production), with optional header tampering.
func (u *uat) call(path string, payload any, mutate func(http.Header)) envelope {
	u.rec.mutate = mutate
	defer func() { u.rec.mutate = nil }()
	env, _, _ := u.a.do(context.Background(), path, payload, "")
	return env
}

func newRef() (id, ref string) {
	id = uuid.NewString()
	ref, _ = shortRef(id)
	return id, ref
}

func TestUAT(t *testing.T) {
	a, rec := uatAdapter(t)
	dir := os.Getenv("DANA_UAT_OUT")
	if dir == "" {
		dir, _ = os.MkdirTemp("", "dana-uat-*")
	}
	out, err := os.Create(filepath.Join(dir, "uat-"+time.Now().Format("20060102-150405")+".md"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { out.Close(); fmt.Println("UAT evidence:", out.Name()) }()
	fmt.Fprintf(out, "# DANA QRIS MPM UAT (sandbox, core) %s\n\n", time.Now().Format(time.RFC3339))
	u := &uat{t: t, a: a, rec: rec, out: out}
	mid := a.cfg.MerchantID

	// 18.2-18.4: the uat-script's triggers (Gapura); whether QRIS core answers the same is what this checks.
	_, ref := newRef()
	env := u.call(pathGenerate, a.generatePayload(ref, uatAmount), func(h http.Header) {
		h.Set("X-SIGNATURE", base64.StdEncoding.EncodeToString(make([]byte, 256)))
	})
	u.record("18.2", "Unauthorized Signature", "4014700", env.ResponseCode)

	_, ref = newRef()
	env = u.call(pathGenerate, a.generatePayload(ref, uatAmount), func(h http.Header) { h.Set("X-TIMESTAMP", "") })
	u.record("18.3", "Missing Mandatory Field (X-TIMESTAMP)", "4004702", env.ResponseCode)

	_, ref = newRef()
	p := a.generatePayload(ref, uatAmount)
	p["amount"] = money{"1000", "IDR"} // no decimals
	env = u.call(pathGenerate, p, nil)
	u.record("18.4", "Invalid Field Format (amount)", "4004701", env.ResponseCode)

	// Observed 2 Dec 2026: the sandbox accepts a repeated X-EXTERNAL-ID on Generate, even for an identical request.
	ext := strings.ReplaceAll(uuid.NewString(), "-", "")
	sameExt := func(h http.Header) { h.Set("X-EXTERNAL-ID", ext) }
	_, ref = newRef()
	u.call(pathGenerate, a.generatePayload(ref, uatAmount), sameExt)
	_, ref = newRef()
	env = u.call(pathGenerate, a.generatePayload(ref, uatAmount), sameExt)
	u.record("18.5", "Same X-EXTERNAL-ID (second request)", "4094700", env.ResponseCode)

	unpaidID, unpaidRef := newRef()
	env = u.call(pathGenerate, a.generatePayload(unpaidRef, uatAmount), nil)
	u.record("18.6", "Generate QR", rcGenerateOK, env.ResponseCode)

	_, ref = newRef()
	p = a.generatePayload(ref, uatAmount)
	// Sandbox: a wrong merchantId answers 4004701 "Merchant Not Valid"; 4044708 "Invalid Merchant" comes from a wrong storeId.
	p["storeId"] = "uat_unknown_shop"
	env = u.call(pathGenerate, p, nil)
	u.record("18.7", "Invalid Merchant (unknown storeId)", "4044708", env.ResponseCode)

	// Known: the sandbox answers 4045501 for a QR that was never scanned; recorded as is.
	_, _ = a.GetPayment(context.Background(), gateway.QueryRequest{Reference: unpaidID})
	u.record("18.15", "Query Pending Transaction", rcQueryOK, gjson(rec.respB, "responseCode"))

	_, _ = a.GetPayment(context.Background(), gateway.QueryRequest{Reference: uuid.NewString()})
	u.record("18.16", "Query Transaction Not Found", rcQueryNotFound, gjson(rec.respB, "responseCode"))

	// Whether Cancel closes an unpaid QR is unconfirmed (dana.md); this run is how we find out.
	env = u.call(pathCancel, map[string]any{"originalPartnerReferenceNo": unpaidRef, "merchantId": mid, "reason": "UAT cancel"}, nil)
	u.record("18.19", "Cancel (unpaid QR)", "2005700", env.ResponseCode)

	env = u.call(pathCancel, map[string]any{"originalPartnerReferenceNo": "2025700", "merchantId": mid, "reason": "UAT cancel"}, nil)
	u.record("18.20", "Cancel In Progress (magic ref 2025700)", "2025700", env.ResponseCode)

	if os.Getenv("DANA_UAT_PAY") != "1" {
		t.Log("DANA_UAT_PAY != 1: paid scenarios 18.17, 18.21, 18.22 skipped")
		return
	}
	paidID, paidRef := newRef()
	env = u.call(pathGenerate, a.generatePayload(paidRef, uatAmount), nil)
	if env.QRContent == "" {
		t.Fatalf("generate for payment failed: %s %s", env.ResponseCode, env.ResponseMessage)
	}
	fmt.Printf("\n=== BAYAR QR INI (Rp%d, partnerReferenceNo %s) ===\n%s\n=== menunggu maks 10 menit ===\n\n", uatAmount, paidRef, env.QRContent)
	paid := false
	for deadline := time.Now().Add(10 * time.Minute); time.Now().Before(deadline); time.Sleep(5 * time.Second) {
		if q, err := a.GetPayment(context.Background(), gateway.QueryRequest{Reference: paidID}); err == nil && q.RawStatus == "00" {
			paid = true
			break
		}
	}
	u.record("18.17", "Paid (Query after payment; Finish Notify is in the server's webhook capture)", "00", gjson(rec.respB, "latestTransactionStatus"))
	if !paid {
		t.Fatal("QR not paid within 10 minutes; refund scenarios skipped")
	}

	refund := func(amount string) envelope {
		_, rno := newRef()
		return u.call(pathRefund, map[string]any{"merchantId": mid, "originalPartnerReferenceNo": paidRef, "partnerRefundNo": rno,
			"refundAmount": money{amount, "IDR"}, "reason": "UAT refund"}, nil)
	}
	// In-progress first: the full refund afterwards would leave nothing to refund.
	env = refund("225800.00")
	u.record("18.22", "Refund In Progress (magic amount 225800.00)", "2025800", env.ResponseCode)
	env = refund(fmtMoney(uatAmount))
	u.record("18.21", "Refund Success", "2005800", env.ResponseCode)
}

// gjson reads one top-level string field of a JSON body (enough for responseCode/status in evidence checks).
func gjson(body, key string) string {
	var env map[string]any
	_ = json.Unmarshal([]byte(body), &env)
	s, _ := env[key].(string)
	return s
}

// uatAdapter builds the core-mode adapter from the local database's DANA sandbox credentials.
func uatAdapter(t *testing.T) (*Adapter, *recorder) {
	loadDotEnv(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("ERAPAY_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	key, err := secretbox.ParseKey(os.Getenv("ERAPAY_ENCRYPTION_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	box, err := secretbox.New(key)
	if err != nil {
		t.Fatal(err)
	}
	c, ok, err := gwcred.NewService(pool, box, "sandbox", nil, nil).Load(ctx, Code, "sandbox")
	if err != nil || !ok {
		t.Fatalf("no DANA sandbox credentials in the local database (ok=%v err=%v)", ok, err)
	}
	if c["mode"] != "" && c["mode"] != ModeCore {
		t.Fatalf("DANA sandbox credentials are in mode %q; this sheet needs core", c["mode"])
	}
	rec := &recorder{}
	a, err := New(Config{BaseURL: SandboxURL, MerchantID: c["merchant_id"], ClientID: c["client_id"], StoreID: c["store_id"],
		ChannelID: c["channel_id"], PrivateKeyPEM: c["private_key"], HTTP: &http.Client{Timeout: 12 * time.Second, Transport: rec}})
	if err != nil {
		t.Fatal(err)
	}
	return a, rec
}

// loadDotEnv reads KEY=VALUE lines of the nearest .env upwards into the process env (existing vars win).
func loadDotEnv(t *testing.T) {
	dir, _ := os.Getwd()
	for ; ; dir = filepath.Dir(dir) {
		f, err := os.Open(filepath.Join(dir, ".env"))
		if err == nil {
			defer f.Close()
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 1<<20), 1<<20)
			for sc.Scan() {
				k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
				k = strings.TrimSpace(k)
				if ok && !strings.HasPrefix(k, "#") && os.Getenv(k) == "" {
					os.Setenv(k, strings.Trim(strings.TrimSpace(v), `"'`))
				}
			}
			return
		}
		if filepath.Dir(dir) == dir {
			t.Fatal(".env not found")
		}
	}
}
