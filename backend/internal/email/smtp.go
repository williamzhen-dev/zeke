// Package email sends queued emails over SMTP.
package email

import (
	"context"
	"fmt"
	"slices"

	"github.com/wneessen/go-mail"
)

// Message is a plain-text email.
type Message struct {
	To, Subject, Body string
}

// SMTPConfig says how to reach the mail server.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

// SMTP sends messages through a mail server.
type SMTP struct {
	from   string
	client *mail.Client
}

// NewSMTP returns a sender. With credentials it refuses to send unencrypted;
// without them, as with a local mail catcher, TLS is used only if offered.
func NewSMTP(cfg SMTPConfig) (*SMTP, error) {
	opts := []mail.Option{mail.WithPort(cfg.Port), mail.WithTLSPolicy(mail.TLSOpportunistic)}
	if cfg.Username != "" {
		opts = append(opts,
			mail.WithTLSPolicy(mail.TLSMandatory),
			mail.WithSMTPAuth(mail.SMTPAuthPlain),
			mail.WithUsername(cfg.Username),
			mail.WithPassword(cfg.Password))
	}
	// These ports expect TLS from the first byte rather than STARTTLS.
	if slices.Contains([]int{465, 2465}, cfg.Port) {
		opts = append(opts, mail.WithSSL())
	}
	client, err := mail.NewClient(cfg.Host, opts...)
	if err != nil {
		return nil, fmt.Errorf("create SMTP client: %w", err)
	}
	return &SMTP{from: cfg.From, client: client}, nil
}

// Send delivers m. Returned errors may contain addresses, so don't log them.
func (s *SMTP) Send(ctx context.Context, m Message) error {
	msg := mail.NewMsg()
	if err := msg.From(s.from); err != nil {
		return fmt.Errorf("set sender: %w", err)
	}
	if err := msg.To(m.To); err != nil {
		return fmt.Errorf("set recipient: %w", err)
	}
	msg.Subject(m.Subject)
	msg.SetBodyString(mail.TypeTextPlain, m.Body)
	return s.client.DialAndSendWithContext(ctx, msg)
}
