import json
import collections
from pathlib import Path

p = Path('artifacts/i18n-new-en.json')
d = json.loads(p.read_text(encoding='utf-8'), object_pairs_hook=collections.OrderedDict)
d.update({
    "ui.folder-labels.inbox": "Inbox",
    "ui.folder-labels.starred": "Starred",
    "ui.folder-labels.snoozed": "Snoozed",
    "ui.folder-labels.sent": "Sent",
    "ui.folder-labels.drafts": "Drafts",
    "ui.folder-labels.archive": "Archive",
    "ui.folder-labels.spam": "Spam",
    "ui.folder-labels.trash": "Trash",
    "ui.theme-preferences.light": "Light",
    "ui.theme-preferences.dark": "Dark",
    "ui.theme-preferences.system": "System",
    "ui.mandatory-first-login-onboarding.appearance-summary": "{theme} · {accent} accent",
    "ui.hash-tasks.calendar": "Calendar",
    "ui.hash-tasks.people": "People",
    "ui.hash-tasks.tasks": "Tasks",
    "ui.hash-tasks.files": "Files",
    "ui.hash-tasks.scheduled": "Scheduled",
    "ui.alt8mail-office.untitled": "Untitled",
    "ui.alt8mail-intelligence-pre-send-spell-che.morning": "Morning",
    "ui.alt8mail-intelligence-pre-send-spell-che.afternoon": "Afternoon",
    "ui.alt8mail-office.type-document": "Document",
    "ui.alt8mail-office.type-spreadsheet": "Spreadsheet",
    "ui.alt8mail-office.type-presentation": "Presentation",
    "ui.alt8mail-office.noun-document": "document",
    "ui.alt8mail-office.noun-spreadsheet": "spreadsheet",
    "ui.alt8mail-office.noun-presentation": "presentation",
    "ui.alt8mail-office.kicker-documents": "Documents",
    "ui.alt8mail-office.kicker-spreadsheets": "Spreadsheets",
    "ui.alt8mail-office.kicker-presentations": "Presentations",
    "ui.alt8mail-intelligence-pre-send-spell-che.review": "Review",
    "ui.alt8mail-intelligence-pre-send-spell-che.close": "Close",
    "ui.compose-manager.this-sender": "this sender",
    "ui.ai-styles.assertive": "Assertive",
    "ui.ai-styles.casual": "Casual",
    "ui.ai-styles.enthusiastic": "Enthusiastic",
    "ui.ai-styles.funny": "Funny",
    "ui.ai-styles.informational": "Informational",
    "ui.ai-styles.professional": "Professional",
    "ui.ai-styles.urgent": "Urgent",
    "ui.ai-styles.witty": "Witty",
})
p.write_text(json.dumps(d, ensure_ascii=False, indent=2) + "\n", encoding='utf-8')
print(len(d))
