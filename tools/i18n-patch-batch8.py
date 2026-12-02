from pathlib import Path

p = Path('public/app.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:120]!r}")
    s = s.replace(old, new)


rep('''<span>Work hours ${start ? esc(formatClock(start)) : ""} – ${end ? esc(formatClock(end)) : ""} · ${esc(workDays || t("ui.server-backed-workspace-preferences.no-working-days"))}</span>''',
    '''<span>${esc(t("ui.server-backed-workspace-preferences.work-hours-range", { start: start ? formatClock(start) : "", end: end ? formatClock(end) : "", days: workDays || t("ui.server-backed-workspace-preferences.no-working-days") }))}</span>''')
rep('''message: `“${rule.name || t("ui.account-chrome.reaction-rule")}” will stop adding reactions to new mail. Existing reactions stay in place.`,''',
    '''message: t("ui.account-chrome.reaction-rule-delete-confirm", { rule: rule.name || t("ui.account-chrome.reaction-rule") }),''')
rep('''} · received and sent</p></div>''',
    '''} ${t("ui.mail-home-pulse-search-reports-sticky-no.received-and-sent")}</p></div>''')
rep('''<div class="pulse-chart-foot"><span>Busiest day: ${esc(data.busiestDay && data.busiestDay.date ? formatDateOnly(data.busiestDay.date) : "—")}</span><span>Busiest hour: ${esc(Number.isFinite(Number(data.busiestHour && data.busiestHour.hour)) ? `${data.busiestHour.hour}:00` : "—")}</span><span>${yearNumber(totals.unread)} unread</span></div>''',
    '''<div class="pulse-chart-foot"><span>${esc(t("ui.account-chrome.busiest-day", { date: data.busiestDay && data.busiestDay.date ? formatDateOnly(data.busiestDay.date) : "—" }))}</span><span>${esc(t("ui.account-chrome.busiest-hour", { hour: Number.isFinite(Number(data.busiestHour && data.busiestHour.hour)) ? `${data.busiestHour.hour}:00` : "—" }))}</span><span>${esc(tn("ui.account-chrome.unread-count", totals.unread, { count: yearNumber(totals.unread) }))}</span></div>''')
rep('''<h3>${t("ui.mail-home-pulse-search-reports-sticky-no.reactions-you-shared")}</h3><span>${yearNumber(data.reactions && data.reactions.given)} total</span>''',
    '''<h3>${t("ui.mail-home-pulse-search-reports-sticky-no.reactions-you-shared")}</h3><span>${esc(t("ui.mail-home-pulse-search-reports-sticky-no.total-count", { count: yearNumber(data.reactions && data.reactions.given) }))}</span>''')
rep('''<b>${esc(item.semantic || "reaction")}</b><small>${yearNumber(item.count)} times</small>''',
    '''<b>${esc(item.semantic || t("ui.mail-home-pulse-search-reports-sticky-no.reaction"))}</b><small>${esc(tn("ui.mail-home-pulse-search-reports-sticky-no.times-count", item.count, { count: yearNumber(item.count) }))}</small>''')
rep('''<span>Messages carrying a ${esc(meta.singular)} attachment</span>''',
    '''<span>${esc(t("ui.alt8mail-office.messages-carrying-type", { type: meta.singular }))}</span>''')
rep('''<svg class="icon" aria-hidden="true"><use href="#i-folder-open"/></svg>Browse all ${esc(officeTypePlural(type))}</button>''',
    '''<svg class="icon" aria-hidden="true"><use href="#i-folder-open"/></svg>${esc(t("ui.alt8mail-office.browse-all-type", { type: officeTypePlural(type) }))}</button>''')
rep('''showToast(`The Office dock can hold ${OFFICE_DOCK_LIMIT} documents. Close one before opening another.`, null, null, { duration: 6000 });''',
    '''showToast(t("ui.alt8mail-office.dock-limit-open", { limit: OFFICE_DOCK_LIMIT }), null, null, { duration: 6000 });''')
rep('''<strong>Version ${esc(String(version.version))}${dlp}${reviewChip}''',
    '''<strong>${esc(t("ui.alt8mail-office.version-number", { version: String(version.version) }))}${dlp}${reviewChip}''')
rep('''aria-label="Review version ${esc(String(version.version))}"''',
    '''aria-label="${esc(t("ui.alt8mail-office.review-version", { version: String(version.version) }))}"''')
rep('''<option value="${esc(String(version.version))}">Version ${esc(String(version.version))}${version.current ? " (current)" : ""}</option>''',
    '''<option value="${esc(String(version.version))}">${esc(t("ui.alt8mail-office.version-option", { version: String(version.version), current: version.current ? t("ui.alt8mail-office.current-suffix") : "" }))}</option>''')
rep('''title: `Disconnect ${provider.name}?`''',
    '''title: t("ui.alt8mail-office.disconnect-provider-title", { provider: provider.name })''')
rep('''<span>To ${esc(scheduledRecipients(item))} · from ${esc(scheduledAliasLabel(item))}</span>''',
    '''<span>${esc(t("ui.scheduled-outbox.to-from-summary", { to: scheduledRecipients(item), from: scheduledAliasLabel(item) }))}</span>''')
rep('''<svg class="icon" aria-hidden="true"><use href="#i-calendar-clock"/></svg>Was scheduled for ${esc(formatDateTimeFull(item.sendAt))}</span>''',
    '''<svg class="icon" aria-hidden="true"><use href="#i-calendar-clock"/></svg>${esc(t("ui.scheduled-outbox.was-scheduled-for", { when: formatDateTimeFull(item.sendAt) }))}</span>''')
rep('''button.innerHTML = `<svg class="icon" aria-hidden="true"><use href="#i-download"/></svg>Import calendar`;''',
    '''button.innerHTML = `<svg class="icon" aria-hidden="true"><use href="#i-download"/></svg>${t("ui.calendar.import-calendar")}`;''')
rep('''button.innerHTML = `<svg class="icon" aria-hidden="true"><use href="#i-calendar-plus"/></svg>Add to my calendars`;''',
    '''button.innerHTML = `<svg class="icon" aria-hidden="true"><use href="#i-calendar-plus"/></svg>${t("ui.calendar.add-to-my-calendars")}`;''')
rep('''button.innerHTML = `<svg class="icon" aria-hidden="true"><use href="#i-globe"/></svg>Add holiday calendar`;''',
    '''button.innerHTML = `<svg class="icon" aria-hidden="true"><use href="#i-globe"/></svg>${t("ui.calendar.add-holiday-calendar")}`;''')
rep('''patchPreferences({ workStart: start, workEnd: end }, "Work hours saved");''',
    '''patchPreferences({ workStart: start, workEnd: end }, t("ui.server-backed-workspace-preferences.work-hours-saved"));''')
rep('''<div class="status-pop-meta"><span>Rolling ${data.windowHours}-hour window</span><span>${queuedUnits} queued</span></div>''',
    '''<div class="status-pop-meta"><span>${esc(t("ui.status-bar-quota-pending-sends.rolling-window", { hours: data.windowHours }))}</span><span>${esc(tn("ui.status-bar-quota-pending-sends.queued-count", queuedUnits, { count: queuedUnits }))}</span></div>''')
rep('''<span class="thread-meta-chip is-unread">${unread} unread</span>''',
    '''<span class="thread-meta-chip is-unread">${esc(tn("ui.account-chrome.unread-count", unread, { count: unread }))}</span>''')

p.write_text(s, encoding='utf-8')
print('batch8 ok')
