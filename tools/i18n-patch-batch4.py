from pathlib import Path

p = Path('public/app.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:120]!r}")
    s = s.replace(old, new)


rep('''<div class="year-stat"><span>${t("ui.account-chrome.reactions")}</span><strong>${yearNumber(data.reactions?.given || 0)}</strong><small>${yearNumber(data.reactions?.received || 0)} received</small></div>''',
    '''<div class="year-stat"><span>${t("ui.account-chrome.reactions")}</span><strong>${yearNumber(data.reactions?.given || 0)}</strong><small>${esc(tn("ui.account-chrome.received-count", data.reactions?.received || 0, { count: yearNumber(data.reactions?.received || 0) }))}</small></div>''')
rep('''const members = board?.teamCount ? ` · ${board.teamCount} teammate${board.teamCount === 1 ? "" : "s"}` : "";''',
    '''const members = board?.teamCount ? tn("ui.notes-desk.teammates-suffix", board.teamCount, { count: board.teamCount }) : "";''')
rep('''<span class="sticky-desk-copy"><b>${label} · ${total}</b><small>${active} active${archived ? ` · ${archived} archived` : ""}${members} · open notes desk</small></span>''',
    '''<span class="sticky-desk-copy"><b>${label} · ${total}</b><small>${esc(t("ui.notes-desk.launcher-summary", { active, archived: archived ? t("ui.notes-desk.archived-suffix", { count: archived }) : "", members }))}</small></span>''')
rep('''+${extra} note${extra === 1 ? "" : "s"} in desk</button>''',
    '''${esc(tn("ui.notes-desk.more-notes-in-desk", extra, { count: extra }))}</button>''')
rep('''<span aria-hidden="true">📌</span>Notes ${active.length} · Desk</button>''',
    '''<span aria-hidden="true">📌</span>${esc(t("ui.notes-desk.home-chip", { count: active.length }))}</button>''')
rep('''+${active.length - visible.length} more in desk</button>''',
    '''${esc(tn("ui.notes-desk.more-in-desk", active.length - visible.length, { count: active.length - visible.length }))}</button>''')
rep('''${more ? ` — ${more} more line${more === 1 ? "" : "s"}` : ""}''',
    '''${more ? ` — ${tn("ui.notes-desk.more-lines", more, { count: more })}` : ""}''')
rep('''const updated = shared && note.updatedBy ? `<span class="sticky-shared">Visible to delegates · edited by ${esc(note.updatedBy)}</span>` : "";''',
    '''const updated = shared && note.updatedBy ? `<span class="sticky-shared">${esc(t("ui.notes-desk.visible-to-delegates", { name: note.updatedBy }))}</span>` : "";''')
rep('''if (!item) return `<div class="pulse-selection is-empty"><span>Select a bar to inspect that ${state.pulsePeriod === "weeks" ? "week" : "month"}.</span></div>`;''',
    '''if (!item) return `<div class="pulse-selection is-empty"><span>${esc(t("ui.mail-home-pulse-search-reports-sticky-no.select-bar-to-inspect", { period: state.pulsePeriod === "weeks" ? t("ui.mail-home-pulse-search-reports-sticky-no.week") : t("ui.mail-home-pulse-search-reports-sticky-no.month") }))}</span></div>`;''')
rep('''<strong>${yearNumber(item.count || 0)} messages</strong><small>${yearNumber(item.sent || 0)} sent · ${yearNumber(item.received || 0)} received</small>''',
    '''<strong>${esc(tn("ui.mail-home-pulse-search-reports-sticky-no.message-count", item.count || 0, { count: yearNumber(item.count || 0) }))}</strong><small>${esc(t("ui.mail-home-pulse-search-reports-sticky-no.sent-received-counts", { sent: yearNumber(item.sent || 0), received: yearNumber(item.received || 0) }))}</small>''')
rep('''`${yearNumber(totals.threads)} conversations`''',
    '''tn("ui.account-chrome.conversations-count", totals.threads, { count: yearNumber(totals.threads) })''')
rep('''`${yearNumber(totals.received)} received`''',
    '''tn("ui.account-chrome.received-count", totals.received, { count: yearNumber(totals.received) })''')
rep('''`${yearNumber(totals.newsletters)} newsletters`''',
    '''tn("ui.account-chrome.newsletter-count", totals.newsletters, { count: yearNumber(totals.newsletters) })''')
rep('''`${yearNumber(data.reactions && data.reactions.received)} received`''',
    '''tn("ui.account-chrome.received-count", data.reactions && data.reactions.received, { count: yearNumber(data.reactions && data.reactions.received) })''')
rep('''<b>${t("ui.mail-home-pulse-search-reports-sticky-no.searching-your-mailbox")}</b><span>Building a report for “${esc(query)}”.</span>''',
    '''<b>${t("ui.mail-home-pulse-search-reports-sticky-no.searching-your-mailbox")}</b><span>${esc(t("ui.mail-home-pulse-search-reports-sticky-no.building-report", { query }))}</span>''')
rep('''<p>${yearNumber(messages.length)} matching message${messages.length === 1 ? "" : "s"} across ${yearNumber(threads.size)} conversation${threads.size === 1 ? "" : "s"}.</p>''',
    '''<p>${esc(tn("ui.mail-home-pulse-search-reports-sticky-no.matching-message-across", messages.length, { count: yearNumber(messages.length), conversations: tn("ui.account-chrome.conversations-count", threads.size, { count: yearNumber(threads.size) }) }))}</p>''')
rep('''`${yearNumber(threads.size)} conversations`''',
    '''tn("ui.account-chrome.conversations-count", threads.size, { count: yearNumber(threads.size) })''')
rep('''<span>${months.length} months</span>''',
    '''<span>${esc(tn("ui.mail-home-pulse-search-reports-sticky-no.months-count", months.length, { count: months.length }))}</span>''')
rep('''<span>${yearNumber(messages.length)} result${messages.length === 1 ? "" : "s"}</span>''',
    '''<span>${esc(tn("ui.mail-home-pulse-search-reports-sticky-no.result-count", messages.length, { count: yearNumber(messages.length) }))}</span>''')
rep('''button.title = total ? `Notes desk · ${board?.activeCount || 0} active${board?.archivedCount ? ` · ${board.archivedCount} archived` : ""}` : t("ui.mail-home-pulse-search-reports-sticky-no.notes-desk");''',
    '''button.title = total ? t("ui.notes-desk.desk-title", { active: board?.activeCount || 0, archived: board?.archivedCount ? t("ui.notes-desk.archived-suffix", { count: board.archivedCount }) : "" }) : t("ui.mail-home-pulse-search-reports-sticky-no.notes-desk");''')
rep('''<small>${links ? `${links} attached item${links === 1 ? "" : "s"} · ` : ""}''',
    '''<small>${links ? `${esc(tn("ui.notes-desk.attached-items", links, { count: links }))} · ` : ""}''')
rep('''subtitle.textContent = `${state.notesDeskRemote?.count || 0} matching note${state.notesDeskRemote?.count === 1 ? "" : "s"} in the ${state.notesDeskArchive ? "archive" : "desk"}${state.notesDeskScope === "all" && mailboxCount > 1 ? ` across ${mailboxCount} mailboxes` : ""}.`;''',
    '''subtitle.textContent = tn("ui.notes-desk.matching-notes", state.notesDeskRemote?.count || 0, { count: state.notesDeskRemote?.count || 0, place: state.notesDeskArchive ? t("ui.notes-desk.archive") : t("ui.notes-desk.desk"), scope: state.notesDeskScope === "all" && mailboxCount > 1 ? tn("ui.notes-desk.across-mailboxes", mailboxCount, { count: mailboxCount }) : "" });''')
rep('''host.innerHTML = `<div class="sticky-attach-loading"><div class="list-loading-spinner" aria-hidden="true"></div>Loading ${esc(stickyAttachKindLabel(state.stickyAttachKind))}s…</div>`;''',
    '''host.innerHTML = `<div class="sticky-attach-loading"><div class="list-loading-spinner" aria-hidden="true"></div>${esc(t("ui.notes-desk.loading-kind", { kind: stickyAttachKindLabel(state.stickyAttachKind) }))}</div>`;''')
rep('''message: `Attach “${subject}” to a note so it stays close while you wait for a reply.`,''',
    '''message: t("ui.notes-desk.attach-subject-confirm", { subject }),''')
rep('''<div class="cal-mail-change-col is-new"><span>Proposed by ${esc(proposal.attendeeName || proposal.attendeeEmail || "guest")}</span>''',
    '''<div class="cal-mail-change-col is-new"><span>${esc(t("ui.mail-home-pulse-search-reports-sticky-no.proposed-by", { guest: proposal.attendeeName || proposal.attendeeEmail || t("ui.mail-home-pulse-search-reports-sticky-no.guest") }))}</span>''')
rep('''? `<p class="cal-mail-footnote">Your response is saved to the event and sent to ${esc(organizer)}.</p>`''',
    '''? `<p class="cal-mail-footnote">${esc(t("ui.mail-home-pulse-search-reports-sticky-no.response-saved-and-sent", { organizer }))}</p>`''')
rep('''${items.length === 1 ? t("ui.mail-home-pulse-search-reports-sticky-no.a-guest-proposed-a-new-time") : `${items.length} guests proposed new times`}''',
    '''${items.length === 1 ? t("ui.mail-home-pulse-search-reports-sticky-no.a-guest-proposed-a-new-time") : tn("ui.mail-home-pulse-search-reports-sticky-no.guests-proposed-new-times", items.length, { count: items.length })}''')
rep('''`In ${esc(aiLanguageName(result.language))} · AI can make mistakes — verify important details.`''',
    '''esc(t("ui.mail-home-pulse-search-reports-sticky-no.ai-summary-note", { language: aiLanguageName(result.language) }))''')
rep('''if (!quiet) showToast(`${name || data.file.name} saved to ${storageProvider(providerId)?.name || t("nav.files")}`);''',
    '''if (!quiet) showToast(t("ui.files-storage.file-saved-to", { name: name || data.file.name, provider: storageProvider(providerId)?.name || t("nav.files") }));''')
rep('''if (saved) showToast(`${saved} attachment${saved === 1 ? "" : "s"} saved to ${storageProvider(cabinetDestinationId())?.name || t("nav.files")}`);''',
    '''if (saved) showToast(tn("ui.files-storage.attachments-saved-to", saved, { count: saved, provider: storageProvider(cabinetDestinationId())?.name || t("nav.files") }));''')
rep('''aiAttachmentBudgetLabel.textContent = `${formatBytes(total)} of 100 MB`;''',
    '''aiAttachmentBudgetLabel.textContent = t("ui.ai.size-of-limit", { size: formatBytes(total) });''')
rep('''? `AI reply drafted with ${attachmentIds.length} attachment${attachmentIds.length === 1 ? "" : "s"} — review it before sending`''',
    '''? tn("ui.ai.drafted-with-attachments", attachmentIds.length, { count: attachmentIds.length })''')

p.write_text(s, encoding='utf-8')
print('batch4 ok')
