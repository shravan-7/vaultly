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

// Send posts msg to Resend. 2xx is sent. 429 and 5xx are worth retrying;
// any other 4xx (bad key, unverified sender, invalid address) is permanent.
// The idempotency key makes retries of one task send one email.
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
	// The error body names the problem ("The from address is not verified");
	// it never echoes the message, so it's safe to log.
	detail, _ := io.ReadAll(io.LimitReader(res.Body, 512)) //nolint:errcheck // best-effort detail for the error

	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return fmt.Errorf("%w: status %d: %s", errResendUnavailable, res.StatusCode, bytes.TrimSpace(detail))
	default:
		return fmt.Errorf("%w: %w: status %d: %s", ErrPermanent, errResendRejected, res.StatusCode, bytes.TrimSpace(detail))
	}
}
