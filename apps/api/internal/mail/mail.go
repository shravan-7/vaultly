// Package mail delivers Vaultly's email (Slice 2.1, ADR-040).
//
// The API side is the Outbox: it turns a service.AccountEmail into a link,
// seals the result with the master key and queues an email:send task. The
// worker side is the Dispatcher: it opens the envelope, renders the template
// and hands the message to a Sender (Resend in deployed environments, SMTP
// to Mailpit in local development). Redis only ever holds sealed envelopes,
// so the single-use tokens inside links never sit there in plaintext.
package mail

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Message is one rendered email.
type Message struct {
	To      string
	Subject string
	HTML    string
	Text    string
	// IdempotencyKey identifies the delivery attempt chain: a provider that
	// supports it sends one email however many times the task retries.
	IdempotencyKey string
}

// Sender delivers a rendered message. An error wrapping ErrPermanent means
// retrying can't help (a rejected address, a bad API key).
type Sender interface {
	Send(ctx context.Context, msg *Message) error
}

// ErrPermanent marks a delivery failure that retrying won't fix.
var ErrPermanent = errors.New("permanent delivery failure")

// errHeaderInjection guards the headers built from message fields.
var errHeaderInjection = fmt.Errorf("%w: line break in a header value", ErrPermanent)

// checkHeaders refuses header values that could smuggle extra headers.
func checkHeaders(values ...string) error {
	for _, v := range values {
		if strings.ContainsAny(v, "\r\n") {
			return errHeaderInjection
		}
	}
	return nil
}

// MaskAddress keeps an address recognizable in logs without recording it:
// "alice@example.com" becomes "a***@example.com".
func MaskAddress(addr string) string {
	at := strings.LastIndexByte(addr, '@')
	if at <= 0 {
		return "***"
	}
	return addr[:1] + "***" + addr[at:]
}
