package httpapi

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"
)

// resourceApprovalMail is one durable email queued inside the calendar
// transaction that created a pending resource booking. The worker below sends
// it only after that transaction commits, so a rolled-back booking never
// emails an approver.
type resourceApprovalMail struct {
	ID            string
	TenantID      string
	UserID        string
	EventID       string
	ResourceID    string
	ResourceName  string
	ActorID       string
	ToEmail       string
	ToName        string
	EventTitle    string
	StartsAt      *time.Time
	EndsAt        *time.Time
	Timezone      string
	OrganizerName string
	OrganizerMail string
}

func (s *Server) startResourceApprovalMailWorker(ctx context.Context) {
	s.deliverResourceApprovalMails(ctx)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.deliverResourceApprovalMails(ctx)
		}
	}
}

func (s *Server) deliverResourceApprovalMails(ctx context.Context) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT q.id, q.tenant_id::text, q.user_id::text, COALESCE(q.event_id,''),
		       COALESCE(q.resource_id,''), q.resource_name, COALESCE(q.actor_user_id::text,''),
		       u.email::text, u.name, COALESCE(e.title,'Calendar event'),
		       e.starts_at, e.ends_at, COALESCE(e.timezone,'UTC'),
		       COALESCE(e.organizer_name,''), COALESCE(e.organizer_email::text,'')
		FROM public.resource_approval_mail_queue q
		JOIN public.users u ON u.id=q.user_id
		JOIN public.calendar_event_resources er
		  ON er.event_id=q.event_id AND er.resource_id=q.resource_id AND er.status='pending'
		LEFT JOIN public.calendar_events e ON e.id=q.event_id
		WHERE q.sent_at IS NULL AND q.attempts < 3
		  AND (q.last_attempt_at IS NULL OR q.last_attempt_at < now() - interval '10 minutes')
		ORDER BY q.created_at
		LIMIT 20
	`)
	if err != nil {
		return
	}
	items := []resourceApprovalMail{}
	for rows.Next() {
		var item resourceApprovalMail
		if rows.Scan(&item.ID, &item.TenantID, &item.UserID, &item.EventID, &item.ResourceID,
			&item.ResourceName, &item.ActorID, &item.ToEmail, &item.ToName, &item.EventTitle,
			&item.StartsAt, &item.EndsAt, &item.Timezone, &item.OrganizerName, &item.OrganizerMail) == nil {
			items = append(items, item)
		}
	}
	rows.Close()
	for _, item := range items {
		s.deliverResourceApprovalMail(ctx, item)
	}
}

func (s *Server) deliverResourceApprovalMail(ctx context.Context, item resourceApprovalMail) {
	to := strings.TrimSpace(item.ToEmail)
	if to == "" || !calendarEmailPattern.MatchString(to) {
		s.resourceApprovalMailFailed(ctx, item.ID, "recipient email is unavailable")
		return
	}
	subject := "Approval needed: " + sanitizeMailText(item.ResourceName)
	when := resourceApprovalWhen(item.StartsAt, item.EndsAt, item.Timezone)
	organizer := firstNonEmpty(strings.TrimSpace(item.OrganizerName), strings.TrimSpace(item.OrganizerMail), "the organizer")
	loginURL := strings.TrimRight(s.cfg.PublicURL, "/") + "/"
	heading := "A room or resource booking needs your approval"
	intro := fmt.Sprintf("%s requested %s for %s.", organizer, firstNonEmpty(strings.TrimSpace(item.EventTitle), "a calendar event"), firstNonEmpty(when, "a calendar time"))
	textBody := fmt.Sprintf("A calendar booking needs your approval.\n\nResource: %s\nEvent: %s\nWhen: %s\nOrganizer: %s\n\nOpen the Alt8Mail calendar to approve or decline:\n%s\n",
		item.ResourceName, item.EventTitle, when, organizer, loginURL)
	htmlBody := `<!doctype html><html><body style="margin:0;background:#eef2f7;padding:28px 16px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif">` +
		`<div style="max-width:620px;margin:0 auto;background:#ffffff;border:1px solid #e4e9f1;border-radius:14px;padding:26px">` +
		`<div style="font-size:11px;letter-spacing:.12em;text-transform:uppercase;color:#667085">Resource approval</div>` +
		`<h1 style="margin:8px 0 0;font-size:21px;line-height:1.3;color:#101828">` + html.EscapeString(heading) + `</h1>` +
		`<p style="margin:14px 0 0;font-size:14px;line-height:1.65;color:#475467">` + html.EscapeString(intro) + `</p>` +
		`<table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="margin:20px 0 0;background:#f7f9fc;border:1px solid #e4e9f1;border-radius:10px"><tr><td style="padding:14px 16px;font-size:13px;line-height:1.8;color:#344054">` +
		`<b>Resource:</b> ` + html.EscapeString(item.ResourceName) + `<br><b>Event:</b> ` + html.EscapeString(item.EventTitle) +
		`<br><b>When:</b> ` + html.EscapeString(when) + `<br><b>Organizer:</b> ` + html.EscapeString(organizer) +
		`</td></tr></table>` +
		`<div style="margin:22px 0 0"><a href="` + html.EscapeString(loginURL) + `" style="display:inline-block;background:#2f6fed;color:#ffffff;text-decoration:none;font-size:14px;font-weight:700;padding:11px 20px;border-radius:8px">Open calendar</a></div>` +
		`</div></body></html>`
	fromEmail, fromName, _, err := s.noticeSenderFor(ctx, item.TenantID, item.ActorID)
	if err != nil {
		s.resourceApprovalMailFailed(ctx, item.ID, err.Error())
		return
	}
	messageID := fmt.Sprintf("<%s@%s>", newID("resmail"), s.cfg.MailDomain)
	raw, err := buildMIMEMessage(map[string]any{
		"from":        map[string]any{"name": fromName, "email": fromEmail},
		"to":          []any{map[string]any{"name": item.ToName, "email": to}},
		"subject":     subject,
		"bodyText":    textBody,
		"bodyHtml":    htmlBody,
		"trustedHtml": true,
	}, messageID, nil)
	if err == nil {
		err = s.submitSMTPMessage(fromEmail, []string{to}, raw)
	}
	if err != nil {
		s.resourceApprovalMailFailed(ctx, item.ID, err.Error())
		return
	}
	s.resourceApprovalMailSent(ctx, item.ID, "")
}

func (s *Server) resourceApprovalMailSent(ctx context.Context, id, note string) {
	_, _ = s.store.DB.Exec(ctx, `
		UPDATE public.resource_approval_mail_queue
		SET sent_at=now(), last_attempt_at=now(), last_error=$2
		WHERE id=$1
	`, id, truncate(note, 500))
}

func (s *Server) resourceApprovalMailFailed(ctx context.Context, id, message string) {
	message = truncate(message, 500)
	_, _ = s.store.DB.Exec(ctx, `
		UPDATE public.resource_approval_mail_queue
		SET attempts=attempts+1, last_attempt_at=now(), last_error=$2
		WHERE id=$1
	`, id, message)
	if message != "" {
		s.logger.Warn("resource approval email failed", "err", message, "queueId", id)
	}
}

func resourceApprovalWhen(starts, ends *time.Time, zone string) string {
	if starts == nil || starts.IsZero() {
		return ""
	}
	location, err := time.LoadLocation(strings.TrimSpace(zone))
	if err != nil || location == nil {
		location = time.UTC
	}
	value := starts.In(location).Format("Mon, Jan 2, 2006 15:04 MST")
	if ends != nil && !ends.IsZero() {
		value += " – " + ends.In(location).Format("15:04 MST")
	}
	return value
}
