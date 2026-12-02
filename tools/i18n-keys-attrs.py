import json
import collections
from pathlib import Path

p = Path('locales/en.json')
e = json.loads(p.read_text(encoding='utf-8'), object_pairs_hook=collections.OrderedDict)
O = collections.OrderedDict
e.update({
    "ui.delegated-mailbox-windows.open-mailbox-in-new-window": "Open {mailbox} in a new window",
    "ui.theme-preferences.density-for": "Density for {folder}",
    "ui.theme-preferences.default-density": "Default ({density})",
    "ui.mail-home-pulse-search-reports-sticky-no.mail-volume-by": "Mail volume by {period}",
    "ui.mail-home-pulse-search-reports-sticky-no.period-message-count": O([("one", "{period}: {count} message"), ("other", "{period}: {count} messages")]),
    "ui.mail-home-pulse-search-reports-sticky-no.date-message-count": "{date}: {count}",
    "ui.mail-home-pulse-search-reports-sticky-no.remove-name": "Remove {name}",
    "ui.files-storage.save-name-to-cabinet": "Save {name} to Cabinet",
    "ui.thread-selection-actions.remove-name": "Remove {name}",
    "ui.compose-manager.priority-label": "{priority} priority",
    "ui.compose-manager.edit-attachment-in-office": "Edit {name} in Office",
    "ui.compose-manager.close-type": "Close {type}",
    "ui.files-storage.data-classification": "Data classification {classification}",
    "ui.files-storage.more-actions-for": "More actions for {name}",
    "ui.files-storage.open-folder-name": "Open folder {name}",
    "ui.files-storage.file": "File",
    "ui.calendar.recurring": "Recurring",
    "ui.calendar.show-or-hide-calendar": "Show or hide {name}",
    "ui.calendar.show-calendar": "Show {name}",
    "ui.calendar.options-for": "Options for {name}",
    "ui.calendar.date-event-count": O([("one", "{date}: {count} event"), ("other", "{date}: {count} events")]),
    "ui.calendar.new-event-on": "New event on {date}",
    "ui.calendar.edit-event-title": "Edit {title}",
    "ui.calendar.use-colour": "Use colour {colour}",
    "ui.settings.shortcut-aria": "{action} shortcut",
    "ui.auth-boot.remove-passkey-name": "Remove {name}",
    "ui.auth-boot.passkey": "passkey",
    "ui.settings.enable-rule-name": "Enable {name}",
    "ui.derived-data.mail-merge-csv-help": "Header row required. Use {{name}} and {{company}} in the subject/body; an unsubscribe link is added automatically.",
    "ui.notes-desk.note-placeholder-example": "Dentist Friday 3pm\n- [ ] Send the Q4 deck\nAlex is out — route refunds to Sam",
    "ui.derived-data.template-subject-example": "Refund for {{order_id}}",
    "ui.derived-data.template-body-example": "Hi {{name}}, …",
    "ui.derived-data.urgent-example": "urgent",
})
p.write_text(json.dumps(e, ensure_ascii=False, indent=2) + "\n", encoding='utf-8', newline='\n')
print(len(e))
