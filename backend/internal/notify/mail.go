// Package notify builds and sends the outbound reimbursement emails (US4). It
// keeps its own bilingual (TH/EN) subject and body templates so a recipient is
// always mailed in their own locale, and sends plain-text mail through an SMTP
// relay via the standard net/smtp package. The web layer adapts request events
// to these messages and owns recipient lookup and retry.
package notify

import (
	"bytes"
	"context"
	"fmt"
	"net/smtp"
	"strings"
	"text/template"

	"disbursement/internal/domain"
)

// Kind identifies which email to render. It mirrors the web layer's notify kinds
// so the adapter can pass them straight through.
type Kind string

const (
	// KindNeedsApproval: an approver must act (approver-action-needed template).
	KindNeedsApproval Kind = "needs_approval"
	// KindApproved: the requester's request was fully approved.
	KindApproved Kind = "approved"
	// KindRejected: the requester's request was rejected (Reason set).
	KindRejected Kind = "rejected"
	// KindPaid: the requester's request was marked paid.
	KindPaid Kind = "paid"
)

// Data is the interpolation payload shared by every template.
type Data struct {
	RecipientName string
	RequesterName string
	Title         string
	TotalTHB      string // pre-formatted, e.g. "10,350.00"
	Link          string // absolute request URL (APP_BASE_URL + /requests/{id})
	Reason        string // rejection reason (KindRejected only)
}

// Message is a rendered, ready-to-send email.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender delivers a rendered message. Split out so the web layer can unit-test
// its wiring with a fake recorder instead of a live SMTP server.
type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// Render produces the localized subject and body for a kind. An unknown locale
// falls back to Thai (the app default); an unknown kind yields empty strings.
func Render(kind Kind, locale string, d Data) (subject, body string) {
	tpl, ok := templates[kind]
	if !ok {
		return "", ""
	}
	loc := domain.LocaleEN
	if locale != domain.LocaleEN {
		loc = domain.LocaleTH
	}
	return tpl[loc].subject, execBody(tpl[loc].body, d)
}

// Build renders a full Message for the given recipient address.
func Build(kind Kind, locale, to string, d Data) Message {
	subject, body := Render(kind, locale, d)
	return Message{To: to, Subject: subject, Body: body}
}

func execBody(body string, d Data) string {
	t, err := template.New("body").Parse(body)
	if err != nil {
		return body
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, d); err != nil {
		return body
	}
	return buf.String()
}

// localized pairs a fixed subject with a body template for one locale.
type localized struct {
	subject string
	body    string
}

// templates holds every kind's TH/EN copy. Bodies are text/template strings
// interpolating Data fields; subjects are fixed per locale.
var templates = map[Kind]map[string]localized{
	KindNeedsApproval: {
		domain.LocaleEN: {
			subject: "Reimbursement request awaiting your approval",
			body: "Hello {{.RecipientName}},\n\n" +
				"A reimbursement request needs your approval.\n\n" +
				"Requester: {{.RequesterName}}\n" +
				"Title: {{.Title}}\n" +
				"Total: {{.TotalTHB}} THB\n\n" +
				"Review it here: {{.Link}}\n",
		},
		domain.LocaleTH: {
			subject: "มีคำขอเบิกจ่ายรอการอนุมัติของคุณ",
			body: "เรียน {{.RecipientName}}\n\n" +
				"มีคำขอเบิกจ่ายที่รอการอนุมัติจากคุณ\n\n" +
				"ผู้ขอ: {{.RequesterName}}\n" +
				"หัวข้อ: {{.Title}}\n" +
				"ยอดรวม: {{.TotalTHB}} บาท\n\n" +
				"ตรวจสอบได้ที่: {{.Link}}\n",
		},
	},
	KindApproved: {
		domain.LocaleEN: {
			subject: "Your reimbursement request was approved",
			body: "Hello {{.RecipientName}},\n\n" +
				"Your reimbursement request \"{{.Title}}\" ({{.TotalTHB}} THB) has been fully approved.\n\n" +
				"View it here: {{.Link}}\n",
		},
		domain.LocaleTH: {
			subject: "คำขอเบิกจ่ายของคุณได้รับการอนุมัติแล้ว",
			body: "เรียน {{.RecipientName}}\n\n" +
				"คำขอเบิกจ่าย \"{{.Title}}\" ({{.TotalTHB}} บาท) ได้รับการอนุมัติครบถ้วนแล้ว\n\n" +
				"ดูรายละเอียดได้ที่: {{.Link}}\n",
		},
	},
	KindRejected: {
		domain.LocaleEN: {
			subject: "Your reimbursement request was rejected",
			body: "Hello {{.RecipientName}},\n\n" +
				"Your reimbursement request \"{{.Title}}\" ({{.TotalTHB}} THB) was rejected.\n\n" +
				"Reason: {{.Reason}}\n\n" +
				"You can edit and resubmit it here: {{.Link}}\n",
		},
		domain.LocaleTH: {
			subject: "คำขอเบิกจ่ายของคุณถูกปฏิเสธ",
			body: "เรียน {{.RecipientName}}\n\n" +
				"คำขอเบิกจ่าย \"{{.Title}}\" ({{.TotalTHB}} บาท) ถูกปฏิเสธ\n\n" +
				"เหตุผล: {{.Reason}}\n\n" +
				"คุณสามารถแก้ไขและส่งใหม่ได้ที่: {{.Link}}\n",
		},
	},
	KindPaid: {
		domain.LocaleEN: {
			subject: "Your reimbursement request has been paid",
			body: "Hello {{.RecipientName}},\n\n" +
				"Your reimbursement request \"{{.Title}}\" ({{.TotalTHB}} THB) has been marked paid.\n\n" +
				"View it here: {{.Link}}\n",
		},
		domain.LocaleTH: {
			subject: "คำขอเบิกจ่ายของคุณได้รับการจ่ายแล้ว",
			body: "เรียน {{.RecipientName}}\n\n" +
				"คำขอเบิกจ่าย \"{{.Title}}\" ({{.TotalTHB}} บาท) ได้ทำเครื่องหมายว่าจ่ายแล้ว\n\n" +
				"ดูรายละเอียดได้ที่: {{.Link}}\n",
		},
	},
}

// SMTPConfig configures the relay connection. User/Pass are optional: when both
// are set a PLAIN auth is attempted, otherwise the relay is used unauthenticated
// (as with a local mailpit/relay).
type SMTPConfig struct {
	Host string
	Port string
	From string
	User string
	Pass string
}

// Addr is the host:port the client dials.
func (c SMTPConfig) Addr() string { return c.Host + ":" + c.Port }

// SMTPSender sends plain-text mail through an SMTP relay using net/smtp.
type SMTPSender struct {
	cfg SMTPConfig
}

// NewSMTPSender builds a sender from cfg.
func NewSMTPSender(cfg SMTPConfig) *SMTPSender { return &SMTPSender{cfg: cfg} }

// Send delivers one plain-text UTF-8 message. It returns an error on failure so
// the caller can retry and log; the caller must never fail its own work on it.
func (s *SMTPSender) Send(_ context.Context, to, subject, body string) error {
	var auth smtp.Auth
	if s.cfg.User != "" && s.cfg.Pass != "" {
		auth = smtp.PlainAuth("", s.cfg.User, s.cfg.Pass, s.cfg.Host)
	}
	msg := buildRFC822(s.cfg.From, to, subject, body)
	if err := smtp.SendMail(s.cfg.Addr(), auth, s.cfg.From, []string{to}, msg); err != nil {
		return fmt.Errorf("notify: send mail: %w", err)
	}
	return nil
}

// buildRFC822 assembles a minimal UTF-8 plain-text message with CRLF line endings.
func buildRFC822(from, to, subject, body string) []byte {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n")
	b.WriteString("\r\n")
	b.WriteString(strings.ReplaceAll(body, "\n", "\r\n"))
	return []byte(b.String())
}
