package apikey

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/audit"
)

var (
	ErrNoBox         = errors.New("hmac secret needs ERAPAY_ENCRYPTION_KEY")
	ErrNoSecret      = errors.New("create an hmac secret first")
	ErrBadAllowlist  = errors.New("invalid ip allowlist")
	ErrBadMode       = errors.New("invalid hmac mode")
	ErrBadType       = errors.New("invalid key type")
	ErrSameActor     = errors.New("maker and checker must differ")
	ErrNoPending     = errors.New("no pending key type change")
	ErrEcosystemOnly = errors.New("ecosystem keys may only carry payment:create and payment:read")
)

const maxAllowlist = 20

// EcosystemScopes: key ekosistem tidak pernah memegang izin lain (tanpa uang keluar).
var EcosystemScopes = []string{"payment:create", "payment:read"}

// ParseAllowlist menerima IP tunggal atau CIDR dan mengembalikan bentuk kanonik. Daftar kosong = tanpa batas.
// /0 ditolak: itu sama saja tanpa daftar dan hampir pasti salah ketik.
func ParseAllowlist(in []string) ([]string, error) {
	if len(in) > maxAllowlist {
		return nil, ErrBadAllowlist
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, aerr := netip.ParseAddr(s)
			if aerr != nil {
				return nil, ErrBadAllowlist
			}
			p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
		}
		if p.Bits() == 0 {
			return nil, ErrBadAllowlist
		}
		if c := p.Masked().String(); !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, nil
}

// Allows: daftar kosong mengizinkan semua; selain itu IP harus ada di salah satu prefix.
func (id *Identity) Allows(ip string) bool {
	if len(id.Allowlist) == 0 {
		return true
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, p := range id.Allowlist {
		if p.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}

// Ref adalah nilai header X-Api-Key untuk HMAC: bagian publik key (tanpa secret Bearer).
func Ref(environment, prefix string) string { return "epk_" + envTag(environment) + "_" + prefix }

func (s *Service) SetIPAllowlist(ctx context.Context, merchantID, keyID string, cidrs []string, actor, requestID string) ([]string, error) {
	list, err := ParseAllowlist(cidrs)
	if err != nil {
		return nil, err
	}
	return list, s.update(ctx, merchantID, keyID, actor, requestID, "api_key.ip_allowlist_changed",
		`UPDATE api_keys SET ip_allowlist = $3 WHERE id = $1 AND merchant_id = $2 AND revoked_at IS NULL`, list,
		map[string]any{"ip_allowlist": list})
}

func (s *Service) SetHMACMode(ctx context.Context, merchantID, keyID, mode, actor, requestID string) error {
	if mode != "bearer" && mode != "hmac_optional" && mode != "hmac_required" {
		return ErrBadMode
	}
	err := s.update(ctx, merchantID, keyID, actor, requestID, "api_key.hmac_mode_changed",
		`UPDATE api_keys SET hmac_mode = $3 WHERE id = $1 AND merchant_id = $2 AND revoked_at IS NULL`, mode,
		map[string]any{"hmac_mode": mode})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "api_keys_hmac_needs_secret" {
		return ErrNoSecret
	}
	return err
}

// update menjalankan satu UPDATE atas key milik merchant + audit dalam satu transaksi.
func (s *Service) update(ctx context.Context, merchantID, keyID, actor, requestID, action, sql string, arg any, md map[string]any) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, sql, keyID, merchantID, arg)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	md["merchant_id"] = merchantID
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: action, EntityType: "api_key", EntityID: keyID, RequestID: requestID, Metadata: md}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RotateHMACSecret membuat (atau mengganti) secret HMAC. Nilai itu hanya dikembalikan di sini; yang tersimpan
// hanya versi terenkripsi, terikat ke id key.
func (s *Service) RotateHMACSecret(ctx context.Context, merchantID, keyID, actor, requestID string) (secret, ref string, err error) {
	if s.box == nil {
		return "", "", ErrNoBox
	}
	raw, err := randHex(32)
	if err != nil {
		return "", "", err
	}
	secret = "eps_" + raw
	sealed, err := s.box.Seal([]byte(secret), []byte(keyID))
	if err != nil {
		return "", "", err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var env, prefix string
	err = tx.QueryRow(ctx, `UPDATE api_keys SET hmac_secret_enc = $3 WHERE id = $1 AND merchant_id = $2 AND revoked_at IS NULL
		RETURNING environment, prefix`, keyID, merchantID, sealed).Scan(&env, &prefix)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "api_key.hmac_secret_rotated", EntityType: "api_key", EntityID: keyID,
		RequestID: requestID, Metadata: map[string]any{"merchant_id": merchantID}}); err != nil {
		return "", "", err
	}
	return secret, Ref(env, prefix), tx.Commit(ctx)
}

// LookupHMAC menemukan key dari X-Api-Key dan mengembalikan secret HMAC-nya (untuk dihitung ulang server).
// Key tanpa secret, tidak dikenal, atau lintas environment semuanya ErrInvalidKey.
func (s *Service) LookupHMAC(ctx context.Context, ref string) (*Identity, []byte, error) {
	parts := strings.Split(ref, "_")
	if len(parts) != 3 || parts[0] != "epk" || len(parts[2]) != 8 {
		return nil, nil, ErrInvalidKey
	}
	r, err := s.load(ctx, parts[2])
	if err != nil {
		return nil, nil, err
	}
	if r.enc == nil || s.box == nil || !s.envOK(r, parts[1]) {
		return nil, nil, ErrInvalidKey
	}
	secret, err := s.box.Open(r.enc, []byte(r.id))
	if err != nil {
		return nil, nil, err
	}
	return s.touch(ctx, r, parts[2]), secret, nil
}

// NoteIP mencatat IP terakhir key. IP baru menghasilkan entri audit; tidak pernah memblokir (Fase 3).
func (s *Service) NoteIP(ctx context.Context, id *Identity, ip, requestID string) {
	if ip == "" || ip == id.LastIP {
		return
	}
	if _, err := s.db.Exec(ctx, `UPDATE api_keys SET last_ip = $2 WHERE id = $1`, id.KeyID, ip); err != nil {
		return
	}
	_ = audit.Record(ctx, s.db, audit.Entry{Action: "api_key.new_ip", EntityType: "api_key", EntityID: id.KeyID, RequestID: requestID,
		Metadata: map[string]any{"merchant_id": id.MerchantID, "ip": ip, "previous_ip": id.LastIP}})
}

// RequestKeyType mengajukan perubahan tipe (maker). Berlaku setelah ApproveKeyType oleh orang lain (checker).
func (s *Service) RequestKeyType(ctx context.Context, keyID, keyType, actor, requestID string) error {
	if keyType != "external" && keyType != "ecosystem" {
		return ErrBadType
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var scopes []string
	var merchantID string
	if err := tx.QueryRow(ctx, `SELECT merchant_id::text, scopes FROM api_keys WHERE id = $1 AND revoked_at IS NULL FOR UPDATE`, keyID).
		Scan(&merchantID, &scopes); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if keyType == "ecosystem" && !subset(scopes, EcosystemScopes) {
		return ErrEcosystemOnly
	}
	if _, err := tx.Exec(ctx, `UPDATE api_keys SET pending_key_type = $2, pending_key_type_by = $3::uuid WHERE id = $1`, keyID, keyType, actor); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "api_key.type_requested", EntityType: "api_key", EntityID: keyID,
		RequestID: requestID, Metadata: map[string]any{"merchant_id": merchantID, "key_type": keyType}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) ApproveKeyType(ctx context.Context, keyID, actor, requestID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var merchantID, maker string
	var pending *string
	var scopes []string
	if err := tx.QueryRow(ctx, `SELECT merchant_id::text, pending_key_type, COALESCE(pending_key_type_by::text, ''), scopes
		FROM api_keys WHERE id = $1 AND revoked_at IS NULL FOR UPDATE`, keyID).Scan(&merchantID, &pending, &maker, &scopes); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	switch {
	case pending == nil:
		return ErrNoPending
	case maker == actor:
		return ErrSameActor
	case *pending == "ecosystem" && !subset(scopes, EcosystemScopes): // scope bisa berubah sejak diajukan
		return ErrEcosystemOnly
	}
	if _, err := tx.Exec(ctx, `UPDATE api_keys SET key_type = pending_key_type, pending_key_type = NULL, pending_key_type_by = NULL WHERE id = $1`, keyID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "api_key.type_approved", EntityType: "api_key", EntityID: keyID,
		RequestID: requestID, Metadata: map[string]any{"merchant_id": merchantID, "key_type": *pending, "requested_by": maker}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func subset(have, allowed []string) bool {
	for _, s := range have {
		if !slices.Contains(allowed, s) {
			return false
		}
	}
	return true
}
