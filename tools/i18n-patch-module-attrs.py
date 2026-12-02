from pathlib import Path

p = Path('public/src/addons/addons.js')
s = p.read_text(encoding='utf-8')
pairs = [
    ('placeholder="Search add-ons" autocomplete="off" spellcheck="false" aria-label="Search add-ons"',
     'placeholder="${esc(t("addons.search-placeholder"))}" autocomplete="off" spellcheck="false" aria-label="${esc(t("addons.search-placeholder"))}"'),
    ('<div class="addons-filters" role="group" aria-label="Filter add-ons">',
     '<div class="addons-filters" role="group" aria-label="${esc(t("addons.filter-aria"))}">'),
    ('aria-label="Close add-on setup"', 'aria-label="${esc(t("addons.setup.close"))}"'),
    ('aria-label="Close result"', 'aria-label="${esc(t("addons.result.close"))}"'),
    ('aria-label="Close add-on details"', 'aria-label="${esc(t("addons.details.close"))}"'),
    ('title="First-party reviewed"', 'title="${esc(t("addons.verified"))}"'),
    ('aria-label="Add-on actions" title="Add-on actions"', 'aria-label="${esc(t("addons.actions"))}" title="${esc(t("addons.actions"))}"'),
    ('<p class="eyebrow" id="addonSetupEyebrow">Add-on setup</p><h2 id="addonSetupTitle">Connect add-on</h2>',
     '<p class="eyebrow" id="addonSetupEyebrow">${t("addons.setup.eyebrow")}</p><h2 id="addonSetupTitle">${t("addons.setup.connect-title")}</h2>'),
    ('<p class="eyebrow" id="addonResultEyebrow">Add-on result</p><h2 id="addonResultTitle">Result</h2>',
     '<p class="eyebrow" id="addonResultEyebrow">${t("addons.result.eyebrow")}</p><h2 id="addonResultTitle">${t("addons.result.title")}</h2>'),
    ('<svg class="icon" aria-hidden="true"><use href="#i-copy"/></svg>Copy</button><button class="btn-primary" type="button" data-addon-result-close>Done</button>',
     '<svg class="icon" aria-hidden="true"><use href="#i-copy"/></svg>${t("addons.result.copy")}</button><button class="btn-primary" type="button" data-addon-result-close>${t("common.done")}</button>'),
    ('<p class="eyebrow" id="addonDetailsEyebrow">Add-on details</p><h2 id="addonDetailsTitle">Add-on</h2>',
     '<p class="eyebrow" id="addonDetailsEyebrow">${t("addons.details.eyebrow")}</p><h2 id="addonDetailsTitle">${t("addons.addon")}</h2>'),
    ('<span class="tool-label">Add-ons</span>', '<span class="tool-label">${t("addons.tool-label")}</span>'),
]
for old, new in pairs:
    if s.count(old) != 1:
        raise SystemExit(f"COUNT {s.count(old)} addons: {old[:90]!r}")
    s = s.replace(old, new)
p.write_text(s, encoding='utf-8', newline='\n')
print('addons attrs ok')

p = Path('public/src/core/dom.js')
s = p.read_text(encoding='utf-8')
s = s.replace('import { t } from "../../i18n.mjs";', 'import { t, tn } from "../../i18n.mjs";')
pairs = [
    ('data-prompt-cancel aria-label="Close"', 'data-prompt-cancel aria-label="${esc(t("common.close"))}"'),
    ('data-followup-close aria-label="Close"', 'data-followup-close aria-label="${esc(t("common.close"))}"'),
    ('<div class="followup-presets" role="group" aria-label="When to follow up">',
     '<div class="followup-presets" role="group" aria-label="${esc(t("followup.when"))}">'),
    ('${[1, 3, 7, 14, 30].map((days) => `<button class="followup-preset" type="button" data-followup-days-preset="${days}">${days} day${days === 1 ? "" : "s"}</button>`).join("")}',
     '${[1, 3, 7, 14, 30].map((days) => `<button class="followup-preset" type="button" data-followup-days-preset="${days}">${esc(tn("followup.days-count", days, { count: days }))}</button>`).join("")}'),
    ('aria-label="Custom days"', 'aria-label="${esc(t("followup.custom-days"))}"'),
    ('<span>days</span>', '<span>${t("followup.days-label")}</span>'),
    ('<span id="followupDueLabel">We\'ll bring this conversation back tomorrow.</span>',
     '<span id="followupDueLabel">${t("followup.initial-due")}</span>'),
]
for old, new in pairs:
    if s.count(old) != 1:
        raise SystemExit(f"COUNT {s.count(old)} dom: {old[:90]!r}")
    s = s.replace(old, new)
p.write_text(s, encoding='utf-8', newline='\n')
print('dom attrs ok')
