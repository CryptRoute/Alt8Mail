package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/licensing"
	"github.com/emersion/go-imap"
)

type recallRecipientResult struct {
	Email   string `json:"email"`
	Outcome string `json:"outcome"`
	Folder  string `json:"folder,omitempty"`
	WasRead bool   `json:"wasRead"`
	Detail  string `json:"detail,omitempty"`
}

// recallMessage implements cloud recall for messages sent to mailboxes inside
// the same organization. It is an Enterprise feature. Internal recipients are
// recalled; external recipients are reported and skipped rather than partially
// deleted outside the tenant.
func (s *Server) recallMessage(w http.ResponseWriter, r *http.Request) {
	sess := s.requireSessionFromContext(r)
	if sess.IsDelegated && !sess.DelegatedCanSend {
		writeError(w, http.StatusForbidden, "DELEGATED_RECALL", "This delegated session cannot recall messages")
		return
	}
	if !s.enterpriseEntitled(licensing.FeatureMailFlow) {
		writeError(w, http.StatusForbidden, "RECALL_ENTERPRISE_ONLY", "Message recall is available only to Alt8Mail Enterprise organizations")
		return
	}
	settings := s.mailFlowSettingsFor(r.Context(), sess.User.TenantID)
	if !settings.MessageRecall {
		writeError(w, http.StatusForbidden, "RECALL_DISABLED", "Message recall is disabled for this organization")
		return
	}
	var message map[string]any
	if err := s.withMailMetadataState(r.Context(), sess.User, func(state map[string]any) error {
		found := findMessageIn(state, r.PathValue("id"))
		if found == nil || stateString(found, "folder") != "sent" {
			return errors.New("only sent messages can be recalled")
		}
		message = deepCopyMap(found)
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, "RECALL_NOT_FOUND", err.Error())
		return
	}
	if stateString(message, "accountId") != "" {
		writeError(w, http.StatusUnprocessableEntity, "RECALL_EXTERNAL", "Recall is available only for messages sent from an Alt8Mail mailbox")
		return
	}
	if settings.RecallMaxAgeSeconds > 0 {
		if sentAt, ok := parseStateTime(stateString(message, "date")); ok && time.Since(sentAt) > time.Duration(settings.RecallMaxAgeSeconds)*time.Second {
			writeError(w, http.StatusUnprocessableEntity, "RECALL_EXPIRED", "This message is older than the organization's recall window")
			return
		}
	}
	messageID := strings.TrimSpace(stateString(message, "messageId"))
	if messageID == "" {
		writeError(w, http.StatusUnprocessableEntity, "RECALL_NO_MESSAGE_ID", "This message has no stable Message-ID to recall")
		return
	}
	from, _ := message["from"].(map[string]any)
	senderEmail := normalizeEmailValue(stateString(from, "email"))
	if senderEmail == "" {
		writeError(w, http.StatusUnprocessableEntity, "RECALL_NO_SENDER", "This message has no sender address to verify")
		return
	}
	recipients := recipientEmails(map[string]any{"to": message["to"], "cc": message["cc"], "bcc": message["bcc"]})
	recipients = uniqueRecallEmails(recipients)
	if len(recipients) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "RECALL_NO_RECIPIENTS", "This message has no recipients to recall")
		return
	}
	type target struct {
		email string
		user  userRecord
	}
	targets := make([]target, 0, len(recipients))
	results := make([]recallRecipientResult, 0, len(recipients))
	for _, email := range recipients {
		user, err := s.recallRecipientUser(r.Context(), sess.User.TenantID, email)
		if err != nil {
			results = append(results, recallRecipientResult{
				Email: email, Outcome: "external", Detail: "External recipients cannot be recalled",
			})
			continue
		}
		targets = append(targets, target{email: email, user: user})
	}
	if len(targets) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "RECALL_NO_LOCAL_RECIPIENTS", "This message has no internal recipients to recall")
		return
	}
	for _, target := range targets {
		result := s.recallFromMailbox(target.email, messageID, senderEmail, settings.RecallAllowRead)
		results = append(results, result)
		if settings.RecallAlerts && result.Outcome != "not_found" && result.Outcome != "read_protected" &&
			(settings.RecallAlertScope == "all" || result.WasRead) {
			s.createRecallNotification(r.Context(), sess.User, target.user, stateString(message, "subject"), result)
		}
	}
	status := "complete"
	recalledCount := 0
	for _, result := range results {
		if result.Outcome == "removed" || result.Outcome == "hidden" {
			recalledCount++
			continue
		}
		status = "partial"
	}
	payload, _ := json.Marshal(results)
	_, _ = s.store.DB.Exec(r.Context(), `
		INSERT INTO public.message_recalls (tenant_id, sender_user_id, outbox_id, message_id, subject, status, recipients)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, sess.User.TenantID, sess.User.ID, stateString(message, "id"), messageID,
		stateString(message, "subject"), status, payload)
	s.insertAudit(sess.User, "mail.recall", stateString(message, "subject"),
		"Recalled "+messageID+" for "+strconv.Itoa(recalledCount)+" recipient(s)", "", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": status, "recipients": results})
}

func uniqueRecallEmails(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func (s *Server) recallRecipientUser(ctx context.Context, tenantID, email string) (userRecord, error) {
	var user userRecord
	err := s.store.DB.QueryRow(ctx, `
		SELECT u.id::text, u.tenant_id::text, u.email::text, u.name, u.status
		FROM users u WHERE u.tenant_id=$1 AND lower(u.email::text)=lower($2) AND u.deleted_at IS NULL AND u.status='active'
	`, tenantID, email).Scan(&user.ID, &user.TenantID, &user.Email, &user.Name, &user.Status)
	if err == nil {
		return user, nil
	}
	// A send-to alias still resolves to the owning mailbox.
	err = s.store.DB.QueryRow(ctx, `
		SELECT u.id::text, u.tenant_id::text, u.email::text, u.name, u.status
		FROM user_aliases a JOIN users u ON u.id=a.user_id
		WHERE a.tenant_id=$1 AND lower(a.email::text)=lower($2) AND a.active
		  AND u.deleted_at IS NULL AND u.status='active'
	`, tenantID, email).Scan(&user.ID, &user.TenantID, &user.Email, &user.Name, &user.Status)
	if err == nil {
		return user, nil
	}
	return user, errors.New("recipient is not a local mailbox")
}

func (s *Server) recallFromMailbox(email, messageID, senderEmail string, allowRead bool) recallRecipientResult {
	result := recallRecipientResult{Email: email, Outcome: "not_found"}
	conn, err := s.dialLocalTarget(email)
	if err != nil {
		result.Outcome = "unavailable"
		result.Detail = truncate(err.Error(), 200)
		return result
	}
	defer conn.Logout()
	mailboxes := make(chan *imap.MailboxInfo, 32)
	done := make(chan error, 1)
	go func() { done <- conn.List("", "*", mailboxes) }()
	for mailbox := range mailboxes {
		if mailbox == nil || imapFlagPresent(mailbox.Attributes, imap.NoSelectAttr) {
			continue
		}
		if _, err := conn.Select(mailbox.Name, false); err != nil {
			continue
		}
		criteria := imap.NewSearchCriteria()
		criteria.Header = textproto.MIMEHeader{"Message-Id": []string{messageID}}
		uids, err := conn.UidSearch(criteria)
		if err != nil || len(uids) == 0 {
			continue
		}
		seqSet := new(imap.SeqSet)
		seqSet.AddNum(uids...)
		flagsCh := make(chan *imap.Message, len(uids))
		if err := conn.UidFetch(seqSet, []imap.FetchItem{imap.FetchFlags, imap.FetchEnvelope}, flagsCh); err != nil {
			continue
		}
		seen := false
		matched := false
		for message := range flagsCh {
			if message == nil || !recallEnvelopeFromMatches(message.Envelope, senderEmail) {
				continue
			}
			matched = true
			if imapFlagPresent(message.Flags, imap.SeenFlag) {
				seen = true
			}
		}
		if !matched {
			continue
		}
		result.Folder = mailbox.Name
		result.WasRead = seen
		if seen && !allowRead {
			result.Outcome = "read_protected"
			result.Detail = "The recipient has already read this message"
			return result
		}
		if err := conn.UidStore(seqSet, imap.FormatFlagsOp(imap.AddFlags, true), []interface{}{imap.DeletedFlag}, nil); err != nil {
			result.Outcome = "unavailable"
			result.Detail = truncate(err.Error(), 200)
			return result
		}
		// Expunge only when no other message in this mailbox is already marked
		// deleted; Expunge has no UID-scoped operation in this IMAP version.
		deletedCriteria := imap.NewSearchCriteria()
		deletedCriteria.WithFlags = []string{imap.DeletedFlag}
		deleted, _ := conn.UidSearch(deletedCriteria)
		if len(deleted) <= 1 {
			_ = conn.Expunge(nil)
			result.Outcome = "removed"
		} else {
			result.Outcome = "hidden"
			result.Detail = "Removed from the mailbox view; another deleted message prevented physical expunge"
		}
		return result
	}
	if err := <-done; err != nil {
		result.Outcome = "unavailable"
		result.Detail = truncate(err.Error(), 200)
	}
	return result
}

func recallEnvelopeFromMatches(envelope *imap.Envelope, senderEmail string) bool {
	if envelope == nil || strings.TrimSpace(senderEmail) == "" {
		return false
	}
	for _, address := range envelope.From {
		if address == nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(address.Address()), senderEmail) {
			return true
		}
	}
	return false
}

func imapFlagPresent(flags []string, wanted string) bool {
	for _, flag := range flags {
		if strings.EqualFold(flag, wanted) {
			return true
		}
	}
	return false
}

func (s *Server) createRecallNotification(ctx context.Context, sender userRecord, recipient userRecord, subject string, result recallRecipientResult) {
	title := "A message was recalled"
	body := sender.Name + " recalled \"" + subject + "\" before you read it."
	detail := "Recalled from " + result.Folder
	if result.WasRead {
		body = sender.Name + " recalled \"" + subject + "\" after you read it."
	}
	_, _ = s.store.DB.Exec(ctx, `
		INSERT INTO public.mail_notifications (id, tenant_id, user_id, kind, title, body, detail, actor_user_id, actor_name, actor_email)
		VALUES ($1,$2,$3,'recall',$4,$5,$6,$7,$8,$9)
	`, newID("recall"), recipient.TenantID, recipient.ID, title, body, detail,
		sender.ID, sender.Name, sender.Email)
}
