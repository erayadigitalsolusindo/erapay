// Package gateway defines the gateway-neutral adapter contract and registry
// (PRD §0 #11, architecture.md). Domain code depends on this package only, never
// on a concrete gateway package. Concrete adapters live in subpackages and are
// wired in cmd/api.
package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"
)

// Status is the normalized payment status an adapter maps a raw gateway status to.
// Values intentionally equal the payment domain's status strings.
type Status string

const (
	StatusPending   Status = "pending"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusExpired   Status = "expired"
	StatusCancelled Status = "cancelled"
)

// Capabilities are read by the API/UI instead of hard-coding per gateway.
type Capabilities struct {
	PaymentMethods   []string
	Inquiry          bool
	Cancel           bool
	Refund           bool
	PartialRefund    bool
	SettlementReport bool
	Disbursement     bool
	// PlatformAccount: the gateway is contracted once for the whole platform, so a merchant needs no
	// merchant_gateway_accounts row (and no gateway-side merchant id) to be routed to it.
	PlatformAccount bool
	// Direct: the payer's money goes straight to the merchant's own account (detected from their bank/e-wallet
	// mutation), never through the platform. No clearing, no settlement, no merchant_payable credit, no refund.
	Direct bool
	// Hosted: CreatePayment honors CreateRequest.Hosted (the payer pays on the gateway's own checkout page).
	Hosted bool
}

func (c Capabilities) SupportsMethod(m string) bool {
	for _, x := range c.PaymentMethods {
		if x == m {
			return true
		}
	}
	return false
}

// CreateRequest: Reference is our opaque payment ID (the gateway's partner reference).
// AccountRef is the merchant's identifier AT the gateway (merchant_gateway_accounts.gateway_ref).
type CreateRequest struct {
	Reference   string
	AccountRef  string
	Method      string
	Amount      int64 // minor units of Currency
	Currency    string
	ExpiresAt   time.Time
	Description string
	// Hosted asks for the gateway's own checkout page; CreateResult.QRPayload then holds its https URL
	// (shortcut: temporary, reuses qr_payload instead of a redirect_url column, until hosted checkout is kept).
	Hosted bool
}

type CreateResult struct {
	GatewayReference string
	QRPayload        string // provider_defined
	RawStatus        string
	ResponseCode     string // safe to store/log
}

type QueryRequest struct {
	Reference        string
	GatewayReference string
	AccountRef       string
	ExpiresAt        time.Time // the payment's own expiry; zero when it has none
}

type QueryResult struct {
	RawStatus        string
	GatewayReference string // the gateway's own transaction id when the inquiry returns one; empty otherwise
	Amount           int64  // -1 when the gateway did not return a usable amount
	Currency         string
	PaidAt           *time.Time
	ResponseCode     string
}

type CancelRequest struct {
	Reference        string
	GatewayReference string
	AccountRef       string
}

// Kind classifies a failed gateway call. The distinction is financially critical:
// Rejected = the gateway definitively did not accept it; Ambiguous = it may have
// been processed, so the outcome is UNKNOWN and must be resolved by inquiry
// (PRD §0 #3: never treat as failed, never blindly retry create).
type Kind int

const (
	Rejected Kind = iota + 1
	Ambiguous
)

type Error struct {
	Kind       Kind
	Code       string // gateway response code, safe to expose to ops
	HTTPStatus int
	Retryable  bool
	Message    string // sanitized; never contains secrets or raw bodies
}

func (e *Error) Error() string {
	k := "rejected"
	if e.Kind == Ambiguous {
		k = "ambiguous"
	}
	return fmt.Sprintf("gateway %s (http %d, code %q): %s", k, e.HTTPStatus, e.Code, e.Message)
}

func IsAmbiguous(err error) bool { var e *Error; return errors.As(err, &e) && e.Kind == Ambiguous }
func IsRejected(err error) bool  { var e *Error; return errors.As(err, &e) && e.Kind == Rejected }

var ErrNotSupported = errors.New("gateway: operation not supported")

// Adapter is the contract every gateway implements. Webhook verification/parsing and
// refunds join the interface when their official specs are confirmed (docs/integrations).
type Adapter interface {
	Code() string
	Capabilities() Capabilities
	CreatePayment(ctx context.Context, r CreateRequest) (CreateResult, error)
	GetPayment(ctx context.Context, r QueryRequest) (QueryResult, error)
	CancelPayment(ctx context.Context, r CancelRequest) error
	// MapStatus maps a raw gateway status to a normalized one. ok=false means
	// "no confirmed mapping": callers must leave the payment unchanged.
	MapStatus(raw string) (Status, bool)
}

// Simulator is implemented only by sandbox-only adapters (the fake gateway): it builds the notification a real
// gateway would send for an outcome ("paid", "expired", "failed"), so the sandbox simulator can apply it through
// the same path as a verified webhook. Production adapters never implement it.
type Simulator interface {
	SimulateEvent(paymentID string, amount int64, currency, outcome string) (WebhookEvent, error)
}

// ErrUnknownOutcome: a simulator was asked for an outcome it does not know.
var ErrUnknownOutcome = errors.New("gateway: unknown simulation outcome")

// ConnectionStep is one check of a connection test. Message is safe to show to an operator
// (never a secret or a raw gateway body).
type ConnectionStep struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// ConnectionTester is implemented by adapters that can verify their credentials and a merchant's
// account reference without moving money. With deep=false only credentials are checked (no
// merchant data is sent). With deep=true the adapter also exercises accountRef the way a real
// payment would (e.g. a short-lived QR that is cancelled right away) and must clean up after itself.
type ConnectionTester interface {
	TestConnection(ctx context.Context, accountRef string, deep bool) []ConnectionStep
}

// UATStep is one scenario of a gateway's functional-test sheet, run against its sandbox, with the raw
// exchange as evidence. QR and Ref are set by the step that makes a QR to be paid by hand.
type UATStep struct {
	No       string `json:"no"`
	Name     string `json:"name"`
	Optional bool   `json:"optional"` // greyed out in the sheet: not mandatory
	Expected string `json:"expected"`
	Got      string `json:"got"`
	OK       bool   `json:"ok"`
	URL      string `json:"url"`
	Request  string `json:"request"`
	Response string `json:"response"`
	QR       string `json:"qr,omitempty"`
	Ref      string `json:"ref,omitempty"`
}

// UATRunner is implemented by adapters that can replay their gateway's functional-test sheet. It must refuse to
// run against anything but the gateway's sandbox host. ref is the partner reference of an earlier "qr" step.
type UATRunner interface {
	RunUAT(ctx context.Context, action, ref string) ([]UATStep, error)
}

// ErrInvalidSignature: the notification is not authentic. Callers answer 4xx and change nothing.
var ErrInvalidSignature = errors.New("gateway: invalid webhook signature")

// SignatureError is an ErrInvalidSignature that also says WHICH check failed (e.g. "missing_signature_header",
// "timestamp_skew:512s", "signature_mismatch"). The reason is for operator logs only: it is never sent back to the
// caller, and it never contains a secret, a signature, or a body.
type SignatureError struct{ Reason string }

func (e *SignatureError) Error() string {
	return "gateway: invalid webhook signature (" + e.Reason + ")"
}
func (e *SignatureError) Is(target error) bool { return target == ErrInvalidSignature }

// WebhookEvent is an authenticated, normalized inbound payment notification.
// It carries no PII: adapters must drop payer data while parsing.
type WebhookEvent struct {
	PaymentRef string // our payment ID (the gateway's partner/invoice reference)
	RawStatus  string // gateway's own status string
	Status     Status // normalized; meaningful only when StatusOK
	StatusOK   bool   // false = no confirmed mapping: record, never apply
	Amount     int64  // minor units
	Currency   string
	DedupKey   string // unique per notification (gateway-scoped)
	// MerchantID is set by adapters whose credentials are per merchant: the notification was authenticated with
	// THAT merchant's secret, so it may only touch that merchant's payments.
	MerchantID string
}

// WebhookVerifier is implemented by adapters whose notification format and signature
// are confirmed. path is the request path exactly as the gateway called it.
// A verified-but-unparseable payload returns a non-ErrInvalidSignature error.
type WebhookVerifier interface {
	VerifyWebhook(h http.Header, path string, body []byte) (WebhookEvent, error)
}

// WebhookAcker is implemented by adapters whose gateway needs a specific success body to stop retrying
// (DANA: responseCode 2005600). Adapters without it get the generic {"status":"ok"}.
type WebhookAcker interface {
	WebhookAck() []byte
}

// TransferStatus is the normalized payout status an adapter maps a raw transfer status to.
// Distinct from payment Status: a payout that fails or is returned is its own state machine.
type TransferStatus string

const (
	TransferSucceeded TransferStatus = "succeeded"
	TransferPending   TransferStatus = "pending"
	TransferFailed    TransferStatus = "failed"
	TransferRefunded  TransferStatus = "refunded" // beneficiary was credited back; separate state machine
)

// Disburser is implemented by adapters whose payout endpoints are confirmed
// (docs/integrations/<gateway>.md). The payout executor depends on this contract, never
// on a concrete adapter, so a second gateway can join or replace it (PRD §0 #11).
// Flow: InquiryBankAccount (mandatory before a transfer, partner-paid per success so
// callers cache it) -> TransferBank -> TransferStatus (recovery for ambiguous outcomes).
type Disburser interface {
	// Code is the gateway code (matching the registered adapter), recorded on the payout.
	Code() string
	// InquiryBankAccount validates the beneficiary and returns the gateway's session id,
	// which TransferBank requires, plus the fee the gateway will charge for the transfer.
	InquiryBankAccount(ctx context.Context, r BankInquiryRequest) (BankInquiryResult, error)
	// TransferBank moves funds. Reference (the gateway's partner reference) must be unique
	// per attempt; a duplicate is ambiguous and must never be re-sent blindly (PRD §0 #3).
	TransferBank(ctx context.Context, r TransferRequest) (TransferResult, error)
	// TransferStatus asks for the current outcome of a transfer.
	TransferStatus(ctx context.Context, r TransferStatusRequest) (TransferStatusResult, error)
	// MapTransferStatus maps a raw transfer status; ok=false = no confirmed mapping,
	// callers leave the payout unchanged.
	MapTransferStatus(raw string) (TransferStatus, bool)
}

// CustomerNumber is the remitter's phone as the gateway expects it. Bank codes are the
// gateway's own (see docs/integrations); AccountNo is the account number, or the
// beneficiary's phone number for e-wallets.

type BankInquiryRequest struct {
	CustomerNumber string // remitter phone (adapter normalizes to the gateway's format)
	AccountNo      string // beneficiary account number, or phone for e-wallets
	AccountName    string // beneficiary name as the merchant stated it
	BankCode       string // gateway bank code
	BankName       string // optional, when the domain already knows it
	Amount         int64
	Currency       string
	SenderCountry  string // ISO 3166-1 alpha-2
	ChannelCode    string // "07" bank deposit | "11" BI-FAST; "" = gateway default
	Reference      string // optional partner reference (not the payout reference)
}

type BankInquiryResult struct {
	SessionID     string // required by TransferBank; gateway-scoped invoice id
	AccountName   string // name the gateway reports for the account
	BankName      string
	BankShortName string
	FeeAmount     int64 // -1 when the gateway did not return one
	ResponseCode  string
}

type TransferRequest struct {
	Reference      string // partner reference (unique per attempt = gateway idempotency)
	CustomerNumber string
	SessionID      string // from InquiryBankAccount
	AccountNo      string
	BankCode       string
	BankName       string // optional
	Amount         int64
	Currency       string
	// Beneficiary: the merchant receiving the payout.
	BeneficiaryFirstName   string
	BeneficiaryLastName    string
	BeneficiaryPhone       string
	BeneficiaryAccountName string // as returned by the inquiry
	// Sender: the platform entity remitting the funds.
	SenderCountry    string // ISO 3166-1 alpha-2
	SenderFirstName  string
	SenderLastName   string
	SenderPersonalID string // national id; for a business remitter this is [?] per gateway
	SenderIDType     string // gateway-defined, e.g. "KTP" | "PASSPORT"
	ChannelCode      string // "07" | "11"; "" = gateway default
	Remark           string
}

type TransferResult struct {
	GatewayReference string
	TransactionDate  *time.Time
	ResponseCode     string
}

type TransferStatusRequest struct {
	OriginalPartnerReference string // the transfer's Reference, when known
	OriginalReference        string // the gateway reference from TransferResult, when known
	AccountNo                string
	BankCode                 string
	ServiceCode              string // service code of the original request; gateway-specific, may be ""
}

type TransferStatusResult struct {
	RawStatus       string
	Amount          int64 // -1 when the gateway did not return a usable amount
	TransactionDate *time.Time
	ResponseCode    string
}

// Registry maps gateway code -> adapter. Only adapters explicitly registered exist.
// Safe for concurrent use: Replace swaps an adapter while requests are in flight.
type Registry struct {
	mu sync.RWMutex
	m  map[string]Adapter
}

func NewRegistry() *Registry { return &Registry{m: map[string]Adapter{}} }

func (r *Registry) Register(a Adapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.m[a.Code()]; dup {
		panic("gateway: duplicate adapter " + a.Code())
	}
	r.m[a.Code()] = a
}

// Replace registers a, or swaps the adapter already registered under the same code (credential
// rotation without a restart). Callers that already hold the old adapter finish with it.
func (r *Registry) Replace(a Adapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.m[a.Code()] = a
}

func (r *Registry) Get(code string) (Adapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.m[code]
	return a, ok
}

// Codes lists the registered gateway codes, sorted.
func (r *Registry) Codes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.m))
	for c := range r.m {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}
