package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	netmail "net/mail"
	"strings"
	"time"
)

// Message is a plain-text e-mail sent through a Mailer.
type Message struct {
	To       string
	Subject  string
	TextBody string
}

// Mailer abstracts sending mail so development can log messages while
// production sends them through SMTP.
type Mailer interface {
	SendMail(ctx context.Context, message Message) error
}

func validateMessage(message Message) error {
	if strings.ContainsAny(message.To, "\r\n") || strings.ContainsAny(message.Subject, "\r\n") {
		return errors.New("e-mailadres of onderwerp bevat een ongeldige regeleinde")
	}
	to := strings.TrimSpace(message.To)
	if to == "" {
		return errors.New("e-mailadres ontbreekt")
	}
	if _, err := netmail.ParseAddress(to); err != nil {
		return errors.New("e-mailadres is ongeldig")
	}
	if strings.TrimSpace(message.Subject) == "" {
		return errors.New("onderwerp ontbreekt")
	}
	if strings.TrimSpace(message.TextBody) == "" {
		return errors.New("berichttekst ontbreekt")
	}
	return nil
}

// LogMailer logs messages to the application output. It is intended for
// development and tests: the reset link appears in the logs instead of being
// sent over the network.
type LogMailer struct {
	logger *slog.Logger
}

func NewLogMailer(logger *slog.Logger) *LogMailer {
	if logger == nil {
		logger = slog.Default()
	}
	return &LogMailer{logger: logger}
}

func (m *LogMailer) SendMail(ctx context.Context, message Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateMessage(message); err != nil {
		return err
	}
	m.logger.Info("Mock e-mail verstuurd",
		slog.String("to", strings.TrimSpace(message.To)),
		slog.String("subject", message.Subject),
		slog.String("body", message.TextBody),
	)
	return nil
}

// Config selects and configures the mailer implementation.
type Config struct {
	Driver       string
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPTLSMode  string
	SMTPTimeout  time.Duration
}

// New creates a Mailer for the configured driver ("log" or "smtp").
func New(cfg Config, logger *slog.Logger) (Mailer, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Driver)) {
	case "log":
		return NewLogMailer(logger), nil
	case "smtp":
		return NewSMTPMailer(SMTPConfig{
			Host:     cfg.SMTPHost,
			Port:     cfg.SMTPPort,
			Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword,
			From:     cfg.SMTPFrom,
			TLSMode:  cfg.SMTPTLSMode,
			Timeout:  cfg.SMTPTimeout,
		})
	default:
		return nil, fmt.Errorf("onbekende maildriver %q (gebruik \"log\" of \"smtp\")", cfg.Driver)
	}
}
