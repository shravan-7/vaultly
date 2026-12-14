package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/http/httptest"
	netmail "net/mail"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testMessage = Message{
	To: "ada@example.com", Subject: "Verify your email for Vaultly",
	HTML: "<p>Hi</p>", Text: "Hi", IdempotencyKey: "vaultly-email-task1",
}

// Resend gets the documented request: bearer key, JSON body, idempotency
// key; and its answers map to sent, retry, or permanent failure.
func TestResendSender(t *testing.T) {
	var got struct {
		auth, idem string
		body       resendEmail
	}
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/emails", r.URL.Path)
		got.auth, got.idem = r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got.body))
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"name":"validation_error","message":"Invalid to: ada@example.com"}`)
	}))
	defer srv.Close()

	s, err := NewResendSender("re_test", "Vaultly <no-reply@vaultly.test>", srv.URL+"/")
	require.NoError(t, err)

	require.NoError(t, s.Send(context.Background(), &testMessage))
	assert.Equal(t, "Bearer re_test", got.auth)
	assert.Equal(t, "vaultly-email-task1", got.idem)
	assert.Equal(t, resendEmail{
		From: "Vaultly <no-reply@vaultly.test>", To: []string{"ada@example.com"},
		Subject: testMessage.Subject, HTML: "<p>Hi</p>", Text: "Hi",
	}, got.body)

	for code, permanent := range map[int]bool{
		http.StatusRequestTimeout: false, http.StatusConflict: false, // 409: same idempotency key in flight
		http.StatusTooManyRequests: false, http.StatusBadGateway: false,
		http.StatusUnauthorized: true, http.StatusUnprocessableEntity: true,
	} {
		status = code
		err := s.Send(context.Background(), &testMessage)
		require.Error(t, err, code)
		assert.Equal(t, permanent, errors.Is(err, ErrPermanent), "status %d", code)
		assert.Contains(t, err.Error(), "validation_error", "the error keeps Resend's error name")
		assert.NotContains(t, err.Error(), "ada@example.com", "but never its message text, which can quote the recipient")
	}
}

func TestResendSender_RequiresKeyAndRefusesHeaderInjection(t *testing.T) {
	_, err := NewResendSender("", "x@y.z", ResendBaseURL)
	require.ErrorIs(t, err, errMissingResendKey)

	s, err := NewResendSender("k", "x@y.z", "http://127.0.0.1:1")
	require.NoError(t, err)
	bad := testMessage
	bad.Subject = "Hi\r\nBcc: victim@example.com"
	assert.ErrorIs(t, s.Send(context.Background(), &bad), ErrPermanent)
}

// The SMTP message is well-formed MIME: the headers parse, and the body is a
// multipart/alternative with the text part then the HTML part.
func TestSMTPSender_BuildsMultipartAlternative(t *testing.T) {
	s := NewSMTPSender("localhost:1025", FormatFrom("Vaultly", "no-reply@vaultly.test"), SMTPOptions{})
	msg := testMessage
	msg.HTML = "<p>Hi Ada, a long line = with an equals sign</p>"
	raw, err := s.build(&msg)
	require.NoError(t, err)

	parsed, err := netmail.ReadMessage(bytes.NewReader(raw))
	require.NoError(t, err)
	assert.Equal(t, `"Vaultly" <no-reply@vaultly.test>`, parsed.Header.Get("From"))
	assert.Equal(t, "ada@example.com", parsed.Header.Get("To"))
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, msg.Subject, subject)

	mediaType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	require.NoError(t, err)
	assert.Equal(t, "multipart/alternative", mediaType)
	parts := multipart.NewReader(parsed.Body, params["boundary"])
	for _, want := range []struct{ contentType, body string }{
		{"text/plain; charset=utf-8", msg.Text},
		{"text/html; charset=utf-8", msg.HTML},
	} {
		part, err := parts.NextRawPart()
		require.NoError(t, err)
		assert.Equal(t, want.contentType, part.Header.Get("Content-Type"))
		body, err := io.ReadAll(quotedprintable.NewReader(part))
		require.NoError(t, err)
		assert.Equal(t, want.body, string(body))
	}
}

func TestSMTPSender_RejectsBadRecipientPermanently(t *testing.T) {
	s := NewSMTPSender("127.0.0.1:1", FormatFrom("Vaultly", "no-reply@vaultly.test"), SMTPOptions{})
	bad := testMessage
	bad.To = "not an address"
	assert.ErrorIs(t, s.Send(context.Background(), &bad), ErrPermanent)
}
