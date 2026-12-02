from pathlib import Path


def patch(path, pairs):
    p = Path(path)
    s = p.read_text(encoding='utf-8')
    for old, new in pairs:
        n = s.count(old)
        if n != 1:
            raise SystemExit(f"COUNT {n} in {path}: {old[:100]!r}")
        s = s.replace(old, new)
    p.write_text(s, encoding='utf-8')
    print(path, 'ok')


patch('public/src/addons/addons.js', [
    ('''    ["Website", addon.websiteUrl],
    ["Support", addon.supportUrl],
    ["Docs", addon.docsUrl],
    ["Privacy", addon.privacyUrl]''',
     '''    [t("addons.links.website"), addon.websiteUrl],
    [t("addons.links.support"), addon.supportUrl],
    [t("addons.links.docs"), addon.docsUrl],
    [t("addons.links.privacy"), addon.privacyUrl]'''),
])

patch('public/src/core/format.js', [
    ('''if (key === addDaysToKey(today, -1)) return "Yesterday";''',
     '''if (key === addDaysToKey(today, -1)) return t("format.yesterday");'''),
])

patch('public/src/people/people.js', [
    ('''if (person.source === "directory") return "Directory";
  if (person.source === "auto") return "Auto-saved";
  return "Contact";''',
     '''if (person.source === "directory") return t("people.source.directory");
  if (person.source === "auto") return t("people.source.auto-saved");
  return t("people.contact");'''),
    ('''<span class="info-label">Email</span>''', '''<span class="info-label">${t("people.detail.email")}</span>'''),
    ('''<span class="info-label">Phone</span>''', '''<span class="info-label">${t("people.detail.phone")}</span>'''),
    ('''<span class="info-label">Company</span>''', '''<span class="info-label">${t("people.detail.company")}</span>'''),
    ('''<span class="info-label">Birthday</span>''', '''<span class="info-label">${t("people.detail.birthday")}</span>'''),
    ('''<span class="info-label">Address book</span>''', '''<span class="info-label">${t("people.detail.address-book")}</span>'''),
    ('''<span class="info-label">Title</span>''', '''<span class="info-label">${t("people.detail.title")}</span>'''),
    ('''<span class="info-label">Team</span>''', '''<span class="info-label">${t("people.detail.team")}</span>'''),
    ('''<span class="info-label">Location</span>''', '''<span class="info-label">${t("people.detail.location")}</span>'''),
    ('''<span class="info-label">Reports to</span>''', '''<span class="info-label">${t("people.detail.reports-to")}</span>'''),
    ('''?.name || "Contacts")''', '''?.name || t("people.contacts"))'''),
])

patch('public/sw.js', [
    ('''new Response("Offline", { status: 503, headers: { "Content-Type": "text/plain" } })''',
     '''new Response("", { status: 503, headers: { "Content-Type": "text/plain" } })'''),
])
