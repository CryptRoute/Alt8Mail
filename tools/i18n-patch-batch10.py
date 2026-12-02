from pathlib import Path

p = Path('public/app.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:120]!r}")
    s = s.replace(old, new)


rep('''const FOLDER_LABELS = { inbox: "Inbox", starred: "Starred", snoozed: "Snoozed", sent: "Sent", drafts: "Drafts", archive: "Archive", spam: "Spam", trash: "Trash" };''',
    '''const FOLDER_LABELS_EN = { inbox: "Inbox", starred: "Starred", snoozed: "Snoozed", sent: "Sent", drafts: "Drafts", archive: "Archive", spam: "Spam", trash: "Trash" };
const FOLDER_LABELS = { inbox: t("ui.folder-labels.inbox"), starred: t("ui.folder-labels.starred"), snoozed: t("ui.folder-labels.snoozed"), sent: t("ui.folder-labels.sent"), drafts: t("ui.folder-labels.drafts"), archive: t("ui.folder-labels.archive"), spam: t("ui.folder-labels.spam"), trash: t("ui.folder-labels.trash") };''')
rep('''const builtin = Object.entries(FOLDER_LABELS).find(([id, label]) => id === value || label.toLowerCase() === value);''',
    '''const builtin = Object.entries(FOLDER_LABELS).find(([id, label]) => id === value || label.toLowerCase() === value || FOLDER_LABELS_EN[id] === value);''')
rep('''const themeLabel = { light: "Light", dark: "Dark", system: "System" }[selection.theme] || selection.theme;''',
    '''const themeLabel = { light: t("ui.theme-preferences.light"), dark: t("ui.theme-preferences.dark"), system: t("ui.theme-preferences.system") }[selection.theme] || selection.theme;''')
rep('''document.getElementById("onboardingSummaryAppearance").textContent = `${themeLabel} · ${accentLabel} accent`;''',
    '''document.getElementById("onboardingSummaryAppearance").textContent = t("ui.mandatory-first-login-onboarding.appearance-summary", { theme: themeLabel, accent: accentLabel });''')
rep('''const HASH_TASK_LABELS = {
  calendar: "Calendar", people: "People", tasks: "Tasks",
  files: "Files", scheduled: "Scheduled"
};''',
    '''const HASH_TASK_LABELS = {
  calendar: t("ui.hash-tasks.calendar"), people: t("ui.hash-tasks.people"), tasks: t("ui.hash-tasks.tasks"),
  files: t("ui.hash-tasks.files"), scheduled: t("ui.hash-tasks.scheduled")
};''')
rep('''name: name || "Attachment",''',
    '''name: name || t("ui.compose-manager.attachment"),''')
rep('''path: "Files",''',
    '''path: t("nav.files"),''')
rep('''input.value.trim() || input.placeholder || "Untitled", format''',
    '''input.value.trim() || input.placeholder || t("ui.alt8mail-office.untitled"), format''')
rep('''kicker: "Morning"''', '''kicker: t("ui.alt8mail-intelligence-pre-send-spell-che.morning")''')
rep('''kicker: "Afternoon"''', '''kicker: t("ui.alt8mail-intelligence-pre-send-spell-che.afternoon")''')
rep('''return { word: "Document", cell: "Spreadsheet", slide: "Presentation", pdf: "PDF" }[type] || t("ui.alt8mail-office.document");''',
    '''return { word: t("ui.alt8mail-office.type-document"), cell: t("ui.alt8mail-office.type-spreadsheet"), slide: t("ui.alt8mail-office.type-presentation"), pdf: "PDF" }[type] || t("ui.alt8mail-office.document");''')
rep('''word: { label: t("shell.wordDocuments"), singular: "document", format: "docx", icon: "i-office-word", kicker: "Documents",''',
    '''word: { label: t("shell.wordDocuments"), singular: t("ui.alt8mail-office.noun-document"), format: "docx", icon: "i-office-word", kicker: t("ui.alt8mail-office.kicker-documents"),''')
rep('''cell: { label: t("shell.excelSpreadsheets"), singular: "spreadsheet", format: "xlsx", icon: "i-office-sheet", kicker: "Spreadsheets",''',
    '''cell: { label: t("shell.excelSpreadsheets"), singular: t("ui.alt8mail-office.noun-spreadsheet"), format: "xlsx", icon: "i-office-sheet", kicker: t("ui.alt8mail-office.kicker-spreadsheets"),''')
rep('''slide: { label: t("shell.powerPointPresentations"), singular: "presentation", format: "pptx", icon: "i-office-slides", kicker: "Presentations",''',
    '''slide: { label: t("shell.powerPointPresentations"), singular: t("ui.alt8mail-office.noun-presentation"), format: "pptx", icon: "i-office-slides", kicker: t("ui.alt8mail-office.kicker-presentations"),''')
rep('''return OFFICE_HUB_META[type]?.singular || "document";''',
    '''return OFFICE_HUB_META[type]?.singular || t("ui.alt8mail-office.noun-document");''')
s = s.replace('''cancelLabel: "Review",''', '''cancelLabel: t("ui.alt8mail-intelligence-pre-send-spell-che.review"),''')
s = s.replace('''cancelLabel: "Close",''', '''cancelLabel: t("ui.alt8mail-intelligence-pre-send-spell-che.close"),''')
rep('''const name = warning?.senderName || warning?.senderEmail || "this sender";''',
    '''const name = warning?.senderName || warning?.senderEmail || t("ui.compose-manager.this-sender");''')

p.write_text(s, encoding='utf-8')
print('batch10 ok')
