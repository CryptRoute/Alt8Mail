import json
import collections
from pathlib import Path

p = Path('artifacts/i18n-new-en.json')
d = json.loads(p.read_text(encoding='utf-8'), object_pairs_hook=collections.OrderedDict)
d.update({
    "addons.links.website": "Website",
    "addons.links.support": "Support",
    "addons.links.docs": "Docs",
    "addons.links.privacy": "Privacy",
    "format.yesterday": "Yesterday",
    "people.source.directory": "Directory",
    "people.source.auto-saved": "Auto-saved",
    "people.detail.email": "Email",
    "people.detail.phone": "Phone",
    "people.detail.company": "Company",
    "people.detail.birthday": "Birthday",
    "people.detail.address-book": "Address book",
    "people.detail.title": "Title",
    "people.detail.team": "Team",
    "people.detail.location": "Location",
    "people.detail.reports-to": "Reports to",
    "people.contacts": "Contacts",
})
p.write_text(json.dumps(d, ensure_ascii=False, indent=2) + "\n", encoding='utf-8')
print(len(d))
