package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/auth"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/merchant"
)

const sessionCookie = "erapay_session"

type ctxKey struct{}

// PrincipalFrom returns the authenticated principal set by requireAuth.
func PrincipalFrom(ctx context.Context) *auth.Principal {
	p, _ := ctx.Value(ctxKey{}).(*auth.Principal)
	return p
}

type apiError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Retryable bool   `json:"retryable"`
}

// problem is an RFC 9457 problem document. The nested "error" object duplicates code/message/request_id/retryable
// for clients written against the earlier shape (ARUS, Listener, dashboard); drop it once they read the top level.
type problem struct {
	Type      string   `json:"type"`
	Title     string   `json:"title"`
	Status    int      `json:"status"`
	Detail    string   `json:"detail"`
	Instance  string   `json:"instance"`
	Code      string   `json:"code"`
	RequestID string   `json:"request_id"`
	Retryable bool     `json:"retryable"`
	Error     apiError `json:"error"`
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, msg string, retryable bool) {
	id := middleware.GetReqID(r.Context())
	if (status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable) && w.Header().Get("Retry-After") == "" {
		w.Header().Set("Retry-After", "30")
	}
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem{
		Type: "urn:erapay:error:" + code, Title: http.StatusText(status), Status: status, Detail: msg, Instance: r.URL.Path,
		Code: code, RequestID: id, Retryable: retryable, Error: apiError{code, msg, id, retryable},
	})
}

func tokenFrom(r *http.Request) string {
	if c, err := r.Cookie(sessionCookie); err == nil {
		return c.Value
	}
	return ""
}

// requireAuth authenticates the session and stores the Principal. Tenant identity
// comes only from here; headers/query/body merchant IDs are never read.
func (d Deps) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := d.Auth.Authenticate(r.Context(), tokenFrom(r))
		if errors.Is(err, auth.ErrUnauthenticated) {
			writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required", false)
			return
		}
		if err != nil {
			d.Log.Error("authenticate", "err", err)
			writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
			return
		}
		if p.ImpersonatorID != "" && !d.guardImpersonation(w, r, p) {
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)))
	})
}

func requirePerm(perm string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if p := PrincipalFrom(r.Context()); p == nil || !p.Has(perm) {
				writeError(w, r, http.StatusForbidden, "FORBIDDEN", "permission denied", false)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requireTenant rejects platform sessions on tenant-scoped routes.
func requireTenant(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := PrincipalFrom(r.Context()); p == nil || p.MerchantID == "" {
			writeError(w, r, http.StatusForbidden, "FORBIDDEN", "merchant session required", false)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (d Deps) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		MerchantID string `json:"merchant_id"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" || body.Password == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "email and password are required", false)
		return
	}
	token, p, err := d.Auth.Login(r.Context(), auth.LoginInput{
		Email: body.Email, Password: body.Password, MerchantID: body.MerchantID,
		IP: d.clientIP(r), UserAgent: r.UserAgent(), RequestID: middleware.GetReqID(r.Context()),
	})
	switch {
	case errors.Is(err, auth.ErrRateLimited):
		secs := 900
		var rl *auth.RateLimitedError
		if errors.As(err, &rl) {
			secs = int(math.Ceil(rl.RetryAfter.Seconds()))
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many attempts, try again later", true)
		return
	case errors.Is(err, auth.ErrMerchantRequired):
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "merchant_id is required for this account", false)
		return
	case errors.Is(err, auth.ErrInvalidCredentials):
		var bc *auth.BadCredentialsError
		if errors.As(err, &bc) {
			w.Header().Set("X-Attempts-Left", strconv.Itoa(max(bc.AttemptsLeft, 0)))
			w.Header().Set("X-Lockout-Seconds", strconv.Itoa(int(d.Auth.LockoutWindow().Seconds())))
		}
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid credentials", false)
		return
	case errors.Is(err, auth.ErrMFARequired):
		var mfaErr *auth.MFARequiredError
		if errors.As(err, &mfaErr) {
			writeJSON(w, http.StatusOK, map[string]any{
				"mfa_required": true,
				"challenge_id": mfaErr.ChallengeID,
				"expires_at":   mfaErr.ExpiresAt,
			})
			return
		}
		writeError(w, r, http.StatusUnauthorized, "MFA_REQUIRED", "MFA required", false)
		return
	case err != nil:
		d.Log.Error("login", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	if p == nil || p.MerchantID == "" { // platform accounts sign in at the panel only
		d.rejectPlatformLogin(w, r, p)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: d.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: int(d.Auth.SessionTTL().Seconds()),
	})
	writeJSON(w, http.StatusOK, meResponse(p))
}

func (d Deps) logout(w http.ResponseWriter, r *http.Request) {
	if err := d.Auth.Logout(r.Context(), PrincipalFrom(r.Context()), middleware.GetReqID(r.Context())); err != nil {
		d.Log.Error("logout", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: d.SecureCookies, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

// mfaChallenge generates an MFA challenge for the authenticated user.
// Requires an active session (platform admin with MFA enrolled).
func (d Deps) mfaChallenge(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	if p == nil || p.MerchantID != "" {
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "platform admin session required", false)
		return
	}
	challengeID, secret, err := d.Auth.GenerateMFAChallenge(r.Context(), p.UserID)
	if err != nil {
		if errors.Is(err, auth.ErrMFANotEnrolled) {
			writeError(w, r, http.StatusBadRequest, "MFA_NOT_ENROLLED", "MFA not enrolled", false)
			return
		}
		d.Log.Error("mfa.challenge", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge_id": challengeID,
		"secret":       secret, // for QR code display (only on enrollment)
		"expires_at":   time.Now().Add(5 * time.Minute),
	})
}

// mfaVerify verifies an MFA code (TOTP or recovery code) and completes login.
// Called after login returns MFA_REQUIRED with a challenge_id.
func (d Deps) mfaVerify(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		MerchantID  string `json:"merchant_id"`
		Code        string `json:"code"`
		ChallengeID string `json:"challenge_id"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" || body.Password == "" || body.Code == "" || body.ChallengeID == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "email, password, code, and challenge_id are required", false)
		return
	}
	token, p, err := d.Auth.CompleteMFALogin(r.Context(), auth.LoginInput{
		Email: body.Email, Password: body.Password, MerchantID: body.MerchantID,
		IP: d.clientIP(r), UserAgent: r.UserAgent(), RequestID: middleware.GetReqID(r.Context()),
	}, body.Code, body.ChallengeID)
	switch {
	case errors.Is(err, auth.ErrMFAInvalidCode):
		writeError(w, r, http.StatusUnauthorized, "MFA_INVALID_CODE", "invalid MFA code", false)
		return
	case errors.Is(err, auth.ErrMFAChallengeExpired):
		writeError(w, r, http.StatusUnauthorized, "MFA_CHALLENGE_EXPIRED", "MFA challenge expired", false)
		return
	case errors.Is(err, auth.ErrRateLimited):
		var rl *auth.RateLimitedError
		secs := 900
		if errors.As(err, &rl) {
			secs = int(math.Ceil(rl.RetryAfter.Seconds()))
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many MFA attempts, try again later", true)
		return
	case errors.Is(err, auth.ErrMerchantRequired):
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "merchant_id is required for this account", false)
		return
	case errors.Is(err, auth.ErrInvalidCredentials):
		var bc *auth.BadCredentialsError
		if errors.As(err, &bc) {
			w.Header().Set("X-Attempts-Left", strconv.Itoa(max(bc.AttemptsLeft, 0)))
		}
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid credentials", false)
		return
	case err != nil:
		d.Log.Error("mfa.verify", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	if p == nil || p.MerchantID == "" {
		d.rejectPlatformLogin(w, r, p)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: d.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: int(d.Auth.SessionTTL().Seconds()),
	})
	writeJSON(w, http.StatusOK, meResponse(p))
}

// mfaStatus returns the current MFA enrollment status for the authenticated user.
func (d Deps) mfaStatus(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	if p == nil {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required", false)
		return
	}
	info, err := d.Auth.GetMFAEnrollmentStatus(r.Context(), p.UserID)
	if err != nil {
		if errors.Is(err, auth.ErrMFANotEnrolled) {
			writeJSON(w, http.StatusOK, map[string]any{"enrolled": false})
			return
		}
		d.Log.Error("mfa.status", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enrolled":      info.MFAEnrolled,
		"registered_at": info.MFARegisteredAt,
	})
}

// mfaEnroll starts MFA enrollment for the authenticated user (platform admin or merchant user).
func (d Deps) mfaEnroll(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	if p == nil || p.UserID == "" {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required", false)
		return
	}
	enrollment, err := d.Auth.EnrollMFA(r.Context(), p.UserID, p.Email)
	if err != nil {
		if errors.Is(err, auth.ErrMFAAlreadyEnrolled) {
			writeError(w, r, http.StatusConflict, "MFA_ALREADY_ENROLLED", "MFA already enrolled", false)
			return
		}
		if errors.Is(err, auth.ErrMFAEnrollmentPending) {
			writeError(w, r, http.StatusConflict, "MFA_ENROLLMENT_PENDING", "MFA enrollment already pending", false)
			return
		}
		d.Log.Error("mfa.enroll", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":         enrollment.Secret,
		"qr_code_url":    enrollment.QRCodeURL,
		"recovery_codes": enrollment.RecoveryCodes,
		"expires_at":     enrollment.ExpiresAt,
	})
}

// mfaConfirm confirms MFA enrollment with the first TOTP code.
func (d Deps) mfaConfirm(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	if p == nil {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required", false)
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Code == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "code is required", false)
		return
	}
	err := d.Auth.ConfirmMFAEnrollment(r.Context(), p.UserID, body.Code, middleware.GetReqID(r.Context()))
	if err != nil {
		if errors.Is(err, auth.ErrMFAEnrollmentExpired) {
			writeError(w, r, http.StatusBadRequest, "MFA_ENROLLMENT_EXPIRED", "MFA enrollment expired", false)
			return
		}
		if errors.Is(err, auth.ErrMFAInvalidCode) {
			writeError(w, r, http.StatusUnauthorized, "MFA_INVALID_CODE", "invalid TOTP code", false)
			return
		}
		d.Log.Error("mfa.confirm", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "MFA enrolled successfully"})
}

// mfaDisable disables MFA for the authenticated user.
func (d Deps) mfaDisable(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	if p == nil {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required", false)
		return
	}
	if !d.mfaStepUp(w, r, p) {
		return
	}
	err := d.Auth.DisableMFA(r.Context(), p.UserID, p.UserID, middleware.GetReqID(r.Context()))
	if err != nil {
		d.Log.Error("mfa.disable", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "MFA disabled successfully"})
}

// mfaRegenerateRecoveryCodes generates new recovery codes for the authenticated user.
func (d Deps) mfaRegenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	if p == nil {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required", false)
		return
	}
	if !d.mfaStepUp(w, r, p) {
		return
	}
	codes, err := d.Auth.RegenerateRecoveryCodes(r.Context(), p.UserID, middleware.GetReqID(r.Context()))
	if err != nil {
		if errors.Is(err, auth.ErrMFANotEnrolled) {
			writeError(w, r, http.StatusBadRequest, "MFA_NOT_ENROLLED", "MFA not enrolled", false)
			return
		}
		d.Log.Error("mfa.regenerate_recovery_codes", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func meResponse(p *auth.Principal) map[string]any {
	perms := make([]string, 0, len(p.Permissions))
	for c := range p.Permissions {
		perms = append(perms, c)
	}
	m := map[string]any{"user_id": p.UserID, "email": p.Email, "full_name": p.FullName, "merchant_id": p.MerchantID, "email_verified": p.EmailVerified, "permissions": perms}
	if p.ImpersonatorID != "" {
		m["impersonating"] = true
		m["impersonation_reason"] = p.ImpersonationReason
	}
	return m
}

func (d Deps) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, meResponse(PrincipalFrom(r.Context())))
}

// merchantProfile and merchantOutlets read the tenant ONLY from the Principal.
func (d Deps) merchantProfile(w http.ResponseWriter, r *http.Request) {
	prof, err := d.Merchants.Profile(r.Context(), PrincipalFrom(r.Context()).MerchantID)
	if errors.Is(err, merchant.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "not found", false)
		return
	}
	if err != nil {
		d.Log.Error("profile", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, prof)
}

func (d Deps) merchantOutlets(w http.ResponseWriter, r *http.Request) {
	o, err := d.Merchants.Outlets(r.Context(), PrincipalFrom(r.Context()).MerchantID)
	if err != nil {
		d.Log.Error("outlets", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": o})
}

// requireJSON blocks cross-site form posts (defense in depth beside SameSite=Strict).
func requireJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeError(w, r, http.StatusUnsupportedMediaType, "VALIDATION_ERROR", "Content-Type must be application/json", false)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (d Deps) mountV1(r chi.Router) {
	r.Route("/v1", func(r chi.Router) {
		// Auth + account: JSON bodies only (requireJSON blocks cross-site form posts).
		r.Group(func(r chi.Router) {
			r.Use(requireJSON)
			r.Post("/auth/login", d.login)
			r.Post("/auth/mfa/verify", d.mfaVerify) // Complete login with MFA code
			r.Post("/auth/sso/exchange", d.ssoExchange)
			if d.Onboarding != nil && d.Onboarding.CanRegister() {
				r.Post("/auth/register", d.register)
			}
			if d.Account != nil {
				r.Post("/auth/verify-email", d.verifyEmail)
				r.Post("/auth/resend-verification", d.resendVerification)
				r.Post("/auth/forgot-password", d.forgotPassword)
				r.Post("/auth/reset-password", d.resetPassword)
			}
		})
		if d.APIKeys != nil {
			r.With(d.requireAPIKey).Get("/api-keys/self", d.apiKeySelf)
		}
		if d.APIKeys != nil && d.Payments != nil {
			r.With(d.requireAnyAuth, requireTenant, requirePerm("payment:read")).Get("/payments/{id}", d.getPayment)
			r.With(d.requireAnyAuth, requireTenant, requirePerm("payment:read")).Get("/payments/{id}/timeline", d.paymentTimeline)
			r.With(d.requireAnyAuth, requireTenant, requirePerm("payment:read")).Get("/payments", d.listPayments)
			r.With(d.requireAnyAuth, requireTenant, requirePerm("report:read")).Get("/reports/summary", d.reportSummary)
		}
		if d.APIKeys != nil && d.PaymentFlow != nil {
			r.With(d.requireAnyAuth, requireJSON, requireTenant, requirePerm("payment:create")).Post("/payments", d.createPayment)
			// Cek status manual: menanyakan ulang status ke gateway (DOKU) berdasarkan
			// nomor referensi transaksi, lalu menerapkan hasil dengan source=inquiry.
			r.With(d.requireAnyAuth, requireJSON, requireTenant, requirePerm("payment:read")).Post("/payments/{id}/inquiry", d.paymentInquiry)
		}
		if d.APIKeys != nil && d.Payments != nil && d.PaymentFlow != nil && d.SandboxGateways != nil {
			// Sandbox simulator: sandbox API keys only (checked in the handler), same scope as creating a payment.
			r.With(d.requireAPIKey, requireJSON, requireTenant, requirePerm("payment:create")).Post("/sandbox/payments/{id}/simulate", d.simulatePayment)
		}
		if d.APIKeys != nil && d.Settlement != nil {
			r.With(d.requireAnyAuth, requireTenant, requirePerm("report:read")).Get("/balance", d.getBalance)
			r.With(d.requireAnyAuth, requireTenant, requirePerm("settlement:read")).Get("/settlement/unsettled", d.listMyUnsettled)
		}
		if d.AppReleases != nil {
			// Publik (tanpa login): APK Listener tidak berisi rahasia; rahasia penerima dikirim lewat tautan setup setelah login.
			r.Get("/public/listener/apk", d.qrisgateListenerDownload)
		}
		d.mountPlatform(r) // panel DEWA (/platform), auth terpisah dari dashboard (/v1)
		r.Group(func(r chi.Router) {
			r.Use(d.requireAuth, requireJSON)
			r.Get("/menus", d.listMenus)
			r.Get("/banks", d.listBanks) // daftar bank Kirim DOKU untuk form rekening
			r.Post("/auth/logout", d.logout)
			r.Get("/auth/me", d.me)
			r.Get("/profile", d.getProfile)
			r.Put("/profile", d.updateProfile)
			r.Post("/profile/password", d.changePassword)
			// MFA endpoints (platform admin only, gated by role in handlers)
			r.Get("/auth/mfa/status", d.mfaStatus)
			r.Post("/auth/mfa/enroll", d.mfaEnroll)
			r.Post("/auth/mfa/confirm", d.mfaConfirm)
			r.Post("/auth/mfa/disable", d.mfaDisable)
			r.Post("/auth/mfa/regenerate-recovery-codes", d.mfaRegenerateRecoveryCodes)
			// Platform (Finance / Ops) endpoints: cross-tenant by design, gated by permission only.
			r.Route("/admin", func(r chi.Router) {
				// Seluruh /admin lintas-tenant: sesi merchant ditolak walau role-nya punya izin yang sama
				// (mis. settlement:read dipakai juga oleh tampilan tenant).
				r.Use(requirePlatform)
				if d.Onboarding != nil {
					r.Group(func(r chi.Router) {
						r.Use(requirePlatform)
						r.With(requirePerm("merchant:review")).Get("/merchants", d.adminListMerchants)
						r.With(requirePerm("merchant:review")).Get("/merchants/{id}", d.adminGetMerchant)
						r.With(requirePerm("merchant:review")).Post("/merchants/{id}/start-review", d.adminReviewAction("start-review"))
						r.With(requirePerm("merchant:review")).Post("/merchants/{id}/request-changes", d.adminReviewAction("request-changes"))
						r.With(requirePerm("merchant:approve")).Post("/merchants/{id}/approve", d.adminApproveMerchant)
						r.With(requirePerm("merchant:approve")).Post("/merchants/{id}/pricing", d.adminChangePricing)
						r.With(requirePerm("merchant:approve")).Post("/merchants/{id}/reject", d.adminRejectMerchant)
						r.With(requirePerm("merchant:approve")).Post("/merchants/{id}/revoke", d.adminRevokeMerchant)
						r.With(requirePerm("merchant:approve")).Post("/merchants/{id}/suspend", d.adminSuspendMerchant(false))
						r.With(requirePerm("merchant:approve")).Post("/merchants/{id}/reactivate", d.adminSuspendMerchant(true))
						r.With(requirePerm("merchant:review")).Post("/merchants/{id}/verify-email", d.adminVerifyMerchantEmail)
					})
				}
				if d.KYC != nil {
					d.mountKYCAdmin(r)
				}
				if d.Settlement != nil {
					r.With(requirePerm("settlement:read")).Get("/unsettled-payments", d.listUnsettled)
					r.With(requirePerm("settlement:read")).Get("/settlement-batches", d.listSettlementBatches)
					r.With(requirePerm("settlement:read")).Get("/reconciliation-exceptions", d.listExceptions)
					r.With(requirePerm("settlement:read")).Get("/gateway-margin", d.gatewayMargin)
					r.With(requirePerm("settlement:manage")).Post("/settlement-batches", d.recordSettlementBatch)
					r.With(requirePerm("settlement:manage")).Post("/reconciliation-exceptions/{id}/resolve", d.resolveException)
					if d.QRISGate != nil {
						r.With(requirePerm("settlement:read")).Get("/qrisgate-topups", d.adminListQRISGateTopups)
						r.With(requirePerm("settlement:manage")).Post("/qrisgate-topups/{id}/confirm", d.adminDecideQRISGateTopup(true))
						r.With(requirePerm("settlement:manage")).Post("/qrisgate-topups/{id}/reject", d.adminDecideQRISGateTopup(false))
					}
				}
				if d.Refunds != nil {
					r.With(requirePerm("refund:review")).Get("/refunds", d.adminListRefunds)
					r.With(requirePerm("refund:review")).Get("/refunds/{id}", d.adminGetRefund)
					r.With(requirePerm("refund:approve")).Post("/refunds/{id}/approve", d.adminRefundAction("approve"))
					r.With(requirePerm("refund:approve")).Post("/refunds/{id}/reject", d.adminRefundAction("reject"))
					r.With(requirePerm("refund:execute")).Post("/refunds/{id}/mark-refunded", d.adminRefundAction("mark-refunded"))
					r.With(requirePerm("refund:execute")).Post("/refunds/{id}/mark-failed", d.adminRefundAction("mark-failed"))
				}
				if d.Payouts != nil {
					r.With(requirePerm("payout:review")).Get("/bank-accounts", d.adminListBankAccounts)
					r.With(requirePerm("bank_account:verify")).Post("/bank-accounts/{id}/verify", d.adminVerifyBankAccount)
					r.With(requirePerm("payout:review")).Get("/payouts", d.adminListPayouts)
					r.With(requirePerm("payout:review")).Get("/payouts/{id}", d.adminGetPayout)
					r.With(requirePerm("payout:approve")).Post("/payouts/{id}/approve", d.adminPayoutAction("approve"))
					r.With(requirePerm("payout:approve")).Post("/payouts/{id}/reject", d.adminPayoutAction("reject"))
					r.With(requirePerm("payout:execute")).Post("/payouts/{id}/execute", d.adminPayoutAction("execute"))
					r.With(requirePerm("payout:execute")).Post("/payouts/{id}/check-status", d.adminPayoutAction("check-status"))
					r.With(requirePerm("payout:execute")).Post("/payouts/{id}/mark-paid", d.adminPayoutAction("mark-paid"))
					r.With(requirePerm("payout:execute")).Post("/payouts/{id}/mark-failed", d.adminPayoutAction("mark-failed"))
					r.With(requirePerm("payout:execute")).Get("/payouts/{id}/destination", d.adminPayoutDestination)
				}
			})
			r.Group(func(r chi.Router) {
				r.Use(requireTenant)
				r.With(requirePerm("merchant:read")).Get("/merchant/profile", d.merchantProfile)
				r.With(requirePerm("outlet:read")).Get("/merchant/outlets", d.merchantOutlets)
				if d.Onboarding != nil {
					r.With(requirePerm("merchant:read")).Get("/merchant/identity", d.merchantIdentity)
					r.With(requirePerm("merchant:write")).Post("/merchant/identity", d.merchantSetIdentity)
					// Edit identitas pemilik dari halaman Profil: baca (NIK/NPWP terbuka untuk pemilik) + simpan.
					r.With(requirePerm("merchant:read")).Get("/merchant/identity/edit", d.merchantOwnIdentity)
					r.With(requirePerm("merchant:write")).Put("/merchant/identity", d.merchantUpdateOwnIdentity)
					r.With(requirePerm("merchant:write")).Post("/merchant/resubmit", d.merchantResubmit)
				}
				if d.APIKeys != nil {
					r.Group(func(r chi.Router) {
						r.Use(requirePerm("api_key:manage"))
						r.Post("/api-keys", d.createAPIKey)
						r.Get("/api-keys", d.listAPIKeys)
						r.Post("/api-keys/{id}/revoke", d.revokeAPIKey)
						r.Post("/api-keys/{id}/rotate", d.rotateAPIKey)
						r.Put("/api-keys/{id}/ip-allowlist", d.setKeyAllowlist)
						r.Put("/api-keys/{id}/hmac-mode", d.setKeyHMACMode)
						r.Post("/api-keys/{id}/hmac-secret", d.rotateKeyHMACSecret)
						r.Delete("/api-keys/{id}", d.deleteAPIKey)
					})
				}
				if d.APIKeys != nil && d.Merchants != nil {
					// Sandbox twin of this merchant; keys are issued for the twin, not for this merchant.
					r.With(requirePerm("merchant:read")).Get("/sandbox", d.sandboxStatus)
					if d.AppReleases != nil {
						r.With(requirePerm("merchant:read")).Get("/qrisgate/listener", d.qrisgateListenerInfo)
						r.With(requirePerm("merchant:read")).Get("/qrisgate/listener/download", d.qrisgateListenerDownload)
					}
					if d.Settings != nil && d.QRISGate != nil {
						r.With(requirePerm("merchant:read")).Get("/qrisgate", d.qrisgateOverview)
						r.With(requirePerm("merchant:read")).Get("/qrisgate/topups", d.qrisgateListTopups)
						r.With(requirePerm("merchant:read")).Get("/qrisgate/history", d.qrisgateHistory)
						r.With(requirePerm("merchant:write")).Post("/qrisgate/topups", d.qrisgateRequestTopup)
						r.With(requirePerm("merchant:write")).Put("/qrisgate/qris", d.qrisgateSaveQRIS)
						r.With(requirePerm("merchant:write")).Put("/qrisgate/packages", d.qrisgateSavePackages)
						r.With(requirePerm("merchant:write")).Post("/qrisgate/listener-secret", d.qrisgateRotateSecret)
						r.With(requirePerm("merchant:read")).Get("/qrisgate/events", d.qrisgateEvents)
						r.With(requirePerm("merchant:write")).Post("/qrisgate/account/test", d.qrisgateTestWebhook)
						r.With(requirePerm("merchant:write")).Post("/qrisgate/topups/qris", d.qrisgateRequestQRISTopup)
						r.With(requirePerm("merchant:write")).Post("/qrisgate/topups/{id}/cancel", d.qrisgateCancelTopup)
					}
					r.With(requirePerm("merchant:write")).Post("/sandbox", d.enableSandbox)
					r.With(requirePerm("merchant:read")).Post("/sandbox/switch", d.switchSandbox)
					r.Group(func(r chi.Router) {
						r.Use(requirePerm("api_key:manage"))
						r.Post("/sandbox/api-keys", d.createSandboxAPIKey)
						r.Get("/sandbox/api-keys", d.listSandboxAPIKeys)
						r.Post("/sandbox/api-keys/{id}/revoke", d.revokeSandboxAPIKey)
					})
				}
				if d.Refunds != nil {
					// Session only, like payouts.
					r.With(requirePerm("refund:request")).Post("/payments/{id}/refund", d.requestRefund)
					r.With(requirePerm("refund:request")).Post("/refunds/{id}/cancel", d.cancelRefund)
					r.With(requirePerm("refund:read")).Get("/refunds", d.listRefunds)
					r.With(requirePerm("refund:read")).Get("/refunds/{id}", d.getRefund)
				}
				if d.Payouts != nil {
					// Session only: money-out is never reachable with an API key.
					r.With(requirePerm("bank_account:manage")).Post("/bank-accounts", d.createBankAccount)
					r.With(requirePerm("bank_account:manage")).Get("/bank-accounts", d.listBankAccounts)
					r.With(requirePerm("bank_account:manage")).Post("/bank-accounts/{id}/disable", d.disableBankAccount)
					r.With(requirePerm("payout:request")).Post("/payouts", d.requestPayout)
					r.With(requirePerm("payout:request")).Post("/payouts/{id}/cancel", d.cancelPayout)
					r.With(requirePerm("payout:read")).Get("/payouts", d.listPayouts)
					r.With(requirePerm("payout:read")).Get("/payouts/{id}", d.getPayout)
				}
				if d.Outbound != nil {
					r.Group(func(r chi.Router) {
						r.Use(requirePerm("webhook:manage"))
						r.Post("/webhook-endpoints", d.createWebhookEndpoint)
						r.Get("/webhook-endpoints", d.listWebhookEndpoints)
						r.Post("/webhook-endpoints/{id}/rotate-secret", d.rotateWebhookSecret)
						r.Post("/webhook-endpoints/{id}/disable", d.disableWebhookEndpoint)
						r.Post("/webhook-endpoints/{id}/test", d.testWebhookEndpoint)
						r.Get("/webhook-deliveries", d.listWebhookDeliveries)
						r.Post("/webhook-deliveries/{id}/redeliver", d.redeliverWebhook)
					})
				}
			})
		})
		// KYC (dashboard): unggah dokumen/logo/bukti memakai multipart dan DELETE tanpa
		// Content-Type, sehingga TIDAK berada di bawah requireJSON. requireAuth +
		// requireTenant dipasang di dalam mountKYC.
		if d.KYC != nil {
			d.mountKYC(r)
		}
	})
}

// clientIP returns the peer address. X-Forwarded-For is honoured ONLY when the
// peer is a configured trusted proxy (e.g. the SvelteKit server); its last entry
// is the one the trusted proxy appended.
func (d Deps) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, perr := netip.ParseAddr(host)
	if perr != nil {
		return host
	}
	for _, p := range d.TrustedProxies {
		if p.Contains(peer.Unmap()) {
			// Header yang disuntik tunnel (mis. CF-Connecting-IP) lebih akurat daripada XFF, tetapi hanya dipercaya
			// dari peer tepercaya; dari peer lain header ini diabaikan.
			if h := d.ClientIPHeader; h != "" {
				if a, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(h))); err == nil {
					return a.Unmap().String()
				}
			}
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				parts := strings.Split(xff, ",")
				if a, err := netip.ParseAddr(strings.TrimSpace(parts[len(parts)-1])); err == nil {
					return a.Unmap().String()
				}
			}
			break
		}
	}
	return peer.String()
}
