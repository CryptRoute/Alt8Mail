from pathlib import Path

p = Path('public/app.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:110]!r}")
    s = s.replace(old, new)


s = s.replace('''title="Open ${esc(mailbox.email || mailbox.name || "mailbox")} in a new window"''',
    '''title="${esc(t("ui.delegated-mailbox-windows.open-mailbox-in-new-window", { mailbox: mailbox.email || mailbox.name || t("ui.delegated-mailbox-windows.mailbox") }))}"''')
s = s.replace('''aria-label="Density for ${esc(label)}"''',
    '''aria-label="${esc(t("ui.theme-preferences.density-for", { folder: label }))}"''')
s = s.replace('''<option value="">Default (${esc(state.density)})</option>''',
    '''<option value="">${esc(t("ui.theme-preferences.default-density", { density: state.density }))}</option>''')
s = s.replace('''title="React ${esc(emoji)}"''',
    '''title="${esc(t("ui.derived-data.react-with-emoji", { emoji }))}"''')
s = s.replace('''aria-label="Mail volume by ${state.pulsePeriod === "weeks" ? "week" : "month"}"''',
    '''aria-label="${esc(t("ui.mail-home-pulse-search-reports-sticky-no.mail-volume-by", { period: state.pulsePeriod === "weeks" ? t("ui.mail-home-pulse-search-reports-sticky-no.week") : t("ui.mail-home-pulse-search-reports-sticky-no.month") }))}"''')
s = s.replace('''title="${esc(item.label || label)}: ${yearNumber(total)} messages" aria-label="${esc(item.label || label)}: ${yearNumber(total)} messages"''',
    '''title="${esc(tn("ui.mail-home-pulse-search-reports-sticky-no.period-message-count", total, { period: item.label || label, count: yearNumber(total) }))}" aria-label="${esc(tn("ui.mail-home-pulse-search-reports-sticky-no.period-message-count", total, { period: item.label || label, count: yearNumber(total) }))}"''')
s = s.replace('''title="${esc(key)}: ${yearNumber(count)}"''',
    '''title="${esc(t("ui.mail-home-pulse-search-reports-sticky-no.date-message-count", { date: key, count: yearNumber(count) }))}"''')
s = s.replace('''aria-label="Remove ${esc(stickyLinkTitle(link))}"''',
    '''aria-label="${esc(t("ui.mail-home-pulse-search-reports-sticky-no.remove-name", { name: stickyLinkTitle(link) }))}"''')
s = s.replace('''aria-label="Save ${esc(file.name)} to Cabinet"''',
    '''aria-label="${esc(t("ui.files-storage.save-name-to-cabinet", { name: file.name }))}"''')
s = s.replace('''aria-label="Open ${esc(file.name)} in Office"''',
    '''aria-label="${esc(t("ui.compose-manager.open-in-office-title", { name: file.name }))}"''')
s = s.replace('''aria-label="Remove ${esc(entry.email || entry.raw)}"''',
    '''aria-label="${esc(t("ui.thread-selection-actions.remove-name", { name: entry.email || entry.raw }))}"''')
s = s.replace('''title="${label} priority"''',
    '''title="${esc(t("ui.compose-manager.priority-label", { priority: label }))}"''')
s = s.replace('''aria-label="Edit ${esc(file.name || "attachment")} in Office"''',
    '''aria-label="${esc(t("ui.compose-manager.edit-attachment-in-office", { name: file.name || t("ui.compose-manager.attachment") }))}"''')
s = s.replace('''aria-label="Remove ${esc(file.name || "attachment")}"''',
    '''aria-label="${esc(t("ui.thread-selection-actions.remove-name", { name: file.name || t("ui.compose-manager.attachment") }))}"''')
s = s.replace('''aria-label="Close ${esc(meta.singular)}"''',
    '''aria-label="${esc(t("ui.compose-manager.close-type", { type: meta.singular }))}"''')
s = s.replace('''aria-label="Data classification ${esc(file.dlpClassification)}"''',
    '''aria-label="${esc(t("ui.files-storage.data-classification", { classification: file.dlpClassification }))}"''')
s = s.replace('''aria-label="Locked" title="Locked"''',
    '''aria-label="${esc(t("ui.mail-home-pulse-search-reports-sticky-no.locked"))}" title="${esc(t("ui.mail-home-pulse-search-reports-sticky-no.locked"))}"''')
s = s.replace('''aria-label="More actions for ${esc(file.name)}"''',
    '''aria-label="${esc(t("ui.files-storage.more-actions-for", { name: file.name }))}"''')
s = s.replace('''aria-label="Open folder ${esc(folder.name)}"''',
    '''aria-label="${esc(t("ui.files-storage.open-folder-name", { name: folder.name }))}"''')
s = s.replace('''aria-label="More actions for ${esc(folder.name)}"''',
    '''aria-label="${esc(t("ui.files-storage.more-actions-for", { name: folder.name }))}"''')
s = s.replace('''title="Shared with you"''',
    '''title="${esc(t("ui.files-storage.shared-with-you"))}"''')
s = s.replace('''${esc(file.type || "FILE")}''',
    '''${esc(file.type || t("ui.files-storage.file"))}''')
s = s.replace('''aria-label="Recurring"''',
    '''aria-label="${esc(t("ui.calendar.recurring"))}"''')
s = s.replace('''title="Show or hide ${esc(calendar.name)}"''',
    '''title="${esc(t("ui.calendar.show-or-hide-calendar", { name: calendar.name }))}"''')
s = s.replace('''aria-label="Show ${esc(calendar.name)}"''',
    '''aria-label="${esc(t("ui.calendar.show-calendar", { name: calendar.name }))}"''')
s = s.replace('''aria-label="Options for ${esc(calendar.name)}"''',
    '''aria-label="${esc(t("ui.calendar.options-for", { name: calendar.name }))}"''')
s = s.replace('''aria-label="${esc(`${key}: ${events.length} events`)}"''',
    '''aria-label="${esc(tn("ui.calendar.date-event-count", events.length, { date: key, count: events.length }))}"''')
s = s.replace('''aria-label="New event on ${esc(key)}"''',
    '''aria-label="${esc(t("ui.calendar.new-event-on", { date: key }))}"''')
s = s.replace('''title="Edit ${esc(event.title)}"''',
    '''title="${esc(t("ui.calendar.edit-event-title", { title: event.title }))}"''')
s = s.replace('''aria-label="Remove ${esc(attendee.email)}"''',
    '''aria-label="${esc(t("ui.thread-selection-actions.remove-name", { name: attendee.email }))}"''')
s = s.replace('''aria-label="Remove ${esc(resource.name || resource.email)}"''',
    '''aria-label="${esc(t("ui.thread-selection-actions.remove-name", { name: resource.name || resource.email }))}"''')
s = s.replace('''aria-label="Open ${esc(file.name)} in Office" title="${office.editable''',
    '''aria-label="${esc(t("ui.compose-manager.open-in-office-title", { name: file.name }))}" title="${office.editable''')
s = s.replace('''aria-label="Remove ${esc(file.name)}"''',
    '''aria-label="${esc(t("ui.thread-selection-actions.remove-name", { name: file.name }))}"''')
s = s.replace('''aria-label="Use colour ${color}"''',
    '''aria-label="${esc(t("ui.calendar.use-colour", { colour: color }))}"''')
s = s.replace('''aria-label="${esc(label)} shortcut"''',
    '''aria-label="${esc(t("ui.settings.shortcut-aria", { action: label }))}"''')
s = s.replace('''aria-label="Remove ${esc(passkey.name || "passkey")}"''',
    '''aria-label="${esc(t("ui.auth-boot.remove-passkey-name", { name: passkey.name || t("ui.auth-boot.passkey") }))}"''')
s = s.replace('''aria-label="Enable ${esc(rule.name)}"''',
    '''aria-label="${esc(t("ui.settings.enable-rule-name", { name: rule.name }))}"''')
s = s.replace('''<small class="muted">Header row required. Use {{name}} and {{company}} in the subject/body; an unsubscribe link is added automatically.</small>''',
    '''<small class="muted">${t("ui.derived-data.mail-merge-csv-help")}</small>''')
s = s.replace('''placeholder="Dentist Friday 3pm&#10;- [ ] Send the Q4 deck&#10;Alex is out — route refunds to Sam"''',
    '''placeholder="${esc(t("ui.notes-desk.note-placeholder-example"))}"''')
s = s.replace('''placeholder="Refund for {{order_id}}"''',
    '''placeholder="${esc(t("ui.derived-data.template-subject-example"))}"''')
s = s.replace('''placeholder="Hi {{name}}, …"''',
    '''placeholder="${esc(t("ui.derived-data.template-body-example"))}"''')
s = s.replace('''placeholder="urgent"''',
    '''placeholder="${esc(t("ui.derived-data.urgent-example"))}"''')

p.write_text(s, encoding='utf-8', newline='\n')
print('attrs patched')
