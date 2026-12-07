// Package httpapi wires the public HTTP API.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/account"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/apikey"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/apprelease"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/auth"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/gwaccount"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/gwcred"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/kyc"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/merchant"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/observability"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/onboarding"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/outbound"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/payment"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/payout"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/platformsetting"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/qrisgate"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/refund"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/routing"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/settlement"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/webhook"
)

// Pinger is satisfied by pgx pools and redis clients' wrappers.
type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	Auth               *auth.Service // nil disables /v1 routes (health-only tests)
	Merchants          *merchant.Repo
	APIKeys            *apikey.Service
	Payments           *payment.Service
	PaymentFlow        *payment.Orchestrator
	Outbound           *outbound.Service        // nil disables /v1/webhook-endpoints and /v1/webhook-deliveries
	Settlement         *settlement.Service      // nil disables /v1/balance and /v1/admin/settlement routes
	Payouts            *payout.Service          // nil disables bank accounts and payouts
	Refunds            *refund.Service          // nil disables refunds
	Onboarding         *onboarding.Service      // nil disables /v1/admin/merchants; sign-up also needs its notifier
	KYC                *kyc.Service             // nil disables /v1/kyc/* and /v1/admin/merchants/{id}/kyc
	Account            *account.Service         // nil disables email verification and password reset
	GWAccounts         *gwaccount.Service       // nil disables /v1/platform/merchants/{id}/gateway-accounts
	GWCreds            *gwcred.Service          // nil (no ERAPAY_ENCRYPTION_KEY) disables /v1/platform/gateway-credentials
	Routing            *routing.Service         // nil disables /v1/platform/payment-routing
	AppReleases        *apprelease.Service      // nil disables the listener APK upload/download
	QRISGate           *qrisgate.Service        // nil disables QRISGate credit and top-ups
	Settings           *platformsetting.Service // nil disables the QRISGate fee setting
	ARUSKeyToken       string                   // token terpisah (min 32) untuk menerbitkan API key tenant ARUS; kosong = rute mati
	ARUSProvisionToken string                   // server-to-server token for ARUS tenant provisioning
	WebURL             string                   // public dashboard origin; target of ARUS single sign-on links
	PublicAPIURL       string                   // public API origin; base of the QRISGate webhook URL given to the listener app
	PlatformSetupToken string                   // ERAPAY_PLATFORM_SETUP_TOKEN (>= 32 chars) enables /v1/platform/setup until the first DEWA exists
	Webhooks           *webhook.Store           // optional raw capture (ERAPAY_WEBHOOK_CAPTURE); see webhooks.go
	Gateways           payment.Gateways         // adapters implementing gateway.WebhookVerifier enable verified webhooks
	SandboxGateways    payment.Gateways         // sandbox adapters (production server only): serves /webhooks/sandbox/{gateway}
	SecureCookies      bool
	TrustedProxies     []netip.Prefix // peers allowed to set X-Forwarded-For
	ClientIPHeader     string         // ERAPAY_CLIENT_IP_HEADER, mis. CF-Connecting-IP; dibaca hanya dari peer tepercaya
	Nonces             NonceStore     // nil = request HMAC ditolak (Bearer tak terpengaruh)
	RateLimiter        *RateLimiter   // nil = tanpa batas laju
	SplitDoors         bool           // true: /v1/integrations/arus/* hanya di NewInternalRouter, 404 di NewRouter
	Log                *slog.Logger
	DB                 Pinger
	Redis              Pinger
}

// NewRouter melayani pintu publik. Dengan SplitDoors, jalur ARUS tidak ada di sini (404).
func NewRouter(d Deps) http.Handler { return newRouter(d, false) }

// NewInternalRouter melayani pintu internal (loopback/privat; tidak boleh di-expose tunnel/proxy publik):
// seluruh API yang sama ditambah /v1/integrations/arus/*, dengan request ditandai sebagai internal.
func NewInternalRouter(d Deps) http.Handler { return newRouter(d, true) }

func newRouter(d Deps, internal bool) http.Handler {
	r := chi.NewRouter()
	if internal {
		r.Use(internalDoor)
	}
	r.Use(middleware.RequestID) // correlation ID on every request
	r.Use(middleware.Recoverer)
	r.Use(observe(d.Log))

	// Liveness: process is running (no dependency checks, never 503).
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	// Readiness: hard dependencies (postgres, redis). Used by k8s/aaPanel health check.
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		checks := map[string]string{"postgres": "ok", "redis": "ok"}
		code := http.StatusOK
		if d.DB != nil {
			if err := d.DB.Ping(ctx); err != nil {
				checks["postgres"], code = "down", http.StatusServiceUnavailable
			}
		} else {
			checks["postgres"], code = "down", http.StatusServiceUnavailable
		}
		if d.Redis != nil {
			if err := d.Redis.Ping(ctx); err != nil {
				checks["redis"], code = "down", http.StatusServiceUnavailable
			}
		} else {
			checks["redis"], code = "down", http.StatusServiceUnavailable
		}
		observability.SetReadyz(code == http.StatusOK)
		writeJSON(w, code, checks)
	})
	// Prometheus scrape endpoint (no auth; expose only inside trusted network in production).
	r.Get("/metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(observability.Gather()))
	})
	if d.Auth != nil {
		d.mountV1(r)
	}
	arus := internal || !d.SplitDoors
	if arus && d.ARUSProvisionToken != "" {
		r.Route("/v1/integrations/arus", func(ir chi.Router) {
			ir.Use(d.requireARUSProvisionToken)
			ir.Get("/tenants/{tenant_id}", d.arusTenantStatus)
			ir.Post("/tenants", d.provisionARUSTenant)
			ir.Post("/tenants/{tenant_id}/sso", d.arusTenantSSO)
		})
	}
	if arus && d.ARUSKeyToken != "" {
		r.With(d.requireARUSKeyToken).Post("/v1/integrations/arus/tenants/{tenant_id}/api-key", d.arusIssueKey)
		r.With(d.requireARUSKeyToken).Post("/v1/integrations/arus/tenants/{tenant_id}/approve", d.arusApprove)
		r.With(d.requireARUSKeyToken).Post("/v1/integrations/arus/tenants/{tenant_id}/listener-setup", d.arusListenerSetup)
		r.With(d.requireARUSKeyToken).Post("/v1/integrations/arus/tenants/{tenant_id}/webhook-endpoint", d.arusWebhookEndpoint)
		r.With(d.requireARUSKeyToken).Get("/v1/integrations/arus/tenants/{tenant_id}/qrisgate", d.arusQRISGate)
		r.With(d.requireARUSKeyToken).Put("/v1/integrations/arus/tenants/{tenant_id}/qrisgate/qris", d.arusSaveQRIS)
		r.With(d.requireARUSKeyToken).Post("/v1/integrations/arus/tenants/{tenant_id}/qrisgate/enable", d.arusEnableQRISGate)
		r.With(d.requireARUSKeyToken).Get("/v1/integrations/arus/tenants/{tenant_id}/fees", d.arusFees)
	}
	if d.Webhooks != nil || (d.Gateways != nil && d.PaymentFlow != nil) || (d.SandboxGateways != nil && d.PaymentFlow != nil) {
		d.mountWebhooks(r)
	}
	return r
}

// observe adalah satu middleware untuk access log + metrik (sebelumnya dua, masing-masing
// membungkus ResponseWriter sendiri). Metrik tidak dicatat untuk /healthz, /readyz, /metrics.
func observe(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			next.ServeHTTP(ww, r)
			elapsed := time.Since(start)
			status := ww.Status()
			log.Info("http",
				"request_id", middleware.GetReqID(r.Context()),
				"method", r.Method, "path", r.URL.Path,
				"status", status, "ms", elapsed.Milliseconds())
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || r.URL.Path == "/metrics" {
				return
			}
			observability.ObserveHTTP(r.Method, routePattern(r), strconv.Itoa(status), elapsed)
			if status >= 500 {
				log.Error("http 5xx", "method", r.Method, "route", routePattern(r), "status", status, "request_id", middleware.GetReqID(r.Context()))
			}
		})
	}
}

func routePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
		return rc.RoutePattern()
	}
	return r.URL.Path
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
