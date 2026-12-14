package mail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSMTP is a minimal SMTP server for the sender's transport tests: it
// speaks EHLO, optional STARTTLS, AUTH PLAIN, MAIL, RCPT, DATA and QUIT, and
// records what it saw.
type fakeSMTP struct {
	addr     string
	cert     tls.Certificate
	implicit bool // TLS from the first byte
	starttls bool // offer STARTTLS on a plain connection
	// rcptReply answers RCPT TO ("250 ok" when empty); dropQuit hangs up
	// on QUIT without a reply.
	rcptReply string
	dropQuit  bool

	mu       sync.Mutex
	upgraded bool   // the session ran over TLS when the mail was sent
	auth     string // the decoded AUTH PLAIN credentials
	data     string
}

// selfSigned returns a certificate for 127.0.0.1 and a pool that trusts it.
func selfSigned(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "fake smtp"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	leaf, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

func startFakeSMTP(t *testing.T, implicit, starttls bool) (*fakeSMTP, *x509.CertPool) {
	t.Helper()
	cert, pool := selfSigned(t)
	f := &fakeSMTP{cert: cert, implicit: implicit, starttls: starttls}
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	if implicit {
		ln = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	}
	t.Cleanup(func() { _ = ln.Close() })
	f.addr = ln.Addr().String()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	return f, pool
}

// smtpSession is one connection to the fake server.
type smtpSession struct {
	f      *fakeSMTP
	conn   net.Conn
	r      *bufio.Reader
	w      *bufio.Writer
	secure bool
}

func (s *smtpSession) reply(line string) {
	_, _ = s.w.WriteString(line + "\r\n")
	_ = s.w.Flush()
}

func (f *fakeSMTP) serve(conn net.Conn) {
	s := &smtpSession{f: f, conn: conn, r: bufio.NewReader(conn), w: bufio.NewWriter(conn), secure: f.implicit}
	defer func() { _ = s.conn.Close() }()
	s.reply("220 fake ESMTP")
	for {
		line, err := s.r.ReadString('\n')
		if err != nil || !s.handle(strings.TrimRight(line, "\r\n")) {
			return
		}
	}
}

// handle answers one command; false ends the session.
func (s *smtpSession) handle(cmd string) bool {
	upper := strings.ToUpper(cmd)
	switch {
	case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
		if s.f.starttls && !s.secure {
			s.reply("250-fake\r\n250-STARTTLS\r\n250 AUTH PLAIN")
		} else {
			s.reply("250-fake\r\n250 AUTH PLAIN")
		}
	case upper == "STARTTLS":
		return s.startTLS()
	case strings.HasPrefix(upper, "AUTH PLAIN"):
		raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(cmd[len("AUTH PLAIN"):]))
		s.f.mu.Lock()
		s.f.auth = string(raw)
		s.f.mu.Unlock()
		s.reply("235 ok")
	case strings.HasPrefix(upper, "MAIL"):
		s.reply("250 ok")
	case strings.HasPrefix(upper, "RCPT"):
		if s.f.rcptReply != "" {
			s.reply(s.f.rcptReply)
		} else {
			s.reply("250 ok")
		}
	case upper == "DATA":
		s.data()
	case upper == "QUIT":
		if !s.f.dropQuit {
			s.reply("221 bye")
		}
		return false
	default:
		s.reply("502 unknown")
	}
	return true
}

func (s *smtpSession) startTLS() bool {
	s.reply("220 go ahead")
	tlsConn := tls.Server(s.conn, &tls.Config{Certificates: []tls.Certificate{s.f.cert}, MinVersion: tls.VersionTLS12})
	if tlsConn.HandshakeContext(context.Background()) != nil {
		return false
	}
	s.conn, s.secure = tlsConn, true
	s.r, s.w = bufio.NewReader(tlsConn), bufio.NewWriter(tlsConn)
	return true
}

func (s *smtpSession) data() {
	s.reply("354 go")
	var b strings.Builder
	for {
		l, err := s.r.ReadString('\n')
		if err != nil || l == ".\r\n" {
			break
		}
		b.WriteString(l)
	}
	s.f.mu.Lock()
	s.f.data, s.f.upgraded = b.String(), s.secure
	s.f.mu.Unlock()
	s.reply("250 queued")
}

func (f *fakeSMTP) seen() (data, auth string, upgraded bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.data, f.auth, f.upgraded
}

func sendTestMessage(t *testing.T, addr string, opts SMTPOptions) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	msg := testMessage
	return NewSMTPSender(addr, FormatFrom("Vaultly", "vaultly@example.com"), opts).Send(ctx, &msg)
}

// STARTTLS upgrades the session before credentials or the message are sent
// (ADR-056: SMTP in production).
func TestSMTPSender_StartTLSWithAuth(t *testing.T) {
	f, pool := startFakeSMTP(t, false, true)
	err := sendTestMessage(t, f.addr, SMTPOptions{
		Security: SMTPStartTLS, Username: "vaultly", Password: "s3cret",
		TLSConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	})
	require.NoError(t, err)
	data, auth, upgraded := f.seen()
	assert.True(t, upgraded, "the message went over TLS")
	assert.Equal(t, "\x00vaultly\x00s3cret", auth)
	assert.Contains(t, data, "Message-ID: <")
	assert.Contains(t, data, "@example.com>", "Message-ID uses the sender's domain")
}

// A server that doesn't offer STARTTLS is refused, never used in plaintext.
func TestSMTPSender_StartTLSRequired(t *testing.T) {
	f, pool := startFakeSMTP(t, false, false)
	err := sendTestMessage(t, f.addr, SMTPOptions{
		Security:  SMTPStartTLS,
		TLSConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	})
	require.ErrorIs(t, err, ErrNoStartTLS)
	require.ErrorIs(t, err, ErrPermanent, "a misconfiguration isn't retried")
	data, _, _ := f.seen()
	assert.Empty(t, data)
}

// Implicit TLS (port 465 style) works, and the certificate is verified.
func TestSMTPSender_ImplicitTLS(t *testing.T) {
	f, pool := startFakeSMTP(t, true, false)
	require.NoError(t, sendTestMessage(t, f.addr, SMTPOptions{
		Security:  SMTPTLS,
		TLSConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}))
	_, _, upgraded := f.seen()
	assert.True(t, upgraded)

	err := sendTestMessage(t, f.addr, SMTPOptions{Security: SMTPTLS}) // system roots: untrusted
	assert.ErrorContains(t, err, "certificate")
}

// Plain SMTP (Mailpit) still works without TLS or credentials.
func TestSMTPSender_Plain(t *testing.T) {
	f, _ := startFakeSMTP(t, false, true)
	require.NoError(t, sendTestMessage(t, f.addr, SMTPOptions{}))
	data, auth, upgraded := f.seen()
	assert.NotEmpty(t, data)
	assert.Empty(t, auth)
	assert.False(t, upgraded)
}

// A 5xx reply is permanent (the dispatcher stops retrying); a 4xx is not.
func TestSMTPSender_ClassifiesReplies(t *testing.T) {
	f, _ := startFakeSMTP(t, false, false)
	f.rcptReply = "550 no such user"
	err := sendTestMessage(t, f.addr, SMTPOptions{})
	require.ErrorIs(t, err, ErrPermanent)

	g, _ := startFakeSMTP(t, false, false)
	g.rcptReply = "451 try again later"
	err = sendTestMessage(t, g.addr, SMTPOptions{})
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrPermanent)
}

// Once the server accepted the message, a failed QUIT is not a failure: a
// retry would send the email twice.
func TestSMTPSender_AcceptedDespiteFailedQuit(t *testing.T) {
	f, _ := startFakeSMTP(t, false, false)
	f.dropQuit = true
	require.NoError(t, sendTestMessage(t, f.addr, SMTPOptions{}))
	data, _, _ := f.seen()
	assert.NotEmpty(t, data)
}
