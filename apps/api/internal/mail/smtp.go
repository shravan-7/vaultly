package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"time"
)

// SMTPSender delivers over plain, unauthenticated SMTP. It exists for local
// development against Mailpit (docker-compose `mailpit`, UI on :8025);
// config refuses it in production (ADR-040).
type SMTPSender struct {
	addr string // host:port
	from *netmail.Address
}

// NewSMTPSender returns an SMTPSender for addr, sending as from.
func NewSMTPSender(addr string, from *netmail.Address) *SMTPSender {
	return &SMTPSender{addr: addr, from: from}
}

// Send delivers msg as a multipart/alternative (text, then HTML) email.
func (s *SMTPSender) Send(ctx context.Context, msg *Message) error {
	if err := checkHeaders(msg.To, msg.Subject); err != nil {
		return err
	}
	rcpt, err := netmail.ParseAddress(msg.To)
	if err != nil {
		return fmt.Errorf("%w: invalid recipient: %w", ErrPermanent, err)
	}
	raw, err := s.build(msg)
	if err != nil {
		return err
	}

	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("smtp: dial: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline) //nolint:errcheck // best effort; the dial already succeeded
	}
	host, _, _ := net.SplitHostPort(s.addr) //nolint:errcheck // addr dialed fine, so it splits
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close() //nolint:errcheck // already failing
		return fmt.Errorf("smtp: hello: %w", err)
	}
	defer func() { _ = client.Close() }() //nolint:errcheck // Quit already ended the session on success

	if err = client.Mail(s.from.Address); err != nil {
		return fmt.Errorf("smtp: MAIL FROM: %w", err)
	}
	if err = client.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("smtp: RCPT TO: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp: DATA: %w", err)
	}
	if _, err = w.Write(raw); err != nil {
		return fmt.Errorf("smtp: write: %w", err)
	}
	if err = w.Close(); err != nil {
		return fmt.Errorf("smtp: end data: %w", err)
	}
	return client.Quit()
}

// build renders the RFC 5322 message: headers, then a multipart/alternative
// body with quoted-printable text and HTML parts.
func (s *SMTPSender) build(msg *Message) ([]byte, error) {
	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	alternatives := []struct{ contentType, content string }{
		{"text/plain; charset=utf-8", msg.Text},
		{"text/html; charset=utf-8", msg.HTML},
	}
	for i := range alternatives {
		p := &alternatives[i]
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {p.contentType},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, fmt.Errorf("smtp: part: %w", err)
		}
		qp := quotedprintable.NewWriter(w)
		if _, err := qp.Write([]byte(p.content)); err != nil {
			return nil, fmt.Errorf("smtp: encode part: %w", err)
		}
		if err := qp.Close(); err != nil {
			return nil, fmt.Errorf("smtp: encode part: %w", err)
		}
	}
	if err := parts.Close(); err != nil {
		return nil, fmt.Errorf("smtp: close parts: %w", err)
	}

	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return nil, fmt.Errorf("smtp: message id: %w", err)
	}
	var out bytes.Buffer
	headers := [][2]string{
		{"From", s.from.String()},
		{"To", msg.To},
		{"Subject", mime.QEncoding.Encode("utf-8", msg.Subject)},
		{"Date", time.Now().UTC().Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(id) + "@vaultly.local>"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "multipart/alternative; boundary=" + parts.Boundary()},
	}
	for i := range headers {
		out.WriteString(headers[i][0])
		out.WriteString(": ")
		out.WriteString(headers[i][1])
		out.WriteString("\r\n")
	}
	out.WriteString("\r\n")
	out.Write(body.Bytes())
	return out.Bytes(), nil
}
