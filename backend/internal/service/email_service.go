package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidEmailMessage = errors.New("invalid email message")

type EmailMessage struct {
	ToUserID int64
	ToEmail  string
	Subject  string
	Body     string
}

type EmailSender interface {
	SendEmail(context.Context, EmailMessage) error
}

type LogEmailSender struct {
	logger *slog.Logger
	from   string
}

func NewLogEmailSender(logger *slog.Logger, from string) *LogEmailSender {
	if logger == nil {
		logger = slog.Default()
	}
	return &LogEmailSender{
		logger: logger,
		from:   strings.TrimSpace(from),
	}
}

func (s *LogEmailSender) SendEmail(ctx context.Context, message EmailMessage) error {
	if s == nil {
		return nil
	}
	s.logger.InfoContext(ctx, "email delivery logged",
		"from", s.from,
		"to_user_id", message.ToUserID,
		"to_email", strings.TrimSpace(message.ToEmail),
		"subject", message.Subject,
	)
	return nil
}

type SMTPEmailSenderConfig struct {
	Host      string
	Port      int
	Username  string
	Password  string
	From      string
	StartTLS  bool
	Timeout   time.Duration
	LocalName string
}

type SMTPEmailSender struct {
	config SMTPEmailSenderConfig
}

func NewSMTPEmailSender(config SMTPEmailSenderConfig) (*SMTPEmailSender, error) {
	config.Host = strings.TrimSpace(config.Host)
	config.Username = strings.TrimSpace(config.Username)
	config.From = strings.TrimSpace(config.From)
	config.LocalName = strings.TrimSpace(config.LocalName)
	if config.Host == "" {
		return nil, fmt.Errorf("%w: SMTP host is required", ErrInvalidEmailMessage)
	}
	if config.Port <= 0 {
		return nil, fmt.Errorf("%w: SMTP port must be positive", ErrInvalidEmailMessage)
	}
	if config.From == "" {
		return nil, fmt.Errorf("%w: from address is required", ErrInvalidEmailMessage)
	}
	if _, err := mail.ParseAddress(config.From); err != nil {
		return nil, fmt.Errorf("%w: invalid from address: %w", ErrInvalidEmailMessage, err)
	}
	if config.Timeout <= 0 {
		config.Timeout = 10 * time.Second
	}
	if config.LocalName == "" {
		config.LocalName = "localhost"
	}
	return &SMTPEmailSender{config: config}, nil
}

func (s *SMTPEmailSender) SendEmail(ctx context.Context, message EmailMessage) error {
	if s == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	from, err := mail.ParseAddress(s.config.From)
	if err != nil {
		return fmt.Errorf("%w: invalid from address: %w", ErrInvalidEmailMessage, err)
	}
	to, err := mail.ParseAddress(strings.TrimSpace(message.ToEmail))
	if err != nil {
		return fmt.Errorf("%w: invalid to address: %w", ErrInvalidEmailMessage, err)
	}

	addr := net.JoinHostPort(s.config.Host, strconv.Itoa(s.config.Port))
	conn, err := (&net.Dialer{Timeout: s.config.Timeout}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("connect smtp server: %w", err)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(s.config.Timeout))
	}

	client, err := smtp.NewClient(conn, s.config.Host)
	if err != nil {
		return fmt.Errorf("create smtp client: %w", err)
	}
	defer client.Close()
	if err := client.Hello(s.config.LocalName); err != nil {
		return fmt.Errorf("smtp hello: %w", err)
	}
	if s.config.StartTLS {
		if err := client.StartTLS(&tls.Config{ServerName: s.config.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}
	if s.config.Username != "" || s.config.Password != "" {
		if err := client.Auth(smtp.PlainAuth("", s.config.Username, s.config.Password, s.config.Host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := writer.Write(formatSMTPMessage(from, to, message.Subject, message.Body)); err != nil {
		_ = writer.Close()
		return fmt.Errorf("write smtp message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("close smtp data: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("smtp quit: %w", err)
	}
	return nil
}

func formatSMTPMessage(from, to *mail.Address, subject, body string) []byte {
	if subject = sanitizeHeaderValue(subject); subject == "" {
		subject = "(no subject)"
	}
	var builder strings.Builder
	builder.WriteString("From: ")
	builder.WriteString(sanitizeHeaderValue(from.String()))
	builder.WriteString("\r\n")
	builder.WriteString("To: ")
	builder.WriteString(sanitizeHeaderValue(to.String()))
	builder.WriteString("\r\n")
	builder.WriteString("Subject: ")
	builder.WriteString(mime.QEncoding.Encode("UTF-8", subject))
	builder.WriteString("\r\n")
	builder.WriteString("MIME-Version: 1.0\r\n")
	builder.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	builder.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	builder.WriteString("\r\n")
	_, _ = io.WriteString(&builder, normalizeEmailBody(body))
	return []byte(builder.String())
}

func sanitizeHeaderValue(value string) string {
	value = strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(value))
	return strings.Join(strings.Fields(value), " ")
}

func normalizeEmailBody(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	body = strings.Join(strings.Split(body, "\n"), "\r\n")
	if !strings.HasSuffix(body, "\r\n") {
		body += "\r\n"
	}
	return body
}
