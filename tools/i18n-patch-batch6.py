from pathlib import Path

p = Path('public/app.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:120]!r}")
    s = s.replace(old, new)


rep('''warnings.push(`You wrote “tomorrow”, but this will send ${scheduledFor ? "on " + formatDateOnly(target) : "today"}.`);''',
    '''warnings.push(t("ui.alt8mail-intelligence-pre-send-spell-che.warning-tomorrow", { when: scheduledFor ? t("ui.alt8mail-intelligence-pre-send-spell-che.on-date", { date: formatDateOnly(target) }) : t("ui.alt8mail-intelligence-pre-send-spell-che.today") }));''')
rep('''warnings.push(`You wrote about today, but this will send on ${formatDateOnly(target)}.`);''',
    '''warnings.push(t("ui.alt8mail-intelligence-pre-send-spell-che.warning-today", { date: formatDateOnly(target) }));''')
rep('''warnings.push(`You wrote “${match[1]}”, but this will send on ${formatDateOnly(target)}.`);''',
    '''warnings.push(t("ui.alt8mail-intelligence-pre-send-spell-che.warning-date-phrase", { phrase: match[1], date: formatDateOnly(target) }));''')
rep('''showToast(`Classification set to ${result.classification} by policy`);''',
    '''showToast(t("ui.alt8mail-intelligence-pre-send-spell-che.classification-set", { classification: result.classification }));''')
rep('''message: `${warnings.join(" ") || session.error} Remove the flagged content before sending.`,''',
    '''message: `${warnings.join(" ") || session.error} ${t("ui.alt8mail-intelligence-pre-send-spell-che.remove-flagged-content")}`,''')
rep('''message: `${warnings.join(" ") || error.message || t("ui.alt8mail-intelligence-pre-send-spell-che.this-message-is-blocked-by-your-organization-s-d")} Remove the flagged content before sending.`,''',
    '''message: `${warnings.join(" ") || error.message || t("ui.alt8mail-intelligence-pre-send-spell-che.this-message-is-blocked-by-your-organization-s-d")} ${t("ui.alt8mail-intelligence-pre-send-spell-che.remove-flagged-content")}`,''')
rep('''showToast(`${queue.length} offline mailbox change${queue.length === 1 ? "" : "s"} synced`);''',
    '''showToast(tn("ui.derived-data.offline-mailbox-changes-synced", queue.length, { count: queue.length }));''')
rep('''showToast(`${queue.length} offline task change${queue.length === 1 ? "" : "s"} synced`);''',
    '''showToast(tn("ui.derived-data.offline-task-changes-synced", queue.length, { count: queue.length }));''')
rep('''showToast(`Offline message sent: ${item.subject || t("mail.list.noSubject")}`);''',
    '''showToast(t("ui.derived-data.offline-message-sent", { subject: item.subject || t("mail.list.noSubject") }));''')
rep('''<small>Uses ${esc(formatTimeZoneShort())}</small>''',
    '''<small>${esc(t("ui.alt8mail-intelligence-pre-send-spell-che.uses-zone", { zone: formatTimeZoneShort() }))}</small>''')
rep('''scheduleZoneHint.textContent = `Scheduled times are interpreted in ${currentTimeZone().replace(/_/g, " ")}.`;''',
    '''scheduleZoneHint.textContent = t("ui.alt8mail-intelligence-pre-send-spell-che.schedule-zone-hint", { zone: currentTimeZone().replace(/_/g, " ") });''')
rep('''const local = item.known && item.recipientLocal ? `${who} · ${item.recipientLocal} their time` : t("ui.alt8mail-intelligence-pre-send-spell-che.your-working-hours");''',
    '''const local = item.known && item.recipientLocal ? t("ui.alt8mail-intelligence-pre-send-spell-che.recipient-time", { who, time: item.recipientLocal }) : t("ui.alt8mail-intelligence-pre-send-spell-che.your-working-hours");''')
rep('''scheduleWarning.textContent = `Heads up: this is outside your working ${workDay ? "hours" : "days"}. The message will still send at the selected time.`;''',
    '''scheduleWarning.textContent = t("ui.alt8mail-intelligence-pre-send-spell-che.outside-working-time", { period: workDay ? t("ui.alt8mail-intelligence-pre-send-spell-che.hours") : t("ui.alt8mail-intelligence-pre-send-spell-che.days") });''')
rep('''showToast(`Scheduled for ${formatDateTimeFull(data.queued.sendAt)}`, t("ui.status-bar-quota-pending-sends.undo"), async () => {''',
    '''showToast(t("ui.status-bar-quota-pending-sends.scheduled-for", { when: formatDateTimeFull(data.queued.sendAt) }), t("ui.status-bar-quota-pending-sends.undo"), async () => {''')
rep('''? `${value} sent${queuedUnits ? ` · ${queuedUnits} queued` : ""} · no cap`''',
    '''? t("ui.status-bar-quota-pending-sends.sent-no-cap", { value, queued: queuedUnits ? t("ui.status-bar-quota-pending-sends.queued-suffix", { count: queuedUnits }) : "" })''')
rep('''? `No per-mailbox daily cap · ${data.used} sent in the last ${data.windowHours}h${queuedUnits ? `, ${queuedUnits} queued` : ""}`''',
    '''? t("ui.status-bar-quota-pending-sends.no-mailbox-cap-detail", { used: data.used, hours: data.windowHours, queued: queuedUnits ? t("ui.status-bar-quota-pending-sends.queued-suffix-comma", { count: queuedUnits }) : "" })''')
rep(''': `Outbound caps enforced by Alt8Mail and the Control Plane · ${data.used} sent in the last ${data.windowHours}h${queuedUnits ? `, ${queuedUnits} queued` : ""}`;''',
    ''': t("ui.status-bar-quota-pending-sends.outbound-cap-detail", { used: data.used, hours: data.windowHours, queued: queuedUnits ? t("ui.status-bar-quota-pending-sends.queued-suffix-comma", { count: queuedUnits }) : "" });''')
rep('''reset.textContent = data.queued ? `${data.queued} queued in the undo window` : `Rolling ${data.windowHours}-hour window`;''',
    '''reset.textContent = data.queued ? t("ui.status-bar-quota-pending-sends.queued-in-undo", { count: data.queued }) : t("ui.status-bar-quota-pending-sends.rolling-window", { hours: data.windowHours });''')
rep('''? `Sending in ${formatCountdown(remaining)}`''',
    '''? t("ui.status-bar-quota-pending-sends.sending-in", { countdown: formatCountdown(remaining) })''')
rep('''`of ${data.limit} messages`''',
    '''t("ui.status-bar-quota-pending-sends.of-messages", { limit: data.limit })''')
rep('''filesMeta.textContent = `${available.length} item${available.length === 1 ? "" : "s"} · ${connected.length} connected drive${connected.length === 1 ? "" : "s"} · ${formatBytes(used)}${limit ? ` of ${formatBytes(limit)}` : ""}`;''',
    '''filesMeta.textContent = t("ui.files-storage.files-meta", { items: tn("ui.files-storage.item-count", available.length, { count: available.length }), drives: tn("ui.files-storage.connected-drive-count", connected.length, { count: connected.length }), used: formatBytes(used), limit: limit ? t("ui.files-storage.of-size", { size: formatBytes(limit) }) : "" });''')
rep('''<span>${state.files.filter((item) => storageConnected(item.providerId)).length} indexed items</span>''',
    '''<span>${esc(t("ui.files-storage.indexed-items", { count: state.files.filter((item) => storageConnected(item.providerId)).length }))}</span>''')
rep('''(sharedFile ? `Shared by ${file.owner ? file.owner.name : "a colleague"}.` : t("ui.files-storage.no-description"))''',
    '''(sharedFile ? t("ui.files-storage.shared-by-owner", { owner: file.owner ? file.owner.name : t("ui.files-storage.a-colleague") }) : t("ui.files-storage.no-description"))''')
rep('''message: `Files and subfolders inside “${folder.name}” move up one level. The files are not deleted.`,''',
    '''message: t("ui.files-storage.folder-move-up-confirm", { folder: folder.name }),''')
rep('''showToast(`${file.name} moved to ${folder ? folder.name : t("ui.files-storage.all-files")}`);''',
    '''showToast(t("ui.files-storage.file-moved-to", { name: file.name, folder: folder ? folder.name : t("ui.files-storage.all-files") }));''')
rep('''showToast(`${folder.name} moved to ${fileFolderById(parentId)?.name || t("ui.files-storage.all-files")}`);''',
    '''showToast(t("ui.files-storage.file-moved-to", { name: folder.name, folder: fileFolderById(parentId)?.name || t("ui.files-storage.all-files") }));''')
rep('''fileMenuEntry("open-provider", `Open in ${fileProviderName(file)}`, "cloud")''',
    '''fileMenuEntry("open-provider", t("ui.files-storage.open-in-provider", { provider: fileProviderName(file) }), "cloud")''')
rep('''openCompose({ subject: `Sharing ${file.name}`, bodyText: `Hi,\\n\\nI'm sharing ${file.name} from the Alt8Mail Cabinet.\\n\\n` })''',
    '''openCompose({ subject: t("ui.files-storage.sharing-file-subject", { name: file.name }), bodyText: t("ui.files-storage.sharing-file-body", { name: file.name }) + "\\n\\n" })''')
rep('''showToast(`${file.name} attached to the message`);''',
    '''showToast(t("ui.files-storage.file-attached-to-message", { name: file.name }));''')
rep('''search.placeholder = `Search ${officeTypePlural(tab.documentType)}`;''',
    '''search.placeholder = t("ui.alt8mail-office.search-documents", { type: officeTypePlural(tab.documentType) });''')
rep('''search.setAttribute("aria-label", `Search ${officeTypePlural(tab.documentType)}`);''',
    '''search.setAttribute("aria-label", t("ui.alt8mail-office.search-documents", { type: officeTypePlural(tab.documentType) }));''')
rep('''`${count} Office documents are in the dock`''',
    '''tn("ui.alt8mail-office.documents-in-dock", count, { count })''')
rep('''showToast(`The Office dock can hold ${OFFICE_DOCK_LIMIT} documents. Close one before uploading another.`, null, null, { duration: 6000 });''',
    '''showToast(t("ui.alt8mail-office.dock-limit-upload", { limit: OFFICE_DOCK_LIMIT }), null, null, { duration: 6000 });''')
rep('''showToast(`Choose a ${officeTypeNoun(type)} file for this Office window`, null, null, { duration: 5000 });''',
    '''showToast(t("ui.alt8mail-office.choose-file-for-window", { type: officeTypeNoun(type) }), null, null, { duration: 5000 });''')
rep('''showToast(`${file.name} is larger than ${formatBytes(max)}`, null, null, { duration: 5000 });''',
    '''showToast(t("ui.alt8mail-office.file-larger-than-limit", { name: file.name, limit: formatBytes(max) }), null, null, { duration: 5000 });''')
rep('''showToast(`Uploading ${file.name} to Cabinet…`);''',
    '''showToast(t("ui.alt8mail-office.uploading-to-cabinet", { name: file.name }));''')
s = s.replace('''showToast(`${cabinetFile.name} uploaded — opening in Office`);''',
    '''showToast(t("ui.alt8mail-office.uploaded-opening-in-office", { name: cabinetFile.name }));''')
rep('''<span>No ${esc(meta.label.toLowerCase())} yet. Create the first one.</span><button class="btn-secondary small" type="button" data-office-hub-create="${meta.format}">Create ${esc(meta.singular)}</button>''',
    '''<span>${esc(t("ui.alt8mail-office.no-type-yet", { type: meta.label.toLowerCase() }))}</span><button class="btn-secondary small" type="button" data-office-hub-create="${meta.format}">${esc(t("ui.alt8mail-office.create-singular", { type: meta.singular }))}</button>''')
rep('''<span>No recent mail with ${esc(meta.singular)} attachments.</span>''',
    '''<span>${esc(t("ui.alt8mail-office.no-recent-mail-with-type", { type: meta.singular }))}</span>''')
rep('''<p>${esc(meta.description)} Recent Cabinet files and relevant email attachments are gathered here so you can pick up where you left off.</p>''',
    '''<p>${esc(meta.description)} ${t("ui.alt8mail-office.hub-description-suffix")}</p>''')
rep('''<span><strong>New blank ${esc(meta.singular)}</strong>''',
    '''<span><strong>${esc(t("ui.alt8mail-office.new-blank-type", { type: meta.singular }))}</strong>''')
rep('''<h3>Recent ${esc(meta.label.toLowerCase())}</h3><span>${files.length ? `Last ${files.length} file${files.length === 1 ? "" : "s"} from your Cabinet` : t("ui.alt8mail-office.your-recent-work-will-appear-here")}</span>''',
    '''<h3>${esc(t("ui.alt8mail-office.recent-type", { type: meta.label.toLowerCase() }))}</h3><span>${files.length ? esc(tn("ui.alt8mail-office.last-files-from-cabinet", files.length, { count: files.length })) : t("ui.alt8mail-office.your-recent-work-will-appear-here")}</span>''')

p.write_text(s, encoding='utf-8')
print('batch6 ok')
