/* Transport rules 1.0: ordered tenant mail-flow rules, dry-run and run telemetry. */

const rulesState = {
  rules: [],
  total: 0,
  page: 1,
  limit: 50,
  q: "",
  status: "",
  detail: null,
  wizard: null,
  searchTimer: null
};

const RULE_FIELDS = [
  ["all", "Apply to all messages"],
  ["direction", "Message direction"],
  ["sender", "Sender"],
  ["recipient", "Any recipient"],
  ["subject", "Subject"],
  ["body", "Message body"],
  ["header", "Message header"],
  ["attachment", "Attachment name"],
  ["size", "Message size (bytes)"],
  ["recipient_count", "Recipient count"],
  ["domain_pair", "Sender/recipient domains"],
  ["sender_domain", "Sender domain"],
  ["recipient_domain", "Recipient domain"]
];

const RULE_OPERATORS = [
  ["always", "Apply to all"], ["equals", "Equals"], ["not_equals", "Does not equal"],
  ["contains", "Contains"], ["not_contains", "Does not contain"], ["starts_with", "Starts with"],
  ["ends_with", "Ends with"], ["regex", "Matches regex"], ["domain_is", "Domain is"],
  ["domain_in", "Domain is one of"], ["in_list", "Is one of"], ["not_in_list", "Is not one of"],
  ["member_of_group", "Member of group"], ["has_attachment", "Has an attachment"],
  ["extension_is", "Attachment extension is"], ["greater_than", "Greater than"],
  ["less_than", "Less than"], ["greater_or_equal", "Greater than or equal"],
  ["less_or_equal", "Less than or equal"], ["same_domain", "Same domain"],
  ["different_domain", "Different domain"]
];

const RULE_ACTION_TYPES = [
  ["", "Choose an action"],
  ["add_recipients", "Add recipients"], ["redirect", "Redirect to recipients"],
  ["save_copy", "Send a copy to"], ["block", "Block the message"],
  ["discard", "Discard silently"], ["quarantine", "Quarantine"],
  ["prepend_subject", "Prepend subject"], ["add_header", "Add header"],
  ["replace_header", "Replace header"], ["disclaimer", "Add disclaimer"],
  ["incident_report", "Flag an incident"], ["modify_security", "Set security label"]
];

function ruleStatusBadge(rule) {
  if (rule.validationState === "unsupported") return `<span class="badge suspended">Unsupported</span>`;
  if (rule.validationState === "warning") return `<span class="badge invited">Warning</span>`;
  if (!rule.enabled) return `<span class="badge neutral">Disabled</span>`;
  return `<span class="badge active">Enabled</span>`;
}

function ruleValidationLabel(rule) {
  if (rule.validationState === "unsupported") return "Unsupported";
  if (rule.validationState === "warning") return "Warning";
  return "Supported";
}

function ruleFieldLabel(field) {
  return RULE_FIELDS.find(([value]) => value === field)?.[1] || field || "Condition";
}

function ruleActionLabel(action) {
  return RULE_ACTION_TYPES.find(([value]) => value === action)?.[1] || action || "Action";
}

function ruleConditionSummary(rule) {
  const conditions = rule.conditions || [];
  if (!conditions.length) return "No conditions";
  const first = conditions[0];
  const label = first.field === "all" ? "All messages" : `${ruleFieldLabel(first.field)} ${first.operator}`;
  return conditions.length > 1 ? `${label} +${conditions.length - 1}` : label;
}

function ruleActionSummary(rule) {
  const actions = rule.actions || [];
  if (!actions.length) return "No actions";
  const names = actions.map((action) => ruleActionLabel(action.type));
  return names.join(", ");
}

function ruleConditionLine(condition) {
  const parts = [ruleFieldLabel(condition.field), condition.operator];
  if (condition.header) parts.push(condition.header);
  if (condition.value) parts.push(condition.value);
  if (condition.values?.length) parts.push(condition.values.join(", "));
  return parts.join(" · ");
}

function ruleActionLine(action) {
  const parts = [ruleActionLabel(action.type)];
  if (action.recipients?.length) parts.push(action.recipients.join(", "));
  if (action.subjectPrefix) parts.push(action.subjectPrefix);
  if (action.header) parts.push(action.header);
  if (action.value) parts.push(action.value);
  if (action.text) parts.push(action.text.length > 60 ? action.text.slice(0, 60) + "…" : action.text);
  if (action.severity) parts.push(action.severity);
  return parts.join(" · ");
}

async function renderRules() {
  const token = state.renderToken;
  loading("Transport rules");
  try {
    await loadRules();
    if (token !== state.renderToken) return;
    bindRulesDelegation();
    paintRules();
  } catch (error) {
    if (token === state.renderToken) viewError(error);
  }
}

async function loadRules() {
  const params = new URLSearchParams({ page: String(rulesState.page), limit: String(rulesState.limit) });
  if (rulesState.q) params.set("q", rulesState.q);
  if (rulesState.status) params.set("status", rulesState.status);
  const data = await api("mail-flow/rules?" + params.toString());
  rulesState.rules = data.rules || [];
  rulesState.total = Number(data.total || 0);
}

function paintRules() {
  if (state.view !== "rules") return;
  const enabled = rulesState.rules.filter((rule) => rule.enabled && rule.validationState !== "unsupported").length;
  const unsupported = rulesState.rules.filter((rule) => rule.validationState === "unsupported").length;
  $("#viewRoot").innerHTML = `
    <div class="view-head">
      <div>
        <h1>Transport rules</h1>
        <p>Tenant-wide mail flow rules evaluated in priority order. Block, redirect, add recipients, modify headers or add a disclaimer before delivery.</p>
      </div>
      <div class="view-actions">
        ${can("mailflow.manage") ? `<button class="btn secondary" type="button" data-rule-template-menu>${icon("sparkles")}Templates</button><button class="btn primary" type="button" data-rule-add>${icon("plus")}Add a rule</button>` : ""}
      </div>
    </div>
    <div class="rule-summary">
      <span class="rule-summary-chip">${icon("shield")}<b>${rulesState.total}</b> rules</span>
      <span class="rule-summary-chip">${icon("play")}<b>${enabled}</b> active on this page</span>
      ${unsupported ? `<span class="rule-summary-chip is-warning">${icon("alert")}<b>${unsupported}</b> unsupported</span>` : ""}
      <span class="rule-summary-note">Rules run at the SMTP edge before Rspamd. Changes apply within one refresh cycle.</span>
    </div>
    <div class="toolbar rule-toolbar">
      <div class="search-box">${icon("search")}<input id="ruleSearch" type="search" value="${esc(rulesState.q)}" placeholder="Search rule names or descriptions…" aria-label="Search transport rules"></div>
      <select id="ruleStatusFilter" aria-label="Filter by rule status">
        <option value="">All statuses</option>
        <option value="enabled" ${rulesState.status === "enabled" ? "selected" : ""}>Enabled</option>
        <option value="disabled" ${rulesState.status === "disabled" ? "selected" : ""}>Disabled</option>
        <option value="unsupported" ${rulesState.status === "unsupported" ? "selected" : ""}>Unsupported</option>
        <option value="warning" ${rulesState.status === "warning" ? "selected" : ""}>Warning</option>
      </select>
      <button class="btn small secondary" type="button" data-rule-refresh>${icon("refresh")}Refresh</button>
      <span class="spacer"></span>
      <span class="muted">${rulesState.total} rule${rulesState.total === 1 ? "" : "s"}</span>
    </div>
    <div class="table-wrap">
      <div class="table-scroll">
        <table class="data rule-table">
          <thead><tr><th>Status</th><th>Rule</th><th>Priority</th><th>Conditions</th><th>Actions</th><th>Last execution</th><th>Support</th><th></th></tr></thead>
          <tbody id="ruleTableRows">${ruleRows()}</tbody>
        </table>
      </div>
      ${rulePager()}
    </div>`;
}

function ruleRows() {
  if (!rulesState.rules.length) {
    return `<tr><td colspan="8"><div class="empty">${icon("shield")}<h3>No transport rules yet</h3><p>Add a rule or start from a template to control how mail enters and leaves your organization.</p>${can("mailflow.manage") ? `<button class="btn primary" type="button" data-rule-add>${icon("plus")}Add a rule</button>` : ""}</div></td></tr>`;
  }
  return rulesState.rules.map((rule) => `
    <tr class="clickable" tabindex="0" data-rule-view="${esc(rule.id)}">
      <td>${ruleStatusBadge(rule)}</td>
      <td><b>${esc(rule.name)}</b><div class="cell-sub">${rule.stopProcessing ? "Stops processing" : "Continues to next rule"} · ${formatBytes(rule.sizeBytes || 0)}${rule.description ? " · " + esc(rule.description) : ""}</div></td>
      <td>${Number(rule.priority || 0)}</td>
      <td><span class="rule-cell-text">${esc(ruleConditionSummary(rule))}</span></td>
      <td><span class="rule-cell-text">${esc(ruleActionSummary(rule))}</span></td>
      <td>${rule.lastExecutedAt ? formatDate(rule.lastExecutedAt, { time: true }) : "Never"}<div class="cell-sub">${esc(rule.lastExecutionStatus || "")}</div></td>
      <td>${rule.unsupportedReason ? `<span class="badge suspended">Unsupported</span><div class="cell-sub" title="${esc(rule.unsupportedReason)}">${esc(rule.unsupportedReason.length > 50 ? rule.unsupportedReason.slice(0, 50) + "…" : rule.unsupportedReason)}</div>` : `<span class="badge active">${esc(ruleValidationLabel(rule))}</span>`}</td>
      <td class="rule-row-actions">
        ${can("mailflow.manage") ? `<button class="icon-button" type="button" data-rule-move="${esc(rule.id)}" data-rule-direction="up" aria-label="Move rule up">${icon("arrow-up")}</button><button class="icon-button" type="button" data-rule-move="${esc(rule.id)}" data-rule-direction="down" aria-label="Move rule down">${icon("arrow-down")}</button><button class="btn small ghost" type="button" data-rule-edit="${esc(rule.id)}">Edit</button><button class="btn small ghost" type="button" data-rule-dry-run="${esc(rule.id)}">Dry run</button>` : ""}
      </td>
    </tr>`).join("");
}

function rulePager() {
  const pages = Math.max(1, Math.ceil(rulesState.total / rulesState.limit));
  return `<div class="pagination"><span>Page ${rulesState.page} of ${pages} · ${rulesState.total} total</span><span style="display:flex;gap:5px"><button class="btn small secondary" type="button" data-rule-page="prev" ${rulesState.page <= 1 ? "disabled" : ""}>Previous</button><button class="btn small secondary" type="button" data-rule-page="next" ${rulesState.page >= pages ? "disabled" : ""}>Next</button></span></div>`;
}

function bindRulesDelegation() {
  const root = $("#viewRoot");
  if (root.dataset.rulesBound === "1") return;
  root.dataset.rulesBound = "1";
  root.addEventListener("click", (event) => {
    if (state.view !== "rules") return;
    if (event.target.closest("[data-rule-add]")) { openRuleWizard(null); return; }
    if (event.target.closest("[data-rule-template-menu]")) { openRuleTemplates(); return; }
    if (event.target.closest("[data-rule-refresh]")) { refreshRules(); return; }
    const edit = event.target.closest("[data-rule-edit]");
    if (edit) { editRule(edit.dataset.ruleEdit); return; }
    const dry = event.target.closest("[data-rule-dry-run]");
    if (dry) { openRuleDryRun(dry.dataset.ruleDryRun); return; }
    const move = event.target.closest("[data-rule-move]");
    if (move) { moveRule(move.dataset.ruleMove, move.dataset.ruleDirection); return; }
    const page = event.target.closest("[data-rule-page]");
    if (page) {
      const pages = Math.max(1, Math.ceil(rulesState.total / rulesState.limit));
      rulesState.page = page.dataset.rulePage === "next" ? Math.min(pages, rulesState.page + 1) : Math.max(1, rulesState.page - 1);
      refreshRules();
      return;
    }
    if (event.target.closest("button, a")) return;
    const row = event.target.closest("[data-rule-view]");
    if (row) openRuleDrawer(row.dataset.ruleView);
  });
  root.addEventListener("input", (event) => {
    if (state.view !== "rules" || event.target.id !== "ruleSearch") return;
    rulesState.q = event.target.value.trim();
    clearTimeout(rulesState.searchTimer);
    rulesState.searchTimer = setTimeout(() => { rulesState.page = 1; refreshRules(); }, 300);
  });
  root.addEventListener("change", (event) => {
    if (state.view !== "rules" || event.target.id !== "ruleStatusFilter") return;
    rulesState.status = event.target.value;
    rulesState.page = 1;
    refreshRules();
  });
}

async function refreshRules() {
  try {
    await loadRules();
    if (state.view === "rules") paintRules();
  } catch (error) { showError(error); }
}

async function moveRule(id, direction) {
  try {
    await api(`mail-flow/rules/${encodeURIComponent(id)}/move`, { method: "POST", body: { direction } });
    toast(`Rule moved ${direction}`);
    await refreshRules();
  } catch (error) { showError(error); }
}

async function editRule(id) {
  try {
    const data = await api(`mail-flow/rules/${encodeURIComponent(id)}`);
    openRuleWizard(data.rule);
  } catch (error) { showError(error); }
}

async function openRuleDrawer(id) {
  try {
    const data = await api(`mail-flow/rules/${encodeURIComponent(id)}`);
    rulesState.detail = data;
    drawRuleDrawer(data.rule, data.stats || {}, data.recentRuns || []);
  } catch (error) { showError(error); }
}

function drawRuleDrawer(rule, stats, runs) {
  const conditions = (rule.conditions || []).map((condition) => `<div class="rule-condition-line">${icon("check")}<span>${esc(ruleConditionLine(condition))}</span></div>`).join("");
  const exceptions = (rule.exceptions || []).map((condition) => `<div class="rule-condition-line">${icon("x")}<span>${esc(ruleConditionLine(condition))}</span></div>`).join("");
  const actions = (rule.actions || []).map((action) => `<div class="rule-condition-line">${icon("play")}<span>${esc(ruleActionLine(action))}</span></div>`).join("");
  const recent = runs.length ? runs.map((run) => `<tr><td>${formatDate(run.createdAt, { time: true })}</td><td><span class="badge neutral">${esc(run.result)}</span></td><td>${esc(run.action || "—")}</td><td>${esc(run.queueId || "—")}</td><td>${Number(run.durationMs || 0)} ms</td></tr>`).join("") : `<tr><td colspan="5"><div class="empty-mini">No rule executions recorded yet.</div></td></tr>`;
  $("#drawerRoot").innerHTML = `
    <div class="drawer-backdrop" data-rule-drawer-close></div>
    <aside class="drawer rule-drawer" role="dialog" aria-modal="true">
      <div class="drawer-head">
        <div style="flex:1"><div class="avatar-block"><span class="avatar" style="background:var(--brand-soft);color:var(--brand)">${icon("shield")}</span><div><h2>${esc(rule.name)}</h2><p>Priority ${Number(rule.priority || 0)} · ${rule.stopProcessing ? "stops processing" : "continues to next rule"}</p></div></div><div class="rule-detail-badges">${ruleStatusBadge(rule)}${rule.stopProcessing ? `<span class="badge invited">Stop processing</span>` : ""}</div></div>
        <button class="icon-button" type="button" data-rule-drawer-close aria-label="Close">${icon("x")}</button>
      </div>
      <div class="drawer-body">
        ${rule.description ? `<p class="rule-drawer-description">${esc(rule.description)}</p>` : ""}
        ${rule.unsupportedReason ? `<div class="rule-validation-banner is-unsupported">${icon("alert")}<div><b>This rule is not deployed</b><p>${esc(rule.unsupportedReason)}</p></div></div>` : rule.validationState === "warning" ? `<div class="rule-validation-banner is-warning">${icon("alert")}<div><b>Review warning</b><p>${esc(rule.unsupportedReason || "This rule has a validation warning.")}</p></div></div>` : ""}
        <div class="detail-list">
          <div class="detail-row"><span>Priority</span><b>${Number(rule.priority || 0)}</b></div>
          <div class="detail-row"><span>Enabled</span><b>${rule.enabled ? "Yes" : "No"}</b></div>
          <div class="detail-row"><span>Stop processing</span><b>${rule.stopProcessing ? "Yes" : "No"}</b></div>
          <div class="detail-row"><span>Active window</span><b>${rule.activeFrom || rule.activeTo ? `${rule.activeFrom ? formatDate(rule.activeFrom, { time: true }) : "always"} → ${rule.activeTo ? formatDate(rule.activeTo, { time: true }) : "always"}` : "Always"}</b></div>
          <div class="detail-row"><span>Configuration size</span><b>${formatBytes(rule.sizeBytes || 0)}</b></div>
          <div class="detail-row"><span>Last execution</span><b>${rule.lastExecutedAt ? formatDate(rule.lastExecutedAt, { time: true }) : "Never"}</b></div>
        </div>
        <div class="rule-stat-grid">
          <div><span>Runs (30 days)</span><b>${Number(stats.runs || 0)}</b></div>
          <div><span>Modified</span><b>${Number(stats.modified || 0)}</b></div>
          <div><span>Blocked</span><b>${Number(stats.rejected || 0)}</b></div>
        </div>
        <div class="rule-section"><h3>Conditions <span>all must match</span></h3><div class="rule-condition-lines">${conditions || `<div class="empty-mini">No conditions.</div>`}</div></div>
        ${exceptions ? `<div class="rule-section"><h3>Exceptions <span>any suppresses the rule</span></h3><div class="rule-condition-lines">${exceptions}</div></div>` : ""}
        <div class="rule-section"><h3>Actions</h3><div class="rule-condition-lines">${actions || `<div class="empty-mini">No actions.</div>`}</div></div>
        <div class="rule-section"><h3>Recent executions</h3><div class="table-wrap"><div class="table-scroll"><table class="data"><thead><tr><th>Time</th><th>Result</th><th>Action</th><th>Queue</th><th>Duration</th></tr></thead><tbody>${recent}</tbody></table></div></div></div>
      </div>
      <div class="drawer-foot">
        ${can("mailflow.manage") ? `<button class="btn secondary" type="button" data-rule-drawer-toggle="${esc(rule.id)}">${rule.enabled ? "Disable" : "Enable"}</button><button class="btn secondary" type="button" data-rule-drawer-edit="${esc(rule.id)}">Edit</button><button class="btn secondary" type="button" data-rule-drawer-duplicate="${esc(rule.id)}">Duplicate</button><button class="btn danger" type="button" data-rule-drawer-delete="${esc(rule.id)}">Delete</button>` : ""}
        <span class="spacer"></span>${can("mailflow.manage") ? `<button class="btn secondary" type="button" data-rule-drawer-dry="${esc(rule.id)}">${icon("play")}Dry run</button>` : ""}
      </div>
    </aside>`;
  $$("[data-rule-drawer-close]").forEach((button) => button.addEventListener("click", closeRuleDrawer));
  $("[data-rule-drawer-toggle]")?.addEventListener("click", () => toggleRule(rule.id, !rule.enabled));
  $("[data-rule-drawer-edit]")?.addEventListener("click", () => { closeRuleDrawer(); editRule(rule.id); });
  $("[data-rule-drawer-duplicate]")?.addEventListener("click", () => duplicateRule(rule.id));
  $("[data-rule-drawer-delete]")?.addEventListener("click", () => deleteRule(rule.id));
  $("[data-rule-drawer-dry]")?.addEventListener("click", () => openRuleDryRun(rule.id));
}

function closeRuleDrawer() {
  $("#drawerRoot").innerHTML = "";
  rulesState.detail = null;
}

async function toggleRule(id, enabled) {
  try {
    await api(`mail-flow/rules/${encodeURIComponent(id)}`, { method: "PATCH", body: { enabled } });
    toast(enabled ? "Rule enabled" : "Rule disabled");
    closeRuleDrawer();
    await refreshRules();
  } catch (error) { showError(error); }
}

async function duplicateRule(id) {
  try {
    const data = await api(`mail-flow/rules/${encodeURIComponent(id)}/duplicate`, { method: "POST", body: {} });
    toast("Rule duplicated as a disabled draft");
    closeRuleDrawer();
    await refreshRules();
    if (data.rule) openRuleDrawer(data.rule.id);
  } catch (error) { showError(error); }
}

async function deleteRule(id) {
  const rule = rulesState.rules.find((item) => item.id === id) || rulesState.detail?.rule;
  if (!(await confirmDialog("Delete transport rule", `Delete ${rule?.name || "this rule"}? It will stop being evaluated immediately.`, "Delete rule", true))) return;
  try {
    await api(`mail-flow/rules/${encodeURIComponent(id)}`, { method: "DELETE" });
    toast("Rule deleted");
    closeRuleDrawer();
    await refreshRules();
  } catch (error) { showError(error); }
}

/* ------------------------------------------------------------
   Rule templates
------------------------------------------------------------ */
const RULE_TEMPLATES = {
  disclaimer: {
    title: "Add an external disclaimer",
    description: "Append a short notice to every message and mark it with a header.",
    rule: { name: "External disclaimer", conditions: [{ field: "all", operator: "always" }], actions: [{ type: "disclaimer", text: "This message originated outside the organization." }, { type: "add_header", header: "X-Alt8Mail-Disclaimer", value: "external" }] }
  },
  size: {
    title: "Block oversized messages",
    description: "Reject messages larger than 10 MB before they enter a mailbox.",
    rule: { name: "Block messages over 10 MB", conditions: [{ field: "size", operator: "greater_than", value: "10485760" }], actions: [{ type: "block", value: "Message exceeds the organization's 10 MB limit" }] }
  },
  sender: {
    title: "Restrict a sender domain",
    description: "Quarantine or block messages from a domain you do not trust.",
    rule: { name: "Restrict sender domain", conditions: [{ field: "sender_domain", operator: "domain_is", value: "" }], actions: [{ type: "quarantine", value: "Sender domain requires review" }] }
  },
  subject: {
    title: "Tag a subject",
    description: "Prepend a label when the subject matches a word.",
    rule: { name: "Tag matching subject", conditions: [{ field: "subject", operator: "contains", value: "" }], actions: [{ type: "prepend_subject", subjectPrefix: "[Review] " }] }
  },
  redirect: {
    title: "Redirect for review",
    description: "Send matching messages to a review mailbox instead of the original recipient.",
    rule: { name: "Redirect for review", conditions: [{ field: "recipient_domain", operator: "domain_is", value: "" }], actions: [{ type: "redirect", recipients: [] }] }
  },
  savecopy: {
    title: "Save a copy",
    description: "BCC an archive address on every matching message.",
    rule: { name: "Archive copy", conditions: [{ field: "all", operator: "always" }], actions: [{ type: "save_copy", recipients: [] }] }
  }
};

function openRuleTemplates() {
  openModal({
    title: "Rule templates",
    subtitle: "Start with a supported rule. Replace the highlighted placeholder values before saving.",
    wide: true,
    body: `<div class="rule-template-grid">${Object.entries(RULE_TEMPLATES).map(([key, template]) => `<button class="rule-template-card" type="button" data-rule-template="${key}"><span class="report-icon">${icon("sparkles")}</span><b>${esc(template.title)}</b><p>${esc(template.description)}</p><span class="badge neutral">${esc(ruleActionSummary(template.rule))}</span></button>`).join("")}</div>`,
    footer: `<button class="btn secondary" data-modal-close>Cancel</button>`
  });
  $$("[data-rule-template]").forEach((button) => button.addEventListener("click", () => {
    const template = RULE_TEMPLATES[button.dataset.ruleTemplate];
    closeModal();
    openRuleWizard({ ...JSON.parse(JSON.stringify(template.rule)), enabled: true, priority: 0, stopProcessing: false, exceptions: [] });
  }));
}

/* ------------------------------------------------------------
   Rule wizard
------------------------------------------------------------ */
function ruleWizardDefaults(rule = {}) {
  return {
    id: rule.id || "",
    step: 0,
    error: "",
    validation: null,
    name: rule.name || "",
    description: rule.description || "",
    enabled: rule.enabled !== false,
    priority: Number(rule.priority || 0),
    stopProcessing: Boolean(rule.stopProcessing),
    conditions: rule.conditions?.length ? JSON.parse(JSON.stringify(rule.conditions)) : [{ field: "all", operator: "always", value: "" }],
    exceptions: JSON.parse(JSON.stringify(rule.exceptions || [])),
    actions: rule.actions?.length ? JSON.parse(JSON.stringify(rule.actions)) : [{ type: "" }],
    activeFrom: rule.activeFrom ? ruleDateInput(rule.activeFrom) : "",
    activeTo: rule.activeTo ? ruleDateInput(rule.activeTo) : ""
  };
}

function ruleDateInput(value) {
  const date = new Date(value);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

function ruleDateISO(value) {
  if (!value) return "";
  return new Date(value).toISOString();
}

function openRuleWizard(rule) {
  rulesState.wizard = ruleWizardDefaults(rule || {});
  openModal({
    title: rule?.id ? "Edit transport rule" : "Add a transport rule",
    subtitle: "Conditions are evaluated in priority order at the SMTP edge.",
    wide: true,
    body: `<div id="ruleWizardPanel"></div>`,
    footer: `<div id="ruleWizardFoot"></div>`
  });
  renderRuleWizard();
}

function ruleWizardSteps() {
  return ["Conditions and actions", "Rule settings", "Review and finish"];
}

function renderRuleWizard() {
  const wizard = rulesState.wizard;
  const panel = $("#ruleWizardPanel");
  const foot = $("#ruleWizardFoot");
  if (!wizard || !panel || !foot) return;
  const steps = ruleWizardSteps();
  panel.innerHTML = `<div class="wizard-layout"><div class="wizard-steps">${steps.map((label, index) => `<div class="wizard-step ${index === wizard.step ? "current" : index < wizard.step ? "done" : ""}"><span class="wizard-dot">${index < wizard.step ? "✓" : index + 1}</span>${label}</div>`).join("")}</div><div>${ruleWizardStepPanel()}${wizard.error ? `<div class="wizard-error">${esc(wizard.error)}</div>` : ""}</div></div>`;
  foot.innerHTML = `<button class="btn secondary" type="button" data-rule-wizard-back ${wizard.step === 0 ? "hidden" : ""}>Back</button><span class="spacer"></span><button class="btn ghost" type="button" data-modal-close>Cancel</button><button class="btn primary" type="button" data-rule-wizard-next>${wizard.step === steps.length - 1 ? "Save rule" : "Next"}</button>`;
  $("[data-rule-wizard-back]")?.addEventListener("click", () => { captureRuleWizard(); if (rulesState.wizard.step > 0) rulesState.wizard.step -= 1; rulesState.wizard.error = ""; renderRuleWizard(); });
  $("[data-rule-wizard-next]")?.addEventListener("click", async () => {
    captureRuleWizard();
    if (!rulesState.wizard.name.trim()) { rulesState.wizard.error = "A rule name is required."; renderRuleWizard(); return; }
    if (!rulesState.wizard.conditions.length && !rulesState.wizard.actions.length) { rulesState.wizard.error = "Add at least one condition and one action."; renderRuleWizard(); return; }
    if (rulesState.wizard.step < steps.length - 1) {
      rulesState.wizard.step += 1;
      rulesState.wizard.error = "";
      renderRuleWizard();
      if (rulesState.wizard.step === steps.length - 1) refreshRuleWizardValidation();
      return;
    }
    await saveRuleWizard();
  });
  $$("[data-rule-edit-step]").forEach((button) => button.addEventListener("click", () => { captureRuleWizard(); rulesState.wizard.step = Number(button.dataset.ruleEditStep) || 0; renderRuleWizard(); }));
  bindRuleWizardStep();
  const focus = $(".wizard-panel input, .wizard-panel select, .wizard-panel textarea");
  if (focus) setTimeout(() => focus.focus(), 30);
}

function ruleWizardStepPanel() {
  const step = rulesState.wizard.step;
  if (step === 0) return ruleWizardConditionsStep();
  if (step === 1) return ruleWizardSettingsStep();
  return ruleWizardReviewStep();
}

function ruleSelectOptions(entries, selected) {
  return entries.map(([value, label]) => `<option value="${esc(value)}" ${String(selected) === String(value) ? "selected" : ""}>${esc(label)}</option>`).join("");
}

function ruleConditionRows(kind, rows) {
  return rows.map((condition, index) => `
    <div class="rule-condition-row" data-rule-condition-row data-rule-kind="${kind}" data-rule-index="${index}">
      <select data-rule-field aria-label="Condition field">${ruleSelectOptions(RULE_FIELDS, condition.field)}</select>
      <select data-rule-operator aria-label="Condition operator">${ruleSelectOptions(RULE_OPERATORS, condition.operator)}</select>
      <input data-rule-header value="${esc(condition.header || "")}" placeholder="Header name" aria-label="Header name" ${condition.field === "header" ? "" : "hidden"}>
      <input data-rule-value value="${esc(condition.value || (condition.values || []).join(", "))}" placeholder="Value (comma-separate list operators)" aria-label="Condition value">
      <button class="icon-button" type="button" data-rule-remove-row aria-label="Remove condition">${icon("x")}</button>
    </div>`).join("");
}

function ruleActionRows(rows) {
  return rows.map((action, index) => `
    <div class="rule-action-row" data-rule-action-row data-rule-index="${index}">
      <select data-rule-action-type aria-label="Action type">${ruleSelectOptions(RULE_ACTION_TYPES, action.type)}</select>
      ${ruleActionInputs(action)}
      <button class="icon-button" type="button" data-rule-remove-action aria-label="Remove action">${icon("x")}</button>
    </div>`).join("");
}

function ruleActionInputs(action) {
  const type = action.type || "";
  if (["add_recipients", "redirect", "save_copy"].includes(type)) {
    return `<input data-rule-action-recipients value="${esc((action.recipients || []).join(", "))}" placeholder="recipient@example.com, another@example.com" aria-label="Action recipients">`;
  }
  if (["block", "discard", "quarantine"].includes(type)) {
    return `<input data-rule-action-value value="${esc(action.value || "")}" placeholder="Reason shown to the sender or in telemetry" aria-label="Action reason">`;
  }
  if (type === "prepend_subject") {
    return `<input data-rule-action-prefix value="${esc(action.subjectPrefix || "")}" placeholder="[External] " aria-label="Subject prefix">`;
  }
  if (["add_header", "replace_header"].includes(type)) {
    return `<input data-rule-action-header value="${esc(action.header || "")}" placeholder="Header name" aria-label="Header name"><input data-rule-action-value value="${esc(action.value || "")}" placeholder="Header value" aria-label="Header value">`;
  }
  if (type === "disclaimer") {
    return `<textarea data-rule-action-text rows="2" placeholder="Disclaimer text appended to the message body" aria-label="Disclaimer text">${esc(action.text || "")}</textarea>`;
  }
  if (type === "incident_report") {
    return `<select data-rule-action-severity aria-label="Incident severity">${ruleSelectOptions([["medium", "Medium"], ["low", "Low"], ["high", "High"], ["critical", "Critical"]], action.severity || "medium")}</select><input data-rule-action-value value="${esc(action.value || "")}" placeholder="Incident description" aria-label="Incident description">`;
  }
  if (type === "modify_security") {
    return `<input data-rule-action-value value="${esc(action.value || "")}" placeholder="Security label, e.g. reviewed" aria-label="Security label">`;
  }
  return `<span class="muted rule-action-hint">Choose an action to see its options.</span>`;
}

function ruleWizardConditionsStep() {
  const wizard = rulesState.wizard;
  return `<div class="wizard-panel"><h3>Set rule conditions</h3><p>All conditions must match. Exceptions suppress the rule when any exception matches. Actions run in the order shown.</p>
    <div class="field-row"><label class="field"><span>Rule name</span><input id="ruleWizardName" value="${esc(wizard.name)}" maxlength="120" placeholder="Block external invoices"></label><label class="field"><span>Description</span><input id="ruleWizardDescription" value="${esc(wizard.description)}" maxlength="1000" placeholder="What this rule protects"></label></div>
    <div class="rule-wizard-section"><div class="rule-wizard-section-head"><h4>Apply this rule if</h4><button class="btn small secondary" type="button" data-rule-add-condition>${icon("plus")}Condition</button></div><div class="rule-condition-list">${ruleConditionRows("conditions", wizard.conditions)}</div></div>
    <div class="rule-wizard-section"><div class="rule-wizard-section-head"><h4>Do the following</h4><button class="btn small secondary" type="button" data-rule-add-action>${icon("plus")}Action</button></div><div class="rule-action-list">${ruleActionRows(wizard.actions)}</div><div class="wizard-note">Supported actions run through the Go milter. Unsupported combinations are saved as drafts with a reason and are never deployed.</div></div>
    <div class="rule-wizard-section"><div class="rule-wizard-section-head"><h4>Except if</h4><button class="btn small secondary" type="button" data-rule-add-exception>${icon("plus")}Exception</button></div><div class="rule-condition-list">${wizard.exceptions.length ? ruleConditionRows("exceptions", wizard.exceptions) : `<div class="empty-mini">No exceptions. Add one to suppress this rule for trusted senders or messages.</div>`}</div></div>
  </div>`;
}

function ruleWizardSettingsStep() {
  const wizard = rulesState.wizard;
  return `<div class="wizard-panel"><h3>Rule settings</h3><p>Priority is evaluated low to high. A matching rule with stop processing prevents later rules from running.</p>
    <div class="field-row"><label class="field"><span>Priority</span><input id="ruleWizardPriority" type="number" min="0" max="100000" value="${esc(String(wizard.priority))}"></label><label class="field"><span>State</span><select id="ruleWizardEnabled"><option value="true" ${wizard.enabled ? "selected" : ""}>Enabled</option><option value="false" ${!wizard.enabled ? "selected" : ""}>Disabled</option></select></label></div>
    <label class="report-check"><input id="ruleWizardStop" type="checkbox" ${wizard.stopProcessing ? "checked" : ""}><span>Stop processing after this rule matches</span></label>
    <div class="field-row"><label class="field"><span>Active from (optional)</span><input id="ruleWizardActiveFrom" type="datetime-local" value="${esc(wizard.activeFrom)}"></label><label class="field"><span>Active to (optional)</span><input id="ruleWizardActiveTo" type="datetime-local" value="${esc(wizard.activeTo)}"></label></div>
    <div class="wizard-note">You can leave the active window empty. Dates are stored in UTC and evaluated before conditions.</div>
  </div>`;
}

function ruleWizardReviewStep() {
  const wizard = rulesState.wizard;
  const validation = wizard.validation;
  const conditions = wizard.conditions.map((condition) => `<div class="rule-condition-line">${icon("check")}<span>${esc(ruleConditionLine(condition))}</span></div>`).join("") || `<div class="empty-mini">No conditions.</div>`;
  const actions = wizard.actions.map((action) => `<div class="rule-condition-line">${icon("play")}<span>${esc(ruleActionLine(action))}</span></div>`).join("") || `<div class="empty-mini">No actions.</div>`;
  const exceptions = wizard.exceptions.map((condition) => `<div class="rule-condition-line">${icon("x")}<span>${esc(ruleConditionLine(condition))}</span></div>`).join("");
  return `<div class="wizard-panel"><h3>Review and finish</h3><p>Check the order-sensitive behavior before saving.</p>
    ${validation ? `<div class="rule-validation-banner ${["unsupported", "invalid"].includes(validation.state) ? "is-unsupported" : validation.state === "warning" ? "is-warning" : "is-valid"}">${icon(["unsupported", "invalid"].includes(validation.state) ? "alert" : "check")}<div><b>${validation.state === "unsupported" ? "Saved draft will not deploy" : validation.state === "invalid" ? "Fix these issues before saving" : validation.state === "warning" ? "Review warning" : "Configuration supported"}</b><p>${esc(validation.reason || (validation.errors || []).join("; ") || "All conditions and actions are supported.")}</p></div></div>` : `<div class="muted">Validating…</div>`}
    <div class="rule-review-grid">
      <div class="rule-review-block"><div class="rule-review-head"><h4>Conditions</h4><button class="btn small ghost" type="button" data-rule-edit-step="0">Edit</button></div>${conditions}</div>
      <div class="rule-review-block"><div class="rule-review-head"><h4>Actions</h4><button class="btn small ghost" type="button" data-rule-edit-step="0">Edit</button></div>${actions}</div>
      ${exceptions ? `<div class="rule-review-block"><div class="rule-review-head"><h4>Exceptions</h4><button class="btn small ghost" type="button" data-rule-edit-step="0">Edit</button></div>${exceptions}</div>` : ""}
      <div class="rule-review-block"><div class="rule-review-head"><h4>Settings</h4><button class="btn small ghost" type="button" data-rule-edit-step="1">Edit</button></div><div class="detail-list"><div class="detail-row"><span>Priority</span><b>${Number(wizard.priority || 0)}</b></div><div class="detail-row"><span>Enabled</span><b>${wizard.enabled ? "Yes" : "No"}</b></div><div class="detail-row"><span>Stop processing</span><b>${wizard.stopProcessing ? "Yes" : "No"}</b></div><div class="detail-row"><span>Active window</span><b>${wizard.activeFrom || wizard.activeTo ? `${wizard.activeFrom || "Always"} → ${wizard.activeTo || "Always"}` : "Always"}</b></div></div></div>
    </div>
  </div>`;
}

function bindRuleWizardStep() {
  const wizard = rulesState.wizard;
  if (!wizard) return;
  if (wizard.step === 0) {
    $("[data-rule-add-condition]")?.addEventListener("click", () => { captureRuleWizard(); rulesState.wizard.conditions.push({ field: "sender", operator: "contains", value: "" }); renderRuleWizard(); });
    $("[data-rule-add-action]")?.addEventListener("click", () => { captureRuleWizard(); rulesState.wizard.actions.push({ type: "" }); renderRuleWizard(); });
    $("[data-rule-add-exception]")?.addEventListener("click", () => { captureRuleWizard(); rulesState.wizard.exceptions.push({ field: "sender", operator: "member_of_group", value: "" }); renderRuleWizard(); });
    $$("[data-rule-remove-row]").forEach((button) => button.addEventListener("click", () => {
      captureRuleWizard();
      const row = button.closest("[data-rule-condition-row]");
      const kind = row?.dataset.ruleKind;
      const index = Number(row?.dataset.ruleIndex || 0);
      if (kind === "exceptions") rulesState.wizard.exceptions.splice(index, 1);
      else rulesState.wizard.conditions.splice(index, 1);
      renderRuleWizard();
    }));
    $$("[data-rule-remove-action]").forEach((button) => button.addEventListener("click", () => {
      captureRuleWizard();
      const index = Number(button.closest("[data-rule-action-row]")?.dataset.ruleIndex || 0);
      rulesState.wizard.actions.splice(index, 1);
      renderRuleWizard();
    }));
    $$("[data-rule-field]").forEach((select) => select.addEventListener("change", () => { captureRuleWizard(); renderRuleWizard(); }));
    $$("[data-rule-action-type]").forEach((select) => select.addEventListener("change", () => { captureRuleWizard(); renderRuleWizard(); }));
  }
}

function captureRuleWizard() {
  const wizard = rulesState.wizard;
  if (!wizard) return;
  if ($("#ruleWizardName")) wizard.name = $("#ruleWizardName").value;
  if ($("#ruleWizardDescription")) wizard.description = $("#ruleWizardDescription").value;
  if ($("#ruleWizardPriority")) wizard.priority = Number($("#ruleWizardPriority").value || 0);
  if ($("#ruleWizardEnabled")) wizard.enabled = $("#ruleWizardEnabled").value === "true";
  if ($("#ruleWizardStop")) wizard.stopProcessing = $("#ruleWizardStop").checked;
  if ($("#ruleWizardActiveFrom")) wizard.activeFrom = $("#ruleWizardActiveFrom").value;
  if ($("#ruleWizardActiveTo")) wizard.activeTo = $("#ruleWizardActiveTo").value;
  if (wizard.step === 0) {
    const readRows = (kind) => $$(`[data-rule-condition-row][data-rule-kind="${kind}"]`).map((row) => {
      const condition = {
        field: row.querySelector("[data-rule-field]")?.value || "all",
        operator: row.querySelector("[data-rule-operator]")?.value || "always",
        value: row.querySelector("[data-rule-value]")?.value.trim() || ""
      };
      const header = row.querySelector("[data-rule-header]");
      if (header && !header.hidden) condition.header = header.value.trim();
      return condition;
    });
    wizard.conditions = readRows("conditions");
    wizard.exceptions = readRows("exceptions");
    wizard.actions = $$("[data-rule-action-row]").map((row) => {
      const action = { type: row.querySelector("[data-rule-action-type]")?.value || "" };
      const recipients = row.querySelector("[data-rule-action-recipients]")?.value.trim();
      if (recipients) action.recipients = recipients.split(",").map((value) => value.trim()).filter(Boolean);
      const prefix = row.querySelector("[data-rule-action-prefix]")?.value;
      if (prefix !== undefined) action.subjectPrefix = prefix;
      const header = row.querySelector("[data-rule-action-header]")?.value.trim();
      if (header) action.header = header;
      const value = row.querySelector("[data-rule-action-value]")?.value;
      if (value !== undefined) action.value = value.trim();
      const text = row.querySelector("[data-rule-action-text]")?.value;
      if (text !== undefined) action.text = text.trim();
      const severity = row.querySelector("[data-rule-action-severity]")?.value;
      if (severity) action.severity = severity;
      return action;
    });
  }
}

function ruleWizardBody() {
  const wizard = rulesState.wizard;
  return {
    name: wizard.name.trim(),
    description: wizard.description.trim(),
    enabled: wizard.enabled,
    priority: Number(wizard.priority || 0),
    stopProcessing: wizard.stopProcessing,
    conditions: wizard.conditions,
    exceptions: wizard.exceptions,
    actions: wizard.actions,
    activeFrom: ruleDateISO(wizard.activeFrom),
    activeTo: ruleDateISO(wizard.activeTo)
  };
}

async function refreshRuleWizardValidation() {
  const wizard = rulesState.wizard;
  if (!wizard) return;
  try {
    const data = await api("mail-flow/rules/validate", { method: "POST", body: ruleWizardBody() });
    if (rulesState.wizard === wizard) {
      wizard.validation = data.validation;
      renderRuleWizard();
    }
  } catch (error) {
    if (rulesState.wizard === wizard) {
      wizard.validation = { state: "invalid", reason: error.message || "Validation failed" };
      renderRuleWizard();
    }
  }
}

async function saveRuleWizard() {
  const wizard = rulesState.wizard;
  if (!wizard) return;
  const button = $("[data-rule-wizard-next]");
  setBusy(button, true, "Saving…");
  try {
    const path = wizard.id ? `mail-flow/rules/${encodeURIComponent(wizard.id)}` : "mail-flow/rules";
    const method = wizard.id ? "PATCH" : "POST";
    const data = await api(path, { method, body: ruleWizardBody() });
    closeModal();
    toast(wizard.id ? "Transport rule updated" : "Transport rule created");
    rulesState.wizard = null;
    await refreshRules();
    if (data.rule?.id) openRuleDrawer(data.rule.id);
  } catch (error) {
    showError(error);
    setBusy(button, false);
  }
}

/* ------------------------------------------------------------
   Dry run
------------------------------------------------------------ */
function openRuleDryRun(id) {
  const rule = rulesState.rules.find((item) => item.id === id) || rulesState.detail?.rule;
  openModal({
    title: "Dry-run transport rule",
    subtitle: rule?.name || "Transport rule",
    wide: true,
    body: `<form id="ruleDryRunForm"><div class="field-row"><label class="field"><span>Sender</span><input id="ruleDrySender" type="email" placeholder="sender@example.com" autocomplete="off"></label><label class="field"><span>Recipients (comma separated)</span><input id="ruleDryRecipients" placeholder="user@example.com" autocomplete="off"></label></div><label class="field"><span>Subject</span><input id="ruleDrySubject" placeholder="Invoice 42" autocomplete="off"></label><label class="field"><span>Body excerpt</span><textarea id="ruleDryBody" rows="4" placeholder="Paste a message body excerpt…"></textarea></label><div class="field-row"><label class="field"><span>Size (bytes, optional)</span><input id="ruleDrySize" type="number" min="0" placeholder="0"></label><label class="field"><span>Direction</span><select id="ruleDryDirection"><option value="">Auto-detect</option><option value="inbound">Inbound</option><option value="outbound">Outbound</option><option value="internal">Internal</option></select></label></div><p class="muted" style="font-size:11px">Leave the sample empty and choose Scan recent messages to preview the last seven days without modifying mail.</p></form><div id="ruleDryRunResult" style="margin-top:14px"><div class="empty-mini">No dry run yet.</div></div>`,
    footer: `<button class="btn secondary" type="button" data-rule-dry-recent>${icon("search")}Scan recent messages</button><button class="btn primary" type="button" data-rule-dry-sample>${icon("play")}Evaluate sample</button><button class="btn ghost" type="button" data-modal-close>Close</button>`
  });
  $("[data-rule-dry-sample]")?.addEventListener("click", () => runRuleDryRun(id, {
    from: $("#ruleDrySender")?.value.trim() || "",
    recipients: String($("#ruleDryRecipients")?.value || "").split(",").map((value) => value.trim()).filter(Boolean),
    subject: $("#ruleDrySubject")?.value.trim() || "",
    body: $("#ruleDryBody")?.value || "",
    sizeBytes: Number($("#ruleDrySize")?.value || 0),
    direction: $("#ruleDryDirection")?.value || ""
  }));
  $("[data-rule-dry-recent]")?.addEventListener("click", () => runRuleDryRun(id, {}));
}

async function runRuleDryRun(id, sample) {
  const host = $("#ruleDryRunResult");
  if (host) host.innerHTML = `<div class="empty-mini">Evaluating…</div>`;
  try {
    const data = await api(`mail-flow/rules/${encodeURIComponent(id)}/dry-run`, { method: "POST", body: sample });
    if (!host) return;
    if (data.matched) {
      host.innerHTML = `<div class="rule-dry-summary is-match">${icon("check")}<div><b>${data.matched} match${data.matched === 1 ? "" : "es"}</b><p>${esc(data.result?.mode === "recent_events" ? "Recent message scan" : "Sample message matches the rule.")}</p></div></div>${data.result?.mode === "recent_events" ? `<div class="table-wrap" style="margin-top:10px"><div class="table-scroll"><table class="data"><thead><tr><th>Time</th><th>Sender</th><th>Recipient</th><th>Subject</th><th>Action</th><th>Result</th></tr></thead><tbody>${(data.result.matches || []).map((match) => `<tr><td>${formatDate(match.eventAt, { time: true })}</td><td>${esc(match.sender)}</td><td>${esc(match.recipient)}</td><td>${esc(match.subject || "—")}</td><td>${esc(match.action || "—")}</td><td><span class="badge neutral">${esc(match.result)}</span></td></tr>`).join("") || `<tr><td colspan="6"><div class="empty-mini">No matching messages.</div></td></tr>`}</tbody></table></div></div>` : `<pre class="report-json" style="margin-top:10px">${esc(JSON.stringify(data.result?.match?.plan || {}, null, 2))}</pre>`}`;
    } else {
      host.innerHTML = `<div class="rule-dry-summary is-nomatch">${icon("x")}<div><b>No match</b><p>${esc(data.result?.mode === "recent_events" ? `Scanned ${data.result.scanned || 0} recent messages.` : "The sample does not satisfy this rule.")}</p></div></div>`;
    }
  } catch (error) {
    if (host) host.innerHTML = `<div class="wizard-error">${esc(error.message || "Dry run failed")}</div>`;
  }
}
