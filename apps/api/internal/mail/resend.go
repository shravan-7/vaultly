package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ResendBaseURL is Resend's API root.
const ResendBaseURL = "https://api.resend.com"

var (
	errMissingResendKey = errors.New("RESEND_API_KEY is required when MAIL_DRIVER=resend")
	// errResendUnavailable is a 429 or 5xx: worth retrying.
	errResendUnavailable = errors.New("resend unavailable")
	// errResendRejected is any other non-2xx: the request itself is wrong.
	errResendRejected = errors.New("resend rejected the email")
)

// ResendSender delivers through Resend's HTTP API
// (POST /emails, https://resend.com/docs/api-reference/emails/send-email).
type ResendSender struct {
	apiKey  string
	from    string
	baseURL string
	client  *http.Client
}

// NewResendSender returns a ResendSender sending as from (a formatted
// address, see FormatFrom). baseURL is ResendBaseURL outside tests.
func NewResendSender(apiKey, from, baseURL string) (*ResendSender, error) {
	if apiKey == "" {
		return nil, errMissingResendKey
	}
	return &ResendSender{
		apiKey:  apiKey,
		from:    from,
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 20 * time.Second},
	}, nil
}

type resendEmail struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
	Text    string   `json:"text"`
}

// Send posts msg to Resend. 2xx is sent. 408, 409 (a request with the same
// idempotency key still in flight), 429 and 5xx are worth retrying; any other
// 4xx (bad key, unverified sender, invalid address) is permanent. The
// idempotency key makes retries of one task send one email.
func (s *ResendSender) Send(ctx context.Context, msg *Message) error {
	if err := checkHeaders(msg.To, msg.Subject); err != nil {
		return err
	}
	body, err := json.Marshal(resendEmail{From: s.from, To: []string{msg.To}, Subject: msg.Subject, HTML: msg.HTML, Text: msg.Text})
	if err != nil {
		return fmt.Errorf("resend: encode: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/emails", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("resend: request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Content-Type", "application/json")
	if msg.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", msg.IdempotencyKey)
	}

	res, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("resend: %w", err)
	}
	defer func() { _ = res.Body.Close() }() //nolint:errcheck // a drained response body
	switch code := res.StatusCode; {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusRequestTimeout || code == http.StatusConflict ||
		code == http.StatusTooManyRequests || code >= 500:
		return fmt.Errorf("%w: status %d (%s)", errResendUnavailable, code, resendErrorName(res.Body))
	default:
		return fmt.Errorf("%w: %w: status %d (%s)", ErrPermanent, errResendRejected, code, resendErrorName(res.Body))
	}
}

// resendErrorName returns the machine name of a Resend error response
// (e.g. "validation_error"). Only the name is kept: the message text can
// quote request fields such as the recipient, and errors end up in logs.
func resendErrorName(body io.Reader) string {
	var parsed struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(body, 4096)).Decode(&parsed); err != nil || parsed.Name == "" {
		return "no error name"
	}
	return parsed.Name
}
