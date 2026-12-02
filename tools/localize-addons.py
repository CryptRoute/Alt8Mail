import io

p = "public/src/addons/addons.js"
s = open(p, encoding="utf-8").read()
s = s.replace('import { t, tn } from "../../i18n.mjs";', 'import { t, tn, tp } from "../../i18n.mjs";', 1)
repls = [
    ('<div><p class="eyebrow">Curated by Alt8Mail</p><h2>Do more from your inbox</h2><p>Install first-party-reviewed add-ons for your workspace. Nothing runs inside the mail page, and every permission is shown before you connect.</p></div>',
     '<div><p class="eyebrow">${t("addons.curated-by")}</p><h2>${t("addons.hero-title")}</h2><p>${t("addons.hero-body")}</p></div>'),
    ('<span class="addons-reviewed-pill"><svg class="icon" aria-hidden="true"><use href="#i-shield-check"/></svg>First-party reviewed</span><button class="btn-secondary small" id="addonsRefreshBtn" type="button"><svg class="icon" aria-hidden="true"><use href="#i-refresh"/></svg>Refresh</button>',
     '<span class="addons-reviewed-pill"><svg class="icon" aria-hidden="true"><use href="#i-shield-check"/></svg>${t("addons.verified")}</span><button class="btn-secondary small" id="addonsRefreshBtn" type="button"><svg class="icon" aria-hidden="true"><use href="#i-refresh"/></svg>${t("addons.refresh")}</button>'),
    ('<button class="addons-filter is-active" data-addons-filter="all" type="button">All</button>\n          <button class="addons-filter" data-addons-filter="installed" type="button">Installed</button>\n          <button class="addons-filter" data-addons-filter="available" type="button">Available</button>\n          <button class="addons-filter" data-addons-filter="setup" type="button">Needs setup</button>',
     '<button class="addons-filter is-active" data-addons-filter="all" type="button">${t("addons.filter.all")}</button>\n          <button class="addons-filter" data-addons-filter="installed" type="button">${t("addons.filter.installed")}</button>\n          <button class="addons-filter" data-addons-filter="available" type="button">${t("addons.filter.available")}</button>\n          <button class="addons-filter" data-addons-filter="setup" type="button">${t("addons.filter.setup")}</button>'),
    ('<p class="addons-footnote"><svg class="icon" aria-hidden="true"><use href="#i-lock"/></svg>Add-ons are disabled in delegated mailbox windows. Provider credentials are encrypted at rest and only used for the actions you run.</p>',
     '<p class="addons-footnote"><svg class="icon" aria-hidden="true"><use href="#i-lock"/></svg>${t("addons.footnote")}</p>'),
    ('<div class="addon-permissions-head"><svg class="icon" aria-hidden="true"><use href="#i-shield-check"/></svg><strong>What this add-on can do</strong></div>\n            <ul id="addonSetupPermissions"></ul>\n            <p>Alt8Mail only sends data for actions you explicitly run. You can remove access at any time.</p>',
     '<div class="addon-permissions-head"><svg class="icon" aria-hidden="true"><use href="#i-shield-check"/></svg><strong>${t("addons.setup.can-do-title")}</strong></div>\n            <ul id="addonSetupPermissions"></ul>\n            <p>${t("addons.setup.data-note")}</p>'),
    ('<button class="link-btn addon-disable-btn" id="addonSetupDisable" type="button" hidden>Disable for workspace</button>',
     '<button class="link-btn addon-disable-btn" id="addonSetupDisable" type="button" hidden>${t("addons.setup.disable-workspace")}</button>'),
    ('<button class="btn-secondary" type="button" data-addon-setup-close>Cancel</button>\n          <button class="btn-primary" id="addonSetupSave" type="button">Save</button>',
     '<button class="btn-secondary" type="button" data-addon-setup-close>${t("common.cancel")}</button>\n          <button class="btn-primary" id="addonSetupSave" type="button">${t("common.save")}</button>'),
    ('<footer class="addon-setup-foot"><span class="tool-spacer"></span><button class="btn-primary" type="button" data-addon-details-close>Done</button></footer>',
     '<footer class="addon-setup-foot"><span class="tool-spacer"></span><button class="btn-primary" type="button" data-addon-details-close>${t("common.done")}</button></footer>'),
    ('    summary.textContent = state.addonsLoading && !state.addonsLoaded\n      ? "Loading add-ons…"\n      : `${(state.addons || []).length} add-ons · ${available} ready · ${installed} installed`;',
     '    const total = (state.addons || []).length;\n    summary.textContent = state.addonsLoading && !state.addonsLoaded\n      ? t("addons.loading")\n      : tn("addons.summary", total, { count: total, ready: available, installed });'),
    ('    empty.innerHTML = `<svg class="icon" aria-hidden="true"><use href="#i-grid"/></svg><strong>No add-ons match this view</strong><span>Try another search or filter.</span>`;',
     '    empty.innerHTML = `<svg class="icon" aria-hidden="true"><use href="#i-grid"/></svg><strong>${t("addons.empty-title")}</strong><span>${t("addons.empty-hint")}</span>`;'),
    ('    showToast(`${addon.name} removed`);', '    showToast(t("addons.removed", { name: addon.name }));'),
    ('  menu.innerHTML = `<div class="reader-addons-head"><span>Add-on actions</span><span>${actions.length}</span></div>',
     '  menu.innerHTML = `<div class="reader-addons-head"><span>${t("addons.reader-menu-title")}</span><span>${actions.length}</span></div>'),
    ('<small>${esc(addon.name)} · ${esc((addon.permissions || [])[0] || "First-party add-on")}</small>',
     '<small>${esc(addon.name)} · ${esc(tp((addon.permissions || [])[0] || t("addons.first-party")))}</small>'),
]
for old, new in repls:
    if old not in s:
        print("MISS", old[:80])
    s = s.replace(old, new)
s = s.replace('${esc(addon.description || "")}', '${esc(tp(addon.description || ""))}')
s = s.replace('${esc(addon.category || t("addons.addon"))}', '${esc(addonCategoryLabel(addon.category))}')
s = s.replace('document.getElementById("addonSetupSubtitle").textContent = addon.description || "";',
              'document.getElementById("addonSetupSubtitle").textContent = tp(addon.description || "");')
s = s.replace('<span>${esc(field.label)}${field.required ? " *" : ""}</span>',
              '<span>${esc(tp(field.label))}${field.required ? " *" : ""}</span>')
s = s.replace('<option value="${esc(option.value)}" ${String(value) === String(option.value) ? "selected" : ""}>${esc(option.label)}</option>',
              '<option value="${esc(option.value)}" ${String(value) === String(option.value) ? "selected" : ""}>${esc(tp(option.label))}</option>')
s = s.replace('${field.help ? `<small>${esc(field.help)}</small>` : ""}',
              '${field.help ? `<small>${esc(tp(field.help))}</small>` : ""}')
s = s.replace('placeholder="${esc(field.placeholder || "")}"', 'placeholder="${esc(tp(field.placeholder || ""))}"')
s = s.replace('(addon.permissions || []).map((permission) => `<li>${esc(permission)}</li>`)',
              '(addon.permissions || []).map((permission) => `<li>${esc(tp(permission))}</li>`)')
s = s.replace('<p class="addon-details-tagline">${esc(addon.tagline || addon.description || "")}</p>',
              '<p class="addon-details-tagline">${esc(tp(addon.tagline || addon.description || ""))}</p>')
s = s.replace('${esc(addon.category || t("addons.addon"))}</dd>', '${esc(addonCategoryLabel(addon.category))}</dd>')
s = s.replace('${actions.map((action) => `<li><strong>${esc(action.label)}</strong>${action.description ? `<span>${esc(action.description)}</span>` : ""}</li>`).join("")}',
              '${actions.map((action) => `<li><strong>${esc(tp(action.label))}</strong>${action.description ? `<span>${esc(tp(action.description))}</span>` : ""}</li>`).join("")}')
s = s.replace('${permissions.map((permission) => `<li>${esc(permission)}</li>`).join("")}',
              '${permissions.map((permission) => `<li>${esc(tp(permission))}</li>`).join("")}')
if 'function addonCategoryLabel' not in s:
    s = s.replace('export function addonCardMarkup(addon) {', '''function addonCategoryLabel(category) {
  const value = String(category || "").trim();
  if (!value) return t("addons.addon");
  const key = `addons.category.${value.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "")}`;
  const translated = t(key);
  return translated === key ? tp(value) : translated;
}

export function addonCardMarkup(addon) {''', 1)
open(p, "w", encoding="utf-8", newline="\n").write(s)
print("addons localized")
