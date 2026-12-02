//go:build danauat

// Runner for the ASPI SNAP Developer Site sandbox, QR MPM "Aplikasi Pengujian" (asked by DANA after its own UAT,
// 2 Des 2026; docs/integrations/aspi-snap-qris-mpm.md). It talks to ASPI, not DANA, so it uses the standard paths and
// service codes. Token and signatures come from the sandbox's own utilities endpoints, so no signing code is needed.
//
// Credentials from the repo .env: ASPI_CLIENT_ID, ASPI_CLIENT_SECRET, ASPI_PRIVATE_KEY (menu Request Aplikasi
// Pengujian). Run from services/api:
//
//	go test -tags danauat -run TestASPI -v -count=1 ./internal/gateway/dana/
//
// Each of the 8 APIs gets one positive call (sample body from the portal) and one negative call (corrupted
// X-SIGNATURE, expect 401). Evidence goes to ASPI_UAT_OUT (default: a new temp dir) as one .md file; the access
// token and signatures are masked.
package dana

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const aspiBase = "https://apidevportal.aspi-indonesia.or.id:44310"

type aspiCall struct {
	status int
	body   string
}

func TestASPI(t *testing.T) {
	loadDotEnv(t)
	id, secret, priv := os.Getenv("ASPI_CLIENT_ID"), os.Getenv("ASPI_CLIENT_SECRET"), os.Getenv("ASPI_PRIVATE_KEY")
	if id == "" || secret == "" || priv == "" {
		t.Fatal("ASPI_CLIENT_ID, ASPI_CLIENT_SECRET, ASPI_PRIVATE_KEY must be set in .env")
	}
	dir := os.Getenv("ASPI_UAT_OUT")
	if dir == "" {
		dir, _ = os.MkdirTemp("", "aspi-uat-*")
	}
	out, err := os.Create(filepath.Join(dir, "aspi-uat-"+time.Now().Format("20060102-150405")+".md"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { out.Close(); fmt.Println("ASPI evidence:", out.Name()) }()
	fmt.Fprintf(out, "# ASPI SNAP sandbox, QR MPM Aplikasi Pengujian %s\n\nHost: `%s`\n\n", time.Now().Format(time.RFC3339), aspiBase)

	wib := time.FixedZone("WIB", 7*3600)
	now := func() string { return time.Now().In(wib).Format("2006-01-02T15:04:05-07:00") }
	post := func(path string, h map[string]string, body string) aspiCall {
		req, _ := http.NewRequest(http.MethodPost, aspiBase+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range h {
			req.Header.Set(k, v)
		}
		resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return aspiCall{resp.StatusCode, string(b)}
	}

	ts := now()
	sa := post("/api/v1.0/utilities/signature-auth", map[string]string{"X-TIMESTAMP": ts, "X-CLIENT-KEY": id, "Private_Key": priv}, "")
	authSig := jsonField(sa.body, "signature")
	if authSig == "" {
		t.Fatalf("signature-auth HTTP %d: %s", sa.status, sa.body)
	}
	tok := post("/api/v1.0/access-token/b2b", map[string]string{"X-TIMESTAMP": ts, "X-CLIENT-KEY": id, "X-SIGNATURE": authSig},
		`{"grantType":"client_credentials","additionalInfo":{}}`)
	token := jsonField(tok.body, "accessToken")
	if token == "" {
		t.Fatalf("access-token/b2b HTTP %d: %s", tok.status, tok.body)
	}
	fmt.Fprintf(out, "## Access Token B2B\n\nHTTP %d, responseCode `%s`\n\n", tok.status, jsonField(tok.body, "responseCode"))
	mask := func(s string) string {
		return strings.NewReplacer(token, "<accessToken>", authSig, "<signature>").Replace(s)
	}

	ref := time.Now().In(wib).Format("20060102150405")
	cases := []struct{ no, name, path, sc, body string }{
		{"47", "Generate QR MPM", "qr-mpm-generate", "47", `{"partnerReferenceNo":"ERA` + ref + `","amount":{"value":"1000.00","currency":"IDR"},"feeAmount":{"value":"0.00","currency":"IDR"},"merchantId":"merch00001","subMerchantId":"310928924949487","storeId":"abcd","terminalId":"213141251124","validityPeriod":"` + time.Now().In(wib).Add(15*time.Minute).Format("2006-01-02T15:04:05-07:00") + `","additionalInfo":{"deviceId":"12345679237","channel":"mobilephone"}}`},
		{"48", "Decode QR MPM", "qr-mpm-decode", "48", `{"partnerReferenceNo":"ERA` + ref + `","qrContent":"00020101....","amount":{"value":"1000.00","currency":"IDR"},"merchantId":"merch00001","subMerchantId":"23489182303312","scanTime":"` + now() + `","additionalInfo":{"deviceId":"12345679237","channel":"mobilephone"}}`},
		{"49", "Payment Redirect (Apply OTT)", "apply-ott", "49", `{"userResources":["OTT"],"additionalInfo":{"deviceId":"12345679237","channel":"mobilephone"}}`},
		{"50", "Payment Host to Host", "qr-mpm-payment", "50", `{"partnerReferenceNo":"ERA` + ref + `","merchantId":"merch00001","subMerchantId":"310928924949487","amount":{"value":"1000.00","currency":"IDR"},"feeAmount":{"value":"0.00","currency":"IDR"},"otp":"12345678","verificationId":"310928924949487","additionalInfo":{"deviceId":"12345679237","channel":"mobilephone"}}`},
		{"51", "Query Payment", "qr-mpm-query", "51", `{"originalPartnerReferenceNo":"ERA` + ref + `","serviceCode":"47","merchantId":"merch00001","subMerchantId":"310928924949487","additionalInfo":{"deviceId":"12345679237","channel":"mobilephone"}}`},
		{"52", "Payment Notification", "qr-mpm-notify", "52", `{"originalReferenceNo":"2020102977770000000009","originalPartnerReferenceNo":"ERA` + ref + `","latestTransactionStatus":"00","transactionStatusDesc":"success","customerNumber":"17081945","accountType":"tabungan","destinationNumber":"2000200202","destinationAccountName":"John Doe","amount":{"value":"1000.00","currency":"IDR"},"sessionId":"0UYEB77329002HY","bankCode":"002","externalStoreId":"124928924949487","additionalInfo":{"deviceId":"12345679237","channel":"mobilephone"}}`},
		{"77", "Cancel Payment", "qr-mpm-cancel", "77", `{"originalPartnerReferenceNo":"ERA` + ref + `","merchantId":"merch00001","subMerchantId":"310928924949487","externalStoreId":"124928924949487","reason":"cancel reason","amount":{"value":"1000.00","currency":"IDR"},"additionalInfo":{"deviceId":"12345679237","channel":"mobilephone"}}`},
		{"78", "Refund Payment", "qr-mpm-refund", "78", `{"merchantId":"merch00001","subMerchantId":"310928924949487","externalStoreId":"124928924949487","originalPartnerReferenceNo":"ERA` + ref + `","partnerRefundNo":"RF` + ref + `","refundAmount":{"value":"1000.00","currency":"IDR"},"reason":"Customer complain","additionalInfo":{"deviceId":"12345679237","channel":"mobilephone"}}`},
	}
	n := 0
	for _, c := range cases {
		path := "/api/v1.0/qr/" + c.path
		for _, negative := range []bool{false, true} {
			n++
			ts := now()
			ss := post("/api/v1.0/utilities/signature-service", map[string]string{"X-TIMESTAMP": ts, "X-CLIENT-SECRET": secret,
				"HttpMethod": "POST", "EndpoinUrl": path, "AccessToken": token}, c.body)
			sig := jsonField(ss.body, "signature")
			if sig == "" {
				t.Fatalf("signature-service %s HTTP %d: %s", path, ss.status, ss.body)
			}
			tc, want := "TC-"+c.sc+"-P", "200"+c.sc+"00"
			if negative {
				sig, tc, want = "x"+sig[1:], "TC-"+c.sc+"-N", "401"+c.sc+"00"
			}
			extID := fmt.Sprintf("%s%04d", ref, n)
			h := map[string]string{"Authorization": "Bearer " + token, "X-TIMESTAMP": ts, "X-SIGNATURE": sig, "X-PARTNER-ID": id,
				"X-EXTERNAL-ID": extID, "CHANNEL-ID": "95221", "ORIGIN": "erapay.id"}
			r := post(path, h, c.body)
			got := jsonField(r.body, "responseCode")
			verdict := "PASS"
			if got != want {
				verdict = "FAIL"
			}
			t.Logf("%-9s %-30s want %s got %s (HTTP %d) %s", tc, c.name, want, got, r.status, verdict)
			fmt.Fprintf(out, "## %s %s (%s)\n\nExpected `%s`, got `%s` (HTTP %d) → **%s**\n\n`POST %s%s`\n\nHeaders: X-TIMESTAMP `%s`, X-PARTNER-ID `<client id>`, X-EXTERNAL-ID `%s`, CHANNEL-ID `95221`, Authorization `Bearer <accessToken>`, X-SIGNATURE `%s`\n\nRequest:\n```json\n%s\n```\nResponse:\n```json\n%s\n```\n\n",
				tc, c.name, map[bool]string{false: "positif", true: "negatif: X-SIGNATURE dirusak"}[negative], want, got, r.status, verdict,
				aspiBase, path, ts, extID, map[bool]string{false: "<signature>", true: "<signature dirusak>"}[negative], pretty(c.body), mask(pretty(r.body)))
		}
	}
}

// jsonField returns the first string value whose key matches name, case-insensitively, at any depth.
func jsonField(body, name string) string {
	var v any
	if json.Unmarshal([]byte(body), &v) != nil {
		return ""
	}
	var walk func(any) string
	walk = func(v any) string {
		if m, ok := v.(map[string]any); ok {
			for k, x := range m {
				if s, ok := x.(string); ok && strings.EqualFold(k, name) {
					return s
				}
			}
			for _, x := range m {
				if s := walk(x); s != "" {
					return s
				}
			}
		}
		return ""
	}
	return walk(v)
}
