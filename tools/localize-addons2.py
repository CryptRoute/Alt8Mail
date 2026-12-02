p = "public/src/addons/addons.js"
s = open(p, encoding="utf-8").read()
s = s.replace('document.getElementById("addonDetailsSubtitle").textContent = `${addon.vendor || "Alt8Mail"} · ${addon.category || t("addons.addon")}`;',
              'document.getElementById("addonDetailsSubtitle").textContent = `${addon.vendor || "Alt8Mail"} · ${addonCategoryLabel(addon.category)}`;')
s = s.replace('`<span>${esc(addon.connectionLabel)}</span>`', '`<span>${esc(tp(addon.connectionLabel))}</span>`')
s = s.replace('<strong>${esc(action.label)}</strong><small>${esc(addon.name)}', '<strong>${esc(tp(action.label))}</strong><small>${esc(addon.name)}')
s = s.replace('t("addons.setup.enter-field", { field: field.label })', 't("addons.setup.enter-field", { field: tp(field.label) })')
open(p, "w", encoding="utf-8", newline="\n").write(s)
print("addons follow-up")
