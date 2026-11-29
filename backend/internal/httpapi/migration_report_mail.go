package httpapi

import (
	"context"
	"fmt"
	"html"
	"strings"
)

// SendMigrationReport sends a plain migration summary from the tenant's
// administrative sender. It deliberately contains no mailbox credentials.
func (h enterpriseHost) SendMigrationReport(ctx context.Context, tenantID, preferredUserID, to, subject, body string) error {
	fromEmail, fromName, _, err := h.server.noticeSenderFor(ctx, tenantID, preferredUserID)
	if err != nil {
		return err
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("migration report recipient is empty")
	}
	subject = strings.TrimSpace(subject)
	if subject == "" {
		subject = "Mailbox migration report"
	}
	textBody := strings.TrimSpace(body)
	htmlBody := `<!doctype html><html><body style="margin:0;background:#eef2f7;padding:28px 16px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif">` +
		`<div style="max-width:640px;margin:0 auto;background:#ffffff;border:1px solid #e4e9f1;border-radius:14px;padding:26px">` +
		`<h1 style="margin:0 0 14px;font-size:20px;color:#101828">` + html.EscapeString(subject) + `</h1>` +
		`<pre style="margin:0;white-space:pre-wrap;word-break:break-word;font:13px/1.6 ui-monospace,Menlo,Consolas,monospace;color:#344054">` + html.EscapeString(textBody) + `</pre>` +
		`</div></body></html>`
	messageID := fmt.Sprintf("<%s@%s>", newID("migreportmail"), h.server.cfg.MailDomain)
	item := map[string]any{
		"from":        map[string]any{"name": fromName, "email": fromEmail},
		"to":          []any{map[string]any{"name": "", "email": to}},
		"subject":     subject,
		"bodyText":    textBody,
		"bodyHtml":    htmlBody,
		"trustedHtml": true,
	}
	raw, err := buildMIMEMessage(item, messageID, nil)
	if err != nil {
		return err
	}
	return h.server.submitSMTPMessage(fromEmail, []string{to}, raw)
}
