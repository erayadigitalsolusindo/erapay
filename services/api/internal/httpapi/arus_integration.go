package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/apikey"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/auth"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/gwaccount"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/onboarding"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/outbound"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/qrisgate"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/routing"
)

func (d Deps) requireARUSProvisionToken(next http.Handler) http.Handler {
	return requireBearer(d.ARUSProvisionToken, next)
}

// requireARUSKeyToken: token TERPISAH khusus penerbitan API key, agar bocornya token provisioning tidak memberi hak itu.
func (d Deps) requireARUSKeyToken(next http.Handler) http.Handler {
	return requireBearer(d.ARUSKeyToken, next)
}

func requireBearer(want string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == r.Header.Get("Authorization") || subtle.ConstantTimeCompare([]byte(token), []byte(want)) != 1 {
			writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "integration authentication required", false)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// arusKeyName menandai key yang diterbitkan lewat integrasi ini; hanya satu yang boleh aktif per merchant.
const arusKeyName = "ARUS (otomatis)"

// arusIssueKey: POST /v1/integrations/arus/tenants/{tenant_id}/api-key — server-to-server.
// Menerbitkan API key pembayaran (payment:create + payment:read saja, tanpa payout) untuk merchant yang sudah
// tertaut DAN disetujui. Secret hanya ada di respons ini. Bila key ARUS aktif sudah ada: 409 (rotasi lewat dashboard ERAPAY).
func (d Deps) arusIssueKey(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	if err != nil || d.Onboarding == nil || d.APIKeys == nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid tenant_id or key issuing disabled", false)
		return
	}
	link, err := d.Onboarding.ARUSTenantStatus(r.Context(), tenantID)
	if errors.Is(err, onboarding.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "tenant is not linked", false)
		return
	}
	if err == nil && link.MerchantStatus != "approved" {
		writeError(w, r, http.StatusConflict, "MERCHANT_NOT_APPROVED", "merchant must be approved before an API key can be issued", false)
		return
	}
	var keys []apikey.Key
	if err == nil {
		keys, err = d.APIKeys.List(r.Context(), link.MerchantID.String())
	}
	if err != nil {
		d.Log.Error("arus issue key", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	now := time.Now()
	for _, k := range keys {
		if k.Name == arusKeyName && k.RevokedAt == nil && (k.ExpiresAt == nil || k.ExpiresAt.After(now)) {
			writeError(w, r, http.StatusConflict, "API_KEY_EXISTS", "an active ARUS API key already exists; rotate it from the ERAPAY dashboard", false)
			return
		}
	}
	k, err := d.APIKeys.Create(r.Context(), apikey.CreateInput{
		MerchantID: link.MerchantID.String(), Name: arusKeyName, Scopes: []string{"payment:create", "payment:read"},
		RequestID: middleware.GetReqID(r.Context())})
	if err != nil {
		d.Log.Error("arus issue key", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, k)
}

// arusApprove: POST /v1/integrations/arus/tenants/{tenant_id}/approve — server-to-server (token key).
// Persetujuan merchant tertaut oleh Platform Admin ARUS (sudah diverifikasi ulang password + TOTP di ARUS).
// Cek email/KYC dilewati (onboarding.ApproveInput.Via); tarif wajib dinyatakan eksplisit.
func (d Deps) arusApprove(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	if err != nil || d.Onboarding == nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid tenant_id or approval disabled", false)
		return
	}
	var body struct {
		MDRBPS        int    `json:"mdr_bps"`
		PlatformBPS   int    `json:"platform_bps"`
		MDRFixed      int64  `json:"mdr_fixed"`
		PlatformFixed int64  `json:"platform_fixed"`
		MDRFlatUpTo   int64  `json:"mdr_flat_up_to"`
		MDRFlatFee    int64  `json:"mdr_flat_fee"`
		Admin         string `json:"admin"`
	}
	if _, ok := decodeStrict(w, r, 4<<10, &body); !ok {
		return
	}
	link, err := d.Onboarding.ARUSTenantStatus(r.Context(), tenantID)
	if errors.Is(err, onboarding.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "tenant is not linked", false)
		return
	}
	if err != nil {
		d.Log.Error("arus approve", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	m, err := d.Onboarding.Approve(r.Context(), onboarding.ApproveInput{
		MerchantID: link.MerchantID.String(), RequestID: middleware.GetReqID(r.Context()), Via: "arus", Admin: body.Admin,
		MDRBPS: body.MDRBPS, PlatformBPS: body.PlatformBPS, MDRFixed: body.MDRFixed, PlatformFixed: body.PlatformFixed,
		MDRFlatUpTo: body.MDRFlatUpTo, MDRFlatFee: body.MDRFlatFee})
	if !d.onboardingErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (d Deps) arusTenantStatus(w http.ResponseWriter, r *http.Request) {
	if d.Onboarding == nil {
		writeError(w, r, http.StatusServiceUnavailable, "INTEGRATION_DISABLED", "tenant provisioning is unavailable", false)
		return
	}
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid tenant_id", false)
		return
	}
	link, err := d.Onboarding.ARUSTenantStatus(r.Context(), tenantID)
	if errors.Is(err, onboarding.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "tenant is not linked", false)
		return
	}
	if err != nil {
		d.Log.Error("arus tenant status", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, link)
}

func (d Deps) provisionARUSTenant(w http.ResponseWriter, r *http.Request) {
	if d.Onboarding == nil {
		writeError(w, r, http.StatusServiceUnavailable, "INTEGRATION_DISABLED", "tenant provisioning is unavailable", false)
		return
	}
	var body struct {
		TenantID      uuid.UUID `json:"tenant_id"`
		BusinessName  string    `json:"business_name"`
		OwnerName     string    `json:"owner_name"`
		OwnerEmail    string    `json:"owner_email"`
		OwnerPhone    string    `json:"owner_phone"`
		AcceptedTerms bool      `json:"accepted_terms"`
	}
	if _, ok := decodeStrict(w, r, 8<<10, &body); !ok {
		return
	}
	link, err := d.Onboarding.ProvisionARUSTenant(r.Context(), onboarding.ARUSTenantInput{
		TenantID: body.TenantID, BusinessName: body.BusinessName, OwnerName: body.OwnerName,
		OwnerEmail: body.OwnerEmail, OwnerPhone: body.OwnerPhone, AcceptedTerms: body.AcceptedTerms,
		RequestID: middleware.GetReqID(r.Context()),
	})
	if err != nil {
		if !d.onboardingErr(w, r, err) {
			return
		}
		writeError(w, r, http.StatusServiceUnavailable, "INTEGRATION_DISABLED", "owner email delivery is unavailable", false)
		return
	}
	writeJSON(w, http.StatusOK, link)
}

// arusTenantSSO: POST /v1/integrations/arus/tenants/{tenant_id}/sso — server-to-server.
// Returns the dashboard URL carrying a single-use code that signs the tenant's Owner in.
func (d Deps) arusTenantSSO(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	if err != nil || d.Auth == nil || d.WebURL == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid tenant_id or sso disabled", false)
		return
	}
	code, ttl, err := d.Auth.IssueARUSSSOCode(r.Context(), tenantID, middleware.GetReqID(r.Context()))
	if errors.Is(err, auth.ErrSSOUnavailable) {
		writeError(w, r, http.StatusNotFound, "SSO_UNAVAILABLE", "tenant is not linked", false)
		return
	}
	if err != nil {
		d.Log.Error("arus sso", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": d.WebURL + "/sso?code=" + code, "expires_in": int(ttl.Seconds())})
}

// ssoExchange: POST /v1/auth/sso/exchange {code} — public; the single-use code is the credential.
func (d Deps) ssoExchange(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil || body.Code == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "code is required", false)
		return
	}
	token, p, err := d.Auth.ExchangeSSOCode(r.Context(), body.Code, auth.LoginInput{
		IP: d.clientIP(r), UserAgent: r.UserAgent(), RequestID: middleware.GetReqID(r.Context())})
	if errors.Is(err, auth.ErrSSOInvalidCode) {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "code invalid or expired", false)
		return
	}
	if err != nil {
		d.Log.Error("sso exchange", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: d.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: int(d.Auth.SessionTTL().Seconds()),
	})
	writeJSON(w, http.StatusOK, meResponse(p))
}

// arusListenerSetup: POST /v1/integrations/arus/tenants/{tenant_id}/listener-setup — server-to-server (token key).
// Mengembalikan tautan erapaylistener://setup (URL webhook, rahasia, paket) agar app ARUS bisa mengisi app Listener
// tanpa ketik ulang. Rahasia listener dibuat bila belum ada; bila sudah ada dipakai ulang (HP lama tetap jalan).
func (d Deps) arusListenerSetup(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	if err != nil || d.Onboarding == nil || d.QRISGate == nil || d.PublicAPIURL == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid tenant_id or listener setup disabled", false)
		return
	}
	link, err := d.Onboarding.ARUSTenantStatus(r.Context(), tenantID)
	if errors.Is(err, onboarding.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "tenant is not linked", false)
		return
	}
	var acc qrisgate.Account
	var secret string
	if err == nil {
		mid := link.MerchantID.String()
		if acc, err = d.QRISGate.Account(r.Context(), mid); err == nil {
			if acc.HasSecret {
				secret, err = d.QRISGate.ListenerSecret(r.Context(), mid)
			} else {
				secret, err = d.QRISGate.RotateListenerSecret(r.Context(), mid, "", middleware.GetReqID(r.Context()))
			}
		}
	}
	if errors.Is(err, qrisgate.ErrUnavailable) {
		writeError(w, r, http.StatusUnprocessableEntity, "QRISGATE_UNAVAILABLE", "QRISGate cannot be set up for this account", false)
		return
	}
	if err != nil {
		d.Log.Error("arus listener setup", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	q := url.Values{"url": {d.PublicAPIURL + acc.WebhookPath}, "secret": {secret}}
	if len(acc.Packages) > 0 { // kosong: app Listener memakai paket bawaannya
		q.Set("packages", strings.Join(acc.Packages, "\n"))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"link": "erapaylistener://setup?" + q.Encode(), "ready": acc.Ready})
}

// arusWebhookEndpoint: POST /v1/integrations/arus/tenants/{tenant_id}/webhook-endpoint — server-to-server (token key).
// Mendaftarkan URL webhook merchant (penerima di ARUS) tanpa sesi dashboard. Idempoten: endpoint aktif dengan URL yang
// sama diputar rahasianya (rahasia lama tak bisa dibaca ulang), selain itu dibuat baru. Rahasia hanya ada di respons ini.
func (d Deps) arusWebhookEndpoint(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	if err != nil || d.Onboarding == nil || d.Outbound == nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid tenant_id or webhook registration disabled", false)
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if _, ok := decodeStrict(w, r, 4<<10, &body); !ok {
		return
	}
	if body.URL == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "url is required", false)
		return
	}
	link, err := d.Onboarding.ARUSTenantStatus(r.Context(), tenantID)
	if errors.Is(err, onboarding.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "tenant is not linked", false)
		return
	}
	var e outbound.Endpoint
	if err == nil {
		mid, act := link.MerchantID.String(), outbound.Actor{RequestID: middleware.GetReqID(r.Context())}
		var existing []outbound.Endpoint
		if existing, err = d.Outbound.ListEndpoints(r.Context(), mid); err == nil {
			rotated := false
			for _, x := range existing {
				if x.Status == "active" && x.URL == body.URL {
					e, err = d.Outbound.RotateSecret(r.Context(), mid, x.ID, act)
					rotated = true
					break
				}
			}
			if !rotated {
				e, err = d.Outbound.CreateEndpoint(r.Context(), mid, body.URL, act)
			}
		}
	}
	if !d.outboundErr(w, r, err) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, e)
}

// arusQRISGate: GET /v1/integrations/arus/tenants/{tenant_id}/qrisgate — server-to-server (token key).
// Kartu "QRIS toko" di ARUS hanya tampil bila `active` (jalur pembayaran tenant sekarang ke QRISGate).
func (d Deps) arusQRISGate(w http.ResponseWriter, r *http.Request) {
	mid, ok := d.arusQRISGateMerchant(w, r)
	if !ok {
		return
	}
	out := map[string]any{"active": false}
	if d.Routing != nil {
		g, err := d.Routing.Effective(r.Context(), mid)
		if err != nil {
			d.Log.Error("arus qrisgate effective", "err", err, "request_id", middleware.GetReqID(r.Context()))
			writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
			return
		}
		out["active"] = g == "qrisgate"
	}
	payload, name, err := d.QRISGate.StaticQRIS(r.Context(), mid)
	if err != nil {
		d.Log.Error("arus qrisgate qris", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	out["has_qris"], out["qris_name"], out["qris_payload"] = payload != "", name, payload
	seen, err := d.QRISGate.ListenerSeen(r.Context(), mid)
	if err != nil {
		d.Log.Error("arus qrisgate seen", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	out["listener_seen_at"] = nil // RFC3339 UTC; null = belum pernah terlihat
	if seen != nil {
		out["listener_seen_at"] = seen.UTC().Format(time.RFC3339)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// arusSaveQRIS: PUT /v1/integrations/arus/tenants/{tenant_id}/qrisgate/qris — server-to-server (token key).
// Menyimpan QRIS statis baru milik tenant (divalidasi: TLV utuh, CRC16, statis, IDR, ID, tanpa nominal).
func (d Deps) arusSaveQRIS(w http.ResponseWriter, r *http.Request) {
	mid, ok := d.arusQRISGateMerchant(w, r)
	if !ok {
		return
	}
	var body struct {
		Payload string `json:"payload"`
	}
	if _, ok := decodeStrict(w, r, 8<<10, &body); !ok {
		return
	}
	info, err := d.QRISGate.SaveQRIS(r.Context(), mid, "", middleware.GetReqID(r.Context()), body.Payload)
	switch {
	case errors.Is(err, qrisgate.ErrInvalid):
		writeError(w, r, http.StatusUnprocessableEntity, "QRIS_INVALID", "QRIS tidak valid: harus QRIS statis merchant yang utuh (tanpa nominal)", false)
	case errors.Is(err, qrisgate.ErrUnavailable):
		writeError(w, r, http.StatusUnprocessableEntity, "QRISGATE_UNAVAILABLE", "QRISGate cannot be set up for this account", false)
	case err != nil:
		d.Log.Error("arus save qris", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"qris_name": info.MerchantName})
	}
}

// arusFees: GET /v1/integrations/arus/tenants/{tenant_id}/fees — server-to-server (token key).
// Tarif MDR QRIS yang berlaku untuk merchant pada gateway tujuan pembayaran QRIS barunya; ARUS menyalinnya ke metode "EraPay"
// (tarif milik EraPay, tidak bisa diubah di ARUS). 404 bila belum tertaut / belum ada gateway aktif / belum ada rencana tarif.
func (d Deps) arusFees(w http.ResponseWriter, r *http.Request) {
	mid, ok := d.arusQRISGateMerchant(w, r)
	if !ok {
		return
	}
	gw := "doku" // gateway bawaan bila routing tak terpasang
	if d.Routing != nil {
		g, err := d.Routing.Effective(r.Context(), mid)
		if err != nil {
			d.Log.Error("arus fees effective", "err", err, "request_id", middleware.GetReqID(r.Context()))
			writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
			return
		}
		gw = g
	}
	if gw == "" {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "no active gateway", false)
		return
	}
	f, err := d.Onboarding.ARUSMerchantFees(r.Context(), mid, gw, gw == "qrisgate") // qrisgate = satu-satunya gateway Direct
	if errors.Is(err, onboarding.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "no pricing plan", false)
		return
	}
	if err != nil {
		d.Log.Error("arus fees", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, f)
}

// arusQRISGateMerchant resolves the linked EraPay merchant of an ARUS tenant (404 when not linked).
func (d Deps) arusQRISGateMerchant(w http.ResponseWriter, r *http.Request) (string, bool) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	if err != nil || d.Onboarding == nil || d.QRISGate == nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid tenant_id or QRISGate disabled", false)
		return "", false
	}
	link, err := d.Onboarding.ARUSTenantStatus(r.Context(), tenantID)
	if errors.Is(err, onboarding.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "tenant is not linked", false)
		return "", false
	}
	if err != nil {
		d.Log.Error("arus qrisgate link", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return "", false
	}
	return link.MerchantID.String(), true
}

// arusEnableQRISGate: POST /v1/integrations/arus/tenants/{tenant_id}/qrisgate/enable — server-to-server (token key).
// Menyalakan QRISGate satu langkah: akun gateway qrisgate aktif + jalur pembayaran merchant diarahkan ke sana.
// Idempoten. Dipanggil ARUS dari tombol Platform Admin (admin itu sudah mengonfirmasi), jadi tanpa tahap DEWA.
func (d Deps) arusEnableQRISGate(w http.ResponseWriter, r *http.Request) {
	mid, ok := d.arusQRISGateMerchant(w, r)
	if !ok {
		return
	}
	if d.GWAccounts == nil || d.Routing == nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "gateway accounts or routing disabled", false)
		return
	}
	switch err := d.QRISGate.Ensure(r.Context(), mid); {
	case errors.Is(err, qrisgate.ErrUnavailable):
		writeError(w, r, http.StatusUnprocessableEntity, "QRISGATE_UNAVAILABLE", "QRISGate cannot be set up for this account", false)
		return
	case err != nil:
		d.Log.Error("arus enable qrisgate", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	reqID := middleware.GetReqID(r.Context())
	const note = "Aktivasi satu tombol dari Platform Admin ARUS"
	if _, err := d.GWAccounts.Upsert(r.Context(), gwaccount.UpsertInput{
		MerchantID: mid, Gateway: "qrisgate", Environment: "production", GatewayRef: mid, Status: "active", Note: note, RequestID: reqID,
	}); !d.gwAccountErr(w, r, err) {
		return
	}
	ov, err := d.Routing.MerchantOverview(r.Context(), mid)
	if !d.routingErr(w, r, err) {
		return
	}
	if ov.Gateway != "qrisgate" {
		if _, err := d.Routing.SetMerchant(r.Context(), routing.SetMerchantInput{
			MerchantID: mid, Environment: ov.ServerEnvironment, Gateway: "qrisgate", ExpectVersion: ov.Version, Note: note, RequestID: reqID,
		}); !d.routingErr(w, r, err) {
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"active": true})
}
