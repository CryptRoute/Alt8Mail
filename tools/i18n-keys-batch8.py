import json
import collections
from pathlib import Path

p = Path('artifacts/i18n-new-en.json')
d = json.loads(p.read_text(encoding='utf-8'), object_pairs_hook=collections.OrderedDict)
O = collections.OrderedDict
d.update({
    "ui.server-backed-workspace-preferences.work-hours-range": "Work hours {start} – {end} · {days}",
    "ui.server-backed-workspace-preferences.work-hours-saved": "Work hours saved",
    "ui.account-chrome.reaction-rule-delete-confirm": "“{rule}” will stop adding reactions to new mail. Existing reactions stay in place.",
    "ui.mail-home-pulse-search-reports-sticky-no.received-and-sent": "· received and sent",
    "ui.account-chrome.unread-count": O([("one", "{count} unread"), ("other", "{count} unread")]),
    "ui.mail-home-pulse-search-reports-sticky-no.total-count": "{count} total",
    "ui.mail-home-pulse-search-reports-sticky-no.reaction": "reaction",
    "ui.mail-home-pulse-search-reports-sticky-no.times-count": O([("one", "{count} time"), ("other", "{count} times")]),
    "ui.alt8mail-office.messages-carrying-type": "Messages carrying a {type} attachment",
    "ui.alt8mail-office.browse-all-type": "Browse all {type}",
    "ui.alt8mail-office.dock-limit-open": "The Office dock can hold {limit} documents. Close one before opening another.",
    "ui.alt8mail-office.version-number": "Version {version}",
    "ui.alt8mail-office.review-version": "Review version {version}",
    "ui.alt8mail-office.version-option": "Version {version}{current}",
    "ui.alt8mail-office.current-suffix": " (current)",
    "ui.alt8mail-office.disconnect-provider-title": "Disconnect {provider}?",
    "ui.scheduled-outbox.to-from-summary": "To {to} · from {from}",
    "ui.scheduled-outbox.was-scheduled-for": "Was scheduled for {when}",
    "ui.status-bar-quota-pending-sends.queued-count": O([("one", "{count} queued"), ("other", "{count} queued")]),
})
p.write_text(json.dumps(d, ensure_ascii=False, indent=2) + "\n", encoding='utf-8')
print(len(d))
