from pathlib import Path

p = Path('public/app.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:120]!r}")
    s = s.replace(old, new)


rep('''    displayName: "All accounts",''',
    '''    displayName: t("ui.account-chrome.all-accounts"),''')
rep('''    status("Testing the new servers…");''',
    '''    status(t("ui.account-chrome.testing-new-servers"));''')
rep('''    cancelLabel: "Not now",''',
    '''    cancelLabel: t("ui.derived-data.not-now"),''')
rep('''        path: "Email attachments",''',
    '''        path: t("ui.alt8mail-office.email-attachments"),''')
s = s.replace('''expireDelegatedWindow(revoked || "Your primary Alt8Mail session ended. This delegated mailbox has been signed out.");''',
    '''expireDelegatedWindow(revoked || t("ui.auth-boot.delegated-session-ended"));''')
rep('''reject(new ApiFailure(0, "NETWORK", "Cannot reach the mail server. Check your connection."));''',
    '''reject(new ApiFailure(0, "NETWORK", t("ui.auth-boot.network-unreachable")));''')
rep('''reject(new ApiFailure(0, "TIMEOUT", "The upload timed out. Try again."));''',
    '''reject(new ApiFailure(0, "TIMEOUT", t("ui.auth-boot.upload-timed-out")));''')
rep('''    ? recipient ? `only ${recipient}` : t("ui.compose-manager.only-the-recipient-s-exact-email")
    : "anyone with the link";''',
    '''    ? recipient ? t("ui.compose-manager.only-recipient", { email: recipient }) : t("ui.compose-manager.only-the-recipient-s-exact-email")
    : t("ui.compose-manager.anyone-with-the-link");''')
rep('''    name: file.name || "Uploaded file",''',
    '''    name: file.name || t("ui.compose-manager.uploaded-file"),''')
rep('''        sentMessage: "Message sent",''',
    '''        sentMessage: t("ui.compose-manager.message-sent"),''')
rep('''      showToast(`Sending “${data.queued.subject}”`, t("ui.status-bar-quota-pending-sends.undo"), async () => {''',
    '''      showToast(t("ui.status-bar-quota-pending-sends.sending-subject", { subject: data.queued.subject }), t("ui.status-bar-quota-pending-sends.undo"), async () => {''')
s = s.replace('''kicker: "Next work slot"''', '''kicker: t("ui.alt8mail-intelligence-pre-send-spell-che.next-work-slot")''')
s = s.replace('''kicker: "Start of week"''', '''kicker: t("ui.alt8mail-intelligence-pre-send-spell-che.start-of-week")''')
rep('''  template: "Created from template",
  initial: "Initial document",
  editor: "Saved in the Office editor",
  restore: "Restored version"''',
    '''  template: t("ui.alt8mail-office.source-created-from-template"),
  initial: t("ui.alt8mail-office.source-initial-document"),
  editor: t("ui.alt8mail-office.source-saved-in-editor"),
  restore: t("ui.alt8mail-office.source-restored-version")''')
rep('''intro: "Create a blank Word document in this Cabinet folder."''',
    '''intro: t("ui.alt8mail-office.blank-word-intro")''')
rep('''intro: "Create a blank spreadsheet in this Cabinet folder."''',
    '''intro: t("ui.alt8mail-office.blank-excel-intro")''')
rep('''intro: "Create a blank presentation in this Cabinet folder."''',
    '''intro: t("ui.alt8mail-office.blank-powerpoint-intro")''')
rep('''? ` · ${reviewStatus === "approved" ? t("ui.alt8mail-office.approved") : t("ui.alt8mail-office.changes-requested")} by ${esc(version.reviewedBy || "a reviewer")}''',
    '''? esc(t("ui.alt8mail-office.reviewed-by", { status: reviewStatus === "approved" ? t("ui.alt8mail-office.approved") : t("ui.alt8mail-office.changes-requested"), reviewer: version.reviewedBy || t("ui.alt8mail-office.a-reviewer") })) + `''')
rep('''        sentMessage: "Invitations sent"''',
    '''        sentMessage: t("ui.calendar.invitations-sent")''')
rep('''const name = event.target.files?.[0]?.name || "No file selected";''',
    '''const name = event.target.files?.[0]?.name || t("ui.alt8mail-office.no-file-selected");''')
rep('''      detail: "The rolling 24-hour window resets automatically.",''',
    '''      detail: t("ui.status-bar-quota-pending-sends.rolling-window-note"),''')
rep('''const AI_TRIAGE_LABELS = {
  action: "Action", fyi: "FYI", newsletter: "Newsletter", spam_like: "Spam-like", needs_reply: "Needs reply"
};''',
    '''const AI_TRIAGE_LABELS = {
  action: t("ui.alt8mail-intelligence-pre-send-spell-che.triage-action"), fyi: t("ui.alt8mail-intelligence-pre-send-spell-che.triage-fyi"),
  newsletter: t("ui.alt8mail-intelligence-pre-send-spell-che.triage-newsletter"), spam_like: t("ui.alt8mail-intelligence-pre-send-spell-che.triage-spam-like"),
  needs_reply: t("ui.alt8mail-intelligence-pre-send-spell-che.triage-needs-reply")
};''')
rep('''const tool = action ? String(action.tool || "write action").replace(/_/g, " ") : "write action";''',
    '''const tool = action ? String(action.tool || t("ui.settings.write-action")).replace(/_/g, " ") : t("ui.settings.write-action");''')
rep('''options.push({ id: "__custom", name: "Current signature", preview: legacy.text || htmlToText(legacy.html) || t("ui.sending-identity-editor.saved-signature"), badge: "Custom" });''',
    '''options.push({ id: "__custom", name: t("ui.settings.current-signature"), preview: legacy.text || htmlToText(legacy.html) || t("ui.sending-identity-editor.saved-signature"), badge: t("ui.settings.custom-badge") });''')
rep('''options.push({ id: "", name: "No signature", preview: "Send from this identity without a signature.", badge: "" });''',
    '''options.push({ id: "", name: t("ui.settings.no-signature"), preview: t("ui.settings.no-signature-preview"), badge: "" });''')
rep('''setForwardingFieldError("Enter a valid forwarding address, like name@example.com.");''',
    '''setForwardingFieldError(t("ui.settings.invalid-forwarding-address"));''')
rep('''const RULE_OPERATORS = [["contains", "contains"], ["is", "is"], ["matches", "matches"], ["notcontains", "does not contain"], ["over", "is larger than"], ["under", "is smaller than"]];''',
    '''const RULE_OPERATORS = [["contains", t("ui.settings.operator-contains")], ["is", t("ui.settings.operator-is")], ["matches", t("ui.settings.operator-matches")], ["notcontains", t("ui.settings.operator-not-contains")], ["over", t("ui.settings.operator-over")], ["under", t("ui.settings.operator-under")]];''')
rep('''rule.enabled ? "Rule enabled" : "Rule disabled"''',
    '''rule.enabled ? t("ui.settings.rule-enabled") : t("ui.settings.rule-disabled")''')
rep('''saveSieve(state.sieve.rules.filter((item) => item.id !== id), state.sieve.vacation, "Rule deleted");''',
    '''saveSieve(state.sieve.rules.filter((item) => item.id !== id), state.sieve.vacation, t("ui.settings.rule-deleted"));''')
s = s.replace('''saveSieve(rules, state.sieve.vacation, "Rule order updated");''',
    '''saveSieve(rules, state.sieve.vacation, t("ui.settings.rule-order-updated"));''')
rep('''patchPreferences({ defaultPriority: state.defaultPriority }, "Default importance saved");''',
    '''patchPreferences({ defaultPriority: state.defaultPriority }, t("ui.settings.default-importance-saved"));''')
rep('''patchPreferences({ undoSendSeconds: state.undoSendSeconds }, "Undo send window saved");''',
    '''patchPreferences({ undoSendSeconds: state.undoSendSeconds }, t("ui.settings.undo-send-saved"));''')
rep('''patchPreferences({ dateFormat: target.value }, "Date format updated");''',
    '''patchPreferences({ dateFormat: target.value }, t("ui.settings.date-format-updated"));''')
rep('''patchPreferences({ weekStart: target.value }, "Calendar week updated");''',
    '''patchPreferences({ weekStart: target.value }, t("ui.settings.calendar-week-updated"));''')
rep('''patchPreferences({ timeZone: target.value }, "Time zone updated");''',
    '''patchPreferences({ timeZone: target.value }, t("ui.settings.time-zone-updated"));''')
rep('''patchPreferences({ defaultFrom: target.value }, "Default From identity saved");''',
    '''patchPreferences({ defaultFrom: target.value }, t("ui.settings.default-from-saved"));''')
rep('''patchPreferences({ composeMode: target.value }, "Compose format saved");''',
    '''patchPreferences({ composeMode: target.value }, t("ui.settings.compose-format-saved"));''')
rep('''patchPreferences({ composeWidth: target.value }, "Compose window size saved")''',
    '''patchPreferences({ composeWidth: target.value }, t("ui.settings.compose-size-saved"))''')
rep('''patchPreferences({ composePosition: target.value }, "Compose window position saved")''',
    '''patchPreferences({ composePosition: target.value }, t("ui.settings.compose-position-saved"))''')
rep('''target.value === "individual" ? "Individual message view saved" : "Conversation view saved"''',
    '''target.value === "individual" ? t("ui.settings.individual-view-saved") : t("ui.settings.conversation-view-saved")''')

p.write_text(s, encoding='utf-8')
print('batch9 ok')
