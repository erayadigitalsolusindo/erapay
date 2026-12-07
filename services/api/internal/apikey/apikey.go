// Package apikey issues and verifies merchant API keys for POS/integrators.
//
// Key format: epk_<sbx|prd>_<prefix:8 hex>_<secret:64 hex>. The prefix is public
// and used for lookup; the secret (256-bit random) is shown once and only its
// SHA-256 is stored.
package apikey

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/audit"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/secretbox"
)

var (
	ErrInvalidKey = errors.New("invalid api key")
	ErrBadScope   = errors.New("invalid scope")
	ErrNotFound   = errors.New("api key not found")
	ErrNotRevoked = errors.New("api key must be revoked before deletion")
)

// AllowedScopes are the only permissions a key may carry (never admin/user/key management).
var AllowedScopes = []string{"payment:read", "payment:create", "report:read"}

const (
	MaxRotateGrace = 24 * time.Hour
	touchEvery     = time.Minute
)

// Identity is what a verified key proves. MerchantID is the tenant (PRD §0 #7).
type Identity struct {
	KeyID       string
	MerchantID  string
	Environment string
	Prefix      string
	Scopes      []string
	KeyType     string         // external | ecosystem
	HMACMode    string         // bearer | hmac_optional | hmac_required
	Allowlist   []netip.Prefix // kosong = semua IP
	LastIP      string
}

type Key struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Environment    string     `json:"environment"`
	Prefix         string     `json:"prefix"`
	Scopes         []string   `json:"scopes"`
	CreatedAt      time.Time  `json:"created_at"`
	ExpiresAt      *time.Time `json:"expires_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
	LastUsedAt     *time.Time `json:"last_used_at"`
	KeyType        string     `json:"key_type"`
	HMACMode       string     `json:"hmac_mode"`
	HasHMACSecret  bool       `json:"hmac_configured"`
	IPAllowlist    []string   `json:"ip_allowlist"`
	LastIP         *string    `json:"last_ip"`
	PendingKeyType *string    `json:"pending_key_type"`
}

// Issued is returned once; Secret (the full key) cannot be recovered later.
type Issued struct {
	Key
	Secret string `json:"secret"`
}

type Service struct {
	db  *pgxpool.Pool
	env string // "sandbox" | "production": the only environment this deployment issues/accepts
	now func() time.Time
	box *secretbox.Box // nil = secret HMAC tidak bisa dibuat (ERAPAY_ENCRYPTION_KEY kosong)
}

// SetBox mengaktifkan secret HMAC per key (disimpan terenkripsi).
func (s *Service) SetBox(b *secretbox.Box) { s.box = b }

func NewService(db *pgxpool.Pool, environment string) *Service {
	return &Service{db: db, env: environment, now: time.Now}
}

// EnvFromApp maps ERAPAY_ENV to a key environment; production is explicit, all else sandbox.
func EnvFromApp(appEnv string) string {
	if appEnv == "production" {
		return "production"
	}
	return "sandbox"
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// MerchantEnv is the environment a merchant works in. Only a production server hosts sandbox twins;
// on any other server every merchant is already sandbox.
func MerchantEnv(ctx context.Context, q rowQuerier, appEnv, merchantID string) (string, error) {
	if appEnv != "production" {
		return "sandbox", nil
	}
	var sbx bool
	if err := q.QueryRow(ctx, `SELECT is_sandbox FROM merchants WHERE id::text = $1`, merchantID).Scan(&sbx); err != nil {
		return "", err
	}
	if sbx {
		return "sandbox", nil
	}
	return "production", nil
}

func envTag(env string) string {
	if env == "production" {
		return "prd"
	}
	return "sbx"
}

func hashSecret(secret string) []byte { h := sha256.Sum256([]byte(secret)); return h[:] }

func randHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ValidateScopes requires scopes to be non-empty, allowed, and held by the creator.
func ValidateScopes(scopes []string, creatorHas func(string) bool) error {
	if len(scopes) == 0 {
		return ErrBadScope
	}
	for _, s := range scopes {
		if !slices.Contains(AllowedScopes, s) || !creatorHas(s) {
			return ErrBadScope
		}
	}
	return nil
}

type CreateInput struct {
	MerchantID string
	CreatedBy  string
	Name       string
	Scopes     []string
	ExpiresAt  *time.Time
	RequestID  string
}

// Create issues a new key. Scope policy must be checked by the caller via ValidateScopes.
func (s *Service) Create(ctx context.Context, in CreateInput) (Issued, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Issued{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	out, err := s.insert(ctx, tx, in, "")
	if err != nil {
		return Issued{}, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: in.CreatedBy, Action: "api_key.created",
		EntityType: "api_key", EntityID: out.ID, RequestID: in.RequestID,
		Metadata: map[string]any{"merchant_id": in.MerchantID, "prefix": out.Prefix, "scopes": out.Scopes}}); err != nil {
		return Issued{}, err
	}
	return out, tx.Commit(ctx)
}

// HostsSandbox: only a production server hosts sandbox merchants next to real ones.
func (s *Service) HostsSandbox() bool { return s.env == "production" }

func (s *Service) insert(ctx context.Context, tx pgx.Tx, in CreateInput, rotatedFrom string) (Issued, error) {
	// A key lives in its merchant's environment: a sandbox merchant only ever gets epk_sbx_ keys.
	env, err := MerchantEnv(ctx, tx, s.env, in.MerchantID)
	if err != nil {
		return Issued{}, err
	}
	for attempt := 0; attempt < 5; attempt++ {
		prefix, err := randHex(4)
		if err != nil {
			return Issued{}, err
		}
		secret, err := randHex(32)
		if err != nil {
			return Issued{}, err
		}
		full := "epk_" + envTag(env) + "_" + prefix + "_" + secret
		// Savepoint so a prefix collision doesn't abort the surrounding transaction.
		sp, err := tx.Begin(ctx)
		if err != nil {
			return Issued{}, err
		}
		var k Issued
		err = sp.QueryRow(ctx, `
			INSERT INTO api_keys (merchant_id, name, environment, prefix, secret_hash, scopes, created_by, expires_at, rotated_from)
			VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,'')::uuid,$8,NULLIF($9,'')::uuid)
			RETURNING id::text, name, environment, prefix, scopes, created_at, expires_at`,
			in.MerchantID, in.Name, env, prefix, hashSecret(secret), in.Scopes, in.CreatedBy, in.ExpiresAt, rotatedFrom,
		).Scan(&k.ID, &k.Name, &k.Environment, &k.Prefix, &k.Scopes, &k.CreatedAt, &k.ExpiresAt)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "prefix") {
			_ = sp.Rollback(ctx)
			continue
		}
		if err != nil {
			_ = sp.Rollback(ctx)
			return Issued{}, err
		}
		if err := sp.Commit(ctx); err != nil {
			return Issued{}, err
		}
		k.Secret, k.KeyType, k.HMACMode, k.IPAllowlist = full, "external", "bearer", []string{}
		return k, nil
	}
	return Issued{}, errors.New("could not allocate api key prefix")
}

// Verify authenticates a presented key. All failure modes return ErrInvalidKey.
func (s *Service) Verify(ctx context.Context, presented string) (*Identity, error) {
	parts := strings.Split(presented, "_")
	if len(parts) != 4 || parts[0] != "epk" || len(parts[2]) != 8 || len(parts[3]) != 64 {
		return nil, ErrInvalidKey
	}
	r, err := s.load(ctx, parts[2])
	if errors.Is(err, ErrInvalidKey) {
		subtle.ConstantTimeCompare(hashSecret(parts[3]), hashSecret("x")) // keep timing similar
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(hashSecret(parts[3]), r.hash) != 1 || !s.envOK(r, parts[1]) {
		return nil, ErrInvalidKey
	}
	return s.touch(ctx, r, parts[2]), nil
}

type keyRow struct {
	id, mid, env, keyType, mode string
	sandbox                     bool
	hash, enc                   []byte
	scopes, allow               []string
	last                        *time.Time
	lastIP                      *string
}

func (s *Service) load(ctx context.Context, prefix string) (*keyRow, error) {
	var r keyRow
	err := s.db.QueryRow(ctx, `
		SELECT k.id::text, k.merchant_id::text, k.environment, m.is_sandbox, k.secret_hash, k.scopes, k.last_used_at,
		       k.key_type, k.hmac_mode, k.hmac_secret_enc, k.ip_allowlist, k.last_ip
		FROM api_keys k JOIN merchants m ON m.id = k.merchant_id
		WHERE k.prefix = $1 AND k.revoked_at IS NULL AND (k.expires_at IS NULL OR k.expires_at > $2)`,
		prefix, s.now()).Scan(&r.id, &r.mid, &r.env, &r.sandbox, &r.hash, &r.scopes, &r.last, &r.keyType, &r.mode, &r.enc, &r.allow, &r.lastIP)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvalidKey
	}
	return &r, err
}

// envOK: sandbox and production keys never cross environments: the key text, the key row and the merchant
// must all agree, and a non-production server accepts only sandbox keys.
func (s *Service) envOK(r *keyRow, tag string) bool {
	want := "production"
	if r.sandbox || s.env != "production" {
		want = "sandbox"
	}
	return r.env == want && tag == envTag(r.env)
}

func (s *Service) touch(ctx context.Context, r *keyRow, prefix string) *Identity {
	if r.last == nil || s.now().Sub(*r.last) > touchEvery {
		_, _ = s.db.Exec(ctx, `UPDATE api_keys SET last_used_at = $2 WHERE id = $1`, r.id, s.now())
	}
	id := &Identity{KeyID: r.id, MerchantID: r.mid, Environment: r.env, Prefix: prefix, Scopes: r.scopes, KeyType: r.keyType, HMACMode: r.mode}
	if r.lastIP != nil {
		id.LastIP = *r.lastIP
	}
	for _, c := range r.allow { // sudah divalidasi saat disimpan
		if p, err := netip.ParsePrefix(c); err == nil {
			id.Allowlist = append(id.Allowlist, p)
		}
	}
	return id
}

// List returns the merchant's keys (never secrets), newest first.
func (s *Service) List(ctx context.Context, merchantID string) ([]Key, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id::text, name, environment, prefix, scopes, created_at, expires_at, revoked_at, last_used_at,
		       key_type, hmac_mode, hmac_secret_enc IS NOT NULL, ip_allowlist, last_ip, pending_key_type
		FROM api_keys WHERE merchant_id = $1 ORDER BY created_at DESC, id`, merchantID)
	if err != nil {
		return nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Key])
	if keys == nil {
		keys = []Key{}
	}
	return keys, err
}

// Revoke disables a key of the given merchant. Idempotent; unknown/foreign id -> ErrNotFound.
func (s *Service) Revoke(ctx context.Context, merchantID, keyID, actor, reason, requestID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := s.revokeTx(ctx, tx, merchantID, keyID, reason); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "api_key.revoked", EntityType: "api_key",
		EntityID: keyID, RequestID: requestID, Metadata: map[string]any{"merchant_id": merchantID, "reason": reason}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Delete permanently removes a revoked key of the merchant. Active keys -> ErrNotRevoked.
func (s *Service) Delete(ctx context.Context, merchantID, keyID, actor, requestID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var revoked *time.Time
	if err := tx.QueryRow(ctx, `SELECT revoked_at FROM api_keys WHERE id = $1 AND merchant_id = $2 FOR UPDATE`,
		keyID, merchantID).Scan(&revoked); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if revoked == nil {
		return ErrNotRevoked
	}
	// Rotation lineage is informational; detach children so the FK does not block.
	if _, err := tx.Exec(ctx, `UPDATE api_keys SET rotated_from = NULL WHERE rotated_from = $1`, keyID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM api_keys WHERE id = $1`, keyID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "api_key.deleted", EntityType: "api_key",
		EntityID: keyID, RequestID: requestID, Metadata: map[string]any{"merchant_id": merchantID}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) revokeTx(ctx context.Context, tx pgx.Tx, merchantID, keyID, reason string) error {
	var one int
	err := tx.QueryRow(ctx, `
		UPDATE api_keys SET revoked_at = COALESCE(revoked_at, $3), revoked_reason = COALESCE(revoked_reason, $4)
		WHERE id = $1 AND merchant_id = $2 RETURNING 1`,
		keyID, merchantID, s.now(), reason).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// Rotate atomically issues a replacement (same name/scopes/environment) and retires
// the old key: immediately when grace == 0, otherwise it expires after grace (<= 24h)
// so deployments can switch over.
func (s *Service) Rotate(ctx context.Context, merchantID, keyID, actor string, grace time.Duration, requestID string) (Issued, error) {
	if grace < 0 || grace > MaxRotateGrace {
		return Issued{}, errors.New("grace out of range")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Issued{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var name string
	var scopes []string
	var oldExp *time.Time
	var keyType, mode string
	var enc []byte
	var allow []string
	err = tx.QueryRow(ctx, `
		SELECT name, scopes, expires_at, key_type, hmac_mode, hmac_secret_enc, ip_allowlist FROM api_keys
		WHERE id = $1 AND merchant_id = $2 AND revoked_at IS NULL FOR UPDATE`,
		keyID, merchantID).Scan(&name, &scopes, &oldExp, &keyType, &mode, &enc, &allow)
	if errors.Is(err, pgx.ErrNoRows) {
		return Issued{}, ErrNotFound
	}
	if err != nil {
		return Issued{}, err
	}
	out, err := s.insert(ctx, tx, CreateInput{MerchantID: merchantID, CreatedBy: actor, Name: name, Scopes: scopes}, keyID)
	if err != nil {
		return Issued{}, err
	}
	// Rotasi tidak boleh melonggarkan pengaman: tipe, allowlist, dan secret HMAC ikut pindah ke key baru.
	var newEnc []byte
	if enc != nil {
		if s.box == nil {
			return Issued{}, ErrNoBox
		}
		plain, err := s.box.Open(enc, []byte(keyID))
		if err != nil {
			return Issued{}, err
		}
		if newEnc, err = s.box.Seal(plain, []byte(out.ID)); err != nil {
			return Issued{}, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE api_keys SET key_type=$2, hmac_mode=$3, hmac_secret_enc=$4, ip_allowlist=$5 WHERE id=$1`,
		out.ID, keyType, mode, newEnc, allow); err != nil {
		return Issued{}, err
	}
	out.KeyType, out.HMACMode, out.HasHMACSecret, out.IPAllowlist = keyType, mode, newEnc != nil, allow
	if grace == 0 {
		err = s.revokeTx(ctx, tx, merchantID, keyID, "rotated")
	} else {
		exp := s.now().Add(grace)
		if oldExp != nil && oldExp.Before(exp) {
			exp = *oldExp
		}
		_, err = tx.Exec(ctx, `UPDATE api_keys SET expires_at = $2 WHERE id = $1`, keyID, exp)
	}
	if err != nil {
		return Issued{}, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "api_key.rotated", EntityType: "api_key",
		EntityID: keyID, RequestID: requestID,
		Metadata: map[string]any{"merchant_id": merchantID, "new_key_id": out.ID, "grace_seconds": int(grace.Seconds())}}); err != nil {
		return Issued{}, err
	}
	return out, tx.Commit(ctx)
}
