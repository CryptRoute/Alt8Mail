package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"
)

const resendWindow = 24 * time.Hour

// resendMessage returns the original Sent message as a compose prefill. It
// never sends mail by itself: the browser opens a normal new compose window and
// the regular send path re-runs every authorization, DLP and recipient check.
func (s *Server) resendMessage(w http.ResponseWriter, r *http.Request) {
	sess := s.requireSessionFromContext(r)
	if sess.IsDelegated && !sess.DelegatedCanSend {
		writeError(w, http.StatusForbidden, "DELEGATED_RESEND", "This delegated session cannot resend messages")
		return
	}
	var payload map[string]any
	err := s.withMailState(r.Context(), sess.User, []string{r.PathValue("id")}, false, func(state map[string]any) error {
		message := findMessageIn(state, r.PathValue("id"))
		if message == nil || stateString(message, "folder") != "sent" {
			return errors.New("only sent messages can be resent")
		}
		next, code, detail := resendPayload(state, message, time.Now())
		if code != "" {
			return &resendFailure{code: code, detail: detail}
		}
		payload = next
		return nil
	})
	if err != nil {
		var failure *resendFailure
		if errors.As(err, &failure) {
			writeError(w, http.StatusUnprocessableEntity, failure.code, failure.detail)
			return
		}
		writeError(w, http.StatusNotFound, "RESEND_UNAVAILABLE", "This message cannot be reopened for resending")
		return
	}
	if fromEmail := stateString(payload, "fromEmail"); fromEmail != "" && !s.identitySendable(r.Context(), sess.User.ID, fromEmail) {
		delete(payload, "fromEmail")
	}
	s.insertAudit(sess.User, "mail.resend", stateString(payload, "subject"),
		"Reopened sent message "+stateString(payload, "id")+" in compose", "", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": payload})
}

type resendFailure struct {
	code   string
	detail string
}

func (e *resendFailure) Error() string { return e.detail }

func resendPayload(state, message map[string]any, now time.Time) (map[string]any, string, string) {
	if message == nil || stateString(message, "folder") != "sent" || stateBool(message, "draft") {
		return nil, "RESEND_UNAVAILABLE", "This message cannot be resent"
	}
	sentAt, ok := parseStateTime(stateString(message, "date"))
	if !ok {
		return nil, "RESEND_UNAVAILABLE", "This message has no valid sent time"
	}
	if now.Sub(sentAt) > resendWindow {
		return nil, "RESEND_EXPIRED", "This message is more than 24 hours old and can no longer be resent"
	}
	bodyText := stateString(message, "bodyText")
	bodyHTML, bodyText := normalizeComposeBody(stateString(message, "bodyHtml"), bodyText)
	crypto, _ := message["crypto"].(map[string]any)
	if stateBool(crypto, "encrypted") && strings.TrimSpace(bodyText) == "" && strings.TrimSpace(bodyHTML) == "" {
		return nil, "RESEND_ENCRYPTED", "This message was encrypted in the browser and cannot be reopened for resending"
	}
	to := stateSlice(message, "to")
	cc := stateSlice(message, "cc")
	bcc := stateSlice(message, "bcc")
	toText := recipientText(to)
	ccText := recipientText(cc)
	bccText := recipientText(bcc)
	if toText == "" && ccText == "" && bccText == "" {
		return nil, "RESEND_UNAVAILABLE", "This message has no recipients to prefill"
	}
	from, _ := message["from"].(map[string]any)
	attachments := []any{}
	known, _ := state["attachments"].(map[string]any)
	for _, raw := range stateSlice(message, "attachments") {
		file, _ := raw.(map[string]any)
		if file == nil {
			continue
		}
		if id := stateString(file, "id"); id != "" && known != nil {
			if _, exists := known[id]; !exists {
				continue
			}
		}
		attachments = append(attachments, publicAttachment(file))
	}
	return map[string]any{
		"id":             stateString(message, "id"),
		"fromEmail":      strings.ToLower(strings.TrimSpace(stateString(from, "email"))),
		"toText":         toText,
		"ccText":         ccText,
		"bccText":        bccText,
		"subject":        stateString(message, "subject"),
		"bodyText":       bodyText,
		"bodyHtml":       bodyHTML,
		"attachments":    attachments,
		"priority":       stateString(message, "priority"),
		"classification": stateString(message, "classification"),
		"receipt":        stateBool(message, "receipt"),
		"delivery":       stateBool(message, "delivery"),
		"sentAt":         stateString(message, "date"),
	}, "", ""
}
