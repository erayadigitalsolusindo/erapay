package payment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/ledger"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/outbound"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/pricing"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/qris"
)

var (
	ErrNotFound          = errors.New("payment: not found")
	ErrValidation        = errors.New("payment: validation failed")
	ErrMerchantNotActive = errors.New("payment: merchant not active")
	ErrNoPricing         = errors.New("payment: no pricing plan for merchant/gateway/method")
)

// SupportedCurrencies is the allowlist; IDR is the only currency at launch.
var SupportedCurrencies = map[string]bool{"IDR": true}

type Payment struct {
	ID                string     `json:"id"`
	MerchantID        string     `json:"-"`
	OutletID          string     `json:"outlet_id,omitempty"`
	MerchantReference string     `json:"merchant_reference"`
	Description       string     `json:"description,omitempty"`
	Amount            int64      `json:"amount"`
	Currency          string     `json:"currency"`
	PaymentMethod     string     `json:"payment_method"`
	Status            Status     `json:"status"`
	SettlementStatus  string     `json:"settlement_status"` // not_expected | expected | settled; separate from status (PRD §0 #9)
	RefundedAmount    int64      `json:"refunded_amount"`   // refunds already returned to the customer; separate from status
	RefundingAmount   int64      `json:"refunding_amount"`  // refunds requested or approved, not yet returned
	Gateway           string     `json:"gateway"`
	GatewayReference  string     `json:"gateway_reference,omitempty"`
	QRPayload         string     `json:"-"`
	QRCode            *QRCode    `json:"qr_code,omitempty"`
	PayAmount         int64      `json:"pay_amount,omitempty"`   // QRISGate: what the customer actually pays = amount + unique code (the QR asks for exactly this)
	UniqueCode        int64      `json:"unique_code,omitempty"`  // QRISGate: PayAmount - Amount
	QRImageURL        string     `json:"qr_image_url,omitempty"` // sandbox Midtrans only: the image URL its payment simulator asks for
	Fee               Fee        `json:"fee"`
	ExpiresAt         *time.Time `json:"expires_at"`
	FinalAt           *time.Time `json:"final_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

// QRImageURL is set once at startup (cmd/api): it asks the merchant's adapter for a hosted QR image URL
// (only sandbox Midtrans has one). sbx says whether the payment belongs to a sandbox merchant.
var QRImageURL func(sbx bool, gateway, ref string) string

type Fee struct {
	Bearer      string `json:"bearer"`
	MDRFee      int64  `json:"mdr_fee"`
	PlatformFee int64  `json:"platform_fee"`
	MerchantNet int64  `json:"merchant_net"`
}

// CreateInput: MerchantID must come from the authenticated principal. Gateway is the
// routing decision made by the caller (merchant gateway config, step 6); fees and
// status are never accepted from the client (PRD §0 #8).
type CreateInput struct {
	MerchantID        string
	OutletID          string
	MerchantReference string
	Description       string
	Amount            int64
	Currency          string
	PaymentMethod     string
	Gateway           string
	ExpiresAt         *time.Time
	// Purpose is PurposePayment (default) or PurposeQRISGateTopup: a top-up charges no platform fee and its
	// whole net (gross - MDR) is credited to the tenant's QRISGate balance instead of merchant_payable.
	Purpose string
	// Direct marks a payment of a Direct gateway (capability): the money goes to the merchant, not through the
	// platform, so it is priced by the platform's fixed direct plan and never settles or refunds.
	Direct bool
}

const (
	PurposePayment       = "payment"
	PurposeQRISGateTopup = "qrisgate_topup"
)

func (in CreateInput) validate(now time.Time) error {
	switch {
	case in.MerchantID == "" || in.Gateway == "" || in.PaymentMethod == "":
		return fmt.Errorf("%w: merchant, gateway and payment_method are required", ErrValidation)
	case in.MerchantReference == "" || len(in.MerchantReference) > 64:
		return fmt.Errorf("%w: merchant_reference must be 1-64 chars", ErrValidation)
	case len(in.Description) > 255:
		return fmt.Errorf("%w: description too long", ErrValidation)
	case !SupportedCurrencies[in.Currency]:
		return fmt.Errorf("%w: unsupported currency", ErrValidation)
	case in.Amount <= 0 || in.Amount > pricing.MaxGross:
		return fmt.Errorf("%w: amount out of range", ErrValidation)
	case in.ExpiresAt != nil && !in.ExpiresAt.After(now):
		return fmt.Errorf("%w: expires_at must be in the future", ErrValidation)
	}
	return nil
}

type Service struct {
	db  *pgxpool.Pool
	now func() time.Time
}

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db, now: time.Now} }

const cols = `id::text, merchant_id::text, COALESCE(outlet_id::text,''), merchant_reference, COALESCE(description,''),
	amount, currency, payment_method, status, gateway, COALESCE(gateway_reference,''),
	mdr_fee, platform_fee, merchant_net, expires_at, final_at, created_at, COALESCE(qr_payload,''),
		CASE WHEN status <> 'succeeded' OR direct THEN 'not_expected'
		     WHEN EXISTS (SELECT 1 FROM settlement_items si WHERE si.payment_id = payments.id) THEN 'settled'
		     ELSE 'expected' END,
		COALESCE((SELECT SUM(r.amount) FROM refunds r WHERE r.payment_id = payments.id AND r.status = 'refunded'), 0),
		COALESCE((SELECT SUM(r.amount) FROM refunds r WHERE r.payment_id = payments.id AND r.status IN ('pending_approval','approved')), 0),
		COALESCE((SELECT m.is_sandbox FROM merchants m WHERE m.id = payments.merchant_id), false)`

// payAmountOf: a QRISGate QR is dynamic and its tag 54 is base + unique code, so a client must show THAT amount, not the
// base. 0,0 for every other gateway or when the QR carries no unique code.
func payAmountOf(gw, payload string, amount int64) (pay, code int64) {
	if gw != "qrisgate" {
		return 0, 0
	}
	if a := qris.Amount(payload); a > amount {
		return a, a - amount
	}
	return 0, 0
}

func scan(row pgx.Row) (Payment, error) {
	var p Payment
	var st string
	var sbx bool
	err := row.Scan(&p.ID, &p.MerchantID, &p.OutletID, &p.MerchantReference, &p.Description,
		&p.Amount, &p.Currency, &p.PaymentMethod, &st, &p.Gateway, &p.GatewayReference,
		&p.Fee.MDRFee, &p.Fee.PlatformFee, &p.Fee.MerchantNet, &p.ExpiresAt, &p.FinalAt, &p.CreatedAt, &p.QRPayload, &p.SettlementStatus, &p.RefundedAmount, &p.RefundingAmount, &sbx)
	p.Status = Status(st)
	p.Fee.Bearer = "merchant"
	if p.Status == Pending && p.QRPayload != "" { // a dynamic QR is only exposed while it can still be paid
		p.QRCode = &QRCode{Type: "provider_defined", Value: p.QRPayload}
		p.PayAmount, p.UniqueCode = payAmountOf(p.Gateway, p.QRPayload, p.Amount)
	}
	if QRImageURL != nil && p.Status == Pending && p.GatewayReference != "" {
		p.QRImageURL = QRImageURL(sbx, p.Gateway, p.GatewayReference)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// CreateTx inserts a payment in status `created` with its immutable fee snapshot,
// inside the caller's transaction (compose with idempotency.Store.Do so a retried
// request yields the same payment).
func (s *Service) CreateTx(ctx context.Context, tx pgx.Tx, in CreateInput) (Payment, error) {
	if err := in.validate(s.now()); err != nil {
		return Payment{}, err
	}
	var onboarding string
	err := tx.QueryRow(ctx, `SELECT onboarding_status FROM merchants WHERE id = $1`, in.MerchantID).Scan(&onboarding)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && onboarding != "approved") {
		return Payment{}, ErrMerchantNotActive
	}
	if err != nil {
		return Payment{}, err
	}
	if in.OutletID != "" {
		var ok bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM merchant_outlets WHERE id = $1 AND merchant_id = $2)`,
			in.OutletID, in.MerchantID).Scan(&ok); err != nil {
			return Payment{}, err
		}
		if !ok {
			return Payment{}, fmt.Errorf("%w: unknown outlet", ErrValidation)
		}
	}

	var planID string
	var plan pricing.Plan
	var mdrR, platR string
	// A Direct gateway has no per-merchant plan: the platform's fixed zero-fee plan applies to everyone.
	err = tx.QueryRow(ctx, `
		SELECT p.id::text, p.version, p.mdr_bps, p.mdr_fixed, p.mdr_rounding,
		       p.platform_bps, p.platform_fixed, p.platform_rounding,
		       p.mdr_cap, p.mdr_cap_up_to, p.mdr_flat_up_to, p.mdr_flat_fee
		FROM pricing_plans p
		WHERE $5::boolean AND p.code = 'qrisgate-direct' AND p.gateway = $2 AND p.payment_method = $3
		UNION ALL
		SELECT * FROM (
		SELECT p.id::text, p.version, p.mdr_bps, p.mdr_fixed, p.mdr_rounding,
		       p.platform_bps, p.platform_fixed, p.platform_rounding,
		       p.mdr_cap, p.mdr_cap_up_to, p.mdr_flat_up_to, p.mdr_flat_fee
		FROM merchant_pricing_assignments a JOIN pricing_plans p ON p.id = a.plan_id
		WHERE NOT $5::boolean AND a.merchant_id = $1 AND p.gateway = $2 AND p.payment_method = $3 AND a.effective_from <= $4
		ORDER BY a.effective_from DESC LIMIT 1) x
		LIMIT 1`,
		in.MerchantID, in.Gateway, in.PaymentMethod, s.now(), in.Direct).
		Scan(&planID, &plan.Version, &plan.MDR.BPS, &plan.MDR.Fixed, &mdrR,
			&plan.Platform.BPS, &plan.Platform.Fixed, &platR, &plan.MDR.Cap, &plan.MDR.CapUpTo,
			&plan.MDR.FlatUpTo, &plan.MDR.FlatFee)
	if errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, ErrNoPricing
	}
	if err != nil {
		return Payment{}, err
	}
	plan.MDR.Rounding, plan.Platform.Rounding = pricing.Rounding(mdrR), pricing.Rounding(platR)
	b, err := pricing.Compute(in.Amount, in.Currency, plan)
	if err != nil {
		return Payment{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	purpose := in.Purpose
	switch purpose {
	case "":
		purpose = PurposePayment
	case PurposePayment:
	case PurposeQRISGateTopup:
		b.MerchantNet, b.PlatformFee = b.Gross-b.MDRFee, 0
	default:
		return Payment{}, fmt.Errorf("%w: unknown purpose", ErrValidation)
	}

	return scan(tx.QueryRow(ctx, `
		INSERT INTO payments (merchant_id, outlet_id, merchant_reference, description, amount, currency,
		    payment_method, gateway, mdr_fee, platform_fee, merchant_net, pricing_plan_id, plan_version, expires_at, purpose, direct)
		VALUES ($1, NULLIF($2,'')::uuid, $3, NULLIF($4,''), $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING `+cols,
		in.MerchantID, in.OutletID, in.MerchantReference, in.Description, in.Amount, in.Currency,
		in.PaymentMethod, in.Gateway, b.MDRFee, b.PlatformFee, b.MerchantNet, planID, b.PlanVersion, in.ExpiresAt, purpose, in.Direct))
}

// Get is tenant-scoped: a payment of another merchant is indistinguishable from a missing one.
func (s *Service) Get(ctx context.Context, merchantID, id string) (Payment, error) {
	return scan(s.db.QueryRow(ctx, `SELECT `+cols+` FROM payments WHERE id = $1 AND merchant_id = $2`, id, merchantID))
}

type TransitionInput struct {
	PaymentID        string
	To               Status
	Source           Source
	Reason           string
	RawGatewayStatus string // gateway's own status string, stored apart from the normalized one
	GatewayReference string // set once; later values are ignored, except that the gateway's own id replaces our payment id (what some gateways get as the fallback reference)
	DedupKey         string // e.g. webhook event id: the same report is applied once
	QRPayload        string // provider_defined; stored when first provided
}

type Result struct {
	Status    Status // status after the call
	Applied   bool   // the transition happened
	NoOp      bool   // already in the requested status
	Duplicate bool   // dedup key already processed
	Conflict  bool   // payment already final with a different status; recorded, NOT applied
	From      Status
}

// Transition moves a payment under a row lock, so concurrent reports serialize:
// exactly one final status wins and later conflicting reports are recorded as
// applied=false events for reconciliation (never flipping a terminal status).
// When the payment becomes `succeeded`, the Model B journal is posted in the
// SAME transaction (status change and money movement commit together).
func (s *Service) Transition(ctx context.Context, in TransitionInput) (Result, error) {
	if !SourceMaySet(in.Source, in.To) {
		return Result{}, ErrSourceNotAllowed
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var cur string
	var mid, currency, merchantRef, method, gw, purpose string
	var direct bool
	var amount, mdr, plat, net int64
	var planVer int
	err = tx.QueryRow(ctx, `
		SELECT status, merchant_id::text, currency, amount, mdr_fee, platform_fee, merchant_net, plan_version,
		       merchant_reference, payment_method, gateway, purpose, direct
		FROM payments WHERE id = $1 FOR NO KEY UPDATE`, in.PaymentID).
		Scan(&cur, &mid, &currency, &amount, &mdr, &plat, &net, &planVer, &merchantRef, &method, &gw, &purpose, &direct)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, ErrNotFound
	}
	if err != nil {
		return Result{}, err
	}
	from := Status(cur)
	res := Result{Status: from, From: from}

	if in.DedupKey != "" {
		var seen bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_events WHERE dedup_key = $1)`, in.DedupKey).Scan(&seen); err != nil {
			return Result{}, err
		}
		if seen {
			res.Duplicate = true
			return res, nil
		}
	}
	if from == in.To {
		res.NoOp = true
		return res, nil
	}

	event := func(applied bool) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO payment_events (payment_id, from_status, to_status, applied, source, reason, raw_gateway_status, dedup_key)
			VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),NULLIF($8,''))`,
			in.PaymentID, string(from), string(in.To), applied, string(in.Source), in.Reason, in.RawGatewayStatus, in.DedupKey)
		return err
	}

	if from.IsFinal() {
		// Late/conflicting report on a terminal payment: keep the evidence, change nothing.
		if err := event(false); err != nil {
			return Result{}, err
		}
		res.Conflict = true
		return res, tx.Commit(ctx)
	}
	if !CanTransition(from, in.To) {
		return Result{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, from, in.To)
	}

	var finalAt *time.Time
	if err := tx.QueryRow(ctx, `
		UPDATE payments SET status = $2,
		    gateway_raw_status = COALESCE(NULLIF($3,''), gateway_raw_status),
		    gateway_reference = CASE WHEN NULLIF($4,'') IS NOT NULL AND (gateway_reference IS NULL OR gateway_reference = id::text) THEN $4 ELSE gateway_reference END,
		    qr_payload = COALESCE(qr_payload, NULLIF($6,'')),
		    next_inquiry_at = CASE WHEN $2 IN ('pending','unknown') THEN now() + interval '60 seconds' ELSE NULL END,
		    final_at = CASE WHEN $5 THEN now() ELSE final_at END,
		    updated_at = now(), version = version + 1
		WHERE id = $1 RETURNING final_at`,
		in.PaymentID, string(in.To), in.RawGatewayStatus, in.GatewayReference, in.To.IsFinal(), in.QRPayload).Scan(&finalAt); err != nil {
		return Result{}, err
	}
	if err := event(true); err != nil {
		return Result{}, err
	}
	if direct && in.To.IsFinal() {
		// Free the reserved pay amount (base + unique code) so another payment can use it. No-op for gateways without claims.
		if _, err := tx.Exec(ctx, `UPDATE qrisgate_claims SET released_at = now() WHERE payment_id = $1 AND released_at IS NULL`, in.PaymentID); err != nil {
			return Result{}, err
		}
	}
	if purpose == PurposeQRISGateTopup && in.To.IsFinal() {
		// A top-up is not a merchant sale: credit the tenant's QRISGate balance (or close the request) in this
		// same transaction, and queue no merchant webhook.
		if in.To == Succeeded {
			if _, err := ledger.PostTx(ctx, tx, ledger.QRISGateTopupPaid(ledger.ClearingAccount(gw), mid, in.PaymentID, currency, amount, mdr)); err != nil {
				return Result{}, err
			}
		}
		to := "cancelled"
		if in.To == Succeeded {
			to = "confirmed"
		}
		if _, err := tx.Exec(ctx, `UPDATE qrisgate_topups SET status = $2, decided_at = now() WHERE payment_id = $1 AND status = 'requested'`, in.PaymentID, to); err != nil {
			return Result{}, err
		}
		res.Status, res.Applied = in.To, true
		return res, tx.Commit(ctx)
	}
	if in.To == Succeeded && direct {
		// Direct gateway: the money never reached the platform, so there is no sale journal. Only the QRISGate fee
		// (setting qrisgate_fee, default 0 = none) is charged to the tenant's credit; the balance may go negative.
		var fee int64
		if err := tx.QueryRow(ctx, `SELECT int_value FROM platform_settings WHERE key = 'qrisgate_fee'`).Scan(&fee); err != nil {
			return Result{}, err
		}
		if fee > 0 {
			if _, err := ledger.PostTx(ctx, tx, ledger.QRISGateFee(mid, in.PaymentID, currency, fee)); err != nil {
				return Result{}, err
			}
		}
	} else if in.To == Succeeded {
		j, err := ledger.PaymentSucceededVia(ledger.ClearingAccount(gw), mid, in.PaymentID, pricing.Breakdown{
			Currency: currency, Gross: amount, MDRFee: mdr, PlatformFee: plat, MerchantNet: net, PlanVersion: planVer})
		if err != nil {
			return Result{}, err
		}
		if _, err := ledger.PostTx(ctx, tx, j); err != nil {
			return Result{}, err
		}
	}
	if in.To.IsFinal() {
		// Same transaction as the status change: a committed final status always has its merchant
		// notification queued, and a rolled-back one never leaks an event (transactional outbox).
		if err := outbound.EnqueueTx(ctx, tx, mid, "payment."+string(in.To), in.PaymentID, map[string]any{
			"payment": map[string]any{
				"id": in.PaymentID, "merchant_reference": merchantRef, "amount": amount, "currency": currency,
				"payment_method": method, "status": string(in.To), "final_at": finalAt,
				"fee": map[string]any{"bearer": "merchant", "mdr_fee": mdr, "platform_fee": plat, "merchant_net": net},
			}}); err != nil {
			return Result{}, err
		}
	}
	res.Status, res.Applied = in.To, true
	return res, tx.Commit(ctx)
}

// QRCode is the gateway-defined payload; the format is opaque to EraPay.
type QRCode struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}
