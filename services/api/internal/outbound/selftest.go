package outbound

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// TestResult is what the receiver answered to a one-off signed test event.
type TestResult struct {
	OK         bool   `json:"ok"`
	HTTPStatus int    `json:"http_status"`
	LatencyMS  int    `json:"latency_ms"`
	Error      string `json:"error,omitempty"` // short category (see outcome.errKind), never raw error text
	// What the receiver answered (first 1 KiB, as text), so the merchant can see why a test failed.
	ContentType string `json:"content_type,omitempty"`
	Body        string `json:"body,omitempty"`
}

// TestEndpoint sends one signed `webhook.test` event to an active endpoint and reports the answer.
// It is synchronous and leaves no event/delivery row: nothing is retried and no merchant data changes.
// The payment status is "test" (not a final status), so a receiver that verifies the signature and then
// ignores unknown statuses answers 2xx; a wrong secret shows up as 401/403.
func (s *Service) TestEndpoint(ctx context.Context, merchantID, id string) (TestResult, error) {
	var url string
	var secretEnc []byte
	err := s.db.QueryRow(ctx, `SELECT url, secret_enc FROM webhook_endpoints WHERE id = $1 AND merchant_id = $2 AND status = 'active'`,
		id, merchantID).Scan(&url, &secretEnc)
	if errors.Is(err, pgx.ErrNoRows) {
		return TestResult{}, ErrNotFound
	}
	if err != nil {
		return TestResult{}, err
	}
	secret, err := s.box.Open(secretEnc, []byte(id))
	if err != nil {
		return TestResult{Error: "secret_unreadable"}, nil
	}
	eventID, err := randUUID()
	if err != nil {
		return TestResult{}, err
	}
	body, err := json.Marshal(map[string]any{
		"id": eventID, "type": "webhook.test", "created_at": s.now().UTC(),
		"data": map[string]any{"payment": map[string]any{"id": "test", "status": "test"}},
	})
	if err != nil {
		return TestResult{}, err
	}
	o := s.post(ctx, url, string(secret), job{eventID: eventID}, body)
	if len(o.body) > 1024 {
		o.body = o.body[:1024]
	}
	return TestResult{OK: o.errKind == "", HTTPStatus: o.httpStatus, LatencyMS: o.latencyMS, Error: o.errKind,
		ContentType: o.ctype, Body: strings.ToValidUTF8(string(o.body), "�")}, nil
}

func randUUID() (string, error) {
	b, err := randBytes(16)
	if err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	const h = "0123456789abcdef"
	out := make([]byte, 0, 36)
	for i, v := range b {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out = append(out, '-')
		}
		out = append(out, h[v>>4], h[v&0x0f])
	}
	return string(out), nil
}
