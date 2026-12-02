package dana

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/gateway"
)

// RunUAT replays "Skenario Functional Test - QRIS MPM" against the DANA sandbox (docs/integrations/dana.md, UAT).
// Sandbox host and core mode only: it deliberately sends broken requests (bad signature, missing header).
//
// Actions: auto (every scenario that needs no payment), qr (a QR to scan or pay by hand), pending (18.15: Query of a
// scanned but unpaid QR), paid (18.17: Query after payment), refund (18.22 in progress, then 18.21 full refund).
func (a *Adapter) RunUAT(ctx context.Context, action, ref string) ([]gateway.UATStep, error) {
	if a.cfg.BaseURL != SandboxURL || a.cfg.Mode != ModeCore {
		return nil, errors.New("dana uat: only against the sandbox host in core mode")
	}
	if action != "auto" && action != "qr" {
		if _, ok := LongRef(ref); !ok {
			return nil, errUATRef
		}
	}
	base := a.cfg.HTTP.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	rec := &recorder{base: base}
	cp := *a // a copy, so the live adapter's client never carries the tampering transport
	cp.cfg.HTTP = &http.Client{Timeout: a.cfg.HTTP.Timeout, Transport: rec}
	u := &uatRun{a: &cp, rec: rec}
	mid := a.cfg.MerchantID

	switch action {
	case "auto":
		_, r := newRef()
		env := u.call(ctx, pathGenerate, cp.generatePayload(r, uatAmount), func(h http.Header) {
			h.Set("X-SIGNATURE", base64.StdEncoding.EncodeToString(make([]byte, 256)))
		})
		u.add("18.2", "Unauthorized Signature", false, "4014700", env.ResponseCode)

		_, r = newRef()
		env = u.call(ctx, pathGenerate, cp.generatePayload(r, uatAmount), func(h http.Header) { h.Set("X-TIMESTAMP", "") })
		u.add("18.3", "Missing Mandatory Field (X-TIMESTAMP kosong)", false, "4004702", env.ResponseCode)

		_, r = newRef()
		p := cp.generatePayload(r, uatAmount)
		p["amount"] = money{fmt.Sprint(uatAmount), "IDR"} // no decimals
		env = u.call(ctx, pathGenerate, p, nil)
		u.add("18.4", "Invalid Field Format (amount tanpa desimal)", false, "4004701", env.ResponseCode)

		// Observed 2 Dec 2026: the sandbox accepts a repeated X-EXTERNAL-ID, even for an identical request.
		ext := strings.ReplaceAll(uuid.NewString(), "-", "")
		same := func(h http.Header) { h.Set("X-EXTERNAL-ID", ext) }
		_, r = newRef()
		u.call(ctx, pathGenerate, cp.generatePayload(r, uatAmount), same)
		_, r = newRef()
		env = u.call(ctx, pathGenerate, cp.generatePayload(r, uatAmount), same)
		u.add("18.5", "X-EXTERNAL-ID sama (request kedua)", true, "4094700", env.ResponseCode)

		_, unpaid := newRef()
		env = u.call(ctx, pathGenerate, cp.generatePayload(unpaid, uatAmount), nil)
		u.add("18.6", "Generate QR", false, rcGenerateOK, env.ResponseCode)
		qrc := env.QRContent

		// ASPI 48–50 are issuer-side: EraPay as acquirer never calls them. Sent anyway as evidence of whether the DANA
		// sandbox opens them to a merchant. Paths follow Generate's .htm pattern; DANA documents none of them.
		_, r = newRef()
		env = u.call(ctx, pathDecode, map[string]any{"partnerReferenceNo": r, "qrContent": qrc, "merchantId": mid, "scanTime": timestamp(a.cfg.Now())}, nil)
		u.issuer("TC-48-P", "Decode QR valid (sisi issuer)", env)
		broken := qrc
		if len(broken) > 4 {
			broken = broken[:len(broken)-4] + "0000" // wrong CRC (tag 63)
		}
		_, r = newRef()
		env = u.call(ctx, pathDecode, map[string]any{"partnerReferenceNo": r, "qrContent": broken, "merchantId": mid, "scanTime": timestamp(a.cfg.Now())}, nil)
		u.issuer("TC-48-N", "Decode QR dengan CRC salah (sisi issuer)", env)
		env = u.call(ctx, pathApplyOTT, map[string]any{"userResources": []string{"OTT"}}, nil)
		u.issuer("TC-49-P", "Apply OTT (sisi issuer)", env)
		env = u.call(ctx, pathApplyOTT, map[string]any{"userResources": []string{}}, nil)
		u.issuer("TC-49-N", "Apply OTT tanpa userResources (sisi issuer)", env)
		_, r = newRef()
		env = u.call(ctx, pathPaymentH2H, map[string]any{"partnerReferenceNo": r, "merchantId": mid, "amount": money{fmtMoney(uatAmount), "IDR"}}, nil)
		u.issuer("TC-50-P", "Payment Host to Host (sisi issuer)", env)
		_, r = newRef()
		env = u.call(ctx, pathPaymentH2H, map[string]any{"partnerReferenceNo": r, "merchantId": mid, "amount": money{"99999999999999.00", "IDR"}}, nil)
		u.issuer("TC-50-N", "Payment Host to Host melebihi limit (sisi issuer)", env)

		u.notifyNegative(unpaid)

		// A wrong merchantId answers 4004701 "Merchant Not Valid"; 4044708 "Invalid Merchant" comes from a wrong storeId.
		_, r = newRef()
		p = cp.generatePayload(r, uatAmount)
		p["storeId"] = "uat_unknown_shop"
		env = u.call(ctx, pathGenerate, p, nil)
		u.add("18.7", "Invalid Merchant (storeId tidak dikenal)", false, "4044708", env.ResponseCode)

		_, r = newRef()
		env = u.query(ctx, r)
		u.add("18.16", "Query Transaction Not Found", false, rcQueryNotFound, env.ResponseCode)

		env = u.call(ctx, pathCancel, map[string]any{"originalPartnerReferenceNo": unpaid, "merchantId": mid, "reason": "UAT cancel"}, nil)
		u.add("18.19", "Cancel (QR belum dibayar)", false, "2005700", env.ResponseCode)

		env = u.call(ctx, pathCancel, map[string]any{"originalPartnerReferenceNo": "2025700", "merchantId": mid, "reason": "UAT cancel"}, nil)
		u.add("18.20", "Cancel In Progress (ref 2025700)", true, "2025700", env.ResponseCode)

		// Not a sheet row: the negative case per ASPI API handed to DANA (docs/integrations/dana-uat-qris-mpm-testcases.md).
		// Observed 2 Dec 2026: the sandbox answers 2005700 for a reference that never existed.
		_, r = newRef()
		env = u.call(ctx, pathCancel, map[string]any{"originalPartnerReferenceNo": r, "merchantId": mid, "reason": "UAT cancel"}, nil)
		u.add("TC-57-N", "Cancel transaksi yang tidak ada", true, "4045701", env.ResponseCode)
	case "qr":
		_, r := newRef()
		env := u.call(ctx, pathGenerate, cp.generatePayload(r, uatAmount), nil)
		s := u.add("QR", fmt.Sprintf("QR Rp%d untuk dipindai/dibayar", uatAmount), false, rcGenerateOK, env.ResponseCode)
		s.QR, s.Ref = env.QRContent, r
	case "pending":
		// The DANA order only exists once the QR is scanned, so this needs a scanned but unpaid QR.
		env := u.query(ctx, ref)
		u.addOK("18.15", "Query Pending Transaction (QR dipindai, belum dibayar)", "2005500 / status 01",
			env.ResponseCode+" / status "+env.LatestTransactionStatus, env.ResponseCode == rcQueryOK && env.LatestTransactionStatus == "01")
	case "paid":
		env := u.query(ctx, ref)
		u.addOK("18.17", "Pembayaran lunas (Query); bukti Finish Notify ada di log callback server", "2005500 / status 00",
			env.ResponseCode+" / status "+env.LatestTransactionStatus, env.ResponseCode == rcQueryOK && env.LatestTransactionStatus == "00")
	case "refund":
		refund := func(amount string) envelope {
			_, rno := newRef()
			return u.call(ctx, pathRefund, map[string]any{"merchantId": mid, "originalPartnerReferenceNo": ref, "partnerRefundNo": rno,
				"refundAmount": money{amount, "IDR"}, "reason": "UAT refund"}, nil)
		}
		// In-progress first: the full refund afterwards would leave nothing to refund.
		env := refund("225800.00")
		u.add("18.22", "Refund In Progress (nominal 225800.00)", true, "2025800", env.ResponseCode)
		// Before the full refund, so a rejection can only be the excess amount. DANA answers 4035802 (observed 2 Dec 2026),
		// not ASPI's 4045813 Invalid Amount.
		env = refund(fmtMoney(2 * uatAmount))
		u.add("TC-58-N", "Refund melebihi nominal transaksi", true, "4035802", env.ResponseCode)
		env = refund(fmtMoney(uatAmount))
		u.add("18.21", "Refund Success (penuh)", false, "2005800", env.ResponseCode)
	default:
		return nil, errUATRef
	}
	return u.steps, nil
}

const (
	uatAmount      = 1000 // rupiah
	pathCancel     = "/v1.0/debit/cancel.htm"
	pathRefund     = "/v1.0/debit/refund.htm"
	pathDecode     = "/v1.0/qr/qr-mpm-decode.htm"
	pathApplyOTT   = "/v1.0/qr/apply-ott.htm"
	pathPaymentH2H = "/v1.0/qr/qr-mpm-payment.htm"
)

// issuer records an issuer-side probe (ASPI 48–50). It passes when DANA does NOT serve the call to a merchant
// (observed 2 Dec 2026: 48 and 49 demand Authorization-Customer, a payer token; 50 answers HTTP 200 with no body),
// which is the evidence that the row is N/A for an acquirer.
func (u *uatRun) issuer(no, name string, env envelope) {
	got := env.ResponseCode
	if got == "" {
		got = fmt.Sprintf("HTTP %d tanpa isi", u.rec.status)
	}
	u.addOK(no, name, "tidak dilayani untuk merchant (N/A)", got, u.rec.status != 0 && !strings.HasPrefix(env.ResponseCode, "2")).Optional = true
}

// notifyNegative is the negative Payment Notification case (ASPI 52, DANA 56). DANA is the sender, so it is shown on
// EraPay's own verifier: the same VerifyWebhook, keyed with EraPay's public key so a correctly signed control can
// pass. The control must pass and the tampered copy must be refused; the webhook endpoint answers that refusal HTTP 400.
func (u *uatRun) notifyNegative(ref string) {
	v := *u.a
	v.pub = &u.a.priv.PublicKey
	body, _ := json.Marshal(map[string]any{"originalPartnerReferenceNo": ref, "merchantId": u.a.cfg.MerchantID,
		"latestTransactionStatus": "00", "amount": money{fmtMoney(uatAmount), "IDR"}})
	ts := timestamp(u.a.cfg.Now())
	good, err := v.sign(stringToSign(http.MethodPost, pathNotify, body, ts))
	h := http.Header{"X-Timestamp": {ts}, "Content-Type": {"application/json"}}
	h.Set("X-SIGNATURE", good)
	_, ctrl := v.VerifyWebhook(h, pathNotify, body)
	raw, _ := base64.StdEncoding.DecodeString(good)
	if len(raw) > 0 {
		raw[0] ^= 0xff
	}
	h.Set("X-SIGNATURE", base64.StdEncoding.EncodeToString(raw))
	_, bad := v.VerifyWebhook(h, pathNotify, body)
	refused := errors.Is(bad, gateway.ErrInvalidSignature)
	got := "diterima"
	if refused {
		got = "ditolak (HTTP 400)"
	}
	u.steps = append(u.steps, gateway.UATStep{No: "TC-56-N", Name: "Notifikasi dengan signature salah (verifikator EraPay)", Optional: true,
		Expected: "ditolak (HTTP 400)", Got: got, OK: err == nil && ctrl == nil && refused, URL: "POST " + pathNotify + " (callback EraPay, diuji tanpa jaringan)",
		Request: dumpHeader(h) + "\n" + pretty(string(body)),
		Response: fmt.Sprintf("Signature benar (kontrol): %s\nSignature salah: %v\nKunci uji: public key EraPay sendiri; private key DANA tidak ada pada kami.", verdict(ctrl), bad)})
}

func verdict(err error) string {
	if err == nil {
		return "diterima"
	}
	return "ditolak: " + err.Error()
}

var errUATRef = errors.New("dana uat: unknown action or reference")

func newRef() (id, ref string) {
	id = uuid.NewString()
	ref, _ = shortRef(id)
	return id, ref
}

type uatRun struct {
	a     *Adapter
	rec   *recorder
	steps []gateway.UATStep
}

// call sends one signed POST through the adapter (same signing as production), with optional header tampering.
func (u *uatRun) call(ctx context.Context, path string, payload any, mutate func(http.Header)) envelope {
	u.rec.mutate = mutate
	defer func() { u.rec.mutate = nil }()
	env, _, _ := u.a.do(ctx, path, payload, "")
	return env
}

// query is GetPayment's request, sent through call so the raw answer is kept.
func (u *uatRun) query(ctx context.Context, ref string) envelope {
	return u.call(ctx, pathQuery, map[string]string{"originalPartnerReferenceNo": ref, "serviceCode": serviceQRISMPM, "merchantId": u.a.cfg.MerchantID}, nil)
}

func (u *uatRun) add(no, name string, optional bool, want, got string) *gateway.UATStep {
	ok := got == want
	if got == "" && u.rec.status != 0 {
		got = fmt.Sprintf("HTTP %d", u.rec.status) // no SNAP body, e.g. a path DANA does not serve
	}
	s := u.addOK(no, name, want, got, ok)
	s.Optional = optional
	return s
}

// addOK records the last exchange as the evidence of one scenario.
func (u *uatRun) addOK(no, name, want, got string, ok bool) *gateway.UATStep {
	u.steps = append(u.steps, gateway.UATStep{No: no, Name: name, Expected: want, Got: got, OK: ok, URL: u.rec.url,
		Request: u.rec.reqH + "\n" + pretty(u.rec.reqB), Response: fmt.Sprintf("HTTP %d\n%s", u.rec.status, pretty(u.rec.respB))})
	return &u.steps[len(u.steps)-1]
}

func pretty(s string) string {
	var b bytes.Buffer
	if json.Indent(&b, []byte(s), "", "  ") != nil {
		return s
	}
	return b.String()
}

// recorder applies a scenario's header tampering after signing and keeps the last exchange as evidence.
// The private key never passes through it; X-SIGNATURE is single use and is evidence DANA asks for.
type recorder struct {
	base            http.RoundTripper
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
	resp, err := r.base.RoundTrip(req)
	if err != nil {
		r.respB = "transport error: " + err.Error()
		return nil, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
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

var _ gateway.UATRunner = (*Adapter)(nil)
