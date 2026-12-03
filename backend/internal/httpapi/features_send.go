package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailcrypto"
)

type sendBody struct {
	DraftID             string   `json:"draftId"`
	AccountID           string   `json:"accountId"`
	FromEmail           string   `json:"fromEmail"`
	To                  any      `json:"to"`
	CC                  any      `json:"cc"`
	BCC                 any      `json:"bcc"`
	Subject             string   `json:"subject"`
	BodyText            *string  `json:"bodyText"`
	BodyHTML            *string  `json:"bodyHtml"`
	Body                *string  `json:"body"`
	Attachments         []any    `json:"attachments"`
	Mentions            []any    `json:"mentions"`
	Classification      string   `json:"classification"`
	ThreadID            string   `json:"threadId"`
	InReplyTo           *string  `json:"inReplyTo"`
	Priority            string   `json:"priority"`
	Receipt             *bool    `json:"receipt"`
	Delivery            *bool    `json:"delivery"`
	SaveCopy            *bool    `json:"saveCopy"`
	Encrypt             bool     `json:"encrypt"`
	Sign                bool     `json:"sign"`
	Protocol            string   `json:"protocol"`
	ClientEncrypted     bool     `json:"clientEncrypted"`
	ClientEncryptedMIME string   `json:"clientEncryptedMIME"`
	ScheduledFor        string   `json:"scheduledFor"`
	SendAt              string   `json:"sendAt"`
	HoldSeconds         *float64 `json:"holdSeconds"`
	ComposeKind         string   `json:"composeKind"`
	SourceMessageID     string   `json:"sourceMessageId"`
}

type outboxPatch struct {
	FromEmail      string  `json:"fromEmail"`
	To             any     `json:"to"`
	CC             any     `json:"cc"`
	BCC            any     `json:"bcc"`
	Subject        *string `json:"subject"`
	BodyText       *string `json:"bodyText"`
	BodyHTML       *string `json:"bodyHtml"`
	Body           *string `json:"body"`
	Attachments    []any   `json:"attachments"`
	Mentions       []any   `json:"mentions"`
	Classification string  `json:"classification"`
	Encrypt        *bool   `json:"encrypt"`
	Sign           *bool   `json:"sign"`
	Protocol       string  `json:"protocol"`
	SendAt         string  `json:"sendAt"`
	ScheduledFor   string  `json:"scheduledFor"`
}

type sendPreflightBody struct {
	AccountID string `json:"accountId"`
	FromEmail string `json:"fromEmail"`
}

// preflightSend lets the composer fail fast on an unverified sender domain,
// before local spell-checking can delay the user. The authoritative check
// still runs inside sendMessage; this handler deliberately does not queue,
// write drafts or mutate state.
func (s *Server) preflightSend(w http.ResponseWriter, r *http.Request) {
	sess := s.requireSessionFromContext(r)
	var body sendPreflightBody
	if !s.decodeBody(w, r, &body, 64*1024) {
		return
	}
	account, err := s.resolveMailAccount(r.Context(), sess.User.ID, body.AccountID)
	if err != nil {
		writeError(w, http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Mail account not found")
		return
	}
	fromEmail := strings.TrimSpace(body.FromEmail)
	if account.Kind == mailAccountKindExternal {
		if fromEmail == "" {
			fromEmail = account.Email
		}
		if !strings.EqualFold(fromEmail, account.Email) {
			writeError(w, http.StatusForbidden, "BAD_FROM", "Choose the connected account address as the From identity")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "fromEmail": fromEmail})
		return
	}
	if fromEmail == "" {
		fromEmail = sess.User.Email
	}
	var allowed bool
	if err := s.store.DB.QueryRow(r.Context(), `
		SELECT EXISTS(
			SELECT 1 FROM public.users
			WHERE id = $1 AND lower(email::text) = lower($2) AND status = 'active'
			UNION ALL
			SELECT 1 FROM public.user_aliases
			WHERE user_id = $1 AND lower(email::text) = lower($2) AND active = true AND can_send = true
		)
	`, sess.User.ID, fromEmail).Scan(&allowed); err != nil {
		writeError(w, http.StatusInternalServerError, "PREFLIGHT", "Could not validate the sender identity")
		return
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "BAD_FROM", "That From identity is not available for sending")
		return
	}
	if err := s.enforceSenderDomainDNS(r.Context(), sess.User.TenantID, fromEmail); err != nil {
		writeFromError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "fromEmail": fromEmail})
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request) {
	sess := s.requireSessionFromContext(r)
	var body sendBody
	if !s.decodeBody(w, r, &body, 32*1024*1024) {
		return
	}
	idempotencyKey := apiIdempotencyKey(r)
	if idempotencyKey != "" {
		principal := apiPrincipal{TenantID: sess.User.TenantID}
		if status, payload, found := apiIdempotencyLookup(r.Context(), s, principal, idempotencyKey, http.MethodPost, "/api/send"); found {
			writeJSON(w, status, payload)
			return
		}
	}
	accountScope := body.AccountID
	if normalizeMailAccountScope(accountScope) == mailAccountScopeAll {
		accountScope = ""
	}
	account, accountErr := s.resolveMailAccount(r.Context(), sess.User.ID, accountScope)
	if accountErr != nil {
		writeError(w, http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Mail account not found")
		return
	}
	if account.Kind == mailAccountKindExternal {
		policy := s.tenantPolicyFor(r.Context(), sess.User.TenantID)
		if !policy.Mail.ExternalAccounts || !policy.Mail.IMAPAccess {
			writeError(w, http.StatusForbidden, "ACCOUNT_POLICY", "Connected mail accounts are disabled for this organization")
			return
		}
		if account.Status != "active" {
			label := firstNonEmpty(account.DisplayName, account.Email)
			writeErrorParams(w, http.StatusConflict, "ACCOUNT_REAUTH", "Reconnect this mail account before sending", map[string]any{"account": label})
			return
		}
	}
	var response map[string]any
	draftMessageID := ""
	draftIDs := []string{}
	if body.DraftID != "" {
		draftIDs = append(draftIDs, body.DraftID)
	}
	err := s.withMailState(r.Context(), sess.User, draftIDs, false, func(state map[string]any) error {
		policy := s.tenantPolicyFor(r.Context(), sess.User.TenantID)
		flowSettings, flowErr := s.tenantMailFlowSettings(r.Context(), sess.User.TenantID)
		if flowErr != nil {
			return fail(http.StatusServiceUnavailable, "MAIL_FLOW_SETTINGS", "Organization mail-flow settings are temporarily unavailable")
		}
		fromEmail := body.FromEmail
		if fromEmail == "" {
			if account.Kind == mailAccountKindExternal {
				fromEmail = account.Email
			} else {
				fromEmail = stateString(stateMap(state, "user"), "email")
			}
		}
		var fromPerson map[string]any
		replyTo := ""
		if account.Kind == mailAccountKindExternal {
			if !strings.EqualFold(strings.TrimSpace(fromEmail), account.Email) {
				return fail(http.StatusForbidden, "BAD_FROM", "Choose the connected account address as the From identity")
			}
			fromPerson = map[string]any{
				"name": account.DisplayName, "email": account.Email,
				"initials": initialsFor(account.DisplayName, account.Email),
				"color":    account.Color, "kind": "connected",
			}
		} else {
			alias := aliasFor(state, fromEmail)
			if alias == nil || alias["canSend"] == false {
				return fail(http.StatusForbidden, "BAD_FROM", "That From identity is not available for sending")
			}
			if err := s.enforceSenderDomainDNS(r.Context(), sess.User.TenantID, stateString(alias, "email")); err != nil {
				return err
			}
			if !flowSettings.SendFromAliases && !strings.EqualFold(strings.TrimSpace(fromEmail), stateString(stateMap(state, "user"), "email")) {
				return fail(http.StatusForbidden, "ALIAS_SENDING_DISABLED", "Sending from aliases is disabled by organization mail-flow policy")
			}
			if allowed, _ := s.domainOutboundAllowed(r.Context(), sess.User.TenantID, fromEmail); !allowed {
				return fail(http.StatusForbidden, "OUTBOUND_DOMAIN_DISABLED", "Sending from this domain is disabled by its routing policy")
			}
			fromPerson = aliasPerson(alias)
			replyTo = s.identityReplyTo(r.Context(), sess.User.ID, fromEmail)
		}
		to, invalid := parseRecipients(body.To, state)
		if len(invalid) > 0 {
			return fail(http.StatusBadRequest, "BAD_RECIPIENT", "Check these recipients: "+strings.Join(invalid, ", "))
		}
		if len(to) == 0 {
			return fail(http.StatusBadRequest, "NO_RECIPIENT", "Add at least one recipient")
		}
		cc, invalidCC := parseRecipients(body.CC, state)
		bcc, invalidBCC := parseRecipients(body.BCC, state)
		if len(invalidCC)+len(invalidBCC) > 0 {
			return fail(http.StatusBadRequest, "BAD_RECIPIENT", "Check these recipients: "+strings.Join(append(invalidCC, invalidBCC...), ", "))
		}
		if len(to)+len(cc)+len(bcc) > 50 {
			return fail(http.StatusBadRequest, "TOO_MANY_RECIPIENTS", "A message can have at most 50 recipients")
		}
		allRecipients := append(append(append([]any{}, to...), cc...), bcc...)
		if err := s.enforcePlusAddressing(r.Context(), sess.User.TenantID, allRecipients, flowSettings.PlusAddressing); err != nil {
			return err
		}
		if at := strings.LastIndex(fromEmail, "@"); at >= 0 {
			if err := s.checkReplyAllStorm(r.Context(), sess.User.TenantID, fromEmail[at+1:], fromEmail, len(allRecipients), flowSettings); err != nil {
				return err
			}
		}
		subject := truncate(body.Subject, 500)
		bodyText := ""
		bodyHTML := ""
		if body.BodyText != nil {
			bodyText = truncate(*body.BodyText, 200_000)
		} else if body.Body != nil {
			bodyText = truncate(*body.Body, 200_000)
		}
		if body.BodyHTML != nil {
			bodyHTML = truncate(*body.BodyHTML, 4_000_000)
		}
		bodyHTML, bodyText = normalizeComposeBody(bodyHTML, bodyText)
		var draft map[string]any
		if body.DraftID != "" {
			draft = findMessageIn(state, body.DraftID)
			if draft == nil || stateString(draft, "folder") != "drafts" {
				return fail(http.StatusConflict, "DRAFT_MISSING", "This draft is no longer available")
			}
			draftMessageID = stateString(draft, "messageId")
		}
		if err := s.enforceOutboundPolicy(r.Context(), sess.User.TenantID, append(append(append([]any{}, to...), cc...), bcc...), nil, policy); err != nil {
			return err
		}
		protocol := normalizedEncryptionProtocol(policy.Encryption, body.Protocol)
		clientSide := body.ClientEncrypted || strings.TrimSpace(body.ClientEncryptedMIME) != ""
		if policy.Encryption.Mode == "client_side" && !clientSide {
			return fail(http.StatusForbidden, "ENCRYPTION_MODE", "Messages must be encrypted in the browser in client-side encryption mode")
		}
		if clientSide {
			if policy.Encryption.Mode != "client_side" {
				return fail(http.StatusForbidden, "ENCRYPTION_MODE", "Client-side encrypted sending is not enabled for this organization")
			}
			requestedProtocol := strings.ToLower(strings.TrimSpace(body.Protocol))
			if requestedProtocol == "" {
				requestedProtocol = "openpgp"
			}
			if requestedProtocol != "openpgp" && requestedProtocol != "smime" {
				return fail(http.StatusForbidden, "ENCRYPTION_MODE", "Client-side encryption uses OpenPGP or S/MIME")
			}
			if !encryptionAllowsProtocol(policy.Encryption, requestedProtocol) {
				return fail(http.StatusForbidden, "ENCRYPTION_DISABLED", "This encryption protocol is not enabled for this organization")
			}
			if account.Kind != mailAccountKindNative {
				return fail(http.StatusBadRequest, "ENCRYPTION_ACCOUNT", "Client-side encrypted sending is only available for native Alt8Mail mailboxes")
			}
			if len(body.Attachments) > 0 {
				return fail(http.StatusBadRequest, "ENCRYPTION_ATTACHMENT", "Client-side encrypted attachments are not supported yet")
			}
			if (body.BodyText != nil && strings.TrimSpace(*body.BodyText) != "") ||
				(body.Body != nil && strings.TrimSpace(*body.Body) != "") ||
				(body.BodyHTML != nil && strings.TrimSpace(*body.BodyHTML) != "") {
				return fail(http.StatusBadRequest, "ENCRYPTION_PLAINTEXT", "Client-side encrypted sends must not include a plaintext body")
			}
			clientMIME := strings.TrimSpace(body.ClientEncryptedMIME)
			if clientMIME == "" || len(clientMIME) > 24<<20 {
				return fail(http.StatusBadRequest, "ENCRYPTION_MIME", "The client-side ciphertext is missing or too large")
			}
			analysis, err := mailcrypto.Analyze([]byte(clientMIME))
			if err != nil || !analysis.Protection.Encrypted {
				return fail(http.StatusBadRequest, "ENCRYPTION_MIME", "The client-side ciphertext is not a protected MIME entity")
			}
			switch requestedProtocol {
			case "openpgp":
				if analysis.Protection.Protocol != mailcrypto.ProtocolOpenPGP ||
					analysis.Protection.Kind != mailcrypto.KindPGPMIMEEncrypted {
					return fail(http.StatusBadRequest, "ENCRYPTION_MIME", "The client-side ciphertext is not a valid OpenPGP/MIME entity")
				}
			case "smime":
				if analysis.Protection.Protocol != mailcrypto.ProtocolSMIME ||
					analysis.Protection.Kind != mailcrypto.KindSMIMEEnveloped {
					return fail(http.StatusBadRequest, "ENCRYPTION_MIME", "The client-side ciphertext is not a valid S/MIME enveloped entity")
				}
			}
			protocol = requestedProtocol
		}
		if !clientSide && (body.Encrypt || body.Sign) {
			if !encryptionAllowsProtocol(policy.Encryption, protocol) {
				return fail(http.StatusForbidden, "ENCRYPTION_DISABLED", "This encryption protocol is not enabled for this organization")
			}
			if account.Kind != mailAccountKindNative {
				return fail(http.StatusBadRequest, "ENCRYPTION_ACCOUNT", "Encrypted sending is only available for native Alt8Mail mailboxes")
			}
			if err := s.ensureEncryptionIdentity(r.Context(), sess.User, protocol); err != nil {
				return fail(http.StatusUnprocessableEntity, "ENCRYPTION_KEY", "Set up an encryption key or S/MIME certificate in Settings before sending protected mail")
			}
			if body.Encrypt {
				if err := s.ensureEncryptionIdentityFor(r.Context(), sess.User, protocol, mailcrypto.SMIMEUsageEncrypt); err != nil {
					return fail(http.StatusUnprocessableEntity, "ENCRYPTION_KEY", "The S/MIME identity cannot encrypt mail: "+err.Error())
				}
			}
			if body.Encrypt {
				emails := recipientEmailsFromPeople(to, cc, bcc)
				if _, err := s.recipientCryptoKeys(r.Context(), sess.User.ID, sess.User.TenantID, protocol, emails); err != nil {
					return failDetails(http.StatusUnprocessableEntity, "ENCRYPTION_RECIPIENT", err.Error(), map[string]any{"recipients": emails, "protocol": protocol})
				}
			}
		}
		outbound := s.outboundPayload(r.Context(), sess.User, state)
		recipientUnits := len(to) + len(cc) + len(bcc)
		if outboundCapReached(outbound, recipientUnits) {
			return failDetails(http.StatusTooManyRequests, "OUTBOUND_CAP",
				fmt.Sprintf("Daily outbound cap reached (%d/%d recipients). Try again after the window resets.",
					stateInt(outbound, "usedWithQueued")+int64(recipientUnits), stateInt(outbound, "limit")),
				map[string]any{"outbound": outbound})
		}
		now := time.Now().UTC()
		var scheduledAt time.Time
		rawSchedule := firstNonEmpty(body.ScheduledFor, body.SendAt)
		if rawSchedule != "" {
			parsed, err := time.Parse(time.RFC3339Nano, rawSchedule)
			if err != nil {
				return fail(http.StatusBadRequest, "SCHEDULE_INVALID", "Choose a valid date and time")
			}
			if !parsed.After(now.Add(5 * time.Second)) {
				return fail(http.StatusBadRequest, "SCHEDULE_INVALID", "Scheduled time must be at least a few seconds in the future")
			}
			if parsed.After(now.Add(366 * 24 * time.Hour)) {
				return fail(http.StatusBadRequest, "SCHEDULE_INVALID", "Scheduled time can be at most one year ahead")
			}
			scheduledAt = parsed
		}
		maxHold := policy.Mail.UndoSendSeconds
		if maxHold < 5 || maxHold > 60 {
			maxHold = 8
		}
		holdMs := int64(maxHold) * 1000
		if body.HoldSeconds != nil {
			requested := int64(*body.HoldSeconds * 1000)
			if requested >= 5000 && requested <= int64(maxHold)*1000 {
				holdMs = requested
			}
		}
		threadID := normalizeThreadID(body.ThreadID)
		if threadID == "" && draft != nil {
			threadID = normalizeThreadID(stateString(draft, "threadId"))
		}
		if threadID == "" {
			threadID = newThreadID()
		}
		inReplyTo := any(nil)
		if body.InReplyTo != nil {
			inReplyTo = truncate(*body.InReplyTo, 400)
		} else if draft != nil {
			inReplyTo = draft["inReplyTo"]
		}
		priority := body.Priority
		if priority != "low" && priority != "normal" && priority != "high" {
			if draft != nil && stateString(draft, "priority") != "" {
				priority = stateString(draft, "priority")
			} else {
				priority = "normal"
			}
		}
		receipt := body.Receipt != nil && *body.Receipt
		delivery := body.Delivery != nil && *body.Delivery
		saveCopy := body.SaveCopy == nil || *body.SaveCopy
		if draft != nil {
			if body.Receipt == nil && stateBool(draft, "receipt") {
				receipt = true
			}
			if body.Delivery == nil && stateBool(draft, "delivery") {
				delivery = true
			}
			if body.SaveCopy == nil && draft["saveCopy"] == false {
				saveCopy = false
			}
		}
		attachmentIDs := []string{}
		if body.Attachments == nil && draft != nil {
			attachmentIDs = attachmentIDsFromValue(draft["attachments"])
		} else {
			attachmentIDs = attachmentIDsFromValue(body.Attachments)
		}
		s.preloadAttachments(r.Context(), sess.User.ID, state, attachmentIDs)
		attachments := normalizeAttachments(state, body.Attachments)
		if body.Attachments == nil && draft != nil {
			attachments = normalizeAttachments(state, draft["attachments"])
		}
		if clientSide && len(attachments) > 0 {
			return fail(http.StatusBadRequest, "ENCRYPTION_ATTACHMENT", "Client-side encrypted attachments are not supported yet")
		}
		if err := s.enforceOutboundPolicy(r.Context(), sess.User.TenantID, append(append(append([]any{}, to...), cc...), bcc...), attachments, policy); err != nil {
			return err
		}
		selectedClassification := body.Classification
		if selectedClassification == "" && draft != nil {
			selectedClassification = stateString(draft, "classification")
		}
		if selectedClassification != "" && !validDLPClassification(selectedClassification) {
			return fail(http.StatusBadRequest, "CLASSIFICATION", "Choose a valid classification")
		}
		composeKind := body.ComposeKind
		if composeKind != "reply" && composeKind != "replyAll" && composeKind != "forward" {
			composeKind = ""
		}
		if composeKind == "" && draft != nil {
			composeKind = stateString(draft, "composeKind")
		}
		sourceMessageID := body.SourceMessageID
		if sourceMessageID == "" && draft != nil {
			sourceMessageID = stateString(draft, "sourceMessageId")
		}
		if blockedClass, blocked := s.forwardBlocked(r.Context(), sess.User, composeKind, sourceMessageID, policy); blocked {
			s.recordWorkspaceAudit(r.Context(), sess, "mail.forward_blocked", sourceMessageID,
				"Forwarding blocked by classification policy")
			return failDetails(http.StatusUnprocessableEntity, "DLP_PREVENT_FORWARD",
				"This message is classified "+blockedClass+" and cannot be forwarded by organization policy.",
				map[string]any{"classification": blockedClass})
		}
		classification, dlpWarnings, dlpMatches, dlpBlocked := evaluateOutboundDLP(policy, subject, bodyText, dlpAttachmentNames(attachments), selectedClassification)
		if dlpBlocked {
			return failDetails(http.StatusUnprocessableEntity, "DLP_BLOCKED",
				"This message is blocked by your organization's data protection policy.",
				map[string]any{"matches": dlpMatches, "warnings": dlpWarnings, "classification": classification})
		}
		// Watermarks and branding footers are plaintext transformations. In
		// client-side mode the browser already built and encrypted the MIME
		// body, so applying them here would leak policy text into outbox columns
		// without changing the encrypted message.
		if !clientSide && policy.Mail.WatermarkExternal && dlpClassificationRank(classification) >= dlpClassificationRank("Confidential") {
			stamp := classification + " · " + sess.User.Email + " · " + now.Format(time.RFC3339) + " · Alt8Mail"
			bodyText += "\n\n— " + stamp + " —"
			bodyHTML += textToHTML("— " + stamp + " —")
		}
		if !clientSide {
			bodyText, bodyHTML = applyBrandingFooter(policy, bodyText, bodyHTML)
		}
		sendAt := now.Add(time.Duration(holdMs) * time.Millisecond)
		if !scheduledAt.IsZero() {
			sendAt = scheduledAt
			holdMs = 0
		}
		item := map[string]any{
			"id": newID("send"), "draftId": body.DraftID, "accountId": account.ID, "from": fromPerson,
			"replyTo": replyTo,
			"to":      to, "cc": cc, "bcc": bcc, "subject": subject,
			"bodyText": bodyText, "bodyHtml": bodyHTML,
			"attachments": attachments, "mentions": sanitizeMentionInput(body.Mentions),
			"classification": classification, "dlpWarnings": dlpWarnings,
			"threadId": threadID, "inReplyTo": inReplyTo,
			"priority": priority, "receipt": receipt, "delivery": delivery, "saveCopy": saveCopy,
			"queuedAt": now.Format(time.RFC3339), "sendAt": sendAt.Format(time.RFC3339),
			"holdMs": holdMs, "scheduled": !scheduledAt.IsZero(),
			"ip": clientIP(r), "userAgent": sanitizeUserAgent(r.UserAgent()),
			"composeKind": composeKind, "sourceMessageId": truncate(sourceMessageID, 120),
		}
		if clientSide {
			item["cryptoEncrypt"] = true
			item["cryptoSigned"] = body.Sign
			item["cryptoProtocol"] = protocol
			item["cryptoClientSide"] = true
			item["clientMime"] = body.ClientEncryptedMIME
		} else if body.Encrypt || body.Sign {
			item["cryptoEncrypt"] = body.Encrypt
			item["cryptoSigned"] = body.Sign
			item["cryptoProtocol"] = protocol
		}
		if draft != nil {
			item["draftSnapshot"] = map[string]any{
				"toText": stateString(draft, "toText"), "ccText": stateString(draft, "ccText"),
				"bccText": stateString(draft, "bccText"), "createdAt": stateString(draft, "createdAt"),
				"auth": draft["auth"], "priority": stateString(draft, "priority"),
				"receipt": stateBool(draft, "receipt"), "delivery": stateBool(draft, "delivery"),
				"saveCopy": draft["saveCopy"], "classification": stateString(draft, "classification"),
			}
			removeMessage(state, body.DraftID)
		}
		state["outbox"] = append(stateSlice(state, "outbox"), item)
		auditDetail := fmt.Sprintf("Queued for %ds undo window · %d recipient · from %s · %s classification", holdMs/1000, len(to), fromEmail, classification)
		auditAction := "send.queued"
		if !scheduledAt.IsZero() {
			auditAction = "send.scheduled"
			auditDetail = fmt.Sprintf("Scheduled for %s · %d recipient · from %s", sendAt.Format(time.RFC3339), len(to), fromEmail)
		}
		appendStateAudit(state, auditAction, firstNonEmpty(subject, "(no subject)"), stateString(stateMap(state, "user"), "name"),
			auditDetail, clientIP(r), sanitizeUserAgent(r.UserAgent()))
		outbound = s.outboundPayload(r.Context(), sess.User, state)
		undoUntil := any(nil)
		if scheduledAt.IsZero() {
			undoUntil = sendAt.Format(time.RFC3339)
		}
		var scheduledFor any
		if !scheduledAt.IsZero() {
			scheduledFor = sendAt.Format(time.RFC3339)
		}
		response = map[string]any{
			"ok": true, "queued": publicOutboxItem(item), "outbound": outbound,
			"holdMs": holdMs, "scheduled": !scheduledAt.IsZero(),
			"scheduledFor": scheduledFor, "undoUntil": undoUntil,
		}
		return nil
	})
	if err != nil {
		writeFromError(w, err)
		return
	}
	if draftMessageID != "" && account.Kind == mailAccountKindNative {
		s.deleteIMAPDraft(sess.User, draftMessageID)
	}
	if response != nil {
		if queued, ok := response["queued"].(map[string]any); ok {
			recipients := []any{}
			for _, key := range []string{"to", "cc", "bcc"} {
				if list, ok := queued[key].([]any); ok {
					recipients = append(recipients, list...)
				}
			}
			s.maybeAutoAddExternalContacts(r.Context(), sess.User, recipients)
		}
	}
	if idempotencyKey != "" && response != nil {
		apiIdempotencyStore(r.Context(), s, apiPrincipal{TenantID: sess.User.TenantID}, idempotencyKey, http.MethodPost, "/api/send", http.StatusOK, response)
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) getOutbox(w http.ResponseWriter, r *http.Request) {
	sess := s.requireSessionFromContext(r)
	state, ok := s.loadStateWithOutbox(r.Context(), sess.User.ID)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STATE_UNAVAILABLE", "This mailbox is not initialized yet")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pending": statePendingSends(state), "outbound": s.outboundPayload(r.Context(), sess.User, state)})
}

func (s *Server) cancelSend(w http.ResponseWriter, r *http.Request) {
	sess := s.requireSessionFromContext(r)
	id := r.PathValue("id")
	var response map[string]any
	var restoredDraft map[string]any
	var attachmentRecords map[string]any
	err := s.withMailMetadataState(r.Context(), sess.User, func(state map[string]any) error {
		item := stateObjectByID(stateSlice(state, "outbox"), id)
		if item == nil {
			return fail(http.StatusConflict, "SEND_ALREADY_COMMITTED", "This message has already been sent and cannot be undone")
		}
		s.preloadAttachments(r.Context(), sess.User.ID, state, attachmentIDsFromValue(item["attachments"]))
		if stateString(item, "deliveryState") == "sending" {
			return fail(http.StatusConflict, "SEND_IN_PROGRESS", "This message is already being delivered and can no longer be cancelled")
		}
		sendAt, ok := parseStateTime(stateString(item, "sendAt"))
		if !ok || !time.Now().Before(sendAt) {
			return fail(http.StatusConflict, "SEND_ALREADY_COMMITTED", "The undo window has closed")
		}
		state["outbox"] = stateRemoveByID(stateSlice(state, "outbox"), id)
		// Client-side encrypted queued mail has no plaintext on the server to
		// restore. In client-side policy mode, do not turn a legacy plaintext
		// queued item back into a server-backed draft either. Cancelling stops
		// delivery but cannot reconstruct the draft.
		cancelWithoutDraft := stateBool(item, "cryptoClientSide") ||
			stateString(item, "clientMime") != "" ||
			s.tenantPolicyFor(r.Context(), sess.User.TenantID).Encryption.Mode == "client_side"
		if cancelWithoutDraft {
			appendStateAudit(state, "send.cancelled", firstNonEmpty(stateString(item, "subject"), "(no subject)"),
				stateString(stateMap(state, "user"), "name"),
				"Send cancelled; no server-side draft was stored",
				clientIP(r), sanitizeUserAgent(r.UserAgent()))
			response = map[string]any{
				"ok": true, "clientSide": true,
				"outbound": s.outboundPayload(r.Context(), sess.User, state),
			}
			return nil
		}
		draft := restoreDraft(state, item)
		restoredDraft = deepCopyMap(draft)
		attachmentRecords, _ = state["attachments"].(map[string]any)
		detail := "Send undone; restored to Drafts"
		if stateBool(item, "scheduled") {
			detail = "Scheduled send cancelled; restored to Drafts"
		}
		appendStateAudit(state, "send.cancelled", firstNonEmpty(stateString(item, "subject"), "(no subject)"),
			stateString(stateMap(state, "user"), "name"), detail, clientIP(r), sanitizeUserAgent(r.UserAgent()))
		response = map[string]any{"ok": true, "draft": publicStateMessage(state, draft), "outbound": s.outboundPayload(r.Context(), sess.User, state)}
		return nil
	})
	if err != nil {
		writeFromError(w, err)
		return
	}
	if restoredDraft != nil {
		account, accountErr := s.resolveMailAccount(r.Context(), sess.User.ID, stateString(restoredDraft, "accountId"))
		if accountErr == nil && account.Kind == mailAccountKindNative {
			s.persistDraftToIMAP(sess.User, restoredDraft, attachmentRecords)
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) patchOutbox(w http.ResponseWriter, r *http.Request) {
	sess := s.requireSessionFromContext(r)
	id := r.PathValue("id")
	var body outboxPatch
	if !s.decodeBody(w, r, &body, 12*1024*1024) {
		return
	}
	var response map[string]any
	err := s.withMailState(r.Context(), sess.User, nil, false, func(state map[string]any) error {
		item := stateObjectByID(stateSlice(state, "outbox"), id)
		if item == nil {
			return fail(http.StatusConflict, "SEND_ALREADY_COMMITTED", "This message has already been sent and cannot be changed")
		}
		if !stateBool(item, "scheduled") {
			return fail(http.StatusConflict, "NOT_SCHEDULED", "Only scheduled messages can be edited here")
		}
		if stateString(item, "deliveryState") == "sending" {
			return fail(http.StatusConflict, "SEND_IN_PROGRESS", "This message is already being delivered and can no longer be edited")
		}
		if sendAt, ok := parseStateTime(stateString(item, "sendAt")); !ok || !time.Now().Before(sendAt) {
			return fail(http.StatusConflict, "SEND_ALREADY_COMMITTED", "This message is already sending and can no longer be edited")
		}
		if stateString(item, "clientMime") != "" ||
			s.tenantPolicyFor(r.Context(), sess.User.TenantID).Encryption.Mode == "client_side" {
			return fail(http.StatusConflict, "ENCRYPTION_CLIENT_SIDE", "Queued mail cannot be edited in client-side encryption mode; cancel and compose again")
		}
		policy := s.tenantPolicyFor(r.Context(), sess.User.TenantID)
		changed := []string{}
		if body.FromEmail != "" {
			itemAccount, accountErr := s.resolveMailAccount(r.Context(), sess.User.ID, stateString(item, "accountId"))
			if accountErr != nil {
				itemAccount, _ = s.resolveMailAccount(r.Context(), sess.User.ID, "")
			}
			if itemAccount.Kind == mailAccountKindExternal {
				if !strings.EqualFold(strings.TrimSpace(body.FromEmail), itemAccount.Email) {
					return fail(http.StatusForbidden, "BAD_ALIAS", "Use the connected account address for this message")
				}
				item["from"] = map[string]any{
					"name": itemAccount.DisplayName, "email": itemAccount.Email,
					"initials": initialsFor(itemAccount.DisplayName, itemAccount.Email), "color": itemAccount.Color,
					"kind": "connected",
				}
			} else {
				alias := aliasFor(state, body.FromEmail)
				if alias == nil || alias["canSend"] == false {
					return fail(http.StatusForbidden, "BAD_ALIAS", "Choose one of your sendable identities")
				}
				item["from"] = aliasPerson(alias)
			}
			changed = append(changed, "from")
		}
		if body.To != nil {
			parsed, invalid := parseRecipients(body.To, state)
			if len(invalid) > 0 {
				return fail(http.StatusBadRequest, "BAD_RECIPIENT", "Check these recipients: "+strings.Join(invalid, ", "))
			}
			if len(parsed) == 0 {
				return fail(http.StatusBadRequest, "NO_RECIPIENTS", "Add at least one recipient")
			}
			item["to"] = parsed
			changed = append(changed, "recipients")
		}
		if body.CC != nil {
			parsed, invalid := parseRecipients(body.CC, state)
			if len(invalid) > 0 {
				return fail(http.StatusBadRequest, "BAD_RECIPIENT", "Check these recipients: "+strings.Join(invalid, ", "))
			}
			item["cc"] = parsed
			changed = append(changed, "cc")
		}
		if body.BCC != nil {
			parsed, invalid := parseRecipients(body.BCC, state)
			if len(invalid) > 0 {
				return fail(http.StatusBadRequest, "BAD_RECIPIENT", "Check these recipients: "+strings.Join(invalid, ", "))
			}
			item["bcc"] = parsed
			changed = append(changed, "bcc")
		}
		recipientCount := len(stateSlice(item, "to")) + len(stateSlice(item, "cc")) + len(stateSlice(item, "bcc"))
		if recipientCount == 0 {
			return fail(http.StatusBadRequest, "NO_RECIPIENTS", "Add at least one recipient")
		}
		if recipientCount > 50 {
			return fail(http.StatusBadRequest, "TOO_MANY_RECIPIENTS", "A message can have at most 50 recipients")
		}
		if body.Subject != nil {
			item["subject"] = truncate(*body.Subject, 500)
			changed = append(changed, "subject")
		}
		if body.BodyText != nil || body.BodyHTML != nil || body.Body != nil {
			text := stateString(item, "bodyText")
			htmlBody := stateString(item, "bodyHtml")
			if body.BodyText != nil {
				text = *body.BodyText
				htmlBody = ""
			} else if body.Body != nil {
				text = *body.Body
				htmlBody = ""
			}
			if body.BodyHTML != nil {
				htmlBody = *body.BodyHTML
				if body.BodyText == nil && body.Body == nil {
					text = ""
				}
			}
			htmlBody, text = normalizeComposeBody(htmlBody, text)
			text, htmlBody = applyBrandingFooter(policy, text, htmlBody)
			item["bodyText"] = truncate(text, 200_000)
			item["bodyHtml"] = truncate(htmlBody, 500_000)
			changed = append(changed, "body")
		}
		if body.Attachments != nil {
			s.preloadAttachments(r.Context(), sess.User.ID, state, attachmentIDsFromValue(body.Attachments))
			item["attachments"] = normalizeAttachments(state, body.Attachments)
			changed = append(changed, "attachments")
		}
		if body.Mentions != nil {
			item["mentions"] = sanitizeMentionInput(body.Mentions)
			changed = append(changed, "mentions")
		}
		if body.Classification != "" {
			if !validDLPClassification(body.Classification) {
				return fail(http.StatusBadRequest, "CLASSIFICATION", "Choose a valid classification")
			}
			item["classification"] = canonicalDLPClassification(body.Classification)
			changed = append(changed, "classification")
		}
		if body.Encrypt != nil || body.Sign != nil || body.Protocol != "" {
			encrypt := stateBool(item, "cryptoEncrypt")
			sign := stateBool(item, "cryptoSigned")
			if body.Encrypt != nil {
				encrypt = *body.Encrypt
			}
			if body.Sign != nil {
				sign = *body.Sign
			}
			protocol := normalizedEncryptionProtocol(policy.Encryption, firstNonEmpty(body.Protocol, stateString(item, "cryptoProtocol")))
			if encrypt || sign {
				if !encryptionAllowsProtocol(policy.Encryption, protocol) {
					return fail(http.StatusForbidden, "ENCRYPTION_DISABLED", "This encryption protocol is not enabled for this organization")
				}
				if err := s.ensureEncryptionIdentity(r.Context(), sess.User, protocol); err != nil {
					return fail(http.StatusUnprocessableEntity, "ENCRYPTION_KEY", "Set up an encryption key or S/MIME certificate in Settings before sending protected mail")
				}
				if encrypt {
					if err := s.ensureEncryptionIdentityFor(r.Context(), sess.User, protocol, mailcrypto.SMIMEUsageEncrypt); err != nil {
						return fail(http.StatusUnprocessableEntity, "ENCRYPTION_KEY", "The S/MIME identity cannot encrypt mail: "+err.Error())
					}
				}
				if encrypt {
					emails := recipientEmailsFromPeople(stateSlice(item, "to"), stateSlice(item, "cc"), stateSlice(item, "bcc"))
					if _, err := s.recipientCryptoKeys(r.Context(), sess.User.ID, sess.User.TenantID, protocol, emails); err != nil {
						return failDetails(http.StatusUnprocessableEntity, "ENCRYPTION_RECIPIENT", err.Error(), map[string]any{"recipients": emails, "protocol": protocol})
					}
				}
			}
			item["cryptoEncrypt"] = encrypt
			item["cryptoSigned"] = sign
			if encrypt || sign {
				item["cryptoProtocol"] = protocol
			}
			changed = append(changed, "encryption")
		}
		if body.SendAt != "" || body.ScheduledFor != "" {
			raw := firstNonEmpty(body.SendAt, body.ScheduledFor)
			parsed, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				return fail(http.StatusBadRequest, "SCHEDULE_INVALID", "Choose a valid date and time")
			}
			now := time.Now()
			if !parsed.After(now.Add(5 * time.Second)) {
				return fail(http.StatusBadRequest, "SCHEDULE_INVALID", "Scheduled time must be at least a few seconds in the future")
			}
			if parsed.After(now.Add(366 * 24 * time.Hour)) {
				return fail(http.StatusBadRequest, "SCHEDULE_INVALID", "Scheduled time can be at most one year ahead")
			}
			item["sendAt"] = parsed.Format(time.RFC3339)
			item["scheduled"] = true
			changed = append(changed, "schedule")
		}
		if len(changed) == 0 {
			return fail(http.StatusBadRequest, "NOTHING_TO_UPDATE", "No scheduled-message changes were provided")
		}
		classification, dlpWarnings, dlpMatches, dlpBlocked := evaluateOutboundDLP(
			policy, stateString(item, "subject"), stateString(item, "bodyText"),
			dlpAttachmentNames(stateSlice(item, "attachments")), stateString(item, "classification"),
		)
		if dlpBlocked {
			return failDetails(http.StatusUnprocessableEntity, "DLP_BLOCKED",
				"This message is blocked by your organization's data protection policy.",
				map[string]any{"matches": dlpMatches, "warnings": dlpWarnings, "classification": classification})
		}
		item["classification"] = classification
		item["dlpWarnings"] = dlpWarnings
		appendStateAudit(state, "send.rescheduled", firstNonEmpty(stateString(item, "subject"), "(no subject)"),
			stateString(stateMap(state, "user"), "name"),
			fmt.Sprintf("Scheduled message updated · %s · sends %s", strings.Join(changed, ", "), stateString(item, "sendAt")),
			clientIP(r), sanitizeUserAgent(r.UserAgent()))
		response = map[string]any{
			"ok": true, "item": publicOutboxItem(item), "changed": changed,
			"pending": statePendingSends(state), "outbound": s.outboundPayload(r.Context(), sess.User, state),
		}
		return nil
	})
	if err != nil {
		writeFromError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) sendNow(w http.ResponseWriter, r *http.Request) {
	sess := s.requireSessionFromContext(r)
	id := r.PathValue("id")
	state, ok := s.loadStateWithOutbox(r.Context(), sess.User.ID)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STATE_UNAVAILABLE", "This mailbox is not initialized yet")
		return
	}
	item := stateObjectByID(stateSlice(state, "outbox"), id)
	if item == nil {
		writeError(w, http.StatusConflict, "SEND_ALREADY_COMMITTED", "This message has already been sent")
		return
	}
	if !stateBool(item, "scheduled") {
		writeError(w, http.StatusConflict, "NOT_SCHEDULED", "This message is already in the undo-send window")
		return
	}
	originalSendAt := stateString(item, "sendAt")
	subject := firstNonEmpty(stateString(item, "subject"), "(no subject)")
	result, err := s.processOutboxItem(r.Context(), sess.User.ID, sess.User.TenantID, id, true)
	if err != nil {
		var failure *apiError
		if errors.As(err, &failure) {
			writeFromError(w, err)
			return
		}
		s.logger.Warn("send-now delivery failed", "user", sess.User.Email, "item", id, "err", err)
		writeError(w, http.StatusBadGateway, "SEND_DELIVERY_FAILED", "The message could not be delivered and remains queued for retry")
		return
	}
	if err := s.withState(sess.User.ID, sess.User.TenantID, func(current map[string]any) error {
		ensureStateCollections(current)
		appendStateAudit(current, "send.sent_now", subject, stateString(stateMap(current, "user"), "name"),
			"Scheduled send advanced to now · originally "+originalSendAt, clientIP(r), sanitizeUserAgent(r.UserAgent()))
		return nil
	}); err != nil {
		s.logger.Warn("send-now audit failed", "err", err)
	}
	current, _ := s.loadStateWithOutbox(r.Context(), sess.User.ID)
	response := map[string]any{
		"ok": true, "subject": subject, "sentMessageId": result["sentMessageId"],
		"pending": statePendingSends(current), "outbound": s.outboundPayload(r.Context(), sess.User, current),
	}
	writeJSON(w, http.StatusOK, response)
}

func restoreDraft(state map[string]any, item map[string]any) map[string]any {
	now := nowISO()
	snapshot, _ := item["draftSnapshot"].(map[string]any)
	draftID := stateString(item, "draftId")
	if draftID == "" {
		draftID = newID("draft")
	}
	from, _ := item["from"].(map[string]any)
	text := stateString(item, "bodyText")
	htmlBody, text := normalizeComposeBody(stateString(item, "bodyHtml"), text)
	attachments, _ := item["attachments"].([]any)
	if attachments == nil {
		attachments = []any{}
	}
	sizeBytes := int64(4*1024 + len(text))
	for _, raw := range attachments {
		file, _ := raw.(map[string]any)
		if file != nil {
			sizeBytes += stateInt(file, "sizeBytes")
		}
	}
	to := stateSlice(item, "to")
	cc := stateSlice(item, "cc")
	bcc := stateSlice(item, "bcc")
	draft := map[string]any{
		"id": draftID, "folder": "drafts", "draft": true,
		"accountId": stateString(item, "accountId"),
		"from":      from, "fromEmail": stateString(from, "email"),
		"to": to, "toText": firstNonEmpty(stateString(snapshot, "toText"), recipientText(to)),
		"cc": cc, "ccText": firstNonEmpty(stateString(snapshot, "ccText"), recipientText(cc)),
		"bcc": bcc, "bccText": firstNonEmpty(stateString(snapshot, "bccText"), recipientText(bcc)),
		"subject": stateString(item, "subject"), "snippet": snippet(firstNonEmpty(text, stateString(item, "subject"), "Draft")),
		"bodyText": text, "bodyHtml": htmlBody, "attachments": attachments,
		"mentions": stateSlice(item, "mentions"),
		"date":     now, "updatedAt": now, "createdAt": firstNonEmpty(stateString(snapshot, "createdAt"), now),
		"unread": false, "starred": false, "sizeBytes": sizeBytes,
		"threadId":  firstNonEmpty(normalizeThreadID(stateString(item, "threadId")), newThreadID()),
		"inReplyTo": item["inReplyTo"], "windowMode": "floating", "external": false,
		"priority": firstNonEmpty(stateString(item, "priority"), "normal"),
		"receipt":  stateBool(item, "receipt"), "delivery": stateBool(item, "delivery"),
		"saveCopy": item["saveCopy"] != false, "categories": []any{}, "classification": firstNonEmpty(stateString(item, "classification"), "Internal"),
		"messageId": fmt.Sprintf("<%s@a8m.test>", draftID),
		"viaApi":    true, "composeKind": stateString(item, "composeKind"),
		"sourceMessageId": stateString(item, "sourceMessageId"),
	}
	auth, _ := snapshot["auth"].(map[string]any)
	if auth == nil {
		auth = map[string]any{"spf": "pass", "dkim": "pass", "dmarc": "pass", "tls": "TLS 1.3", "ip": "127.0.0.1", "signer": "a8m.test", "firstContact": false, "warnings": []any{}}
	}
	draft["auth"] = auth
	if existing := findMessageIn(state, draftID); existing != nil && stateString(existing, "folder") == "drafts" {
		for key, value := range draft {
			existing[key] = value
		}
		// The restored draft now carries body and attachment fields, so it
		// must take the full persistence path instead of the metadata update.
		delete(existing, "_light")
		return existing
	}
	state["messages"] = append(stateMessages(state), draft)
	return draft
}

func recipientText(people []any) string {
	parts := []string{}
	for _, raw := range people {
		person, _ := raw.(map[string]any)
		if person != nil {
			parts = append(parts, stateString(person, "email"))
		}
	}
	return strings.Join(parts, ", ")
}

func commitQueued(state map[string]any, item map[string]any) string {
	itemID := stateString(item, "id")
	state["outbox"] = stateRemoveByID(stateSlice(state, "outbox"), itemID)
	now := nowISO()
	sentMessageID := ""
	if item["saveCopy"] != false {
		text := stateString(item, "bodyText")
		htmlBody, text := normalizeComposeBody(stateString(item, "bodyHtml"), text)
		attachments, _ := item["attachments"].([]any)
		if attachments == nil {
			attachments = []any{}
		}
		sizeBytes := int64(4*1024 + len(text))
		for _, raw := range attachments {
			file, _ := raw.(map[string]any)
			if file != nil {
				sizeBytes += stateInt(file, "sizeBytes")
			}
		}
		threadID := normalizeThreadID(stateString(item, "threadId"))
		if threadID == "" {
			threadID = newThreadID()
		}
		sent := map[string]any{
			"id": newID("msg"), "threadId": threadID, "folder": "sent",
			"from": item["from"], "to": item["to"], "cc": item["cc"], "bcc": item["bcc"],
			"subject": firstNonEmpty(stateString(item, "subject"), "(no subject)"),
			"snippet": snippet(firstNonEmpty(text, "(no body)")), "bodyHtml": htmlBody, "bodyText": text,
			"date": now, "unread": false, "starred": false, "draft": false,
			"attachments": attachments, "categories": []any{}, "classification": firstNonEmpty(stateString(item, "classification"), "Internal"), "external": false,
			"auth":  map[string]any{"spf": "pass", "dkim": "pass", "dmarc": "pass", "tls": "TLS 1.3", "ip": "127.0.0.1", "signer": "a8m.test", "firstContact": false, "warnings": []any{}},
			"event": nil, "sizeBytes": sizeBytes,
			"messageId": firstNonEmpty(stateString(item, "mimeMessageId"), fmt.Sprintf("<%s@a8m.test>", newID("sent"))),
			"inReplyTo": item["inReplyTo"], "priority": firstNonEmpty(stateString(item, "priority"), "normal"),
			"receipt": stateBool(item, "receipt"), "delivery": stateBool(item, "delivery"),
			"saveCopy": true, "viaApi": true, "windowMode": "floating",
		}
		if accountID := stateString(item, "accountId"); accountID != "" {
			sent["accountId"] = accountID
		}
		if stateString(item, "clientMime") != "" {
			// The browser-encrypted Sent copy has no local plaintext. Mark it so
			// the reader shows the encrypted banner instead of an empty message
			// while IMAP finishes appending and syncing the ciphertext.
			sent["crypto"] = map[string]any{
				"protocol": "openpgp", "encrypted": true,
				"signed": stateBool(item, "cryptoSigned"), "state": "encrypted",
			}
			sent["snippet"] = snippet(firstNonEmpty(stateString(item, "subject"), "(no subject)"))
			sent["sizeBytes"] = int64(len(stateString(item, "clientMime")) + 1024)
		}
		state["messages"] = append(stateMessages(state), sent)
		sentMessageID = stateString(sent, "id")
	}
	user := stateMap(state, "user")
	outbound := stateMap(user, "outbound")
	events, _ := outbound["events"].([]any)
	events = append(events, map[string]any{
		"at": now, "id": itemID, "messageId": sentMessageID,
		"recipients": outboxRecipientUnits(item),
	})
	outbound["events"] = events
	user["outbound"] = outbound
	from, _ := item["from"].(map[string]any)
	to := stateSlice(item, "to")
	appendStateAudit(state, "send.committed", firstNonEmpty(stateString(item, "subject"), "(no subject)"),
		stateString(user, "name"),
		fmt.Sprintf("Delivered to %s · alias %s", recipientText(to), stateString(from, "email")),
		stateString(item, "ip"), stateString(item, "userAgent"))
	return sentMessageID
}

func (s *Server) StartWorkers(ctx context.Context) {
	s.syncSeatPolicy(ctx)
	go s.licenseUsageWorker(ctx)
	s.startMigrationWorker(ctx)
	go s.startResourceApprovalMailWorker(ctx)
	s.StartAdminWorkers(ctx)
	s.startEnterpriseWorkers(ctx)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.dispatchDueSends(ctx)
			}
		}
	}()
	go func() {
		s.dispatchDueSends(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
				s.logger.Debug("outbox worker alive")
			}
		}
	}()
	go s.userImportRecoveryWorker(ctx)
	go s.orphanAttachmentSweepWorker(ctx)
	go s.webPushWorker(ctx)
	go s.reactionDispatchWorker(ctx)
	go s.reactionRuleWorker(ctx)
	go s.calendarInviteWorker(ctx)
	go s.taskReminderWorker(ctx)
	go s.webhookWorker(ctx)
	if s.mailSyncConfigured() {
		go func() {
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					s.processPendingExpunges(ctx)
				}
			}
		}()
		s.logger.Info("mail worker pool starting", "concurrency", s.cfg.MailWorkerConcurrency, "idle", s.cfg.IMAPIdle)
		s.startMailWorkerPool(ctx, s.cfg.MailWorkerConcurrency)
		go s.retentionWorker(ctx)
	}
}

func (s *Server) dispatchDueSends(ctx context.Context) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT id, user_id::text, tenant_id::text
		FROM outbox
		WHERE status='queued' AND send_at <= now()
		  AND delivery_state <> 'blocked'
		  AND (retry_at IS NULL OR retry_at <= now())
		ORDER BY send_at ASC
		LIMIT 200
	`)
	if err != nil {
		s.logger.Warn("outbox scan failed", "err", err)
		return
	}
	defer rows.Close()
	type dueItem struct{ id, userID, tenantID string }
	items := []dueItem{}
	for rows.Next() {
		var item dueItem
		if err := rows.Scan(&item.id, &item.userID, &item.tenantID); err == nil {
			items = append(items, item)
		}
	}
	for _, item := range items {
		result, err := s.processOutboxItem(ctx, item.userID, item.tenantID, item.id, false)
		if err != nil {
			var failure *apiError
			if errors.As(err, &failure) && failure.Code == "SEND_ALREADY_COMMITTED" {
				continue
			}
			s.logger.Warn("dispatch send", "user", item.userID, "item", item.id, "err", err)
			continue
		}
		s.logger.Info("outbound send committed", "user", item.userID, "item", item.id,
			"subject", result["subject"], "message", result["sentMessageId"])
	}
}

// forwardBlocked reports whether forwarding a source message is denied by the
// tenant's classification policy. It intentionally does not block replies.
func (s *Server) forwardBlocked(ctx context.Context, user userRecord, composeKind, sourceMessageID string, policy adminTenantPolicy) (string, bool) {
	if !policy.Mail.PreventForward || composeKind != "forward" || sourceMessageID == "" {
		return "", false
	}
	var sourceClassification string
	if err := s.store.DB.QueryRow(ctx, `
		SELECT classification FROM public.mail_messages
		WHERE id=$1 AND user_id=$2
	`, sourceMessageID, user.ID).Scan(&sourceClassification); err != nil {
		return "", false
	}
	canonical := canonicalDLPClassification(sourceClassification)
	if dlpClassificationRank(canonical) >= dlpClassificationRank("Confidential") {
		return canonical, true
	}
	return "", false
}

func (s *Server) enforceOutboundPolicy(ctx context.Context, tenantID string, recipients []any, attachments []any, policy adminTenantPolicy) error {
	if !policy.Mail.SMTPAccess {
		return fail(http.StatusForbidden, "MAIL_POLICY", "Outbound SMTP is disabled by your organization's mail policy")
	}
	domainSet := map[string]bool{}
	rows, err := s.store.DB.Query(ctx, `SELECT domain::text FROM mail_domains WHERE tenant_id = $1 AND status IN ('verified','manual')`, tenantID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var domain string
			if rows.Scan(&domain) == nil {
				domainSet[strings.ToLower(domain)] = true
			}
		}
	}
	if len(policy.Mail.AllowedExternalRecipients) > 0 {
		for _, raw := range recipients {
			recipient, _ := raw.(map[string]any)
			if recipient == nil {
				continue
			}
			email := strings.ToLower(stateString(recipient, "email"))
			_, domain := splitEmail(email)
			if domain == "" || domainSet[domain] {
				continue
			}
			allowed := false
			for _, rule := range policy.Mail.AllowedExternalRecipients {
				rule = strings.ToLower(strings.TrimSpace(rule))
				if rule == "" {
					continue
				}
				if strings.HasPrefix(rule, "*.") {
					if strings.HasSuffix(domain, rule[1:]) {
						allowed = true
						break
					}
				} else if rule == email || rule == domain {
					allowed = true
					break
				}
			}
			if !allowed {
				return fail(http.StatusForbidden, "MAIL_POLICY", "External recipient "+email+" is not permitted by the organization's mail policy")
			}
		}
	}
	blocked := map[string]bool{}
	for _, extension := range policy.Mail.BlockedExtensions {
		blocked[strings.ToLower(strings.TrimPrefix(strings.TrimSpace(extension), "."))] = true
	}
	var totalBytes int64
	for _, raw := range attachments {
		attachment, _ := raw.(map[string]any)
		if attachment == nil {
			continue
		}
		name := stateString(attachment, "name")
		totalBytes += stateInt(attachment, "sizeBytes")
		if dot := strings.LastIndex(name, "."); dot >= 0 && dot < len(name)-1 {
			extension := strings.ToLower(name[dot+1:])
			if blocked[extension] {
				return fail(http.StatusForbidden, "MAIL_POLICY", "Attachments ending in ."+extension+" are blocked by the organization's mail policy")
			}
		}
	}
	if policy.Mail.MaxAttachmentMB > 0 && totalBytes > int64(policy.Mail.MaxAttachmentMB)*1024*1024 {
		return fail(http.StatusForbidden, "MAIL_POLICY", fmt.Sprintf("Attachments exceed the organization's %d MB limit", policy.Mail.MaxAttachmentMB))
	}
	return nil
}
