from pathlib import Path

p = Path('public/app.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:120]!r}")
    s = s.replace(old, new)


def rep_all(old, new):
    global s
    if s.count(old) < 1:
        raise SystemExit(f"NOT FOUND: {old[:120]!r}")
    s = s.replace(old, new)


rep('''<span>${query ? t("mail.search.results") : `Recent ${esc(officeTypePlural(type))}`}</span><span>${total} match${total === 1 ? "" : "es"}</span>''',
    '''<span>${query ? t("mail.search.results") : esc(t("ui.alt8mail-office.recent-type", { type: officeTypePlural(type) }))}</span><span>${esc(tn("ui.alt8mail-office.match-count", total, { count: total }))}</span>''')
rep('''note.textContent = `Connected · expires ${formatRelativeTime(session.expiresAt)} · uploads open automatically.`;''',
    '''note.textContent = t("ui.alt8mail-office.upload-link-connected", { expires: formatRelativeTime(session.expiresAt) });''')
rep('''showToast(`${file.name} reached Cabinet, but only ${officeTypePlural(officeOpenType)} open in this editor`);''',
    '''showToast(t("ui.alt8mail-office.reached-cabinet-only-type", { name: file.name, type: officeTypePlural(officeOpenType) }));''')
rep('''showToast(`Opening ${file.name} from your phone`);''',
    '''showToast(t("ui.alt8mail-office.opening-from-phone", { name: file.name }));''')
rep('''subtitle.textContent = `Files from Cabinet, email and your phone that open in this ${meta.singular} editor.`;''',
    '''subtitle.textContent = t("ui.alt8mail-office.open-editor-subtitle", { type: meta.singular });''')
rep('''browseHint.textContent = `Choose a ${meta.singular} from this device`;''',
    '''browseHint.textContent = t("ui.alt8mail-office.choose-from-device", { type: meta.singular });''')
rep('''typeNote.textContent = `Only ${officeTypePlural(officeOpenType)} can open in this editor.`;''',
    '''typeNote.textContent = t("ui.alt8mail-office.only-type-opens", { type: officeTypePlural(officeOpenType) });''')
rep('''<strong>No ${esc(officeTypePlural(officeOpenType))} in Cabinet</strong>''',
    '''<strong>${esc(t("ui.alt8mail-office.no-type-in-cabinet", { type: officeTypePlural(officeOpenType) }))}</strong>''')
rep('''<strong>No email ${esc(officeTypePlural(officeOpenType))}</strong>''',
    '''<strong>${esc(t("ui.alt8mail-office.no-email-type", { type: officeTypePlural(officeOpenType) }))}</strong>''')
rep('''showToast(`Updated ${name} is larger than ${formatBytes(max)}; the message keeps the previous attachment`, null, null, { duration: 6000 });''',
    '''showToast(t("ui.alt8mail-office.updated-file-too-large", { name, limit: formatBytes(max) }), null, null, { duration: 6000 });''')
rep('''showToast(`Updated copy of ${current.name} saved to Cabinet`, t("ui.alt8mail-office.reply-with-file"), async () => {''',
    '''showToast(t("ui.alt8mail-office.updated-copy-saved", { name: current.name }), t("ui.alt8mail-office.reply-with-file"), async () => {''')
rep('''openCompose({ subject: `Updated ${current.name}`, bodyText: `Updated ${current.name} is attached.\\n\\n` });''',
    '''openCompose({ subject: t("ui.alt8mail-office.updated-file-subject", { name: current.name }), bodyText: t("ui.alt8mail-office.updated-file-body", { name: current.name }) + "\\n\\n" });''')
rep('''showToast(`The Office dock can hold ${OFFICE_DOCK_LIMIT} documents. Close one before creating another.`, null, null, { duration: 6000 });''',
    '''showToast(t("ui.alt8mail-office.dock-limit-create", { limit: OFFICE_DOCK_LIMIT }), null, null, { duration: 6000 });''')
rep('''folderNote.textContent = `Saving to ${folder ? folder.path : t("ui.files-storage.all-files")}.`;''',
    '''folderNote.textContent = t("ui.alt8mail-office.saving-to-folder", { folder: folder ? folder.path : t("ui.files-storage.all-files") });''')
rep('''meta.textContent = file ? `${file.name} · every editor save is kept as an immutable version.` : t("ui.alt8mail-office.every-editor-save-is-kept-as-an-immutable-versio");''',
    '''meta.textContent = file ? t("ui.alt8mail-office.file-version-note", { name: file.name }) : t("ui.alt8mail-office.every-editor-save-is-kept-as-an-immutable-versio");''')
rep('''<strong>Version ${esc(String(data.from?.version || ""))} → version ${esc(String(data.to?.version || ""))}</strong><span>${changed ? `${changed} changed line${changed === 1 ? "" : "s"}` : t("ui.alt8mail-office.no-text-differences")}''',
    '''<strong>${esc(t("ui.alt8mail-office.version-comparison", { from: String(data.from?.version || ""), to: String(data.to?.version || "") }))}</strong><span>${changed ? esc(tn("ui.alt8mail-office.changed-lines", changed, { count: changed })) : t("ui.alt8mail-office.no-text-differences")}''')
rep('''showToast(`Restored as version ${data.version}`);''',
    '''showToast(t("ui.alt8mail-office.restored-as-version", { version: data.version }));''')
rep('''showToast(file ? `PDF saved to Cabinet as ${file.name}` : t("ui.alt8mail-office.pdf-saved-to-cabinet"));''',
    '''showToast(file ? t("ui.alt8mail-office.pdf-saved-as", { name: file.name }) : t("ui.alt8mail-office.pdf-saved-to-cabinet"));''')
rep('''showToast(`${storageProvider(state.defaultStorage)?.name || t("ui.files-storage.storage")} is now the default`);''',
    '''showToast(t("ui.files-storage.provider-now-default", { provider: storageProvider(state.defaultStorage)?.name || t("ui.files-storage.storage") }));''')
rep('''<span>${provider.connected ? `Connected${provider.account ? ` as ${esc(provider.account)}` : ""}` : provider.configured ? t("ui.alt8mail-office.ready-to-connect") : t("ui.alt8mail-office.credentials-not-configured")}</span>''',
    '''<span>${provider.connected ? (provider.account ? esc(t("ui.alt8mail-office.connected-as-account", { account: provider.account })) : t("ui.alt8mail-office.connected")) : provider.configured ? t("ui.alt8mail-office.ready-to-connect") : t("ui.alt8mail-office.credentials-not-configured")}</span>''')
rep('''? `Configured${provider.source === "environment" ? " from the server environment" : ""}. Saving replaces the tenant configuration.`''',
    '''? t("ui.alt8mail-office.configured-source", { source: provider.source === "environment" ? t("ui.alt8mail-office.from-server-environment") : "" })''')
rep('''showToast(`${provider.name} credentials saved`);''',
    '''showToast(t("ui.alt8mail-office.credentials-saved", { provider: provider.name }));''')
rep('''message: `The ${provider.name} connector will stop working for this organization until credentials are configured again.`,''',
    '''message: t("ui.alt8mail-office.disconnect-connector-confirm", { provider: provider.name }),''')
rep('''<span>${provider.connected ? `Connected as ${esc(provider.account || state.user.email)}` : provider.configured ? esc(provider.description) : t("ui.alt8mail-office.credentials-are-not-configured-for-this-connecto")}</span>''',
    '''<span>${provider.connected ? esc(t("ui.alt8mail-office.connected-as-account", { account: provider.account || state.user.email })) : provider.configured ? esc(provider.description) : t("ui.alt8mail-office.credentials-are-not-configured-for-this-connecto")}</span>''')
rep('''message: `${file.name} will be removed from the Cabinet index.`''',
    '''message: t("ui.alt8mail-office.file-removed-from-index", { name: file.name })''')
rep('''const statusText = item.status === "done" ? `Done${elapsed ? ` · ${elapsed}` : ""}`''',
    '''const statusText = item.status === "done" ? `${t("ui.alt8mail-office.done")}${elapsed ? ` · ${elapsed}` : ""}`''')
rep('''item.status === "uploading" ? `Uploading${elapsed ? ` · ${elapsed}` : ""}`''',
    '''item.status === "uploading" ? `${t("ui.alt8mail-office.uploading")}${elapsed ? ` · ${elapsed}` : ""}`''')
rep('''<span>Expires ${esc(formatRelativeTime(session.expiresAt))}</span>''',
    '''<span>${esc(t("ui.alt8mail-office.expires-relative", { time: formatRelativeTime(session.expiresAt) }))}</span>''')
rep('''showToast(`Upload link extended by ${hours} hour${hours === 1 ? "" : "s"}`);''',
    '''showToast(tn("ui.alt8mail-office.upload-link-extended", hours, { count: hours }));''')
rep(''': query ? `No matches in ${allItems.length} scheduled message${allItems.length === 1 ? "" : "s"}` : t("ui.scheduled-outbox.no-messages-waiting");''',
    ''': query ? tn("ui.scheduled-outbox.no-matches-in-scheduled", allItems.length, { count: allItems.length }) : t("ui.scheduled-outbox.no-messages-waiting");''')
rep('''? `Next message leaves the outbox ${formatRelativeTime(next.sendAt)}. All times are shown in ${currentTimeZone().replace(/_/g, " ")}.`''',
    '''? t("ui.scheduled-outbox.next-leaves-with-zone", { when: formatRelativeTime(next.sendAt), zone: currentTimeZone().replace(/_/g, " ") })''')
rep(''': `Messages you schedule from compose appear here, held safely in the server outbox. Times use ${currentTimeZone().replace(/_/g, " ")}.`;''',
    ''': t("ui.scheduled-outbox.summary-with-zone", { zone: currentTimeZone().replace(/_/g, " ") });''')
rep('''<p>${query ? `No match for “${esc(state.query)}”. Clear the search to see all scheduled mail.` : t("ui.scheduled-outbox.write-a-message-choose-send-later-and-it-will-wa")}</p>''',
    '''<p>${query ? esc(t("ui.scheduled-outbox.no-match-for-query", { query: state.query })) : t("ui.scheduled-outbox.write-a-message-choose-send-later-and-it-will-wa")}</p>''')
rep('''<span>${attachments} attachment${attachments === 1 ? "" : "s"} stay attached to this message.</span>''',
    '''<span>${esc(tn("ui.scheduled-outbox.attachments-stay", attachments, { count: attachments }))}</span>''')
rep('''<span class="scheduled-stat-hint">${items.length - withFiles} text only</span>''',
    '''<span class="scheduled-stat-hint">${esc(tn("ui.scheduled-outbox.text-only-count", items.length - withFiles, { count: items.length - withFiles }))}</span>''')
rep('''showToast(`“${subject}” sent now`, t("ui.scheduled-outbox.view-sent"), () => {''',
    '''showToast(t("ui.scheduled-outbox.sent-now", { subject }), t("ui.scheduled-outbox.view-sent"), () => {''')
rep('''${calendar.shared ? ` · shared by ${esc(calendar.ownerName || calendar.ownerEmail)}` : ""}''',
    '''${calendar.shared ? esc(t("ui.calendar.shared-by-owner", { owner: calendar.ownerName || calendar.ownerEmail })) : ""}''')
rep('''${state.calendarSearch ? `Results for “${esc(state.calendarSearch)}”` : t("ui.calendar.upcoming-schedule")}''',
    '''${state.calendarSearch ? esc(t("ui.calendar.results-for-query", { query: state.calendarSearch })) : t("ui.calendar.upcoming-schedule")}''')
rep('''<span>${occurrences.length} event${occurrences.length === 1 ? "" : "s"}</span>''',
    '''<span>${esc(tn("ui.calendar.event-count", occurrences.length, { count: occurrences.length }))}</span>''')
rep('''? `${state.eventAttendees.length} attendee${state.eventAttendees.length === 1 ? "" : "s"} will be invited.`''',
    '''? tn("ui.calendar.attendees-will-be-invited", state.eventAttendees.length, { count: state.eventAttendees.length })''')
rep('''<span>${guests.length} guest${guests.length === 1 ? "" : "s"} · sequence ${sequence}${delegated ? ` · sent by ${esc(event.senderName || event.senderEmail)}` : ""}</span>''',
    '''<span>${esc(tn("ui.calendar.guest-sequence-summary", guests.length, { count: guests.length, sequence, delegated: delegated ? t("ui.calendar.sent-by-suffix", { name: event.senderName || event.senderEmail }) : "" }))}</span>''')
rep('''data-event-resend>Resend to ${awaiting.length} waiting</button>''',
    '''data-event-resend>${esc(tn("ui.calendar.resend-to-waiting", awaiting.length, { count: awaiting.length }))}</button>''')
rep('''<span>${proposals.length} waiting for your decision</span>''',
    '''<span>${esc(tn("ui.calendar.proposals-waiting", proposals.length, { count: proposals.length }))}</span>''')
rep('''<small>Replied ${esc(formatRelativeTime(guest.respondedAt))}</small>''',
    '''<small>${esc(t("ui.calendar.replied-relative", { time: formatRelativeTime(guest.respondedAt) }))}</small>''')
rep('''showToast(data.resent ? `Invitation resent to ${data.resent} guest${data.resent === 1 ? "" : "s"}` : t("ui.calendar.everyone-has-already-responded"));''',
    '''showToast(data.resent ? tn("ui.calendar.invitation-resent-to-guests", data.resent, { count: data.resent }) : t("ui.calendar.everyone-has-already-responded"));''')
rep('''showToast(`${data.resource?.name || name} is now available in your events`);''',
    '''showToast(t("ui.calendar.resource-now-available", { resource: data.resource?.name || name }));''')
rep('''<p>Add major public holidays for any of ${state.holidayCountries?.length || "190+"} countries. Weekends and public holidays help you plan meetings realistically.</p>''',
    '''<p>${esc(t("ui.calendar.holidays-description", { count: state.holidayCountries?.length || "190+" }))}</p>''')
rep('''showToast(`${data.imported || 0} events imported`);''',
    '''showToast(tn("ui.calendar.events-imported", data.imported || 0, { count: data.imported || 0 }));''')
rep('''showToast(`${added} holiday calendar${added === 1 ? "" : "s"} added`);''',
    '''showToast(tn("ui.calendar.holiday-calendars-added", added, { count: added }));''')
rep('''? `Shared by ${calendar.ownerName || calendar.ownerEmail || "the owner"}`''',
    '''? t("ui.calendar.shared-by-owner-generic", { owner: calendar.ownerName || calendar.ownerEmail || t("ui.calendar.the-owner") })''')
rep('''message: `“${event.title}” repeats. Moving it to ${formatDateOnly(date)} shifts the entire recurring series.`''',
    '''message: t("ui.calendar.move-series-confirm", { title: event.title, date: formatDateOnly(date) })''')
rep('''showToast(`Event moved to ${formatDateOnly(date)}`);''',
    '''showToast(t("ui.calendar.event-moved-to", { date: formatDateOnly(date) }));''')
rep('''`<div class="move-empty">No folder matches “${esc(state.moveSearch)}”.</div>`''',
    '''`<div class="move-empty">${esc(t("ui.move-menu.no-folder-matches", { query: state.moveSearch }))}</div>`''')
rep('''if (always) showToast(`Future mail from this sender will go to ${folder.label}`);''',
    '''if (always) showToast(t("ui.reader.future-mail-goes-to", { folder: folder.label }));''')
rep('''title: `New message from ${sender}`,''',
    '''title: t("ui.navigation-chrome.new-message-from", { sender }),''')
rep(''': `Starts ${formatRelativeTime(start)}`,''',
    ''': t("ui.navigation-chrome.starts-relative", { time: formatRelativeTime(start) }),''')
rep('''body: `${quotaPercent.toFixed(0)}% of your quota is in use`,''',
    '''body: t("ui.navigation-chrome.quota-percent-in-use", { percent: quotaPercent.toFixed(0) }),''')
rep('''body: `${state.outbound.usedWithQueued || 0} of ${state.outbound.limit} messages used`,''',
    '''body: t("ui.navigation-chrome.messages-used", { used: state.outbound.usedWithQueued || 0, limit: state.outbound.limit }),''')
rep('''notifySubtitle.textContent = unread ? `${unread} unread notification${unread === 1 ? "" : "s"}` : t("ui.navigation-chrome.you-re-all-caught-up");''',
    '''notifySubtitle.textContent = unread ? tn("ui.navigation-chrome.unread-notification-count", unread, { count: unread }) : t("ui.navigation-chrome.you-re-all-caught-up");''')
rep('''? `These keys are assigned more than once: ${duplicates.map((value) => value.toUpperCase()).join(", ")}. Only the first action will run.`''',
    '''? t("ui.settings.duplicate-keys", { keys: duplicates.map((value) => value.toUpperCase()).join(", ") })''')
rep('''showToast(`Triaged ${data.count || 0} message${data.count === 1 ? "" : "s"}`);''',
    '''showToast(tn("ui.derived-data.triaged-messages", data.count || 0, { count: data.count || 0 }));''')
rep('''<span>${esc(data.email)} · ${Number(counts.total || 0)} message${Number(counts.total || 0) === 1 ? "" : "s"} · ${Number(counts.unread || 0)} unread · last seen ${esc(formatListWhen(data.lastSeen))}</span>''',
    '''<span>${esc(t("ui.settings.teammate-activity", { email: data.email, messages: tn("ui.settings.message-count", counts.total || 0, { count: Number(counts.total || 0) }), unread: Number(counts.unread || 0), lastSeen: formatListWhen(data.lastSeen) }))}</span>''')
rep('''`<li class="command-palette-empty">No commands match “${esc(value)}”.</li>`''',
    '''`<li class="command-palette-empty">${esc(t("ui.command-palette.no-commands-match", { query: value }))}</li>`''')
rep('''<span class="auto-reply-window">Active ${esc(start)} → ${esc(end)}</span>''',
    '''<span class="auto-reply-window">${esc(t("ui.settings.auto-reply-active-window", { start, end }))}</span>''')
rep('''<span>${esc((connection.scopes || []).join(" · "))} · ${connection.activeTokens || 0} active token${connection.activeTokens === 1 ? "" : "s"} · ${esc(formatListWhen(connection.createdAt))}</span>''',
    '''<span>${esc((connection.scopes || []).join(" · "))} · ${esc(tn("ui.settings.active-token-count", connection.activeTokens || 0, { count: connection.activeTokens || 0 }))} · ${esc(formatListWhen(connection.createdAt))}</span>''')
rep('''message: `Approve this ${tool}? The AI app will act on your behalf.`''',
    '''message: t("ui.settings.approve-this-tool", { tool })''')
rep('''? `${passkeys.length} registered · ready to use`''',
    '''? t("ui.settings.passkeys-registered", { count: passkeys.length })''')
rep('''<span>Added ${esc(formatDateOnly(passkey.createdAt))}${passkey.lastUsedAt ? ` · Last used ${esc(formatDateOnly(passkey.lastUsedAt))}` : t("ui.settings.not-used-yet")}</span>''',
    '''<span>${esc(t("ui.settings.passkey-added", { date: formatDateOnly(passkey.createdAt) }))}${passkey.lastUsedAt ? esc(t("ui.settings.passkey-last-used", { date: formatDateOnly(passkey.lastUsedAt) })) : t("ui.settings.not-used-yet")}</span>''')
rep('''`<span class="security-method"><svg class="icon" aria-hidden="true"><use href="#i-key"/></svg>${factor.recoveryCodesRemaining || 0} recovery code${factor.recoveryCodesRemaining === 1 ? "" : "s"}</span>`''',
    '''`<span class="security-method"><svg class="icon" aria-hidden="true"><use href="#i-key"/></svg>${esc(tn("ui.settings.recovery-code-count", factor.recoveryCodesRemaining || 0, { count: factor.recoveryCodesRemaining || 0 }))}</span>`''')
rep('''counter.textContent = `${data.count || 0} active${passwords.length ? ` · ${passwords.length} in history` : ""}`;''',
    '''counter.textContent = t("ui.settings.app-password-counter", { active: data.count || 0, history: passwords.length ? t("ui.settings.in-history-suffix", { count: passwords.length }) : "" });''')
rep('''details.push(`Created ${formatDateOnly(item.createdAt)}`);''',
    '''details.push(t("ui.settings.created-date", { date: formatDateOnly(item.createdAt) }));''')
rep('''if (item.lastUsedAt) details.push(`Last used ${formatDateOnly(item.lastUsedAt)}`);''',
    '''if (item.lastUsedAt) details.push(t("ui.settings.last-used-date", { date: formatDateOnly(item.lastUsedAt) }));''')
rep('''if (item.revokedAt) details.push(`Revoked ${formatDateOnly(item.revokedAt)}`);''',
    '''if (item.revokedAt) details.push(t("ui.settings.revoked-date", { date: formatDateOnly(item.revokedAt) }));''')
rep('''${data.expiresAt ? `<br><span>Expires ${esc(formatDateOnly(data.expiresAt))}</span>` : ""}''',
    '''${data.expiresAt ? `<br><span>${esc(t("ui.settings.expires-date", { date: formatDateOnly(data.expiresAt) }))}</span>` : ""}''')
rep('''`<p class="settings-note">${data.remaining ? `${data.remaining} recovery codes remain. For security they are stored hashed and shown only when generated.` : t("ui.settings.no-recovery-codes-remain-enable-an-authenticator")}</p>`''',
    '''`<p class="settings-note">${data.remaining ? esc(tn("ui.settings.recovery-codes-remain", data.remaining, { count: data.remaining })) : t("ui.settings.no-recovery-codes-remain-enable-an-authenticator")}</p>`''')
rep('''<span>${esc(item.email)}${item.replyTo ? ` · reply-to ${esc(item.replyTo)}` : ""}</span>''',
    '''<span>${esc(item.email)}${item.replyTo ? esc(t("ui.settings.reply-to-suffix", { email: item.replyTo })) : ""}</span>''')
rep('''message: `“${signature?.name || t("ui.named-signature-library.this-signature")}” will be removed from every message and default.`''',
    '''message: t("ui.named-signature-library.signature-will-be-removed", { name: signature?.name || t("ui.named-signature-library.this-signature") })''')
rep('''const action = rule.action.type === "move" ? `move to ${folderDef(rule.action.value).label}`''',
    '''const action = rule.action.type === "move" ? t("ui.settings.rule-move-to", { folder: folderDef(rule.action.value).label })''')
rep(''': rule.action.type === "redirect" ? `redirect to ${rule.action.value}`''',
    ''': rule.action.type === "redirect" ? t("ui.settings.rule-redirect-to", { address: rule.action.value })''')
rep('''message: connected ? `Alt8Mail will ask ${state.activeAccount.email} for new messages. Open compose windows are kept.` : t("ui.named-signature-library.alt8mail-will-check-the-mail-server-for-new-mess")''',
    '''message: connected ? t("ui.named-signature-library.refresh-mailbox-confirm", { email: state.activeAccount.email }) : t("ui.named-signature-library.alt8mail-will-check-the-mail-server-for-new-mess")''')
rep('''showToast(`Mailbox synced · ${imported} new · ${removed} removed`);''',
    '''showToast(t("ui.named-signature-library.mailbox-synced-detail", { imported, removed }));''')
rep('''patchPreferences({ timeZone: zone }, `Using ${zone}`);''',
    '''patchPreferences({ timeZone: zone }, t("ui.settings.using-zone", { zone }));''')
rep('''showToast(reason ? `${label}: ${reason}` : `Tone suggestion: ${label}`);''',
    '''showToast(reason ? `${label}: ${reason}` : t("ui.compose-manager.tone-suggestion", { tone: label }));''')

p.write_text(s, encoding='utf-8')
print('batch7 ok')
