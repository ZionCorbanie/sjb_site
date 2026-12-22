package mail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLogMailerLogsMessageIncludingResetLink(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	mailer, err := New(Config{Driver: "log"}, logger)
	if err != nil {
		t.Fatalf("New(log): %v", err)
	}

	link := "https://sintjansbrug.nl/wachtwoord-reset/test-token"
	err = mailer.SendMail(context.Background(), Message{
		To:       "lid@sjb.local",
		Subject:  "Wachtwoord opnieuw instellen",
		TextBody: "Open deze link: " + link,
	})
	if err != nil {
		t.Fatalf("SendMail: %v", err)
	}

	got := output.String()
	for _, want := range []string{`"to":"lid@sjb.local"`, `"subject":"Wachtwoord opnieuw instellen"`, link} {
		if !strings.Contains(got, want) {
			t.Fatalf("log output %q does not contain %q", got, want)
		}
	}
}

func TestMailMessageValidation(t *testing.T) {
	mailer := NewLogMailer(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	cases := []struct {
		name    string
		message Message
	}{
		{name: "empty to", message: Message{Subject: "Onderwerp", TextBody: "Tekst"}},
		{name: "invalid to", message: Message{To: "geen-email", Subject: "Onderwerp", TextBody: "Tekst"}},
		{name: "newline in subject", message: Message{To: "lid@sjb.local", Subject: "Onderwerp\r\nBcc: x@y.nl", TextBody: "Tekst"}},
		{name: "empty subject", message: Message{To: "lid@sjb.local", TextBody: "Tekst"}},
		{name: "empty body", message: Message{To: "lid@sjb.local", Subject: "Onderwerp"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := mailer.SendMail(context.Background(), tc.message); err == nil {
				t.Fatalf("expected validation error")
			}
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := mailer.SendMail(ctx, Message{To: "lid@sjb.local", Subject: "Onderwerp", TextBody: "Tekst"})
	if err == nil {
		t.Fatalf("expected canceled context error")
	}
}

func TestNewRejectsUnknownDriver(t *testing.T) {
	if _, err := New(Config{Driver: "onbekend"}, nil); err == nil {
		t.Fatalf("expected unknown driver error")
	}
}

func TestNewSMTPMailerValidation(t *testing.T) {
	valid := SMTPConfig{
		Host:     "smtp.example.test",
		Port:     587,
		Username: "user",
		Password: "secret",
		From:     "Sint Jansbrug <no-reply@sjb.local>",
		TLSMode:  "starttls",
	}
	if _, err := NewSMTPMailer(valid); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	if _, err := NewSMTPMailer(SMTPConfig{Host: "smtp.example.test", From: "no-reply@sjb.local", TLSMode: "implicit", Timeout: time.Second}); err != nil {
		t.Fatalf("implicit TLS default port config rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*SMTPConfig)
	}{
		{name: "missing host", mutate: func(c *SMTPConfig) { c.Host = "" }},
		{name: "invalid host", mutate: func(c *SMTPConfig) { c.Host = "smtp host" }},
		{name: "invalid port", mutate: func(c *SMTPConfig) { c.Port = 70000 }},
		{name: "missing from", mutate: func(c *SMTPConfig) { c.From = "" }},
		{name: "invalid from", mutate: func(c *SMTPConfig) { c.From = "geen-email" }},
		{name: "from newline", mutate: func(c *SMTPConfig) { c.From = "x@y.nl\r\nBcc: z@y.nl" }},
		{name: "only username", mutate: func(c *SMTPConfig) { c.Password = "" }},
		{name: "only password", mutate: func(c *SMTPConfig) { c.Username = "" }},
		{name: "invalid tls mode", mutate: func(c *SMTPConfig) { c.TLSMode = "ssl" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := valid
			tc.mutate(&cfg)
			if _, err := NewSMTPMailer(cfg); err == nil {
				t.Fatalf("expected config error")
			}
		})
	}
}

type fakeSMTPConfig struct {
	authMethods string
	expectLogin bool
}

type fakeSMTPResult struct {
	from       string
	to         string
	data       string
	auth       []string
	authFailed bool
	unexpected string
}

type fakeSMTPServer struct {
	listener net.Listener
	result   chan fakeSMTPResult
	wg       sync.WaitGroup
}

func startFakeSMTPServer(t *testing.T, cfg fakeSMTPConfig) *fakeSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	server := &fakeSMTPServer{listener: listener, result: make(chan fakeSMTPResult, 1)}
	server.wg.Add(1)
	go func() {
		defer server.wg.Done()
		conn, err := listener.Accept()
		if err != nil {
			server.result <- fakeSMTPResult{unexpected: err.Error()}
			return
		}
		server.serve(conn, cfg)
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		server.wg.Wait()
	})
	return server
}

func (s *fakeSMTPServer) hostPort() (string, int) {
	addr := s.listener.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port
}

func (s *fakeSMTPServer) serve(conn net.Conn, cfg fakeSMTPConfig) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	write := func(line string) {
		_, _ = writer.WriteString(line + "\r\n")
		_ = writer.Flush()
	}
	readLine := func() (string, error) {
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}

	write("220 fake ESMTP")
	result := fakeSMTPResult{}
	defer func() { s.result <- result }()

	for {
		line, err := readLine()
		if err != nil {
			result.unexpected = err.Error()
			return
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			if cfg.authMethods != "" {
				write("250-fake")
				write("250 AUTH " + cfg.authMethods)
			} else {
				write("250 fake")
			}
		case strings.HasPrefix(upper, "AUTH PLAIN"):
			payload := strings.TrimSpace(line[len("AUTH PLAIN"):])
			if payload == "" {
				write("334 ")
				encoded, err := readLine()
				if err != nil {
					result.unexpected = err.Error()
					return
				}
				payload = encoded
			}
			decoded, err := base64.StdEncoding.DecodeString(payload)
			if err != nil {
				result.authFailed = true
				write("535 5.7.8 Authentication failed")
				continue
			}
			parts := strings.Split(string(decoded), "\x00")
			if len(parts) == 3 {
				result.auth = append(result.auth, "plain:"+parts[1]+":"+parts[2])
			} else {
				result.authFailed = true
			}
			write("235 2.7.0 Authentication successful")
		case strings.HasPrefix(upper, "AUTH LOGIN"):
			write("334 VXNlcm5hbWU6")
			encodedUser, err := readLine()
			if err != nil {
				result.unexpected = err.Error()
				return
			}
			write("334 UGFzc3dvcmQ6")
			encodedPass, err := readLine()
			if err != nil {
				result.unexpected = err.Error()
				return
			}
			user, userErr := base64.StdEncoding.DecodeString(encodedUser)
			pass, passErr := base64.StdEncoding.DecodeString(encodedPass)
			if userErr != nil || passErr != nil {
				result.authFailed = true
				write("535 5.7.8 Authentication failed")
				continue
			}
			result.auth = append(result.auth, "login:"+string(user)+":"+string(pass))
			write("235 2.7.0 Authentication successful")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			result.from = strings.Trim(line[len("MAIL FROM:"):], " <>")
			write("250 OK")
		case strings.HasPrefix(upper, "RCPT TO:"):
			result.to = strings.Trim(line[len("RCPT TO:"):], " <>")
			write("250 OK")
		case upper == "DATA":
			write("354 End data with <CR><LF>.<CR><LF>")
			var data strings.Builder
			for {
				dataLine, err := readLine()
				if err != nil {
					result.unexpected = err.Error()
					return
				}
				if dataLine == "." {
					break
				}
				if strings.HasPrefix(dataLine, "..") {
					dataLine = dataLine[1:]
				}
				data.WriteString(dataLine)
				data.WriteString("\r\n")
			}
			result.data = data.String()
			write("250 OK queued")
		case upper == "QUIT":
			write("221 Bye")
			return
		default:
			result.unexpected = fmt.Sprintf("unexpected command %q", line)
			write("500 unexpected")
		}
	}
}

func TestSMTPMailerSendsMessageWithAuth(t *testing.T) {
	cases := []struct {
		name        string
		authMethods string
		username    string
		password    string
		wantAuth    string
	}{
		{name: "plain auth", authMethods: "PLAIN LOGIN", username: "smtp-user", password: "smtp-pass", wantAuth: "plain:smtp-user:smtp-pass"},
		{name: "login auth fallback", authMethods: "LOGIN", username: "smtp-user", password: "smtp-pass", wantAuth: "login:smtp-user:smtp-pass"},
		{name: "no auth", authMethods: "", username: "", password: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := startFakeSMTPServer(t, fakeSMTPConfig{authMethods: tc.authMethods})
			host, port := server.hostPort()
			mailer, err := NewSMTPMailer(SMTPConfig{
				Host:     host,
				Port:     port,
				Username: tc.username,
				Password: tc.password,
				From:     "Sint Jansbrug <no-reply@sjb.local>",
				TLSMode:  "none",
				Timeout:  2 * time.Second,
			})
			if err != nil {
				t.Fatalf("NewSMTPMailer: %v", err)
			}

			link := "http://example.test/wachtwoord-reset/test-token"
			body := "Hallo Lid,\r\n\r\nOpen deze link:\r\n" + link + "\r\n"
			err = mailer.SendMail(context.Background(), Message{
				To:       "lid@example.com",
				Subject:  "Wachtwoord opnieuw instellen - Sint Jansbrug",
				TextBody: body,
			})
			if err != nil {
				t.Fatalf("SendMail: %v", err)
			}

			var result fakeSMTPResult
			select {
			case result = <-server.result:
			case <-time.After(3 * time.Second):
				t.Fatalf("timed out waiting for fake SMTP server")
			}
			if result.unexpected != "" {
				t.Fatalf("fake SMTP server: %s", result.unexpected)
			}
			if result.authFailed {
				t.Fatalf("fake SMTP server reported auth failure")
			}
			if result.from != "no-reply@sjb.local" || result.to != "lid@example.com" {
				t.Fatalf("envelope from=%q to=%q", result.from, result.to)
			}
			if tc.wantAuth != "" {
				if len(result.auth) != 1 || result.auth[0] != tc.wantAuth {
					t.Fatalf("auth = %v, want [%s]", result.auth, tc.wantAuth)
				}
			} else if len(result.auth) != 0 {
				t.Fatalf("unexpected auth %v", result.auth)
			}
			for _, want := range []string{"no-reply@sjb.local", "lid@example.com", link, "MIME-Version: 1.0"} {
				if !strings.Contains(result.data, want) {
					t.Fatalf("message %q does not contain %q", result.data, want)
				}
			}
		})
	}
}

func TestSMTPMailerRequiresStartTLSSupport(t *testing.T) {
	server := startFakeSMTPServer(t, fakeSMTPConfig{})
	host, port := server.hostPort()
	mailer, err := NewSMTPMailer(SMTPConfig{
		Host:    host,
		Port:    port,
		From:    "no-reply@sjb.local",
		TLSMode: "starttls",
		Timeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewSMTPMailer: %v", err)
	}
	err = mailer.SendMail(context.Background(), Message{
		To:       "lid@example.com",
		Subject:  "Onderwerp",
		TextBody: "Tekst",
	})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("expected STARTTLS error, got %v", err)
	}

	select {
	case result := <-server.result:
		if result.from != "" || result.data != "" {
			t.Fatalf("did not expect mail to be sent: %+v", result)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for fake SMTP server")
	}
}
