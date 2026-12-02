/* Connectors 1.0: inbound partner allowlists and outbound smart-host routing. */

const connectorsState = {
  connectors: [],
  total: 0,
  page: 1,
  limit: 50,
  q: "",
  direction: "",
  status: "",
  detail: null,
  wizard: null,
  searchTimer: null
};

const CONNECTOR_DIRECTIONS = {
  outbound: { label: "Outbound", hint: "Alt8Mail routes selected recipient domains to a partner, on-premises server or smart host." },
  inbound: { label: "Inbound", hint: "A partner sends mail from allowlisted IP addresses and sender domains to your organization." }
};

const CONNECTOR_TYPES = {
  office365: "Microsoft 365",
  partner: "Partner organization",
  on_prem: "On-premises server",
  alt8mail: "Alt8Mail",
  smart_host: "Smart host"
};

const CONNECTOR_TLS = {
  opportunistic: "Opportunistic TLS",
  required: "TLS required",
  required_with_cert: "TLS + certificate validation"
};

function connectorTypeLabel(value) {
  return CONNECTOR_TYPES[value] || value || "Connector";
}

function connectorTLSLabel(value) {
  return CONNECTOR_TLS[value] || value || "Not configured";
}

function connectorDirectionBadge(connector) {
  return `<span class="badge ${connector.direction === "outbound" ? "invited" : "active"}">${connector.direction === "outbound" ? "Outbound" : "Inbound"}</span>`;
}

function connectorStateBadge(connector) {
  if (connector.validationState === "invalid") return `<span class="badge suspended">Invalid</span>`;
  if (connector.validationState === "warning") return `<span class="badge invited">Warning</span>`;
  if (!connector.enabled) return `<span class="badge neutral">Disabled</span>`;
  return `<span class="badge active">Enabled</span>`;
}

function connectorAppliedBadge(connector) {
  const state = connector.appliedState || (connector.enabled ? "pending" : "disabled");
  const labels = { applied: "Applied", warning: "Applied with warning", error: "Apply failed", pending: "Applying", disabled: "Not routed" };
  const classes = { applied: "active", warning: "invited", error: "suspended", pending: "neutral", disabled: "neutral" };
  return `<span class="badge ${classes[state] || "neutral"}">${labels[state] || state}</span>`;
}

function connectorDomainSummary(connector) {
  const domains = connector.domains || [];
  if (!domains.length) return `<span class="muted">No domains</span>`;
  const shown = domains.slice(0, 3).map((domain) => `<span class="connector-domain">${esc(domain)}</span>`).join("");
  return shown + (domains.length > 3 ? `<span class="connector-domain more">+${domains.length - 3}</span>` : "");
}

function connectorSecuritySummary(connector) {
  if (connector.direction === "inbound") {
    return `${connectorTLSLabel(connector.tlsMode)} · ${(connector.allowedIps || []).length} IP allowlist${(connector.allowedIps || []).length === 1 ? "" : "s"}`;
  }
  const auth = connector.authType === "basic" ? `SMTP AUTH as ${connector.username || "configured user"}` : "No SMTP AUTH";
  return `${connectorTLSLabel(connector.tlsMode)} · ${auth}`;
}

async function renderConnectors() {
  const token = state.renderToken;
  connectorsState.detail = null;
  $("#drawerRoot").innerHTML = "";
  loading("Connectors");
  try {
    await loadConnectors();
    if (token !== state.renderToken) return;
    bindConnectorsDelegation();
    paintConnectors();
  } catch (error) {
    if (token === state.renderToken) viewError(error);
  }
}

async function loadConnectors() {
  const params = new URLSearchParams({ page: String(connectorsState.page), limit: String(connectorsState.limit) });
  if (connectorsState.q) params.set("q", connectorsState.q);
  if (connectorsState.direction) params.set("direction", connectorsState.direction);
  if (connectorsState.status) params.set("status", connectorsState.status);
  const data = await api("mail-flow/connectors?" + params.toString());
  connectorsState.connectors = data.connectors || [];
  connectorsState.total = Number(data.total || 0);
}

function paintConnectors() {
  if (state.view !== "connectors") return;
  const outbound = connectorsState.connectors.filter((item) => item.direction === "outbound").length;
  const inbound = connectorsState.connectors.filter((item) => item.direction === "inbound").length;
  const invalid = connectorsState.connectors.filter((item) => item.validationState === "invalid").length;
  const warnings = connectorsState.connectors.filter((item) => item.validationState === "warning").length;
  $("#viewRoot").innerHTML = `
    <div class="view-head">
      <div>
        <h1>Connectors</h1>
        <p>Route outbound mail through a partner or smart host, and let selected partners deliver inbound mail without editing Postfix.</p>
      </div>
      <div class="view-actions">
        ${can("mailflow.manage") ? `<button class="btn primary" type="button" data-connector-add>${icon("plus")}Add a connector</button>` : ""}
      </div>
    </div>
    <div class="rule-summary">
      <span class="rule-summary-chip">${icon("plug")}<b>${connectorsState.total}</b> connectors</span>
      <span class="rule-summary-chip">${icon("send")}<b>${outbound}</b> outbound on this page</span>
      <span class="rule-summary-chip">${icon("arrow-down")}<b>${inbound}</b> inbound on this page</span>
      ${invalid ? `<span class="rule-summary-chip is-danger">${icon("alert")}<b>${invalid}</b> invalid</span>` : ""}
      ${warnings ? `<span class="rule-summary-chip is-warning">${icon("alert")}<b>${warnings}</b> warning</span>` : ""}
      <span class="rule-summary-note">Validated changes are applied by System Control within one short refresh cycle.</span>
    </div>
    <div class="toolbar connector-toolbar">
      <div class="search-box">${icon("search")}<input id="connectorSearch" type="search" value="${esc(connectorsState.q)}" placeholder="Search names, use cases or domains…" aria-label="Search connectors"></div>
      <select id="connectorDirectionFilter" aria-label="Filter by direction">
        <option value="">All directions</option>
        <option value="outbound" ${connectorsState.direction === "outbound" ? "selected" : ""}>Outbound</option>
        <option value="inbound" ${connectorsState.direction === "inbound" ? "selected" : ""}>Inbound</option>
      </select>
      <select id="connectorStatusFilter" aria-label="Filter by connector status">
        <option value="">All statuses</option>
        <option value="enabled" ${connectorsState.status === "enabled" ? "selected" : ""}>Enabled</option>
        <option value="disabled" ${connectorsState.status === "disabled" ? "selected" : ""}>Disabled</option>
        <option value="warning" ${connectorsState.status === "warning" ? "selected" : ""}>Warning</option>
        <option value="invalid" ${connectorsState.status === "invalid" ? "selected" : ""}>Invalid</option>
      </select>
      <button class="btn small secondary" type="button" data-connector-refresh>${icon("refresh")}Refresh</button>
      <span class="spacer"></span>
      <span class="muted">${connectorsState.total} connector${connectorsState.total === 1 ? "" : "s"}</span>
    </div>
    <div class="table-wrap">
      <div class="table-scroll">
        <table class="data connector-table">
          <thead><tr><th>Status</th><th>Connector</th><th>Direction</th><th>Domains</th><th>Security</th><th>Applied</th><th>Last tested</th><th></th></tr></thead>
          <tbody id="connectorTableRows">${connectorRows()}</tbody>
        </table>
      </div>
      ${connectorPager()}
    </div>`;
}

function connectorRows() {
  if (!connectorsState.connectors.length) {
    return `<tr><td colspan="8"><div class="empty">${icon("plug")}<h3>No connectors yet</h3><p>Add an outbound smart host for a partner domain, or let a partner deliver mail from an allowlisted IP range.</p>${can("mailflow.manage") ? `<button class="btn primary" type="button" data-connector-add>${icon("plus")}Add a connector</button>` : ""}</div></td></tr>`;
  }
  return connectorsState.connectors.map((connector) => `
    <tr class="clickable" tabindex="0" data-connector-view="${esc(connector.id)}">
      <td>${connectorStateBadge(connector)}</td>
      <td><b>${esc(connector.name)}</b><div class="cell-sub">${esc(connector.useCase || connectorTypeLabel(connector.direction === "outbound" ? connector.targetType : connector.sourceType))}</div></td>
      <td>${connectorDirectionBadge(connector)}</td>
      <td><div class="connector-domain-list">${connectorDomainSummary(connector)}</div></td>
      <td><span class="connector-cell-text" title="${esc(connectorSecuritySummary(connector))}">${esc(connectorSecuritySummary(connector))}</span></td>
      <td>${connectorAppliedBadge(connector)}</td>
      <td>${connector.lastTestedAt ? formatDate(connector.lastTestedAt, { time: true }) : `<span class="muted">Never</span>`}<div class="cell-sub">${esc(connector.lastTestStatus || "")}</div></td>
      <td class="connector-row-actions">${can("mailflow.manage") ? `<button class="btn small ghost" type="button" data-connector-edit="${esc(connector.id)}">Edit</button>` : ""}</td>
    </tr>`).join("");
}

function connectorPager() {
  const pages = Math.max(1, Math.ceil(connectorsState.total / connectorsState.limit));
  return `<div class="pagination"><span>Page ${connectorsState.page} of ${pages} · ${connectorsState.total} total</span><span style="display:flex;gap:5px"><button class="btn small secondary" type="button" data-connector-page="prev" ${connectorsState.page <= 1 ? "disabled" : ""}>Previous</button><button class="btn small secondary" type="button" data-connector-page="next" ${connectorsState.page >= pages ? "disabled" : ""}>Next</button></span></div>`;
}

function bindConnectorsDelegation() {
  const root = $("#viewRoot");
  if (root.dataset.connectorsBound === "1") return;
  root.dataset.connectorsBound = "1";
  root.addEventListener("click", (event) => {
    if (state.view !== "connectors") return;
    if (event.target.closest("[data-connector-add]")) { openConnectorWizard(null); return; }
    if (event.target.closest("[data-connector-refresh]")) { refreshConnectors(); return; }
    const edit = event.target.closest("[data-connector-edit]");
    if (edit) { editConnector(edit.dataset.connectorEdit); return; }
    const page = event.target.closest("[data-connector-page]");
    if (page) {
      const pages = Math.max(1, Math.ceil(connectorsState.total / connectorsState.limit));
      connectorsState.page = page.dataset.connectorPage === "next" ? Math.min(pages, connectorsState.page + 1) : Math.max(1, connectorsState.page - 1);
      refreshConnectors();
      return;
    }
    if (event.target.closest("button, a")) return;
    const row = event.target.closest("[data-connector-view]");
    if (row) openConnectorDrawer(row.dataset.connectorView);
  });
  root.addEventListener("input", (event) => {
    if (state.view !== "connectors" || event.target.id !== "connectorSearch") return;
    connectorsState.q = event.target.value.trim();
    clearTimeout(connectorsState.searchTimer);
    connectorsState.searchTimer = setTimeout(() => { connectorsState.page = 1; refreshConnectors(); }, 300);
  });
  root.addEventListener("change", (event) => {
    if (state.view !== "connectors") return;
    if (event.target.id === "connectorDirectionFilter") {
      connectorsState.direction = event.target.value;
      connectorsState.page = 1;
      refreshConnectors();
    }
    if (event.target.id === "connectorStatusFilter") {
      connectorsState.status = event.target.value;
      connectorsState.page = 1;
      refreshConnectors();
    }
  });
}

async function refreshConnectors() {
  try {
    await loadConnectors();
    if (state.view === "connectors") paintConnectors();
  } catch (error) { showError(error); }
}

async function editConnector(id) {
  try {
    const data = await api(`mail-flow/connectors/${encodeURIComponent(id)}`);
    openConnectorWizard(data.connector);
  } catch (error) { showError(error); }
}

async function openConnectorDrawer(id, autoTestRecipient = "") {
  try {
    const data = await api(`mail-flow/connectors/${encodeURIComponent(id)}`);
    connectorsState.detail = data;
    drawConnectorDrawer(data);
    if (autoTestRecipient) runConnectorTest(id, autoTestRecipient, true);
  } catch (error) { showError(error); }
}

function drawConnectorDrawer(data) {
  const connector = data.connector;
  const tests = data.tests || [];
  const deliveries = data.recentDeliveries || [];
  const audit = data.audit || [];
  const isOutbound = connector.direction === "outbound";
  const flowSource = isOutbound ? "Alt8Mail" : connectorTypeLabel(connector.sourceType);
  const flowTarget = isOutbound ? connectorTypeLabel(connector.targetType) : "Alt8Mail";
  const lastTest = tests[0];
  const testRows = tests.length ? tests.map((test) => `<tr><td>${formatDate(test.createdAt, { time: true })}</td><td><span class="badge ${test.status === "ok" ? "active" : "suspended"}">${test.status === "ok" ? "Accepted" : "Failed"}</span></td><td>${esc(test.testAddress || "—")}</td><td class="connector-smtp-cell">${esc(test.smtpResponse || "—")}</td></tr>`).join("") : `<tr><td colspan="4"><div class="empty-mini">No validation mail has been sent yet.</div></td></tr>`;
  const deliveryRows = deliveries.length ? deliveries.map((event) => `<tr><td>${formatDate(event.at, { time: true })}</td><td>${esc(event.sender || "—")}</td><td>${esc(event.recipient || "—")}</td><td><span class="badge neutral">${esc(event.status || "—")}</span></td><td>${esc(event.queueId || "—")}</td></tr>`).join("") : `<tr><td colspan="5"><div class="empty-mini">No recent ${isOutbound ? "outbound" : "inbound"} deliveries match this connector's domains.</div></td></tr>`;
  const auditRows = audit.length ? audit.map((event) => `<tr><td>${formatDate(event.createdAt, { time: true })}</td><td>${esc(event.action.replace(/^admin\./, ""))}</td><td>${esc(event.actor || "—")}</td><td>${esc(event.detail || "—")}</td></tr>`).join("") : `<tr><td colspan="4"><div class="empty-mini">No connector changes recorded yet.</div></td></tr>`;
  const warning = connector.validationState === "invalid"
    ? `<div class="rule-validation-banner is-unsupported">${icon("alert")}<div><b>This connector is not routed</b><p>${esc(connector.lastError || "Fix the validation errors, then enable it.")}</p></div></div>`
    : connector.validationState === "warning"
      ? `<div class="rule-validation-banner is-warning">${icon("alert")}<div><b>Security warning</b><p>${esc((connector.validationWarnings || []).join(" "))}</p></div></div>`
      : "";
  const appliedWarning = connector.appliedState === "error"
    ? `<div class="rule-validation-banner is-unsupported">${icon("alert")}<div><b>System Control could not apply this connector</b><p>${esc(connector.appliedDetail || "Check Postfix and the connector secret file.")}</p></div></div>`
    : "";
  $("#drawerRoot").innerHTML = `
    <div class="drawer-backdrop" data-connector-drawer-close></div>
    <aside class="drawer connector-drawer" role="dialog" aria-modal="true" aria-label="${esc(connector.name)}">
      <div class="drawer-head">
        <div style="flex:1">
          <div class="avatar-block">
            <span class="avatar" style="background:var(--brand-soft);color:var(--brand)">${icon("plug")}</span>
            <div><h2>${esc(connector.name)}</h2><p>${esc(connector.useCase || connectorTypeLabel(isOutbound ? connector.targetType : connector.sourceType))}</p></div>
          </div>
          <div class="rule-detail-badges">${connectorStateBadge(connector)}${connectorDirectionBadge(connector)}${connectorAppliedBadge(connector)}</div>
        </div>
        <button class="icon-button" type="button" data-connector-drawer-close aria-label="Close">${icon("x")}</button>
      </div>
      <div class="drawer-body">
        ${warning}${appliedWarning}
        <div class="connector-flow">
          <div class="connector-flow-node"><span>${icon(isOutbound ? "mail" : "globe")}</span><b>${esc(flowSource)}</b></div>
          <div class="connector-flow-arrow">${icon("send")}<small>${esc(connectorTLSLabel(connector.tlsMode))}</small></div>
          <div class="connector-flow-node"><span>${icon(isOutbound ? "globe" : "mail")}</span><b>${esc(flowTarget)}</b><small>${esc((connector.domains || []).join(", "))}</small></div>
        </div>
        <div class="detail-list">
          <div class="detail-row"><span>Use case</span><b>${esc(connector.useCase || "—")}</b></div>
          <div class="detail-row"><span>Domains</span><b><bdi>${esc((connector.domains || []).join(", "))}</bdi></b></div>
          ${isOutbound
            ? `<div class="detail-row"><span>Smart host</span><b><bdi>${esc(connector.smartHost || "—")}:${Number(connector.port || 0)}</bdi></b></div>
               <div class="detail-row"><span>Authentication</span><b class="i18n-translate"><bdi>${connector.authType === "basic" ? `SMTP AUTH · ${esc(connector.username || "")} · ${connector.hasSecret ? "password stored" : "no password"}` : "None"}</bdi></b></div>`
            : `<div class="detail-row"><span>Allowed IPs</span><b><bdi>${esc((connector.allowedIps || []).join(", ") || "—")}</bdi></b></div>`}
          <div class="detail-row"><span>TLS policy</span><b class="i18n-translate">${esc(connectorTLSLabel(connector.tlsMode))}</b></div>
          ${connector.tlsMode === "required_with_cert" ? `<div class="detail-row"><span>Certificate</span><b>${connector.certificateConfigured ? "Custom certificate bundle stored" : "Missing"}</b></div>` : ""}
          <div class="detail-row"><span>Priority</span><b>${Number(connector.priority || 0)}</b></div>
          <div class="detail-row"><span>Configuration updated</span><b>${connector.updatedAt ? formatDate(connector.updatedAt, { time: true }) : "—"}</b></div>
          <div class="detail-row"><span>Last test</span><b class="i18n-translate">${connector.lastTestedAt ? `${formatDate(connector.lastTestedAt, { time: true })} · ${esc(connector.lastTestStatus || "")}` : "Never"}</b></div>
        </div>
        <div class="rule-section connector-test-section">
          <h3>Validation mail <span>${lastTest ? `last ${esc(lastTest.status)}` : "not tested"}</span></h3>
          <p class="muted">${isOutbound ? "Alt8Mail connects to the smart host with this connector's TLS and authentication policy, then reports the actual SMTP response." : "Alt8Mail injects a local validation message to confirm the mailbox path. Full partner validation requires the partner to connect from an allowlisted IP address."}</p>
          <div class="connector-test-controls">
            <input class="input" id="connectorTestRecipient" type="email" value="${esc(connector.lastTestedAt && lastTest ? lastTest.testAddress : (isOutbound ? "" : (state.admin?.email || "")))}" placeholder="validation@example.com" aria-label="Validation recipient">
            ${can("mailflow.manage") ? `<button class="btn secondary" type="button" data-connector-test="${esc(connector.id)}">${icon("play")}Send validation email</button>` : ""}
          </div>
          ${connector.lastTestDetail ? `<pre class="connector-test-detail">${esc(connector.lastTestDetail)}</pre>` : ""}
          <div class="table-wrap"><div class="table-scroll"><table class="data"><thead><tr><th>Time</th><th>Result</th><th>Recipient</th><th>SMTP response</th></tr></thead><tbody>${testRows}</tbody></table></div></div>
        </div>
        <div class="rule-section">
          <h3>Recent deliveries <span>last 10</span></h3>
          <div class="table-wrap"><div class="table-scroll"><table class="data"><thead><tr><th>Time</th><th>Sender</th><th>Recipient</th><th>Status</th><th>Queue</th></tr></thead><tbody>${deliveryRows}</tbody></table></div></div>
        </div>
        <div class="rule-section">
          <h3>Connector audit <span>last 8 changes</span></h3>
          <div class="table-wrap"><div class="table-scroll"><table class="data"><thead><tr><th>Time</th><th>Action</th><th>Actor</th><th>Detail</th></tr></thead><tbody>${auditRows}</tbody></table></div></div>
        </div>
      </div>
      <div class="drawer-foot">
        ${can("mailflow.manage") ? `<button class="btn secondary" type="button" data-connector-drawer-toggle="${esc(connector.id)}">${connector.enabled ? "Disable" : "Enable"}</button><button class="btn secondary" type="button" data-connector-drawer-edit="${esc(connector.id)}">Edit</button><button class="btn secondary" type="button" data-connector-drawer-validate="${esc(connector.id)}">Revalidate</button><button class="btn danger" type="button" data-connector-drawer-delete="${esc(connector.id)}">Delete</button>` : ""}
        <span class="spacer"></span>
        <span class="muted">${connector.enabled ? "Applies within one refresh cycle." : "Saved, not routing mail."}</span>
      </div>
    </aside>`;
  $$("[data-connector-drawer-close]").forEach((button) => button.addEventListener("click", closeConnectorDrawer));
  $("[data-connector-drawer-toggle]")?.addEventListener("click", () => toggleConnector(connector.id, !connector.enabled));
  $("[data-connector-drawer-edit]")?.addEventListener("click", () => { closeConnectorDrawer(); editConnector(connector.id); });
  $("[data-connector-drawer-validate]")?.addEventListener("click", () => validateConnector(connector.id));
  $("[data-connector-drawer-delete]")?.addEventListener("click", () => deleteConnector(connector.id, connector));
  $("[data-connector-test]")?.addEventListener("click", () => runConnectorTest(connector.id, $("#connectorTestRecipient")?.value || ""));
}

function closeConnectorDrawer() {
  $("#drawerRoot").innerHTML = "";
  connectorsState.detail = null;
}

async function validateConnector(id) {
  try {
    const data = await api(`mail-flow/connectors/${encodeURIComponent(id)}/validate`, { method: "POST", body: {} });
    toast(data.ok ? "Connector configuration is valid" : "Connector has validation errors", data.ok ? "success" : "error");
    await refreshConnectors();
    await openConnectorDrawer(id);
  } catch (error) { showError(error); }
}

async function toggleConnector(id, enabled) {
  try {
    await api(`mail-flow/connectors/${encodeURIComponent(id)}`, { method: "PATCH", body: { enabled } });
    toast(enabled ? "Connector enabled; routing applies within one refresh cycle" : "Connector disabled; default routing restores within one refresh cycle");
    await refreshConnectors();
    await openConnectorDrawer(id);
  } catch (error) {
    if (error.details?.validationErrors?.length) {
      toast(error.details.validationErrors.join(" "), "error");
    } else {
      showError(error);
    }
  }
}

async function deleteConnector(id, connector) {
  const domains = (connector?.domains || []).join(", ") || "no domains";
  const message = window.A8M_I18N?.tp("Delete {name}? Affected domains: {domains}. Mail will immediately return to the default route or stop matching this inbound allowlist.", { name: connector?.name || "this connector", domains }) || `Delete ${connector?.name || "this connector"}? Affected domains: ${domains}. Mail will immediately return to the default route or stop matching this inbound allowlist.`;
  if (!(await confirmDialog("Delete connector", message, "Delete connector", true))) return;
  try {
    await api(`mail-flow/connectors/${encodeURIComponent(id)}`, { method: "DELETE" });
    toast("Connector deleted");
    closeConnectorDrawer();
    await refreshConnectors();
  } catch (error) { showError(error); }
}

async function runConnectorTest(id, recipient) {
  if (!recipient) {
    toast("Enter a validation recipient", "error");
    return;
  }
  const button = $("[data-connector-test]");
  if (button) { button.disabled = true; button.textContent = "Sending…"; }
  try {
    const data = await api(`mail-flow/connectors/${encodeURIComponent(id)}/test`, { method: "POST", body: { recipient } });
    toast(data.status === "ok" ? "Validation mail accepted" : "Validation mail failed", data.status === "ok" ? "success" : "error");
    await openConnectorDrawer(id);
  } catch (error) {
    showError(error);
    if (button) { button.disabled = false; button.innerHTML = `${icon("play")}Send validation email`; }
  }
}

/* ------------------------------------------------------------
   Connector wizard
------------------------------------------------------------ */
function connectorWizardDefaults(connector = {}) {
  return {
    id: connector.id || "",
    step: connector.id ? 1 : 0,
    error: "",
    validation: null,
    direction: connector.direction || "outbound",
    name: connector.name || "",
    useCase: connector.useCase || "",
    priority: Number(connector.priority || 100),
    sourceType: connector.sourceType || "partner",
    targetType: connector.targetType || "partner",
    domains: (connector.domains || []).join(", "),
    allowedIps: (connector.allowedIps || []).join(", "),
    smartHost: connector.smartHost || "",
    port: Number(connector.port || 587),
    tlsMode: connector.tlsMode || "required",
    authType: connector.authType || "none",
    username: connector.username || "",
    secret: "",
    hasSecret: Boolean(connector.hasSecret),
    certificatePem: connector.certificatePem || "",
    enabled: Boolean(connector.enabled),
    testRecipient: ""
  };
}

function openConnectorWizard(connector) {
  connectorsState.wizard = connectorWizardDefaults(connector || {});
  openModal({
    title: connector?.id ? "Edit connector" : "Add a connector",
    subtitle: connector?.id ? "Changes are validated before System Control applies them." : "Connect Alt8Mail to a partner, on-premises server or smart host.",
    wide: true,
    body: `<div id="connectorWizardPanel"></div>`,
    footer: `<div id="connectorWizardFoot"></div>`
  });
  paintConnectorWizard();
}

function connectorWizardSteps() {
  return ["New connector", "Name", "Use of connector", "Routing", "Security", "Validation email", "Review"];
}

function paintConnectorWizard() {
  const wizard = connectorsState.wizard;
  const panel = $("#connectorWizardPanel");
  const foot = $("#connectorWizardFoot");
  if (!panel || !foot) return;
  panel.innerHTML = `<div class="wizard-layout"><div class="wizard-steps">${connectorWizardSteps().map((label, index) => `<div class="wizard-step ${index === wizard.step ? "current" : index < wizard.step ? "done" : ""}"><span class="wizard-dot">${index < wizard.step ? "✓" : index + 1}</span>${label}</div>`).join("")}</div><div>${connectorWizardStepPanel()}</div></div>`;
  const last = wizard.step === connectorWizardSteps().length - 1;
  foot.innerHTML = `<button class="btn secondary" type="button" data-connector-wizard-cancel>Cancel</button><span class="spacer"></span>${wizard.step > 0 ? `<button class="btn secondary" type="button" data-connector-wizard-back>Back</button>` : ""}${last ? `<button class="btn primary" type="button" data-connector-wizard-save>${wizard.id ? "Save connector" : "Create connector"}</button>` : `<button class="btn primary" type="button" data-connector-wizard-next>Next</button>`}`;
  $("[data-connector-wizard-cancel]")?.addEventListener("click", () => closeModal());
  $("[data-connector-wizard-back]")?.addEventListener("click", () => { syncConnectorWizardFromDOM(); wizard.step = Math.max(0, wizard.step - 1); paintConnectorWizard(); });
  $("[data-connector-wizard-next]")?.addEventListener("click", () => {
    syncConnectorWizardFromDOM();
    const error = connectorWizardStepError(wizard.step);
    if (error) { wizard.error = error; paintConnectorWizard(); return; }
    wizard.error = "";
    wizard.step = Math.min(connectorWizardSteps().length - 1, wizard.step + 1);
    paintConnectorWizard();
  });
  $("[data-connector-wizard-save]")?.addEventListener("click", saveConnectorWizard);
  $$("[data-connector-wizard-direction]").forEach((button) => button.addEventListener("click", () => {
    if (wizard.id) return;
    wizard.direction = button.dataset.connectorWizardDirection;
    paintConnectorWizard();
  }));
  $$("[data-connector-wizard-type]").forEach((button) => button.addEventListener("click", () => {
    syncConnectorWizardFromDOM();
    if (wizard.direction === "outbound") wizard.targetType = button.dataset.connectorWizardType;
    else wizard.sourceType = button.dataset.connectorWizardType;
    paintConnectorWizard();
  }));
  $("#connectorWizardTls")?.addEventListener("change", () => { syncConnectorWizardFromDOM(); paintConnectorWizard(); });
  $("#connectorWizardAuth")?.addEventListener("change", () => { syncConnectorWizardFromDOM(); paintConnectorWizard(); });
}

function connectorWizardStepPanel() {
  const wizard = connectorsState.wizard;
  const step = wizard.step;
  const body = step === 0 ? connectorWizardDirectionStep()
    : step === 1 ? connectorWizardNameStep()
      : step === 2 ? connectorWizardUseStep()
        : step === 3 ? connectorWizardRoutingStep()
          : step === 4 ? connectorWizardSecurityStep()
            : step === 5 ? connectorWizardValidationStep()
              : connectorWizardReviewStep();
  const validation = wizard.validation
    ? `<div class="wizard-error"><b>Connector was not saved.</b><ul>${(wizard.validation.validationErrors || []).map((item) => `<li>${esc(item)}</li>`).join("")}</ul>${(wizard.validation.validationWarnings || []).length ? `<p>${esc(wizard.validation.validationWarnings.join(" "))}</p>` : ""}</div>`
    : "";
  return body + validation + (wizard.error ? `<div class="wizard-error">${esc(wizard.error)}</div>` : "");
}

function connectorWizardDirectionStep() {
  const wizard = connectorsState.wizard;
  return `
    <div class="wizard-panel">
      <h3>Choose the connection direction</h3>
      <p>Outbound connectors add a recipient-domain route to a partner or smart host. Inbound connectors authorize a partner's IPs and sender domains. Hybrid and arbitrary third-party connector types are out of scope.</p>
      <div class="connector-direction-grid">
        ${Object.entries(CONNECTOR_DIRECTIONS).map(([value, meta]) => `<button class="connector-direction-card ${wizard.direction === value ? "selected" : ""}" type="button" data-connector-wizard-direction="${value}" ${wizard.id ? "disabled" : ""}><span class="connector-direction-icon">${icon(value === "outbound" ? "send" : "arrow-down")}</span><b>${meta.label}</b><p>${meta.hint}</p></button>`).join("")}
      </div>
      ${wizard.id ? `<p class="muted">The direction is fixed after creation.</p>` : ""}
    </div>`;
}

function connectorWizardNameStep() {
  const wizard = connectorsState.wizard;
  return `
    <div class="wizard-panel">
      <h3>Name this connector</h3>
      <p>The name is unique inside your organization. Use a name an operator can recognize during an incident.</p>
      <label class="field"><span>Connector name</span><input id="connectorWizardName" value="${esc(wizard.name)}" maxlength="120" placeholder="Contoso partner relay"></label>
      <label class="field"><span>Description or use case <small class="muted">optional</small></span><textarea id="connectorWizardUseCase" rows="3" maxlength="1000" placeholder="Routes invoices to Contoso's smart host under the finance migration.">${esc(wizard.useCase)}</textarea></label>
    </div>`;
}

function connectorWizardUseStep() {
  const wizard = connectorsState.wizard;
  const choices = wizard.direction === "outbound"
    ? [["partner", "Partner organization", "Use the partner's smart host for selected recipient domains."], ["on_prem", "On-premises server", "Route to an internal or customer-hosted MTA."], ["office365", "Microsoft 365", "Route to a Microsoft 365 tenant's inbound endpoint."], ["smart_host", "Smart host", "Any SMTP relay with a hostname, port and TLS policy."]]
    : [["partner", "Partner organization", "Allow a partner's mail servers by IP and sender domain."], ["on_prem", "On-premises server", "Allow a branch or legacy MTA you operate."], ["office365", "Microsoft 365", "Allow a Microsoft 365 tenant's outbound IPs."], ["smart_host", "Smart host", "Allow a relay or hosting provider."]];
  const selected = wizard.direction === "outbound" ? wizard.targetType : wizard.sourceType;
  return `
    <div class="wizard-panel">
      <h3>${wizard.direction === "outbound" ? "What are you connecting to?" : "Where does the partner mail come from?"}</h3>
      <div class="connector-type-grid">${choices.map(([value, label, description]) => `<button class="type-choice ${selected === value ? "selected" : ""}" type="button" data-connector-wizard-type="${value}"><span><b>${label}</b><small>${description}</small></span></button>`).join("")}</div>
    </div>`;
}

function connectorWizardRoutingStep() {
  const wizard = connectorsState.wizard;
  const outbound = wizard.direction === "outbound";
  return `
    <div class="wizard-panel">
      <h3>${outbound ? "Route recipient domains" : "Allow partner domains"}</h3>
      <p>${outbound ? "Only these recipient domains use this connector. Every other domain keeps the default route." : "Messages from these sender domains must arrive from an allowlisted IP address. Subdomains are included."}</p>
      <label class="field"><span>Domains</span><textarea id="connectorWizardDomains" rows="3" placeholder="contoso.com, fabrikam.com">${esc(wizard.domains)}</textarea><small class="muted">Comma, space or newline separated. Subdomains are covered automatically.</small></label>
      ${outbound ? `<div class="field-row"><label class="field"><span>Smart host</span><input id="connectorWizardSmartHost" value="${esc(wizard.smartHost)}" placeholder="smtp.contoso.com"></label><label class="field"><span>Port</span><input id="connectorWizardPort" type="number" min="1" max="65535" value="${esc(String(wizard.port))}"></label></div><small class="muted connector-port-hint">Port 465 uses implicit TLS. Other ports use STARTTLS.</small>`
        : `<label class="field"><span>Allowed IP addresses or ranges</span><textarea id="connectorWizardAllowedIps" rows="3" placeholder="203.0.113.10, 198.51.100.0/24">${esc(wizard.allowedIps)}</textarea><small class="muted">At least one address or CIDR range is required. Local and authenticated submissions bypass inbound connectors.</small></label>`}
      <label class="field"><span>Evaluation priority</span><input id="connectorWizardPriority" type="number" min="0" max="100000" value="${esc(String(wizard.priority))}"><small class="muted">Lower numbers are considered first when displaying and reconciling connectors.</small></label>
    </div>`;
}

function connectorWizardSecurityStep() {
  const wizard = connectorsState.wizard;
  const outbound = wizard.direction === "outbound";
  return `
    <div class="wizard-panel">
      <h3>Security restrictions</h3>
      <p>${outbound ? "Postfix applies this TLS and authentication policy only to this connector's transport." : "The policy service requires TLS and rejects spoofed MAIL FROM domains from unauthorized IPs."}</p>
      <label class="field"><span>TLS policy</span><select id="connectorWizardTls">
        <option value="required" ${wizard.tlsMode === "required" ? "selected" : ""}>Required — fail closed when TLS is unavailable</option>
        <option value="required_with_cert" ${wizard.tlsMode === "required_with_cert" ? "selected" : ""} ${outbound ? "" : "disabled"}>Required with certificate validation — outbound only</option>
        <option value="opportunistic" ${wizard.tlsMode === "opportunistic" ? "selected" : ""}>Opportunistic — warn and allow cleartext fallback</option>
      </select></label>
      ${wizard.tlsMode === "required_with_cert" ? `<label class="field"><span>Remote certificate or CA bundle (PEM)</span><textarea id="connectorWizardCertificate" rows="5" placeholder="-----BEGIN CERTIFICATE-----">${esc(wizard.certificatePem)}</textarea><small class="muted">The smart host certificate must validate against this bundle and match its hostname.</small></label>` : ""}
      ${outbound ? `<div class="field-row"><label class="field"><span>SMTP authentication</span><select id="connectorWizardAuth"><option value="none" ${wizard.authType === "none" ? "selected" : ""}>None</option><option value="basic" ${wizard.authType === "basic" ? "selected" : ""}>Username and password</option></select></label><label class="field"><span>Username</span><input id="connectorWizardUsername" value="${esc(wizard.username)}" ${wizard.authType === "basic" ? "" : "disabled"} placeholder="alt8mail"></label></div>
      ${wizard.authType === "basic" ? `<label class="field"><span>Password</span><input id="connectorWizardSecret" type="password" value="" placeholder="${wizard.hasSecret ? "Password stored — leave blank to keep it" : "SMTP password"}" autocomplete="new-password"><small class="muted">The password is sealed with the shared connector key and never returned by the API.</small></label>` : ""}
      <div class="connector-notice">${icon("shield")}<div><strong>How this policy is enforced</strong><p>TLS required rejects delivery when the smart host cannot negotiate TLS. SMTP AUTH is only allowed with enforced TLS. Certificate validation trusts only the PEM bundle you provide, not the host's public CA directory.</p></div></div>`
        : `<div class="connector-notice">${icon("shield")}<div><strong>Inbound restriction</strong><p>Only allowlisted IP addresses may send as the configured domains. A sender domain outside the allowlist is rejected with 550 5.7.1. TLS required rejects cleartext partner mail.</p></div></div>`}
    </div>`;
}

function connectorWizardValidationStep() {
  const wizard = connectorsState.wizard;
  return `
    <div class="wizard-panel">
      <h3>Validation email</h3>
      <p>Alt8Mail saves the connector first, then sends one validation message and records the real SMTP response. ${wizard.direction === "outbound" ? "Use an address at the remote organization." : "For inbound connectors the local mailbox path is tested; full partner validation requires the partner to send from an allowlisted IP."}</p>
      <label class="field"><span>Validation recipient <small class="muted">optional</small></span><input id="connectorWizardTestRecipient" type="email" value="${esc(wizard.testRecipient)}" placeholder="validation@example.com"><small class="muted">Leave blank to save without sending a validation email. You can send one later from the connector detail.</small></label>
      <div class="connector-notice">${icon("play")}<div><strong>What will be tested</strong><p>${wizard.direction === "outbound" ? `Connect to ${esc(wizard.smartHost || "the smart host")}, apply ${esc(connectorTLSLabel(wizard.tlsMode))}, authenticate if configured, then send MAIL FROM, RCPT TO and DATA.` : `Inject a local message from postmaster to the validation recipient. The policy allowlist is validated by configuration; a partner-side test must originate from an allowlisted IP.`}</p></div></div>
    </div>`;
}

function connectorWizardReviewStep() {
  const wizard = connectorsState.wizard;
  const domains = parseConnectorList(wizard.domains);
  return `
    <div class="wizard-panel">
      <h3>Review connector</h3>
      <div class="connector-review-grid">
        <div><span>Direction</span><b>${wizard.direction === "outbound" ? "Outbound" : "Inbound"}</b></div>
        <div><span>Name</span><b>${esc(wizard.name)}</b></div>
        <div><span>Use</span><b>${esc(connectorTypeLabel(wizard.direction === "outbound" ? wizard.targetType : wizard.sourceType))}</b></div>
        <div><span>Domains</span><b><bdi>${esc(domains.join(", ") || "—")}</bdi></b></div>
        ${wizard.direction === "outbound" ? `<div><span>Smart host</span><b><bdi>${esc(wizard.smartHost || "—")}:${Number(wizard.port || 0)}</bdi></b></div>` : `<div><span>Allowed IPs</span><b><bdi>${esc(parseConnectorList(wizard.allowedIps).join(", ") || "—")}</bdi></b></div>`}
        <div><span>TLS</span><b>${esc(connectorTLSLabel(wizard.tlsMode))}</b></div>
        <div><span>Authentication</span><b><bdi>${wizard.direction === "outbound" && wizard.authType === "basic" ? `SMTP AUTH · ${esc(wizard.username || "username missing")} · ${wizard.secret || wizard.hasSecret ? "password set" : "password missing"}` : "None"}</bdi></b></div>
        <div><span>Priority</span><b>${Number(wizard.priority || 0)}</b></div>
        <div><span>Use case</span><b>${esc(wizard.useCase || "Not described")}</b></div>
      </div>
      <label class="report-check"><input id="connectorWizardEnabled" type="checkbox" ${wizard.enabled ? "checked" : ""}><span>Enable immediately after saving</span></label>
      <p class="muted">Enable after validation if you want to inspect the SMTP response first. Disabling restores the default route for these domains without deleting mail.</p>
    </div>`;
}

function syncConnectorWizardFromDOM() {
  const wizard = connectorsState.wizard;
  if (!wizard) return;
  if ($("#connectorWizardName")) wizard.name = $("#connectorWizardName").value;
  if ($("#connectorWizardUseCase")) wizard.useCase = $("#connectorWizardUseCase").value;
  if ($("#connectorWizardDomains")) wizard.domains = $("#connectorWizardDomains").value;
  if ($("#connectorWizardAllowedIps")) wizard.allowedIps = $("#connectorWizardAllowedIps").value;
  if ($("#connectorWizardSmartHost")) wizard.smartHost = $("#connectorWizardSmartHost").value;
  if ($("#connectorWizardPort")) wizard.port = Number($("#connectorWizardPort").value || 0);
  if ($("#connectorWizardPriority")) wizard.priority = Number($("#connectorWizardPriority").value || 0);
  if ($("#connectorWizardTls")) wizard.tlsMode = $("#connectorWizardTls").value;
  if ($("#connectorWizardCertificate")) wizard.certificatePem = $("#connectorWizardCertificate").value;
  if ($("#connectorWizardAuth")) wizard.authType = $("#connectorWizardAuth").value;
  if ($("#connectorWizardUsername")) wizard.username = $("#connectorWizardUsername").value;
  if ($("#connectorWizardSecret")) wizard.secret = $("#connectorWizardSecret").value;
  if ($("#connectorWizardTestRecipient")) wizard.testRecipient = $("#connectorWizardTestRecipient").value;
  if ($("#connectorWizardEnabled")) wizard.enabled = $("#connectorWizardEnabled").checked;
}

function parseConnectorList(value) {
  return String(value || "").split(/[\s,;]+/).map((item) => item.trim().toLowerCase()).filter(Boolean);
}

function connectorWizardStepError(step) {
  const wizard = connectorsState.wizard;
  if (step === 1 && !wizard.name.trim()) return "Enter a connector name before continuing.";
  if (step === 3) {
    if (!parseConnectorList(wizard.domains).length) return "Add at least one domain.";
    if (wizard.direction === "outbound") {
      if (!wizard.smartHost.trim()) return "Enter the smart host name or IP address.";
      if (!(wizard.port >= 1 && wizard.port <= 65535)) return "Enter a valid port.";
    } else if (!parseConnectorList(wizard.allowedIps).length) {
      return "Add at least one partner IP address or CIDR range.";
    }
  }
  if (step === 4) {
    if (wizard.tlsMode === "required_with_cert" && wizard.direction === "outbound" && !wizard.certificatePem.trim()) return "Add the certificate bundle for certificate validation.";
    if (wizard.direction === "outbound" && wizard.authType === "basic") {
      if (!wizard.username.trim()) return "Enter the SMTP username.";
      if (!wizard.secret && !wizard.hasSecret) return "Enter the SMTP password.";
      if (wizard.tlsMode === "opportunistic") return "SMTP AUTH requires TLS required or certificate validation.";
    }
  }
  return "";
}

function connectorWizardPayload() {
  const wizard = connectorsState.wizard;
  const outbound = wizard.direction === "outbound";
  const payload = {
    direction: wizard.direction,
    name: wizard.name.trim(),
    useCase: wizard.useCase.trim(),
    priority: Number(wizard.priority || 0),
    sourceType: outbound ? "alt8mail" : wizard.sourceType,
    targetType: outbound ? wizard.targetType : "alt8mail",
    domains: parseConnectorList(wizard.domains),
    allowedIps: outbound ? [] : parseConnectorList(wizard.allowedIps),
    smartHost: outbound ? wizard.smartHost.trim() : "",
    port: Number(wizard.port || 587),
    tlsMode: wizard.tlsMode,
    authType: outbound ? wizard.authType : "none",
    username: outbound ? wizard.username.trim() : "",
    secret: outbound && wizard.authType === "basic" ? wizard.secret : "",
    certificatePem: outbound ? wizard.certificatePem.trim() : "",
    enabled: wizard.enabled
  };
  return payload;
}

async function saveConnectorWizard() {
  syncConnectorWizardFromDOM();
  const wizard = connectorsState.wizard;
  for (let step = 0; step < connectorWizardSteps().length; step++) {
    const error = connectorWizardStepError(step);
    if (error) {
      wizard.error = error;
      wizard.step = step;
      paintConnectorWizard();
      return;
    }
  }
  wizard.error = "";
  wizard.validation = null;
  const button = $("[data-connector-wizard-save]");
  if (button) { button.disabled = true; button.textContent = "Saving…"; }
  try {
    const data = await api(wizard.id ? `mail-flow/connectors/${encodeURIComponent(wizard.id)}` : "mail-flow/connectors", {
      method: wizard.id ? "PATCH" : "POST",
      body: connectorWizardPayload()
    });
    const connector = data.connector;
    const testRecipient = wizard.testRecipient.trim();
    closeModal();
    toast(wizard.id ? "Connector saved; changes apply within one refresh cycle" : wizard.enabled ? "Connector created; changes apply within one refresh cycle" : "Connector created as a disabled draft; changes apply within one refresh cycle");
    await refreshConnectors();
    await openConnectorDrawer(connector.id, testRecipient);
  } catch (error) {
    if (button) { button.disabled = false; button.textContent = wizard.id ? "Save connector" : "Create connector"; }
    if (error.details?.validationErrors?.length) {
      wizard.validation = error.details;
      wizard.step = connectorWizardSteps().length - 1;
      paintConnectorWizard();
      return;
    }
    wizard.error = error.message || "The connector could not be saved.";
    paintConnectorWizard();
  }
}
