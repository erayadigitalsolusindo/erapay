package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/redis/go-redis/v9"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/apikey"
)

// Pengamanan API key (docs/prd/api.md [api-sec]): pintu internal, HMAC per request, allowlist IP, batas laju.

const (
	hmacAlgorithm = "HMAC-SHA256" // baris pertama string kanonik; versi algoritma ikut ditandatangani
	hmacSkew      = 5 * time.Minute
	nonceTTL      = 2 * hmacSkew // nonce harus hidup lebih lama dari jendela timestamp
	maxSignedBody = 1 << 20
)

type doorKey struct{}

// internalDoor menandai request yang tiba lewat listener internal (loopback/privat). Pembeda ekosistem adalah
// PINTU, bukan IP: lalu lintas tunnel juga tiba dari localhost.
func internalDoor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), doorKey{}, true)))
	})
}

func isInternal(r *http.Request) bool { v, _ := r.Context().Value(doorKey{}).(bool); return v }

// NonceStore menyimpan nonce HMAC agar request yang sama tidak bisa diputar ulang.
type NonceStore interface {
	// Reserve true bila nonce baru; false bila sudah pernah dipakai key itu.
	Reserve(ctx context.Context, keyID, nonce string, ttl time.Duration) (bool, error)
}

type RedisNonces struct{ C redis.Cmdable }

func (n RedisNonces) Reserve(ctx context.Context, keyID, nonce string, ttl time.Duration) (bool, error) {
	return n.C.SetNX(ctx, "erapay:nonce:"+keyID+":"+nonce, 1, ttl).Result()
}

// RateLimiter: jendela tetap per menit di memori satu proses. Tidak bergantung pada Redis, sehingga jalur
// Bearer tidak ikut mati bila Redis mati. shortcut: bila API dijalankan lebih dari satu instance, batas
// berlaku per instance; pindahkan ke Redis bila perlu batas global.
type RateLimiter struct {
	perKey, perIP int
	mu            sync.Mutex
	window        int64
	count         map[string]int
}

func NewRateLimiter(perKey, perIP int) *RateLimiter {
	return &RateLimiter{perKey: perKey, perIP: perIP, count: map[string]int{}}
}

// allow menghitung satu request; bila lewat batas mengembalikan detik tunggu.
func (l *RateLimiter) allow(kind, id string, limit int, now time.Time) (bool, int) {
	if l == nil || limit <= 0 || id == "" {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if w := now.Unix() / 60; w != l.window {
		l.window, l.count = w, map[string]int{}
	}
	k := kind + ":" + id
	l.count[k]++
	return l.count[k] <= limit, int(60 - now.Unix()%60)
}

// StringToSign menyusun string kanonik 7 baris (sama dengan gateway eksternal ARUS):
// HMAC-SHA256, METHOD, path persis, query terurut, timestamp (epoch detik UTC), nonce, SHA-256 hex badan.
func StringToSign(method, path string, query url.Values, timestamp, nonce string, body []byte) string {
	sum := sha256.Sum256(body)
	return strings.Join([]string{hmacAlgorithm, strings.ToUpper(method), path, canonicalQuery(query), timestamp, nonce, hex.EncodeToString(sum[:])}, "\n")
}

func canonicalQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vals := append([]string(nil), q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(v))
		}
	}
	return strings.Join(parts, "&")
}

func Sign(secret, stringToSign string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(stringToSign))
	return hex.EncodeToString(m.Sum(nil))
}

func validNonce(n string) bool {
	if len(n) < 8 || len(n) > 64 {
		return false
	}
	for _, c := range n {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func hasSignature(r *http.Request) bool { return r.Header.Get("X-Api-Signature") != "" }

// authKey mengautentikasi key lewat HMAC (bila ada X-Api-Signature) atau Bearer, lalu menerapkan mode HMAC,
// allowlist IP, batas laju, dan pencatatan IP. Mengembalikan false setelah menulis respons galat.
func (d Deps) authKey(w http.ResponseWriter, r *http.Request) (*apikey.Identity, bool) {
	ip := d.clientIP(r)
	if ok, retry := d.RateLimiter.allow("ip", ip, d.RateLimiter.ipLimit(), time.Now()); !ok {
		tooMany(w, r, retry)
		return nil, false
	}
	var id *apikey.Identity
	var ok bool
	viaHMAC := hasSignature(r)
	if viaHMAC {
		id, ok = d.hmacIdentity(w, r)
	} else {
		id, ok = d.bearerIdentity(w, r)
	}
	if !ok {
		return nil, false
	}
	// hmac_required menolak Bearer polos; key ekosistem dilonggarkan HANYA di pintu internal. Di pintu publik ia
	// diperlakukan sama dengan key biasa, jadi membalik tipe key tidak pernah melonggarkan apa pun.
	if !viaHMAC && id.HMACMode == "hmac_required" && !(id.KeyType == "ecosystem" && isInternal(r)) {
		writeError(w, r, http.StatusUnauthorized, "HMAC_REQUIRED", "this key requires a signed request (X-Api-Signature)", false)
		return nil, false
	}
	if !id.Allows(ip) {
		writeError(w, r, http.StatusForbidden, "IP_NOT_ALLOWED", "client address is not on this key's allowlist", false)
		return nil, false
	}
	if ok, retry := d.RateLimiter.allow("key", id.KeyID, d.RateLimiter.keyLimit(), time.Now()); !ok {
		tooMany(w, r, retry)
		return nil, false
	}
	d.APIKeys.NoteIP(r.Context(), id, ip, middleware.GetReqID(r.Context()))
	return id, true
}

func (l *RateLimiter) ipLimit() int {
	if l == nil {
		return 0
	}
	return l.perIP
}

func (l *RateLimiter) keyLimit() int {
	if l == nil {
		return 0
	}
	return l.perKey
}

func tooMany(w http.ResponseWriter, r *http.Request, retry int) {
	w.Header().Set("Retry-After", strconv.Itoa(retry))
	writeError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests", true)
}

func (d Deps) bearerIdentity(w http.ResponseWriter, r *http.Request) (*apikey.Identity, bool) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "api key required", false)
		return nil, false
	}
	id, err := d.APIKeys.Verify(r.Context(), strings.TrimSpace(tok))
	if errors.Is(err, apikey.ErrInvalidKey) {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid api key", false)
		return nil, false
	}
	if err != nil {
		d.Log.Error("verify api key", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return nil, false
	}
	return id, true
}

func (d Deps) hmacIdentity(w http.ResponseWriter, r *http.Request) (*apikey.Identity, bool) {
	ref, ts, nonce, sig := r.Header.Get("X-Api-Key"), r.Header.Get("X-Api-Timestamp"), r.Header.Get("X-Api-Nonce"), r.Header.Get("X-Api-Signature")
	if ref == "" || ts == "" || nonce == "" || sig == "" {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "X-Api-Key, X-Api-Timestamp, X-Api-Nonce and X-Api-Signature are all required", false)
		return nil, false
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || !validNonce(nonce) {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "X-Api-Timestamp must be Unix epoch seconds; X-Api-Nonce 8-64 chars [A-Za-z0-9_-]", false)
		return nil, false
	}
	// Epoch detik UTC tidak terpengaruh WIB/WITA. Selisih persis 3600/7200 dtk berarti klien salah zona.
	if diff := time.Now().Unix() - sec; diff > int64(hmacSkew.Seconds()) || diff < -int64(hmacSkew.Seconds()) {
		writeError(w, r, http.StatusUnauthorized, "TIMESTAMP_SKEW", fmt.Sprintf("clock differs from server by %d seconds (max %d); send Unix epoch seconds in UTC", diff, int(hmacSkew.Seconds())), false)
		return nil, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSignedBody))
	if err != nil {
		writeError(w, r, http.StatusRequestEntityTooLarge, "VALIDATION_ERROR", "body too large for a signed request", false)
		return nil, false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	id, secret, err := d.APIKeys.LookupHMAC(r.Context(), ref)
	if errors.Is(err, apikey.ErrInvalidKey) {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid api key", false)
		return nil, false
	}
	if err != nil {
		d.Log.Error("hmac lookup", "err", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error", true)
		return nil, false
	}
	want := Sign(string(secret), StringToSign(r.Method, r.URL.EscapedPath(), r.URL.Query(), ts, nonce, body))
	if !hmac.Equal([]byte(strings.ToLower(sig)), []byte(want)) {
		writeError(w, r, http.StatusUnauthorized, "INVALID_SIGNATURE", "signature does not match", false)
		return nil, false
	}
	if id.HMACMode == "bearer" {
		writeError(w, r, http.StatusUnauthorized, "HMAC_DISABLED", "signed requests are not enabled for this key", false)
		return nil, false
	}
	// Nonce dipesan SETELAH tanda tangan benar, supaya penyerang tanpa secret tidak bisa membakar nonce.
	// Redis mati = request bertanda tangan ditolak (aman gagal); jalur Bearer tidak menyentuh Redis.
	if d.Nonces == nil {
		d.Log.Error("hmac nonce store missing")
		writeError(w, r, http.StatusServiceUnavailable, "HMAC_UNAVAILABLE", "signed requests are temporarily unavailable", true)
		return nil, false
	}
	fresh, err := d.Nonces.Reserve(r.Context(), id.KeyID, nonce, nonceTTL)
	if err != nil {
		d.Log.Error("hmac nonce store down: rejecting signed request", "err", err, "key_id", id.KeyID)
		writeError(w, r, http.StatusServiceUnavailable, "HMAC_UNAVAILABLE", "signed requests are temporarily unavailable", true)
		return nil, false
	}
	if !fresh {
		writeError(w, r, http.StatusUnauthorized, "NONCE_REPLAY", "nonce already used", false)
		return nil, false
	}
	return id, true
}

// --- tenant: kelola pengaman key sendiri (sesi dashboard, izin api_key:manage) ---

func (d Deps) setKeyAllowlist(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CIDRs []string `json:"cidrs"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "cidrs (array of IP or CIDR) is required", false)
		return
	}
	p := PrincipalFrom(r.Context())
	list, err := d.APIKeys.SetIPAllowlist(r.Context(), p.MerchantID, chi.URLParam(r, "id"), body.CIDRs, p.UserID, middleware.GetReqID(r.Context()))
	if errors.Is(err, apikey.ErrBadAllowlist) {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "up to 20 valid IPs or CIDRs; 0.0.0.0/0 is not allowed", false)
		return
	}
	if !d.keyErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ip_allowlist": list})
}

func (d Deps) setKeyHMACMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode string `json:"mode"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "mode is required", false)
		return
	}
	p := PrincipalFrom(r.Context())
	err := d.APIKeys.SetHMACMode(r.Context(), p.MerchantID, chi.URLParam(r, "id"), body.Mode, p.UserID, middleware.GetReqID(r.Context()))
	switch {
	case errors.Is(err, apikey.ErrBadMode):
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "mode must be bearer, hmac_optional or hmac_required", false)
		return
	case errors.Is(err, apikey.ErrNoSecret):
		writeError(w, r, http.StatusConflict, "CONFLICT", "create an HMAC secret before enabling signed requests", false)
		return
	}
	if !d.keyErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hmac_mode": body.Mode})
}

func (d Deps) rotateKeyHMACSecret(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	secret, ref, err := d.APIKeys.RotateHMACSecret(r.Context(), p.MerchantID, chi.URLParam(r, "id"), p.UserID, middleware.GetReqID(r.Context()))
	if errors.Is(err, apikey.ErrNoBox) {
		writeError(w, r, http.StatusServiceUnavailable, "NOT_CONFIGURED", "HMAC secrets need ERAPAY_ENCRYPTION_KEY on the server", false)
		return
	}
	if !d.keyErr(w, r, err) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"hmac_secret": secret, "key_ref": ref})
}

// --- platform: ubah tipe key (maker != checker) ---

func (d Deps) platformKeyTypeRequest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		KeyType string `json:"key_type"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "key_type is required", false)
		return
	}
	d.keyTypeResult(w, r, d.APIKeys.RequestKeyType(r.Context(), chi.URLParam(r, "id"), body.KeyType, PrincipalFrom(r.Context()).UserID, middleware.GetReqID(r.Context())))
}

func (d Deps) platformKeyTypeApprove(w http.ResponseWriter, r *http.Request) {
	d.keyTypeResult(w, r, d.APIKeys.ApproveKeyType(r.Context(), chi.URLParam(r, "id"), PrincipalFrom(r.Context()).UserID, middleware.GetReqID(r.Context())))
}

func (d Deps) keyTypeResult(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, apikey.ErrBadType):
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "key_type must be external or ecosystem", false)
	case errors.Is(err, apikey.ErrEcosystemOnly):
		writeError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error(), false)
	case errors.Is(err, apikey.ErrSameActor):
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "a different platform admin must approve this change", false)
	case errors.Is(err, apikey.ErrNoPending):
		writeError(w, r, http.StatusConflict, "CONFLICT", "no pending key type change", false)
	default:
		if d.keyErr(w, r, err) {
			w.WriteHeader(http.StatusNoContent)
		}
	}
}
