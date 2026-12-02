package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/CryptRoute/Alt8Mail/backend/internal/remotedomain"
	"github.com/jackc/pgx/v5"
)

type remoteDomainRecord struct {
	ID                      string `json:"id"`
	Name                    string `json:"name"`
	Pattern                 string `json:"pattern"`
	IsDefault               bool   `json:"isDefault"`
	ReplyType               string `json:"replyType"`
	AllowAutoReplies        bool   `json:"allowAutoReplies"`
	AllowAutoForwarding     bool   `json:"allowAutoForwarding"`
	AllowDeliveryReports    bool   `json:"allowDeliveryReports"`
	AllowNonDeliveryReports bool   `json:"allowNonDeliveryReports"`
	AllowMeetingForward     bool   `json:"allowMeetingForward"`
	RichText                string `json:"richText"`
	MIMECharset             string `json:"mimeCharset"`
	NonMIMECharset          string `json:"nonMimeCharset"`
	Priority                int    `json:"priority"`
	Notes                   string `json:"notes"`
	CreatedAt               string `json:"createdAt"`
	UpdatedAt               string `json:"updatedAt"`
}

type remoteDomainInput struct {
	Name                    *string `json:"name"`
	Pattern                 *string `json:"pattern"`
	ReplyType               *string `json:"replyType"`
	AllowAutoReplies        *bool   `json:"allowAutoReplies"`
	AllowAutoForwarding     *bool   `json:"allowAutoForwarding"`
	AllowDeliveryReports    *bool   `json:"allowDeliveryReports"`
	AllowNonDeliveryReports *bool   `json:"allowNonDeliveryReports"`
	AllowMeetingForward     *bool   `json:"allowMeetingForward"`
	RichText                *string `json:"richText"`
	MIMECharset             *string `json:"mimeCharset"`
	NonMIMECharset          *string `json:"nonMimeCharset"`
	Priority                *int    `json:"priority"`
	Notes                   *string `json:"notes"`
}

var remoteCharsetWhitelist = map[string]bool{
	"": true, "utf-8": true, "us-ascii": true, "iso-8859-1": true, "iso-8859-2": true,
	"iso-8859-5": true, "iso-8859-7": true, "iso-8859-8": true, "iso-8859-9": true,
	"iso-8859-15": true, "windows-1250": true, "windows-1251": true, "windows-1252": true,
	"windows-1256": true, "koi8-r": true, "shift_jis": true, "euc-jp": true,
	"gb18030": true, "big5": true, "euc-kr": true,
}

func validRemotePattern(pattern string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" {
		return false
	}
	if pattern == "*" {
		return true
	}
	if strings.HasPrefix(pattern, "*.") {
		return validMailDomain(strings.TrimPrefix(pattern, "*."))
	}
	return validMailDomain(pattern)
}

func validRemoteReplyType(value string) bool {
	return value == "none" || value == "external" || value == "internal"
}

func normalizeRemoteCharset(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func (s *Server) adminListRemoteDomains(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rules, err := s.remoteDomainRecords(r.Context(), sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "REMOTE_DOMAINS", "Could not load remote domains")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"remoteDomains": rules, "count": len(rules)})
}

func (s *Server) remoteDomainRecords(ctx context.Context, tenantID string) ([]remoteDomainRecord, error) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT id::text, name, pattern::text, is_default, reply_type, allow_auto_replies,
		       allow_auto_forwarding, allow_delivery_reports, allow_non_delivery_reports,
		       allow_meeting_forward, rich_text, mime_charset, non_mime_charset, priority, notes,
		       created_at, updated_at
		FROM public.remote_domains WHERE tenant_id=$1
		ORDER BY is_default DESC, priority, pattern
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []remoteDomainRecord{}
	for rows.Next() {
		var row remoteDomainRecord
		var created, updated any
		if rows.Scan(&row.ID, &row.Name, &row.Pattern, &row.IsDefault, &row.ReplyType,
			&row.AllowAutoReplies, &row.AllowAutoForwarding, &row.AllowDeliveryReports,
			&row.AllowNonDeliveryReports, &row.AllowMeetingForward, &row.RichText,
			&row.MIMECharset, &row.NonMIMECharset, &row.Priority, &row.Notes, &created, &updated) != nil {
			continue
		}
		if stamp, ok := created.(interface{ Format(string) string }); ok {
			row.CreatedAt = stamp.Format("2006-01-02T15:04:05Z07:00")
		}
		if stamp, ok := updated.(interface{ Format(string) string }); ok {
			row.UpdatedAt = stamp.Format("2006-01-02T15:04:05Z07:00")
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (s *Server) remoteRulesFor(ctx context.Context, tenantID string) []remotedomain.Rule {
	rows, err := s.store.DB.Query(ctx, `
		SELECT id::text, name, pattern::text, is_default, reply_type, allow_auto_replies,
		       allow_auto_forwarding, allow_delivery_reports, allow_non_delivery_reports,
		       allow_meeting_forward, rich_text, mime_charset, non_mime_charset, priority
		FROM public.remote_domains WHERE tenant_id=$1
		ORDER BY is_default DESC, priority, pattern
	`, tenantID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := []remotedomain.Rule{}
	for rows.Next() {
		var rule remotedomain.Rule
		if rows.Scan(&rule.ID, &rule.Name, &rule.Pattern, &rule.IsDefault, &rule.ReplyType,
			&rule.AllowAutoReplies, &rule.AllowAutoForwarding, &rule.AllowDeliveryReports,
			&rule.AllowNonDeliveryReports, &rule.AllowMeetingForward, &rule.RichText,
			&rule.MIMECharset, &rule.NonMIMECharset, &rule.Priority) == nil {
			result = append(result, rule)
		}
	}
	return result
}

func (s *Server) remotePolicyForRecipients(ctx context.Context, tenantID string, recipientDomains []string) remotedomain.Effective {
	return remotedomain.Merge(s.remoteRulesFor(ctx, tenantID), recipientDomains)
}

func (s *Server) adminCreateRemoteDomain(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body remoteDomainInput
	if err := decodeJSON(w, r, &body, 32*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	record, err := s.validateRemoteDomain(r.Context(), sess.ActiveTenantID, "", body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "REMOTE_DOMAIN", err.Error())
		return
	}
	var id string
	err = s.store.DB.QueryRow(r.Context(), `
		INSERT INTO public.remote_domains (tenant_id, name, pattern, reply_type, allow_auto_replies,
			allow_auto_forwarding, allow_delivery_reports, allow_non_delivery_reports,
			allow_meeting_forward, rich_text, mime_charset, non_mime_charset, priority, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id::text
	`, sess.ActiveTenantID, record.Name, record.Pattern, record.ReplyType, record.AllowAutoReplies,
		record.AllowAutoForwarding, record.AllowDeliveryReports, record.AllowNonDeliveryReports,
		record.AllowMeetingForward, record.RichText, record.MIMECharset, record.NonMIMECharset,
		record.Priority, record.Notes, sess.User.ID).Scan(&id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "REMOTE_DOMAIN_EXISTS", "That remote domain pattern already exists")
		} else {
			writeError(w, http.StatusInternalServerError, "REMOTE_DOMAIN", "Could not add remote domain")
		}
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.remote_domain_created", record.Pattern, "Added remote domain policy", map[string]any{
		"remoteDomainId": id, "pattern": record.Pattern, "replyType": record.ReplyType,
	})
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": id})
}

func (s *Server) adminUpdateRemoteDomain(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	id := r.PathValue("id")
	var isDefault bool
	if err := s.store.DB.QueryRow(r.Context(), `SELECT is_default FROM public.remote_domains WHERE id=$1 AND tenant_id=$2`, id, sess.ActiveTenantID).Scan(&isDefault); err != nil {
		writeError(w, http.StatusNotFound, "REMOTE_DOMAIN_NOT_FOUND", "Remote domain not found")
		return
	}
	if isDefault {
		writeError(w, http.StatusForbidden, "REMOTE_DOMAIN_DEFAULT", "The default remote domain policy cannot be edited")
		return
	}
	var body remoteDomainInput
	if err := decodeJSON(w, r, &body, 32*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	record, err := s.validateRemoteDomain(r.Context(), sess.ActiveTenantID, id, body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "REMOTE_DOMAIN", err.Error())
		return
	}
	_, err = s.store.DB.Exec(r.Context(), `
		UPDATE public.remote_domains SET name=$2, pattern=$3, reply_type=$4, allow_auto_replies=$5,
			allow_auto_forwarding=$6, allow_delivery_reports=$7, allow_non_delivery_reports=$8,
			allow_meeting_forward=$9, rich_text=$10, mime_charset=$11, non_mime_charset=$12,
			priority=$13, notes=$14, updated_at=now()
		WHERE id=$1 AND tenant_id=$15 AND NOT is_default
	`, id, record.Name, record.Pattern, record.ReplyType, record.AllowAutoReplies, record.AllowAutoForwarding,
		record.AllowDeliveryReports, record.AllowNonDeliveryReports, record.AllowMeetingForward,
		record.RichText, record.MIMECharset, record.NonMIMECharset, record.Priority, record.Notes, sess.ActiveTenantID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "REMOTE_DOMAIN_EXISTS", "That remote domain pattern already exists")
		} else {
			writeError(w, http.StatusInternalServerError, "REMOTE_DOMAIN", "Could not update remote domain")
		}
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.remote_domain_updated", record.Pattern, "Updated remote domain policy", map[string]any{
		"remoteDomainId": id, "pattern": record.Pattern, "replyType": record.ReplyType,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminDeleteRemoteDomain(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var pattern string
	var isDefault bool
	if err := s.store.DB.QueryRow(r.Context(), `SELECT pattern::text, is_default FROM public.remote_domains WHERE id=$1 AND tenant_id=$2`, r.PathValue("id"), sess.ActiveTenantID).Scan(&pattern, &isDefault); err != nil {
		writeError(w, http.StatusNotFound, "REMOTE_DOMAIN_NOT_FOUND", "Remote domain not found")
		return
	}
	if isDefault {
		writeError(w, http.StatusForbidden, "REMOTE_DOMAIN_DEFAULT", "The default remote domain policy cannot be deleted")
		return
	}
	_, _ = s.store.DB.Exec(r.Context(), `DELETE FROM public.remote_domains WHERE id=$1 AND tenant_id=$2`, r.PathValue("id"), sess.ActiveTenantID)
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.remote_domain_deleted", pattern, "Deleted remote domain policy", map[string]any{"pattern": pattern})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) validateRemoteDomain(ctx context.Context, tenantID, id string, body remoteDomainInput) (remoteDomainRecord, error) {
	record := remoteDomainRecord{
		ReplyType: "external", AllowAutoReplies: true, AllowAutoForwarding: true,
		AllowDeliveryReports: true, AllowNonDeliveryReports: true, RichText: "follow_user",
		Priority: 100, MIMECharset: "", NonMIMECharset: "",
	}
	if id != "" {
		_ = s.store.DB.QueryRow(ctx, `SELECT name, pattern::text, reply_type, allow_auto_replies,
			allow_auto_forwarding, allow_delivery_reports, allow_non_delivery_reports,
			allow_meeting_forward, rich_text, mime_charset, non_mime_charset, priority, notes
			FROM public.remote_domains WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(
			&record.Name, &record.Pattern, &record.ReplyType, &record.AllowAutoReplies,
			&record.AllowAutoForwarding, &record.AllowDeliveryReports, &record.AllowNonDeliveryReports,
			&record.AllowMeetingForward, &record.RichText, &record.MIMECharset, &record.NonMIMECharset,
			&record.Priority, &record.Notes)
	}
	if body.Name != nil {
		record.Name = strings.TrimSpace(*body.Name)
	}
	if body.Pattern != nil {
		record.Pattern = strings.ToLower(strings.TrimSpace(*body.Pattern))
	}
	if body.ReplyType != nil {
		record.ReplyType = strings.ToLower(strings.TrimSpace(*body.ReplyType))
	}
	if body.AllowAutoReplies != nil {
		record.AllowAutoReplies = *body.AllowAutoReplies
	}
	if body.AllowAutoForwarding != nil {
		record.AllowAutoForwarding = *body.AllowAutoForwarding
	}
	if body.AllowDeliveryReports != nil {
		record.AllowDeliveryReports = *body.AllowDeliveryReports
	}
	if body.AllowNonDeliveryReports != nil {
		record.AllowNonDeliveryReports = *body.AllowNonDeliveryReports
	}
	if body.AllowMeetingForward != nil {
		record.AllowMeetingForward = *body.AllowMeetingForward
	}
	if body.RichText != nil {
		record.RichText = strings.ToLower(strings.TrimSpace(*body.RichText))
	}
	if body.MIMECharset != nil {
		record.MIMECharset = normalizeRemoteCharset(*body.MIMECharset)
	}
	if body.NonMIMECharset != nil {
		record.NonMIMECharset = normalizeRemoteCharset(*body.NonMIMECharset)
	}
	if body.Priority != nil {
		record.Priority = *body.Priority
	}
	if body.Notes != nil {
		record.Notes = truncate(strings.TrimSpace(*body.Notes), 2000)
	}
	if record.Name == "" {
		return record, errors.New("Enter a name for the remote domain")
	}
	if len(record.Name) > 120 {
		return record, errors.New("Remote domain name must be 120 characters or fewer")
	}
	if record.Pattern == "*" {
		return record, errors.New("The wildcard remote domain is managed automatically")
	}
	if !validRemotePattern(record.Pattern) {
		return record, errors.New("Enter a domain or a wildcard such as *.partner.com")
	}
	if !validRemoteReplyType(record.ReplyType) {
		return record, errors.New("Choose a valid automatic reply type")
	}
	if record.RichText != "always" && record.RichText != "never" && record.RichText != "follow_user" {
		return record, errors.New("Choose a valid rich-text format")
	}
	if !remoteCharsetWhitelist[record.MIMECharset] || !remoteCharsetWhitelist[record.NonMIMECharset] {
		return record, errors.New("Choose a supported character set")
	}
	if record.Priority < 0 || record.Priority > 100000 {
		return record, errors.New("Priority must be between 0 and 100000")
	}
	return record, nil
}

type mailFlowSettings struct {
	PlusAddressing        bool   `json:"plusAddressing"`
	SendFromAliases       bool   `json:"sendFromAliases"`
	SMTPAuth              bool   `json:"smtpAuth"`
	ReplyAllProtection    bool   `json:"replyAllProtection"`
	ReplyAllMinRecipients int    `json:"replyAllMinRecipients"`
	ReplyAllMinMessages   int    `json:"replyAllMinMessages"`
	ReplyAllBlockHours    int    `json:"replyAllBlockHours"`
	MessageRecall         bool   `json:"messageRecall"`
	RecallAllowRead       bool   `json:"recallAllowRead"`
	RecallAlerts          bool   `json:"recallAlerts"`
	RecallAlertScope      string `json:"recallAlertScope"`
	RecallMaxAgeSeconds   int    `json:"recallMaxAgeSeconds"`
}

func defaultMailFlowSettings() mailFlowSettings {
	return mailFlowSettings{
		PlusAddressing: true, SendFromAliases: true, SMTPAuth: true,
		ReplyAllProtection: true, ReplyAllMinRecipients: 2500, ReplyAllMinMessages: 10,
		ReplyAllBlockHours: 6, MessageRecall: true, RecallAllowRead: true, RecallAlerts: true,
		RecallAlertScope: "all", RecallMaxAgeSeconds: 31536000,
	}
}

func (s *Server) mailFlowSettingsFor(ctx context.Context, tenantID string) mailFlowSettings {
	settings := defaultMailFlowSettings()
	_ = s.store.DB.QueryRow(ctx, `
		SELECT plus_addressing, send_from_aliases, smtp_auth, reply_all_protection,
		       reply_all_min_recipients, reply_all_min_messages, reply_all_block_hours,
		       message_recall, recall_allow_read, recall_alerts, recall_alert_scope,
		       recall_max_age_seconds
		FROM public.tenant_mail_flow_settings WHERE tenant_id=$1
	`, tenantID).Scan(&settings.PlusAddressing, &settings.SendFromAliases, &settings.SMTPAuth,
		&settings.ReplyAllProtection, &settings.ReplyAllMinRecipients, &settings.ReplyAllMinMessages,
		&settings.ReplyAllBlockHours, &settings.MessageRecall, &settings.RecallAllowRead,
		&settings.RecallAlerts, &settings.RecallAlertScope, &settings.RecallMaxAgeSeconds)
	return settings
}

func (s *Server) adminGetMailFlowSettings(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.mailFlowSettingsFor(r.Context(), sess.ActiveTenantID)})
}

func (s *Server) adminUpdateMailFlowSettings(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		PlusAddressing        *bool   `json:"plusAddressing"`
		SendFromAliases       *bool   `json:"sendFromAliases"`
		SMTPAuth              *bool   `json:"smtpAuth"`
		ReplyAllProtection    *bool   `json:"replyAllProtection"`
		ReplyAllMinRecipients *int    `json:"replyAllMinRecipients"`
		ReplyAllMinMessages   *int    `json:"replyAllMinMessages"`
		ReplyAllBlockHours    *int    `json:"replyAllBlockHours"`
		MessageRecall         *bool   `json:"messageRecall"`
		RecallAllowRead       *bool   `json:"recallAllowRead"`
		RecallAlerts          *bool   `json:"recallAlerts"`
		RecallAlertScope      *string `json:"recallAlertScope"`
		RecallMaxAgeSeconds   *int    `json:"recallMaxAgeSeconds"`
	}
	if err := decodeJSON(w, r, &body, 16*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	current := s.mailFlowSettingsFor(r.Context(), sess.ActiveTenantID)
	if body.PlusAddressing != nil {
		current.PlusAddressing = *body.PlusAddressing
	}
	if body.SendFromAliases != nil {
		current.SendFromAliases = *body.SendFromAliases
	}
	if body.SMTPAuth != nil {
		current.SMTPAuth = *body.SMTPAuth
	}
	if body.ReplyAllProtection != nil {
		current.ReplyAllProtection = *body.ReplyAllProtection
	}
	if body.ReplyAllMinRecipients != nil {
		current.ReplyAllMinRecipients = *body.ReplyAllMinRecipients
	}
	if body.ReplyAllMinMessages != nil {
		current.ReplyAllMinMessages = *body.ReplyAllMinMessages
	}
	if body.ReplyAllBlockHours != nil {
		current.ReplyAllBlockHours = *body.ReplyAllBlockHours
	}
	if body.MessageRecall != nil {
		current.MessageRecall = *body.MessageRecall
	}
	if body.RecallAllowRead != nil {
		current.RecallAllowRead = *body.RecallAllowRead
	}
	if body.RecallAlerts != nil {
		current.RecallAlerts = *body.RecallAlerts
	}
	if body.RecallAlertScope != nil {
		current.RecallAlertScope = strings.ToLower(strings.TrimSpace(*body.RecallAlertScope))
	}
	if body.RecallMaxAgeSeconds != nil {
		current.RecallMaxAgeSeconds = *body.RecallMaxAgeSeconds
	}
	if current.ReplyAllMinRecipients < 1000 || current.ReplyAllMinRecipients > 5000 {
		writeError(w, http.StatusBadRequest, "REPLY_ALL_RECIPIENTS", "Minimum recipients must be between 1000 and 5000")
		return
	}
	if current.ReplyAllMinMessages < 2 || current.ReplyAllMinMessages > 20 {
		writeError(w, http.StatusBadRequest, "REPLY_ALL_MESSAGES", "Minimum reply-alls must be between 2 and 20")
		return
	}
	if current.ReplyAllBlockHours < 1 || current.ReplyAllBlockHours > 24 {
		writeError(w, http.StatusBadRequest, "REPLY_ALL_BLOCK", "Block duration must be between 1 and 24 hours")
		return
	}
	if current.RecallAlertScope != "all" && current.RecallAlertScope != "read" {
		writeError(w, http.StatusBadRequest, "RECALL_SCOPE", "Recall alert scope must be all or read")
		return
	}
	if current.RecallMaxAgeSeconds < 0 || current.RecallMaxAgeSeconds > 31536000 {
		writeError(w, http.StatusBadRequest, "RECALL_AGE", "Recall age must be between 0 and 365 days")
		return
	}
	_, err := s.store.DB.Exec(r.Context(), `
		INSERT INTO public.tenant_mail_flow_settings (tenant_id, plus_addressing, send_from_aliases,
			smtp_auth, reply_all_protection, reply_all_min_recipients, reply_all_min_messages,
			reply_all_block_hours, message_recall, recall_allow_read, recall_alerts,
			recall_alert_scope, recall_max_age_seconds, updated_by, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,now())
		ON CONFLICT (tenant_id) DO UPDATE SET plus_addressing=excluded.plus_addressing,
			send_from_aliases=excluded.send_from_aliases, smtp_auth=excluded.smtp_auth,
			reply_all_protection=excluded.reply_all_protection,
			reply_all_min_recipients=excluded.reply_all_min_recipients,
			reply_all_min_messages=excluded.reply_all_min_messages,
			reply_all_block_hours=excluded.reply_all_block_hours,
			message_recall=excluded.message_recall, recall_allow_read=excluded.recall_allow_read,
			recall_alerts=excluded.recall_alerts, recall_alert_scope=excluded.recall_alert_scope,
			recall_max_age_seconds=excluded.recall_max_age_seconds, updated_by=excluded.updated_by,
			updated_at=now()
	`, sess.ActiveTenantID, current.PlusAddressing, current.SendFromAliases, current.SMTPAuth,
		current.ReplyAllProtection, current.ReplyAllMinRecipients, current.ReplyAllMinMessages,
		current.ReplyAllBlockHours, current.MessageRecall, current.RecallAllowRead, current.RecallAlerts,
		current.RecallAlertScope, current.RecallMaxAgeSeconds, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MAIL_FLOW_SETTINGS", "Could not save mail flow settings")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.mail_flow_updated", "Mail flow", "Updated organization mail-flow settings", map[string]any{
		"plusAddressing": current.PlusAddressing, "sendFromAliases": current.SendFromAliases,
		"smtpAuth": current.SMTPAuth, "replyAllProtection": current.ReplyAllProtection,
		"messageRecall": current.MessageRecall,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": current})
}

func (s *Server) adminDomainRelayConnectors(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, name, target_type, smart_host, port, tls_mode
		FROM mail_connectors
		WHERE tenant_id=$1 AND direction='outbound' AND enabled AND validation_state <> 'invalid'
		ORDER BY priority, lower(name)
	`, sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CONNECTORS", "Could not load relay connectors")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, targetType, host, tlsMode string
		var port int
		if rows.Scan(&id, &name, &targetType, &host, &port, &tlsMode) == nil {
			items = append(items, map[string]any{"id": id, "name": name, "targetType": targetType,
				"smartHost": host, "port": port, "tlsMode": tlsMode})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"connectors": items, "count": len(items)})
}

// recipientDomains returns the unique domains in a recipients array.
func recipientDomains(value any) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, raw := range value.([]any) {
		person, _ := raw.(map[string]any)
		email := strings.TrimSpace(stateString(person, "email"))
		if at := strings.LastIndex(email, "@"); at >= 0 {
			domain := strings.ToLower(email[at+1:])
			if domain != "" && !seen[domain] {
				seen[domain] = true
				result = append(result, domain)
			}
		}
	}
	return result
}

func parseRecallMaxAge(value string) int {
	days, _ := strconv.Atoi(value)
	if days < 0 {
		days = 0
	}
	if days > 365 {
		days = 365
	}
	return days * 86400
}

func (s *Server) tenantMailFlowSettings(ctx context.Context, tenantID string) (mailFlowSettings, error) {
	var settings mailFlowSettings
	err := s.store.DB.QueryRow(ctx, `SELECT plus_addressing, send_from_aliases, smtp_auth,
		reply_all_protection, reply_all_min_recipients, reply_all_min_messages, reply_all_block_hours,
		message_recall, recall_allow_read, recall_alerts, recall_alert_scope, recall_max_age_seconds
		FROM public.tenant_mail_flow_settings WHERE tenant_id=$1`, tenantID).Scan(
		&settings.PlusAddressing, &settings.SendFromAliases, &settings.SMTPAuth,
		&settings.ReplyAllProtection, &settings.ReplyAllMinRecipients, &settings.ReplyAllMinMessages,
		&settings.ReplyAllBlockHours, &settings.MessageRecall, &settings.RecallAllowRead,
		&settings.RecallAlerts, &settings.RecallAlertScope, &settings.RecallMaxAgeSeconds)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultMailFlowSettings(), nil
	}
	return settings, err
}
