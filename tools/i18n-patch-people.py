from pathlib import Path

p = Path('public/src/people/people.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:100]!r}")
    s = s.replace(old, new)


rep('''import { showError, showToast } from "../core/toast.js";''',
    '''import { showError, showToast } from "../core/toast.js";
import { t, tn } from "../../i18n.mjs";''')
rep('''const primary = String(person.title || (person.source === "directory" ? person.role : "Contact") || "").trim();''',
    '''const primary = String(person.title || (person.source === "directory" ? person.role : t("people.contact")) || "").trim();''')
rep('''return primary || company || "Saved contact";''', '''return primary || company || t("people.saved-contact");''')
rep('''<strong>${query ? "No people found" : "No contacts here yet"}</strong>
      <span>${query ? "Try a different name, email or company." : "Recipients you email are saved automatically and appear here."}</span>''',
    '''<strong>${query ? t("people.no-people-found") : t("people.no-contacts")}</strong>
      <span>${query ? t("people.try-different") : t("people.auto-saved-note")}</span>''')
rep('''groups.push({ key: "directory", label: "Internal directory", people:''',
    '''groups.push({ key: "directory", label: t("people.internal-directory"), people:''')
rep('''groups.push({ key: "contacts", label: "Your contacts", people:''',
    '''groups.push({ key: "contacts", label: t("people.your-contacts"), people:''')
rep('''if (email && !record) { showToast("Contact not found"); return; }''',
    '''if (email && !record) { showToast(t("people.contact-not-found")); return; }''')
rep('''textContent = record ? "Edit contact" : "New contact";''',
    '''textContent = record ? t("people.edit-contact") : t("people.new-contact");''')
rep('''if (!name) { showToast("Give the address book a name"); return; }''',
    '''if (!name) { showToast(t("people.address-book-name-required")); return; }''')
rep('''showToast("Address book created");''', '''showToast(t("people.address-book-created"));''')
rep('''if (!name) { showToast("Add a contact name"); return; }''',
    '''if (!name) { showToast(t("people.name-required")); return; }''')
rep('''if (!email || !email.includes("@")) { showToast("Add a valid email address"); return; }''',
    '''if (!email || !email.includes("@")) { showToast(t("people.email-required")); return; }''')
rep('''showToast(editingId ? "Contact updated" : "Contact created");''',
    '''showToast(editingId ? t("people.contact-updated") : t("people.contact-created"));''')
rep('''title: "Delete this contact?", message: "The contact will be removed from People. Existing messages are not affected.", confirmLabel: "Delete contact",''',
    '''title: t("people.delete-title"), message: t("people.delete-message"), confirmLabel: t("people.delete-contact"),''')
rep('''if (!record) { showToast("Contact not found"); return; }''',
    '''if (!record) { showToast(t("people.contact-not-found")); return; }''')
rep('''showToast("Contact deleted");''', '''showToast(t("people.contact-deleted"));''')
rep('''const sourceLabel = person.source === "directory" ? "Internal directory" : person.source === "auto" ? "Auto-saved recipient" : "Personal contact";''',
    '''const sourceLabel = person.source === "directory" ? t("people.internal-directory") : person.source === "auto" ? t("people.auto-saved-recipient") : t("people.personal-contact");''')
rep('''data-edit-contact="${esc(person.email)}" type="button">Edit contact</button>''',
    '''data-edit-contact="${esc(person.email)}" type="button">${t("people.edit-contact")}</button>''')
rep('''data-delete-contact="${esc(person.email)}" type="button">Delete</button>''',
    '''data-delete-contact="${esc(person.email)}" type="button">${t("people.delete")}</button>''')
rep('''() => showToast("Email address copied"),''', '''() => showToast(t("people.email-copied")),''')
rep('''() => showToast("Copy failed — select the address instead")''', '''() => showToast(t("people.copy-failed"))''')
rep('''showToast("Copy failed — select the address instead");''', '''showToast(t("people.copy-failed"));''')
p.write_text(s, encoding='utf-8')
print('people ok')
