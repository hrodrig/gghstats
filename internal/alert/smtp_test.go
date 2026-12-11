package alert

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseSinksJSON_SMTP(t *testing.T) {
	getenv := func(k string) string {
		m := map[string]string{
			"GGHSTATS_SMTP_HOST":     "smtp.example.com",
			"GGHSTATS_SMTP_PORT":     "587",
			"GGHSTATS_SMTP_USER":     "alerts@example.com",
			"GGHSTATS_SMTP_PASSWORD": "secret",
			"GGHSTATS_SMTP_TO":       "a@x.com; b@y.com",
		}
		return m[k]
	}
	sinks, err := ParseSinksJSON(`[
	  {"type":"smtp","host_env":"GGHSTATS_SMTP_HOST","port_env":"GGHSTATS_SMTP_PORT",
	   "user_env":"GGHSTATS_SMTP_USER","password_env":"GGHSTATS_SMTP_PASSWORD",
	   "to_env":"GGHSTATS_SMTP_TO"}
	]`, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if len(sinks) != 1 || sinks[0].Type != TypeSMTP {
		t.Fatalf("got %+v", sinks)
	}
	s := sinks[0]
	if s.SMTPHost != "smtp.example.com" || s.SMTPPort != 587 || s.SMTPFrom != "alerts@example.com" {
		t.Fatalf("smtp fields=%+v", s)
	}
	if len(s.SMTPTo) != 2 || s.SMTPTo[0] != "a@x.com" || s.SMTPTo[1] != "b@y.com" {
		t.Fatalf("to=%v", s.SMTPTo)
	}
}

func TestBuildSMTPMessage(t *testing.T) {
	msg := string(buildSMTPMessage("from@ex.com", []string{"a@x.com"}, "subj line", "hello\nworld"))
	for _, want := range []string{
		"From: from@ex.com",
		"To: a@x.com",
		"Subject: subj line",
		"hello",
		"world",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("missing %q in:\n%s", want, msg)
		}
	}
}

func TestSMTPTLSConfigSkipVerify(t *testing.T) {
	s := &SMTP{Host: "smtp.example.com"}
	if s.tlsConfig().InsecureSkipVerify {
		t.Fatal("SkipVerify default should keep certificate checks")
	}
	s.SkipVerify = true
	cfg := s.tlsConfig()
	if !cfg.InsecureSkipVerify {
		t.Fatal("SkipVerify should set InsecureSkipVerify")
	}
	if cfg.ServerName != "smtp.example.com" {
		t.Fatalf("ServerName = %q", cfg.ServerName)
	}
}

func TestBuildSMTPMessage_sanitizesCRLF(t *testing.T) {
	msg := string(buildSMTPMessage("from\r@ex.com", []string{"a@\r\nx.com", "b@y.com"}, "subj", "body"))
	if strings.Contains(msg, "\r\nFrom: from\r") || strings.Contains(msg, "a@\r") {
		t.Fatalf("CRLF not stripped from headers:\n%s", msg)
	}
	if !strings.Contains(msg, "From: from@ex.com") || !strings.Contains(msg, "To: a@ x.com, b@y.com") {
		t.Fatalf("sanitized headers unexpected:\n%s", msg)
	}
}

func TestSMTP_Send_port587_noSTARTTLS_refused(t *testing.T) {
	srv := startFakeSMTPOnPort(t, 587, fakeSMTPOptions{})
	defer srv.Close()

	s := &SMTP{
		Host: "127.0.0.1",
		Port: 587,
		From: "gghstats@example.com",
		To:   []string{"ops@example.com"},
	}
	err := s.Send(context.Background(), Payload{Kind: KindTraffic, Metric: "stars", Value: "SECRET-BODY-CANARY"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("want STARTTLS refusal, got err=%v", err)
	}
	if len(srv.messages()) != 0 {
		t.Fatalf("want no message delivered, got %d", len(srv.messages()))
	}
}

func TestSMTP_Send_port587_allowPlaintext(t *testing.T) {
	srv := startFakeSMTPOnPort(t, 587, fakeSMTPOptions{})
	defer srv.Close()

	s := &SMTP{
		Host:           "127.0.0.1",
		Port:           587,
		From:           "gghstats@example.com",
		To:             []string{"ops@example.com"},
		AllowPlaintext: true,
	}
	if err := s.Send(context.Background(), Payload{Kind: KindTraffic, Metric: "stars", Value: "ok"}); err != nil {
		t.Fatal(err)
	}
	if len(srv.messages()) != 1 {
		t.Fatalf("messages=%v", srv.messages())
	}
}

func TestSMTP_Send_contextCanceled(t *testing.T) {
	srv := startFakeSMTP(t, fakeSMTPOptions{delayBeforeGreeting: 300 * time.Millisecond})
	defer srv.Close()

	s := &SMTP{
		Host: "127.0.0.1",
		Port: srv.port,
		From: "gghstats@example.com",
		To:   []string{"ops@example.com"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := s.Send(ctx, Payload{Kind: KindTraffic, Metric: "stars"})
	if err == nil {
		t.Fatal("want error")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("Send blocked too long: %v", time.Since(start))
	}
}

func TestSMTP_Send_non587_noSTARTTLS_refused(t *testing.T) {
	srv := startFakeSMTP(t)
	defer srv.Close()

	s := &SMTP{
		Host: "127.0.0.1",
		Port: srv.port,
		From: "gghstats@example.com",
		To:   []string{"ops@example.com"},
	}
	err := s.Send(context.Background(), Payload{Kind: KindTraffic, Metric: "stars", Value: "SECRET-BODY-CANARY"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("want STARTTLS refusal, got err=%v", err)
	}
	if len(srv.messages()) != 0 {
		t.Fatalf("want no message delivered, got %d", len(srv.messages()))
	}
}

func TestSMTP_Send_authConfiguredWithoutAUTH(t *testing.T) {
	srv := startFakeSMTP(t)
	defer srv.Close()

	s := &SMTP{
		Host:           "127.0.0.1",
		Port:           srv.port,
		Username:       "alerts@example.com",
		Password:       "secret",
		From:           "gghstats@example.com",
		To:             []string{"ops@example.com"},
		AllowPlaintext: true,
	}
	err := s.Send(context.Background(), Payload{Kind: KindTraffic, Metric: "stars", Value: "ok"})
	if err == nil || !strings.Contains(err.Error(), "AUTH") {
		t.Fatalf("want AUTH refusal, got err=%v", err)
	}
	if len(srv.messages()) != 0 {
		t.Fatalf("want no message delivered, got %d", len(srv.messages()))
	}
}

func TestSMTP_Send_plain(t *testing.T) {
	srv := startFakeSMTP(t)
	defer srv.Close()

	s := &SMTP{
		Host:           "127.0.0.1",
		Port:           srv.port,
		From:           "gghstats@example.com",
		To:             []string{"ops@example.com"},
		AllowPlaintext: true,
	}
	p := Payload{
		Kind: KindTraffic, Version: "0.10.1", Repo: "hrodrig/pgwd",
		Metric: "stars", Window: "milestone", Value: "100", Rule: "crossed 100 (next 500)",
		When: time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC),
	}
	if err := s.Send(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	msgs := srv.messages()
	if len(msgs) != 1 || !strings.Contains(string(msgs[0]), "crossed 100") {
		t.Fatalf("messages=%v", msgs)
	}
	if !strings.Contains(string(msgs[0]), "Subject: gghstats/") {
		t.Fatalf("subject missing in %s", msgs[0])
	}
}

func TestBuildSenders_SMTP(t *testing.T) {
	senders := BuildSenders([]ResolvedSink{{
		Type: TypeSMTP, SMTPHost: "h", SMTPPort: 25, SMTPFrom: "a@b.com", SMTPTo: []string{"c@d.com"},
	}}, nil)
	if len(senders) != 1 || senders[0].Type() != TypeSMTP {
		t.Fatalf("got %#v", senders)
	}
}

func TestFilterSinks_SMTP(t *testing.T) {
	got, err := FilterSinks([]ResolvedSink{
		{Type: TypeSlack, URL: "http://s"},
		{Type: TypeSMTP, SMTPHost: "h"},
	}, "smtp")
	if err != nil || len(got) != 1 || got[0].Type != TypeSMTP {
		t.Fatalf("got %+v err=%v", got, err)
	}
}

type fakeSMTPOptions struct {
	advertiseSTARTTLS   bool
	delayBeforeGreeting time.Duration
}

type fakeSMTPServer struct {
	t      *testing.T
	ln     net.Listener
	port   int
	opts   fakeSMTPOptions
	mu     sync.Mutex
	msgs   [][]byte
	closed bool
}

func startFakeSMTP(t *testing.T, opt ...fakeSMTPOptions) *fakeSMTPServer {
	t.Helper()
	return startFakeSMTPOnPort(t, 0, firstFakeSMTPOptions(opt))
}

func startFakeSMTPOnPort(t *testing.T, port int, opts fakeSMTPOptions) *fakeSMTPServer {
	t.Helper()
	addr := "127.0.0.1:0"
	if port != 0 {
		addr = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if port == 587 {
			t.Skipf("bind %s: %v", addr, err)
		}
		t.Fatal(err)
	}
	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	p, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeSMTPServer{t: t, ln: ln, port: p, opts: opts}
	go s.acceptLoop()
	t.Cleanup(func() { s.Close() })
	return s
}

func firstFakeSMTPOptions(opt []fakeSMTPOptions) fakeSMTPOptions {
	if len(opt) == 0 {
		return fakeSMTPOptions{}
	}
	return opt[0]
}

func (s *fakeSMTPServer) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	_ = s.ln.Close()
}

func (s *fakeSMTPServer) messages() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([][]byte, len(s.msgs))
	copy(out, s.msgs)
	return out
}

func (s *fakeSMTPServer) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return
			}
			return
		}
		go s.handleConn(conn)
	}
}

func (s *fakeSMTPServer) handleConn(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	write := func(line string) error {
		_, err := conn.Write([]byte(line + "\r\n"))
		return err
	}
	if s.opts.delayBeforeGreeting > 0 {
		time.Sleep(s.opts.delayBeforeGreeting)
	}
	_ = write("220 fake.local ESMTP")
	var inData bool
	var dataBuf strings.Builder
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if inData {
			if line == "." {
				s.mu.Lock()
				s.msgs = append(s.msgs, []byte(dataBuf.String()))
				s.mu.Unlock()
				inData = false
				dataBuf.Reset()
				_ = write("250 OK")
				continue
			}
			dataBuf.WriteString(line)
			dataBuf.WriteString("\r\n")
			continue
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			_ = write("250-fake.local")
			if s.opts.advertiseSTARTTLS {
				_ = write("250-STARTTLS")
			}
			_ = write("250 OK")
		case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"):
			_ = write("250 OK")
		case upper == "DATA":
			_ = write("354 End data with <CR><LF>.<CR><LF>")
			inData = true
		case upper == "QUIT":
			_ = write("221 Bye")
			return
		case upper == "RSET":
			_ = write("250 OK")
		default:
			_ = write("502 not implemented")
		}
	}
}

func TestSMTP_Send_optionalSTARTTLS_advertisedButUnsupported(t *testing.T) {
	// Fake server advertises STARTTLS but rejects the upgrade; optional path must surface the error.
	srv := startFakeSMTP(t, fakeSMTPOptions{advertiseSTARTTLS: true})
	defer srv.Close()
	s := &SMTP{
		Host: "127.0.0.1",
		Port: srv.port,
		From: "gghstats@example.com",
		To:   []string{"ops@example.com"},
	}
	err := s.Send(context.Background(), Payload{Kind: KindTraffic, Metric: "stars", Value: "1", Rule: "n"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("want STARTTLS error, got %v", err)
	}
}
