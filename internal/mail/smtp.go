package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	netmail "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// SMTPConfig contains the SMTP server and credentials. Keep these values in
// environment variables and never commit them to the repository.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	TLSMode  string
	Timeout  time.Duration
}

type SMTPMailer struct {
	host     string
	port     int
	username string
	password string
	from     *netmail.Address
	tlsMode  string
	timeout  time.Duration
}

// NewSMTPMailer validates the SMTP configuration. TLSMode can be "starttls"
// (default), "implicit" or "none".
func NewSMTPMailer(cfg SMTPConfig) (*SMTPMailer, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return nil, errors.New("SMTP_HOST ontbreekt")
	}
	if strings.ContainsAny(host, "\r\n /") {
		return nil, errors.New("SMTP_HOST is ongeldig")
	}

	tlsMode := strings.ToLower(strings.TrimSpace(cfg.TLSMode))
	if tlsMode == "" {
		tlsMode = "starttls"
	}
	switch tlsMode {
	case "starttls", "implicit", "none":
	default:
		return nil, fmt.Errorf("ongeldige SMTP_TLS_MODE %q (gebruik starttls, implicit of none)", cfg.TLSMode)
	}

	port := cfg.Port
	if port == 0 {
		if tlsMode == "implicit" {
			port = 465
		} else {
			port = 587
		}
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("SMTP_PORT is ongeldig")
	}

	fromRaw := strings.TrimSpace(cfg.From)
	if fromRaw == "" {
		return nil, errors.New("SMTP_FROM ontbreekt")
	}
	if strings.ContainsAny(fromRaw, "\r\n") {
		return nil, errors.New("SMTP_FROM is ongeldig")
	}
	from, err := netmail.ParseAddress(fromRaw)
	if err != nil || from.Address == "" {
		return nil, errors.New("SMTP_FROM is geen geldig e-mailadres")
	}

	username := strings.TrimSpace(cfg.Username)
	if (username == "") != (cfg.Password == "") {
		return nil, errors.New("SMTP_USERNAME en SMTP_PASSWORD moeten samen worden ingesteld")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	return &SMTPMailer{
		host:     host,
		port:     port,
		username: username,
		password: cfg.Password,
		from:     from,
		tlsMode:  tlsMode,
		timeout:  timeout,
	}, nil
}

func (m *SMTPMailer) SendMail(ctx context.Context, message Message) error {
	if err := validateMessage(message); err != nil {
		return err
	}
	recipient, err := netmail.ParseAddress(strings.TrimSpace(message.To))
	if err != nil || recipient.Address == "" {
		return errors.New("e-mailadres is ongeldig")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	address := net.JoinHostPort(m.host, strconv.Itoa(m.port))
	dialer := &net.Dialer{Timeout: m.timeout}
	var conn net.Conn
	tlsConfig := &tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}
	if m.tlsMode == "implicit" {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: tlsConfig}
		conn, err = tlsDialer.DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return fmt.Errorf("SMTP-verbinding met %s mislukt: %w", address, err)
	}
	defer conn.Close()

	deadline := time.Now().Add(m.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}

	client, err := smtp.NewClient(conn, m.host)
	if err != nil {
		return fmt.Errorf("SMTP-client starten mislukt: %w", err)
	}
	defer client.Close()

	if m.tlsMode == "starttls" {
		ok, _ := client.Extension("STARTTLS")
		if !ok {
			return errors.New("SMTP-server ondersteunt geen STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("STARTTLS mislukt: %w", err)
		}
	}

	if m.username != "" {
		if err := client.Auth(m.authFor(client)); err != nil {
			return fmt.Errorf("SMTP-authenticatie mislukt: %w", err)
		}
	}
	if err := client.Mail(m.from.Address); err != nil {
		return fmt.Errorf("SMTP-afzender weigeren mislukt: %w", err)
	}
	if err := client.Rcpt(recipient.Address); err != nil {
		return fmt.Errorf("SMTP-ontvanger weigeren mislukt: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP-gegevensstream starten mislukt: %w", err)
	}
	if _, err := writer.Write(m.buildMessage(message)); err != nil {
		_ = writer.Close()
		return fmt.Errorf("SMTP-bericht schrijven mislukt: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("SMTP-bericht afronden mislukt: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("SMTP-verbinding sluiten mislukt: %w", err)
	}
	return nil
}

func (m *SMTPMailer) authFor(client *smtp.Client) smtp.Auth {
	ok, mechanisms := client.Extension("AUTH")
	if ok {
		upper := strings.ToUpper(mechanisms)
		if strings.Contains(upper, "PLAIN") {
			return &plainAuth{username: m.username, password: m.password, host: m.host}
		}
		if strings.Contains(upper, "LOGIN") {
			return &loginAuth{username: m.username, password: m.password}
		}
	}
	return &plainAuth{username: m.username, password: m.password, host: m.host}
}

func (m *SMTPMailer) buildMessage(message Message) []byte {
	recipient, _ := netmail.ParseAddress(strings.TrimSpace(message.To))

	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		id = []byte(strconv.FormatInt(time.Now().UnixNano(), 16))
	}

	var b strings.Builder
	b.WriteString("From: " + m.from.String() + "\r\n")
	b.WriteString("To: " + recipient.String() + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("UTF-8", message.Subject) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: <" + hex.EncodeToString(id) + "@" + m.host + ">\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")

	body := strings.ReplaceAll(message.TextBody, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	body = strings.ReplaceAll(body, "\n", "\r\n")
	if !strings.HasSuffix(body, "\r\n") {
		body += "\r\n"
	}
	b.WriteString(body)
	return []byte(b.String())
}

// plainAuth implements AUTH PLAIN without net/smtp's built-in TLS guard. The
// operator explicitly chooses SMTP_TLS_MODE=none when using a trusted local
// relay without TLS.
type plainAuth struct {
	username string
	password string
	host     string
}

func (a *plainAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if server.Name != "" && !strings.EqualFold(server.Name, a.host) {
		return "", nil, errors.New("SMTP-servernaam komt niet overeen")
	}
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}

func (a *plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	return nil, errors.New("onverwachte SMTP-authenticatie-uitdaging")
}

type loginAuth struct {
	username string
	password string
	step     int
}

func (a *loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch a.step {
	case 0:
		a.step++
		return []byte(a.username), nil
	case 1:
		a.step++
		return []byte(a.password), nil
	default:
		return nil, errors.New("onverwachte SMTP-authenticatie-uitdaging")
	}
}
