package alert

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const smtpPhaseTimeout = 10 * time.Second

// SMTP delivers CanonicalText as a plain-text email (SPEC §8.5).
// Pattern matches groot internal/notifier/email.go: STARTTLS on 587, optional implicit TLS.
type SMTP struct {
	Host           string
	Port           int
	Username       string
	Password       string
	From           string
	To             []string
	UseTLS         bool // implicit TLS (e.g. port 465)
	SkipVerify     bool
	AllowPlaintext bool // allow cleartext on port 587 when server omits STARTTLS (lab only)
}

func (s *SMTP) Type() string { return TypeSMTP }

func (s *SMTP) Send(ctx context.Context, p Payload) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	if strings.TrimSpace(s.Host) == "" || strings.TrimSpace(s.From) == "" {
		return fmt.Errorf("smtp: host and from are required")
	}
	if len(s.To) == 0 {
		return fmt.Errorf("smtp: at least one recipient is required")
	}
	port := s.Port
	if port == 0 {
		port = 587
	}
	from := sanitizeSMTPHeaderField(s.From)
	to := sanitizeSMTPRecipients(s.To)
	if from == "" {
		return fmt.Errorf("smtp: from is required")
	}
	if len(to) == 0 {
		return fmt.Errorf("smtp: at least one recipient is required")
	}
	msg := buildSMTPMessage(from, to, p.OneLine(), p.CanonicalText())
	auth := smtpAuth(s.Host, s.Username, s.Password)
	addr := net.JoinHostPort(s.Host, strconv.Itoa(port))

	switch {
	case s.UseTLS:
		return s.sendImplicitTLS(ctx, addr, auth, from, to, msg)
	case port == 587:
		return s.sendSTARTTLS(ctx, addr, auth, from, to, msg, port)
	default:
		// Prefer STARTTLS when advertised on other submission ports.
		return s.sendSTARTTLSOptional(ctx, addr, auth, from, to, msg)
	}
}

func sanitizeSMTPHeaderField(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func sanitizeSMTPRecipients(recipients []string) []string {
	out := make([]string, 0, len(recipients))
	for _, r := range recipients {
		u := sanitizeSMTPHeaderField(r)
		if u != "" {
			out = append(out, u)
		}
	}
	return out
}

func buildSMTPMessage(from string, recipients []string, subject, text string) []byte {
	from = sanitizeSMTPHeaderField(from)
	rcpts := sanitizeSMTPRecipients(recipients)
	body := strings.ReplaceAll(text, "\r\n", "\n")
	subj := sanitizeSMTPHeaderField(subject)
	if subj == "" {
		subj = "gghstats alert"
	}
	msg := strings.Join([]string{
		"From: " + from,
		"To: " + strings.Join(rcpts, ", "),
		"Subject: " + subj,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n")
	return []byte(msg)
}

func smtpAuth(host, username, password string) smtp.Auth {
	if strings.TrimSpace(username) == "" {
		return nil
	}
	return smtp.PlainAuth("", username, password, host)
}

func (s *SMTP) tlsConfig() *tls.Config {
	cfg := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	if s.SkipVerify {
		cfg.InsecureSkipVerify = true //nolint:gosec // operator opt-in for lab / self-signed
	}
	return cfg
}

type smtpPhaseConn struct {
	ctx  context.Context
	conn net.Conn
}

func (c *smtpPhaseConn) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	touchSMTPDeadline(c.conn)
	return c.conn.Read(b)
}

func (c *smtpPhaseConn) Write(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	touchSMTPDeadline(c.conn)
	return c.conn.Write(b)
}

func (c *smtpPhaseConn) Close() error                       { return c.conn.Close() }
func (c *smtpPhaseConn) LocalAddr() net.Addr                { return c.conn.LocalAddr() }
func (c *smtpPhaseConn) RemoteAddr() net.Addr               { return c.conn.RemoteAddr() }
func (c *smtpPhaseConn) SetDeadline(t time.Time) error      { return c.conn.SetDeadline(t) }
func (c *smtpPhaseConn) SetReadDeadline(t time.Time) error  { return c.conn.SetReadDeadline(t) }
func (c *smtpPhaseConn) SetWriteDeadline(t time.Time) error { return c.conn.SetWriteDeadline(t) }

func touchSMTPDeadline(conn net.Conn) {
	_ = conn.SetDeadline(time.Now().Add(smtpPhaseTimeout))
}

func smtpCheckCtx(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	return nil
}

func (s *SMTP) dialTCP(ctx context.Context, addr string) (net.Conn, error) {
	if err := smtpCheckCtx(ctx); err != nil {
		return nil, err
	}
	d := &net.Dialer{Timeout: smtpPhaseTimeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("smtp dial: %w", err)
	}
	touchSMTPDeadline(conn)
	return conn, nil
}

func (s *SMTP) newSMTPClient(ctx context.Context, conn net.Conn) (*smtp.Client, error) {
	pc := &smtpPhaseConn{ctx: ctx, conn: conn}
	client, err := smtp.NewClient(pc, s.Host)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("smtp client: %w", err)
	}
	return client, nil
}

func (s *SMTP) sendImplicitTLS(ctx context.Context, addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	if err := smtpCheckCtx(ctx); err != nil {
		return err
	}
	tcp, err := s.dialTCP(ctx, addr)
	if err != nil {
		return err
	}
	tlsConn := tls.Client(tcp, s.tlsConfig())
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = tlsConn.Close()
		return fmt.Errorf("smtp TLS handshake: %w", err)
	}
	touchSMTPDeadline(tlsConn)
	return s.runSMTPSession(ctx, tlsConn, auth, from, to, msg)
}

func (s *SMTP) sendSTARTTLS(ctx context.Context, addr string, auth smtp.Auth, from string, to []string, msg []byte, port int) error {
	conn, err := s.dialTCP(ctx, addr)
	if err != nil {
		return err
	}
	client, err := s.newSMTPClient(ctx, conn)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := smtpCheckCtx(ctx); err != nil {
		return err
	}
	ok, _ := client.Extension("STARTTLS")
	switch {
	case ok:
		if err := client.StartTLS(s.tlsConfig()); err != nil {
			return fmt.Errorf("smtp STARTTLS: %w", err)
		}
	case !s.AllowPlaintext:
		return fmt.Errorf("smtp: server does not support STARTTLS (refusing plaintext on port %d)", port)
	}
	if err := s.smtpAuthenticate(ctx, client, auth); err != nil {
		return err
	}
	return deliverSMTP(ctx, client, from, to, msg)
}

func (s *SMTP) sendSTARTTLSOptional(ctx context.Context, addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	conn, err := s.dialTCP(ctx, addr)
	if err != nil {
		return err
	}
	client, err := s.newSMTPClient(ctx, conn)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := smtpCheckCtx(ctx); err != nil {
		return err
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(s.tlsConfig()); err != nil {
			return fmt.Errorf("smtp STARTTLS: %w", err)
		}
	}
	if err := s.smtpAuthenticate(ctx, client, auth); err != nil {
		return err
	}
	return deliverSMTP(ctx, client, from, to, msg)
}

func (s *SMTP) sendPlain(ctx context.Context, addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	conn, err := s.dialTCP(ctx, addr)
	if err != nil {
		return err
	}
	return s.runSMTPSession(ctx, conn, auth, from, to, msg)
}

func (s *SMTP) runSMTPSession(ctx context.Context, conn net.Conn, auth smtp.Auth, from string, to []string, msg []byte) error {
	client, err := s.newSMTPClient(ctx, conn)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := s.smtpAuthenticate(ctx, client, auth); err != nil {
		return err
	}
	return deliverSMTP(ctx, client, from, to, msg)
}

func (s *SMTP) smtpAuthenticate(ctx context.Context, client *smtp.Client, auth smtp.Auth) error {
	if err := smtpCheckCtx(ctx); err != nil {
		return err
	}
	if auth == nil {
		return nil
	}
	ok, _ := client.Extension("AUTH")
	if !ok {
		return nil
	}
	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("smtp auth: %w", err)
	}
	return nil
}

func deliverSMTP(ctx context.Context, client *smtp.Client, from string, recipients []string, msg []byte) error {
	if err := smtpCheckCtx(ctx); err != nil {
		return err
	}
	if err := client.Mail(from); err != nil {
		return fmt.Errorf("smtp MAIL FROM: %w", err)
	}
	for _, rcpt := range recipients {
		if err := smtpCheckCtx(ctx); err != nil {
			return err
		}
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("smtp RCPT TO %s: %w", rcpt, err)
		}
	}
	if err := smtpCheckCtx(ctx); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	if err := smtpCheckCtx(ctx); err != nil {
		return err
	}
	return client.Quit()
}

// splitRecipients accepts semicolon and/or comma separated addresses (groot uses ';').
func splitRecipients(raw string) []string {
	raw = strings.ReplaceAll(raw, ",", ";")
	parts := strings.Split(raw, ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		u := strings.TrimSpace(p)
		if u != "" {
			out = append(out, u)
		}
	}
	return out
}
