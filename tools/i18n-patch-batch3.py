from pathlib import Path

p = Path('public/app.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:120]!r}")
    s = s.replace(old, new)


rep('''`<div class="reaction-catalog-empty">No emoji match “${esc(query)}”.</div>`''',
    '''`<div class="reaction-catalog-empty">${esc(t("ui.reactions.no-emoji-match", { query }))}</div>`''')
rep('''    <p><strong>${esc(senderName)}</strong> will receive a short email from ${esc(reactorName)} at ${esc(organization)}.</p>''',
    '''    <p>${esc(t("ui.derived-data.reaction-confirm-copy", { sender: senderName, reactor: reactorName, organization }))}</p>''')
rep('''<div><b>${esc(reactorName)} from ${esc(organization)}</b><small>''',
    '''<div><b>${esc(t("ui.derived-data.reactor-from-org", { reactor: reactorName, organization }))}</b><small>''')
rep('''title="${esc(item.label)}: ${yearNumber(count)} messages" aria-label="${esc(item.label)}: ${yearNumber(count)} messages"''',
    '''title="${esc(tn("ui.account-chrome.month-message-count", count, { month: item.label, count: yearNumber(count) }))}" aria-label="${esc(tn("ui.account-chrome.month-message-count", count, { month: item.label, count: yearNumber(count) }))}"''')
rep('''<h3>${esc(data.year)} in your inbox</h3>''',
    '''<h3>${esc(t("ui.account-chrome.year-in-your-inbox", { year: data.year }))}</h3>''')
rep('''<small>${yearNumber(totals.threads)} conversations</small>''',
    '''<small>${esc(tn("ui.account-chrome.conversations-count", totals.threads, { count: yearNumber(totals.threads) }))}</small>''')
rep('''<small>${yearNumber(totals.received)} received</small>''',
    '''<small>${esc(tn("ui.account-chrome.received-count", totals.received, { count: yearNumber(totals.received) }))}</small>''')
rep('''<small>about ${yearNumber(totals.newsletters)} newsletters</small>''',
    '''<small>${esc(tn("ui.account-chrome.about-newsletters", totals.newsletters, { count: yearNumber(totals.newsletters) }))}</small>''')
rep('''<span>Busiest: ${esc(data.busiestMonth?.label || "—")} · ${yearNumber(data.busiestMonth?.count || 0)}</span>''',
    '''<span>${esc(t("ui.account-chrome.busiest-month", { month: data.busiestMonth?.label || "—", count: yearNumber(data.busiestMonth?.count || 0) }))}</span>''')
rep('''<span>Busiest day: ${esc(data.busiestDay?.date ? formatDateOnly(data.busiestDay.date) : "—")}</span><span>Busiest hour: ${esc(Number.isFinite(Number(data.busiestHour?.hour)) ? `${data.busiestHour.hour}:00` : "—")}</span><span>${yearNumber(totals.newsletters)} newsletters</span>${data.unsubscribed ? `<span>${yearNumber(data.unsubscribed)} ${Number(data.unsubscribed) === 1 ? "unsubscribe" : "unsubscribes"}</span>` : ""}''',
    '''<span>${esc(t("ui.account-chrome.busiest-day", { date: data.busiestDay?.date ? formatDateOnly(data.busiestDay.date) : "—" }))}</span><span>${esc(t("ui.account-chrome.busiest-hour", { hour: Number.isFinite(Number(data.busiestHour?.hour)) ? `${data.busiestHour.hour}:00` : "—" }))}</span><span>${esc(tn("ui.account-chrome.newsletter-count", totals.newsletters, { count: yearNumber(totals.newsletters) }))}</span>${data.unsubscribed ? `<span>${esc(tn("ui.account-chrome.unsubscribe-count", data.unsubscribed, { count: yearNumber(data.unsubscribed) }))}</span>` : ""}''')
rep('''topAvatar.title = `${user.name} — account settings`;''',
    '''topAvatar.title = t("ui.account-chrome.account-settings-for", { name: user.name });''')
rep('''return `${count} ${count === 1 ? "mailbox" : "mailboxes"} · unified inbox`;''',
    '''return tn("ui.account-chrome.mailbox-unified-inbox", count, { count });''')
rep('''title="${unread} unread message${unread === 1 ? "" : "s"}"''',
    '''title="${esc(tn("ui.account-chrome.unread-message-count", unread, { count: unread }))}"''')
rep('''? `Delegated mailbox: ${title}${subtitle ? `, ${subtitle}` : ""}${unreadTotal ? `, ${unreadTotal} unread` : ""}`''',
    '''? t("ui.account-chrome.delegated-mailbox-aria", { title, subtitle: subtitle ? `, ${subtitle}` : "", unread: unreadTotal ? t("ui.account-chrome.unread-suffix", { count: unreadTotal }) : "" })''')
rep(''': `Mailbox: ${title}${subtitle ? `, ${subtitle}` : ""}${unreadTotal ? `, ${unreadTotal} unread across mailboxes` : ""}. Switch mailbox`);''',
    ''': t("ui.account-chrome.mailbox-aria", { title, subtitle: subtitle ? `, ${subtitle}` : "", unread: unreadTotal ? t("ui.account-chrome.unread-across-mailboxes-suffix", { count: unreadTotal }) : "" }));''')
rep('''open.setAttribute("aria-label", `Open ${accountMenuTitle(account)} with new mail from ${sender}`);''',
    '''open.setAttribute("aria-label", t("ui.account-chrome.open-account-new-mail-from", { account: accountMenuTitle(account), sender }));''')
rep('''showBrowserNotification(`New mail in ${accountMenuTitle(account)}`, `${sender}: ${subject}`, `a8m-account-${account.id}`);''',
    '''showBrowserNotification(t("ui.account-chrome.new-mail-in-account", { account: accountMenuTitle(account) }), `${sender}: ${subject}`, `a8m-account-${account.id}`);''')
rep('''showToast(`New mail in ${accountMenuTitle(account)}: ${subject}`, t("tasks.status.open"), () => {''',
    '''showToast(t("ui.account-chrome.new-mail-in-account-subject", { account: accountMenuTitle(account), subject }), t("tasks.status.open"), () => {''')
rep('''<p class="mailbox-footnote">${icon("i-lock")} Your password or OAuth token is encrypted and never shown after saving.</p>''',
    '''<p class="mailbox-footnote">${icon("i-lock")} ${t("ui.account-chrome.password-encrypted-note")}</p>''')
rep('''<div><strong>${esc(selected.name)} sign-in is not set up yet</strong><span>Ask your administrator to add the ${selected.id === "microsoft" ? t("ui.auth-boot.microsoft") : t("ui.account-chrome.google")} OAuth application in System Control → Mail OAuth.''',
    '''<div><strong>${esc(t("ui.account-chrome.provider-sign-in-not-set-up", { provider: selected.name }))}</strong><span>${esc(t("ui.account-chrome.ask-admin-oauth", { provider: selected.id === "microsoft" ? t("ui.auth-boot.microsoft") : t("ui.account-chrome.google") }))}''')
rep('''data-gmail-password>${icon("i-key")}Use an app password instead</button>''',
    '''data-gmail-password>${icon("i-key")}${t("ui.account-chrome.use-an-app-password-instead")}</button>''')
rep('''data-gmail-oauth>${icon("i-arrow-left")}Use Google sign-in instead</button>''',
    '''data-gmail-oauth>${icon("i-arrow-left")}${t("ui.account-chrome.use-google-sign-in-instead")}</button>''')
rep('''<summary>${icon("i-sliders")}Advanced server settings<span>''',
    '''<summary>${icon("i-sliders")}${t("ui.account-chrome.advanced-server-settings")}<span>''')
rep('''<p>${esc(selected?.name || t("ui.account-chrome.your-mailbox"))} is ready. Alt8Mail will read new mail and send through this account's own server.</p>''',
    '''<p>${esc(t("ui.account-chrome.account-ready-copy", { provider: selected?.name || t("ui.account-chrome.your-mailbox") }))}</p>''')
rep('''<strong>${esc((reauth ? account.imapHost : draft.imapHost) || "provider default")}</strong><small>${icon("i-check-circle")} Verified</small>''',
    '''<strong>${esc((reauth ? account.imapHost : draft.imapHost) || t("ui.account-chrome.provider-default"))}</strong><small>${icon("i-check-circle")} ${t("ui.account-chrome.verified")}</small>''')
rep('''<strong>${esc((reauth ? account.smtpHost : draft.smtpHost) || "provider default")}</strong><small>${icon("i-check-circle")} Verified</small>''',
    '''<strong>${esc((reauth ? account.smtpHost : draft.smtpHost) || t("ui.account-chrome.provider-default"))}</strong><small>${icon("i-check-circle")} ${t("ui.account-chrome.verified")}</small>''')
rep('''<p class="mailbox-footnote">${icon("i-lock")} You can remove this account at any time from Settings → Connected accounts.</p>''',
    '''<p class="mailbox-footnote">${icon("i-lock")} ${t("ui.account-chrome.remove-account-note")}</p>''')
rep('''${icon("i-close")}Cancel</button>`;''',
    '''${icon("i-close")}${t("tasks.action.cancel")}</button>`;''')
rep('''${icon("i-arrow-left")}Back</button>`''',
    '''${icon("i-arrow-left")}${t("ui.account-chrome.back")}</button>`''')
rep('''<span>${esc(selected.name)} sign-in unavailable</span>''',
    '''<span>${esc(t("ui.account-chrome.provider-sign-in-unavailable", { provider: selected.name }))}</span>''')
rep('''disabled>${icon("i-check-circle")}Connect account</button>''',
    '''disabled>${icon("i-check-circle")}${t("ui.account-chrome.connect-account")}</button>''')
rep('''${icon("i-arrow-left")}Back to edit</button>''',
    '''${icon("i-arrow-left")}${t("ui.account-chrome.back-to-edit")}</button>''')
rep('''message: `Cached messages and folders for ${account.email} will be removed from Alt8Mail. The account itself is not changed.`,''',
    '''message: t("ui.account-chrome.remove-account-confirm", { email: account.email }),''')
rep('''const when = session.current ? t("ui.account-chrome.current-session") : `Last active ${formatRelativeTime(session.lastSeenAt)}`;''',
    '''const when = session.current ? t("ui.account-chrome.current-session") : t("ui.account-chrome.last-active", { time: formatRelativeTime(session.lastSeenAt) });''')
rep('''showToast(`${data.revoked || 0} other session${data.revoked === 1 ? "" : "s"} signed out`);''',
    '''showToast(tn("ui.account-chrome.other-sessions-signed-out", data.revoked || 0, { count: data.revoked || 0 }));''')

p.write_text(s, encoding='utf-8')
print('batch3 ok')
