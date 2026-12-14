package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

// SMTP transport security modes (config SMTP_TLS).
const (
	SMTPStartTLS = "starttls" // upgrade a plain connection; a server without STARTTLS is an error
	SMTPTLS      = "tls"      // TLS from the first byte (usually port 465)
	SMTPPlain    = "none"     // no TLS: Mailpit in development, or an operator's explicit choice
)

// ErrNoStartTLS: SMTP_TLS=starttls, but the server doesn't offer it. Never a
// silent fall back to plaintext.
var ErrNoStartTLS = errors.New("smtp: the server doesn't offer STARTTLS (set SMTP_TLS=tls for implicit TLS)")

// SMTPOptions configures an SMTPSender beyond its address and sender.
type SMTPOptions struct {
	// Security is SMTPStartTLS, SMTPTLS or SMTPPlain (the zero value).
	Security string
	// Username and Password, when set, authenticate with AUTH PLAIN, which
	// net/smtp only sends over TLS (or to localhost).
	Username, Password string
	// TLSConfig overrides the TLS settings (tests trust their own CA). Nil
	// means verify the server's certificate for its host name, TLS 1.2+.
	TLSConfig *tls.Config
}

// SMTPSender delivers over SMTP: any server an operator runs or rents
// (ADR-056), or Mailpit in local development (docker-compose `mailpit`, UI
// on :8025). Config refuses plaintext outside development unless the
// operator opts in.
type SMTPSender struct {
	addr string // host:port
	from *netmail.Address
	opts SMTPOptions
}

// NewSMTPSender returns an SMTPSender for addr, sending as from.
func NewSMTPSender(addr string, from *netmail.Address, opts SMTPOptions) *SMTPSender {
	return &SMTPSender{addr: addr, from: from, opts: opts}
}

// tlsConfig is the TLS configuration for host.
func (s *SMTPSender) tlsConfig(host string) *tls.Config {
	if s.opts.TLSConfig != nil {
		c := s.opts.TLSConfig.Clone()
		if c.ServerName == "" {
			c.ServerName = host
		}
		return c
	}
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
}

// connect opens the SMTP session: dial (with TLS for SMTPTLS), say hello,
// upgrade with STARTTLS when asked, and authenticate when credentials are
// set. A server that doesn't offer STARTTLS is an error, never a silent
// fall back to plaintext.
func (s *SMTPSender) connect(ctx context.Context) (*smtp.Client, error) {
	host, _, err := net.SplitHostPort(s.addr)
	if err != nil {
		return nil, fmt.Errorf("%w: smtp address %q: %w", ErrPermanent, s.addr, err)
	}
	dialer := net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	if s.opts.Security == SMTPTLS {
		td := tls.Dialer{NetDialer: &dialer, Config: s.tlsConfig(host)}
		conn, err = td.DialContext(ctx, "tcp", s.addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", s.addr)
	}
	if err != nil {
		return nil, fmt.Errorf("smtp: dial: %w", err)
	}
	// Every send is bounded, even with no deadline on ctx: a server that
	// accepts the connection and then stalls must not hold a worker.
	deadline := time.Now().Add(smtpSessionTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline) //nolint:errcheck // best effort; the dial already succeeded
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close() //nolint:errcheck // already failing
		return nil, fmt.Errorf("smtp: hello: %w", err)
	}
	if s.opts.Security == SMTPStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			_ = client.Close() //nolint:errcheck // already failing
			return nil, fmt.Errorf("%w: %w: %s", ErrPermanent, ErrNoStartTLS, s.addr)
		}
		if err := client.StartTLS(s.tlsConfig(host)); err != nil {
			_ = client.Close() //nolint:errcheck // already failing
			return nil, fmt.Errorf("smtp: STARTTLS: %w", err)
		}
	}
	if s.opts.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.opts.Username, s.opts.Password, host)); err != nil {
			_ = client.Close() //nolint:errcheck // already failing
			return nil, smtpError("AUTH", err)
		}
	}
	return client, nil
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

	client, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }() //nolint:errcheck // Quit already ended the session on success

	if err = client.Mail(s.from.Address); err != nil {
		return smtpError("MAIL FROM", err)
	}
	if err = client.Rcpt(rcpt.Address); err != nil {
		return smtpError("RCPT TO", err)
	}
	w, err := client.Data()
	if err != nil {
		return smtpError("DATA", err)
	}
	if _, err = w.Write(raw); err != nil {
		return fmt.Errorf("smtp: write: %w", err)
	}
	if err = w.Close(); err != nil {
		return smtpError("end of data", err)
	}
	// The server has accepted the message: a failed QUIT mustn't make the
	// worker send it again (SMTP has no idempotency key).
	_ = client.Quit() //nolint:errcheck // delivered already
	return nil
}

// smtpSessionTimeout bounds a whole SMTP session when ctx has no earlier
// deadline.
const smtpSessionTimeout = 60 * time.Second

// smtpError wraps a failed SMTP step. A 5xx reply is permanent (a bounced
// address, a refused sender, bad credentials): retrying can't help, so the
// dispatcher stops (ErrPermanent). Anything else, a 4xx reply or a network
// error, is retried.
func smtpError(step string, err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) && reply.Code >= 500 {
		return fmt.Errorf("%w: smtp: %s: %w", ErrPermanent, step, err)
	}
	return fmt.Errorf("smtp: %s: %w", step, err)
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
		{"Message-ID", "<" + hex.EncodeToString(id) + "@" + messageIDDomain(s.from.Address) + ">"},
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

// messageIDDomain is the right-hand side of Message-ID: the sender's domain,
// which receiving servers expect to match the From address.
func messageIDDomain(from string) string {
	if at := strings.LastIndexByte(from, '@'); at >= 0 && at < len(from)-1 {
		return from[at+1:]
	}
	return "vaultly.local"
}
