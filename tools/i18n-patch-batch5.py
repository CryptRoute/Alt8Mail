from pathlib import Path

p = Path('public/app.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:120]!r}")
    s = s.replace(old, new)


rep('''showToast(`Copied ${count} conversation${count === 1 ? "" : "s"} to ${folderDef(folderValue).label}`);''',
    '''showToast(tn("ui.thread-selection-actions.copied-conversations-to", count, { count, folder: folderDef(folderValue).label }));''')
rep('''languageLabel.textContent = `Translating to ${selectionTargetLanguageLabel()}`;''',
    '''languageLabel.textContent = t("ui.thread-selection-actions.translating-to", { language: selectionTargetLanguageLabel() });''')
rep('''languageLabel.textContent = `Translated to ${selectionTargetLanguageLabel(data.language || selectionTargetLanguage())}`;''',
    '''languageLabel.textContent = t("ui.thread-selection-actions.translated-to", { language: selectionTargetLanguageLabel(data.language || selectionTargetLanguage()) });''')
rep('''if (name) name.value = `Messages from ${senderName}`;''',
    '''if (name) name.value = t("ui.settings.messages-from", { sender: senderName });''')
rep('''message: `“${label.name}” will be removed from every message that uses it.`,''',
    '''message: t("ui.thread-selection-actions.label-will-be-removed", { label: label.name }),''')
rep('''reportMessageCard.innerHTML = `<strong>${esc(threadSubject(thread))}</strong><span>From ${esc(sender)} · ${thread.count} message${thread.count === 1 ? "" : "s"} selected for review</span>`;''',
    '''reportMessageCard.innerHTML = `<strong>${esc(threadSubject(thread))}</strong><span>${esc(tn("ui.thread-selection-actions.report-card-summary", thread.count, { sender, count: thread.count }))}</span>`;''')
rep('''chip.title = suggestion.reason || `Suggested tone: ${suggestion.label || suggestion.style}`;''',
    '''chip.title = suggestion.reason || t("ui.compose-manager.suggested-tone", { tone: suggestion.label || suggestion.style });''')
rep('''? `You received ${count} other messages from ${esc(name)} with this exact subject in the last 3 days.`''',
    '''? esc(tn("ui.thread-selection-actions.other-messages-same-subject", count, { count, name }))''')
rep(''': `You received another message from ${esc(name)} with this exact subject in the last 3 days.`;''',
    ''': esc(t("ui.thread-selection-actions.another-message-same-subject", { name }));''')
rep('''identity.title = `Sending as ${session.fromEmail}`;''',
    '''identity.title = t("ui.compose-manager.sending-as", { email: session.fromEmail });''')
rep('''const title = office ? `Open ${file.name || "attachment"} in Office` : preview ? `Preview ${file.name || "attachment"}` : t("ui.compose-manager.manage-attachments");''',
    '''const title = office ? t("ui.compose-manager.open-in-office-title", { name: file.name || t("ui.compose-manager.attachment") }) : preview ? t("ui.compose-manager.preview-file-title", { name: file.name || t("ui.compose-manager.attachment") }) : t("ui.compose-manager.manage-attachments");''')
rep('''? `${selected.size} selected · ${formatBytes(total)} exceeds the 100 MB limit`''',
    '''? esc(tn("ui.compose-manager.selected-budget-exceeds", selected.size, { count: selected.size, size: formatBytes(total) }))''')
rep(''': `${selected.size} selected · ${formatBytes(total)} of 100 MB`''',
    ''': esc(tn("ui.compose-manager.selected-budget", selected.size, { count: selected.size, size: formatBytes(total) }))''')
rep('''${selectedAttachmentCount} attachment${selectedAttachmentCount === 1 ? "" : "s"} selected as context.''',
    '''${esc(tn("ui.compose-manager.attachments-selected-as-context", selectedAttachmentCount, { count: selectedAttachmentCount }))}''')
s = s.replace('''detail.message || `Upload failed (${xhr.status})`''',
    '''detail.message || t("ui.compose-manager.upload-failed-status", { status: xhr.status })''')
rep('''preview.textContent = `A secure Cabinet link, open to ${audience}, expires in ${days} day${days === 1 ? "" : "s"}.`;''',
    '''preview.textContent = tn("ui.compose-manager.secure-cabinet-link-expires", days, { count: days, audience });''')
rep('''label.textContent = percent >= 100 ? t("ui.compose-manager.creating-secure-link") : `Uploading ${percent}%…`;''',
    '''label.textContent = percent >= 100 ? t("ui.compose-manager.creating-secure-link") : t("ui.compose-manager.uploading-percent", { percent });''')
rep('''reject(new Error(detail.message || `Request failed (${xhr.status})`));''',
    '''reject(new Error(detail.message || t("ui.compose-manager.request-failed-status", { status: xhr.status })));''')
rep('''const privacy = recipientEmail ? `Private link for ${recipientEmail}` : t("ui.compose-manager.anyone-with-the-link");''',
    '''const privacy = recipientEmail ? t("ui.compose-manager.private-link-for", { email: recipientEmail }) : t("ui.compose-manager.anyone-with-the-link");''')
rep('''note.textContent = `Draft version ${session.sharedDraft.version} · ${session.sharedDraft.teamId || ""}`;''',
    '''note.textContent = t("ui.compose-manager.draft-version", { version: session.sharedDraft.version, team: session.sharedDraft.teamId || "" });''')
rep('''<strong>Version ${version.version}''',
    '''<strong>${esc(t("ui.compose-manager.version-number", { version: version.version }))}''')
s = s.replace('''title: `Restore version ${version}?`''',
    '''title: t("ui.compose-manager.restore-version-title", { version })''')
rep('''showToast(`Restored shared draft version ${version}`);''',
    '''showToast(t("ui.compose-manager.restored-version", { version }));''')
rep('''reason: `${file.name} is larger than ${formatBytes(limits.perFile)}. Use a secure Cabinet link instead.`''',
    '''reason: t("ui.compose-manager.file-too-large-link-instead", { name: file.name, limit: formatBytes(limits.perFile) })''')
rep('''reason: `This compose already has ${formatBytes(usage)} attached. The total limit is ${formatBytes(limits.total)}; share ${file.name} from the Cabinet instead.`''',
    '''reason: t("ui.compose-manager.compose-limit-share-from-cabinet", { usage: formatBytes(usage), limit: formatBytes(limits.total), name: file.name })''')
rep('''showToast(`${file.name} is already attached`);''',
    '''showToast(t("ui.compose-manager.file-already-attached", { name: file.name }));''')
rep('''`Preparing ${file.name} · ${index + 1} of ${queue.length}`);''',
    '''t("ui.compose-manager.preparing-progress", { name: file.name, index: index + 1, total: queue.length }));''')
rep('''status.textContent = `Uploading ${file.name}…`;''',
    '''status.textContent = t("ui.compose-manager.uploading-file", { name: file.name });''')
rep('''`Uploading ${file.name} · ${index + 1} of ${queue.length}`''',
    '''t("ui.compose-manager.uploading-progress", { name: file.name, index: index + 1, total: queue.length })''')
rep('''`Scanning ${file.name} · ${index + 1} of ${queue.length}`,''',
    '''t("ui.compose-manager.scanning-progress", { name: file.name, index: index + 1, total: queue.length }),''')
rep('''reason: `${file.name} would exceed the compose attachment limit. Share the existing Cabinet file as a secure link instead.`''',
    '''reason: t("ui.compose-manager.file-would-exceed-limit", { name: file.name })''')

p.write_text(s, encoding='utf-8')
print('batch5 ok')
