package izengo

import (
	"fmt"
	"net/smtp"
	"regexp"
	"strings"
)

// SMTPConfig holds SMTP delivery options.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
}

// Mailer state (class-level configuration in the Ruby framework).
var (
	MailDeliveryMethod = "smtp" // "smtp" or "test"
	MailSMTPOptions    = SMTPConfig{}
	// TestDeliveries captures messages delivered in test mode.
	TestDeliveries []*Message
)

// Message is an outgoing HTML email.
type Message struct {
	From    string
	To      string
	Subject string
	Body    string
}

// EmailTemplate is an app template with {{placeholder}} placeholders.
type EmailTemplate struct {
	Subject string
	Body    string
}

var mailPlaceholderRe = regexp.MustCompile(`\{\{(\w+)\}\}`)

// SubstitutePlaceholders replaces {{name}} with replacements[name] (unknown
// placeholders are kept).
func SubstitutePlaceholders(text string, replacements map[string]string) string {
	return mailPlaceholderRe.ReplaceAllStringFunc(text, func(match string) string {
		key := mailPlaceholderRe.FindStringSubmatch(match)[1]
		if v, ok := replacements[key]; ok {
			return v
		}
		return match
	})
}

// BuildEmail builds a message from a template with placeholder substitution.
func BuildEmail(tmpl EmailTemplate, to string, replacements map[string]string, subjectReplacements map[string]string, from string) *Message {
	subjectValues := map[string]string{}
	for k, v := range replacements {
		subjectValues[k] = v
	}
	for k, v := range subjectReplacements {
		subjectValues[k] = v
	}
	if from == "" {
		from = MailerDefaultFrom()
	}
	return BuildMessage(from, to,
		SubstitutePlaceholders(tmpl.Subject, subjectValues),
		SubstitutePlaceholders(tmpl.Body, replacements))
}

// BuildMessage builds a message.
func BuildMessage(from, to, subject, body string) *Message {
	return &Message{From: from, To: to, Subject: subject, Body: body}
}

// MailerDefaultFrom returns the default sender address.
func MailerDefaultFrom() string { return "noreply@example.com" }

// MailerAdminEmail returns ADMIN_EMAIL or admin@example.com.
func MailerAdminEmail() string { return Env("ADMIN_EMAIL", "admin@example.com") }

// MailerAppURL returns APP_URL or http://localhost:3000.
func MailerAppURL() string { return Env("APP_URL", "http://localhost:3000") }

// MailerSMTPAddress returns value or "localhost".
func MailerSMTPAddress(value string) string {
	if strings.TrimSpace(value) == "" {
		return "localhost"
	}
	return value
}

// MailerSMTPPort parses value or returns 587.
func MailerSMTPPort(value any) int {
	if n, ok := numericFloat(value); ok && n > 0 {
		return int(n)
	}
	return 587
}

// MailerDecrypted decrypts an Encryptor payload when it looks encrypted.
func MailerDecrypted(value string) string {
	if value == "" || !strings.HasPrefix(value, "{") {
		return value
	}
	plain, err := Decrypt(value)
	if err != nil {
		return value
	}
	return plain
}

// DeliverNow sends m immediately.
func DeliverNow(m *Message) error {
	if m == nil {
		return nil
	}
	return deliverMessage(m)
}

// DeliverLater sends m on the background worker.
func DeliverLater(m *Message) error {
	if m == nil {
		return nil
	}
	JobRun(func() { _ = deliverMessage(m) })
	return nil
}

func deliverMessage(m *Message) error {
	if MailDeliveryMethod == "test" {
		TestDeliveries = append(TestDeliveries, m)
		return nil
	}
	host := MailSMTPOptions.Host
	if host == "" {
		host = "localhost"
	}
	port := MailSMTPOptions.Port
	if port == 0 {
		port = 587
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	raw := strings.Join([]string{
		"From: " + m.From,
		"To: " + m.To,
		"Subject: " + m.Subject,
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=UTF-8",
		"",
		m.Body,
	}, "\r\n")
	var auth smtp.Auth
	if MailSMTPOptions.Username != "" {
		auth = smtp.PlainAuth("", MailSMTPOptions.Username, MailSMTPOptions.Password, host)
	}
	if err := smtp.SendMail(addr, auth, envelopeFrom(m.From), []string{m.To}, []byte(raw)); err != nil {
		return err
	}
	return nil
}

func envelopeFrom(from string) string {
	if i := strings.LastIndex(from, "<"); i >= 0 {
		return strings.TrimSuffix(strings.TrimSpace(from[i+1:]), ">")
	}
	return strings.TrimSpace(from)
}

// EscapeHTML escapes HTML-sensitive characters.
func EscapeHTML(text string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return r.Replace(text)
}

// MailerMoney formats an amount as Rp...
func MailerMoney(amount int64) string { return FormatMoney(amount) }
