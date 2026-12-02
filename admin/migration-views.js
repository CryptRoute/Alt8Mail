/* Migration 2.0: endpoint library and batch dashboard. */

const migrationTypeLabels = {
  imap: "IMAP", pop3: "POP3", gmail: "Gmail API", graph: "Microsoft 365", alt8mail: "Alt8Mail"
};
const migrationStatusLabels = {
  validating: "Validating", awaiting_mapping: "Awaiting mapping", scheduled: "Scheduled",
  queued: "Queued", running: "Running", paused: "Paused", awaiting_completion: "Awaiting completion",
  completed: "Completed", failed: "Failed", cancelled: "Cancelled"
};
const migrationTimezones = ["UTC", "America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "Europe/London", "Europe/Berlin", "Europe/Paris", "Africa/Lagos", "Asia/Dubai", "Asia/Kolkata", "Asia/Singapore", "Asia/Tokyo", "Australia/Sydney"];

const migrationState = {
  tab: "batches",
  status: "active",
  batches: [],
  endpoints: [],
  users: [],
  detail: null,
  wizard: null
};

function migrationStatusBadge(status) {
  const cls = status === "completed" ? "active" : ["failed", "cancelled"].includes(status) ? "suspended" : ["running", "queued"].includes(status) ? "invited" : "neutral";
  return `<span class="badge ${cls}">${esc(migrationStatusLabels[status] || status)}</span>`;
}

function migrationTypeLabel(type) {
  return migrationTypeLabels[type] || String(type || "IMAP");
}

function migrationFormatTime(value) {
  return value ? formatDate(value, { time: true }) : "—";
}

function migrationSplitRecipients(value) {
  return String(value || "").split(/[\s,;]+/).map((item) => item.trim()).filter(Boolean);
}

function migrationCurrentTimezone() {
  try { return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC"; } catch { return "UTC"; }
}

function migrationTimezoneOptions(selected) {
  const values = migrationTimezones.slice();
  if (selected && !values.includes(selected)) values.push(selected);
  return values.map((zone) => `<option value="${esc(zone)}" ${zone === selected ? "selected" : ""}>${esc(zone)}</option>`).join("");
}

function migrationTimeZoneOffset(date, timeZone) {
  try {
    const formatter = new Intl.DateTimeFormat("en-US", {
      timeZone, hour12: false, year: "numeric", month: "2-digit", day: "2-digit",
      hour: "2-digit", minute: "2-digit", second: "2-digit"
    });
    const parts = Object.fromEntries(formatter.formatToParts(date).map((part) => [part.type, part.value]));
    const asUTC = Date.UTC(Number(parts.year), Number(parts.month) - 1, Number(parts.day), Number(parts.hour) % 24, Number(parts.minute), Number(parts.second));
    return (asUTC - date.getTime()) / 60000;
  } catch { return 0; }
}

function migrationZonedToISO(value, timeZone) {
  if (!value) return "";
  const [datePart, timePart = "00:00"] = String(value).split("T");
  const [year, month, day] = datePart.split("-").map(Number);
  const [hour, minute] = timePart.split(":").map(Number);
  const guess = Date.UTC(year, month - 1, day, hour || 0, minute || 0, 0);
  const base = migrationTimeZoneOffset(new Date(guess), timeZone);
  const offsets = new Set([base]);
  for (const delta of [-120, -60, -30, 30, 60, 120]) offsets.add(base + delta);
  let earliest = null;
  for (const offset of offsets) {
    const stamp = guess - offset * 60000;
    if (migrationTimeZoneOffset(new Date(stamp), timeZone) === offset && (earliest === null || stamp < earliest)) earliest = stamp;
  }
  // Ambiguous fall-back times resolve to the first occurrence. A spring-forward
  // gap has no valid local instant, so use the post-transition offset.
  if (earliest !== null) return new Date(earliest).toISOString();
  let stamp = guess - base * 60000;
  stamp = guess - migrationTimeZoneOffset(new Date(stamp), timeZone) * 60000;
  return new Date(stamp).toISOString();
}

function migrationDateTimeLocal(value) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const pad = (number) => String(number).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function migrationFolderValues(value) {
  return String(value || "").split(/[,;\n]+/).map((item) => item.trim()).filter(Boolean);
}

async function renderMigration() {
  const token = state.renderToken;
  loading("Migration");
  try {
    const status = migrationState.tab === "reports" ? "all" : migrationState.status;
    const [batchData, endpointData] = await Promise.all([
      api(`migration/batches?status=${encodeURIComponent(status)}&limit=100`),
      api("migration/endpoints")
    ]);
    if (token !== state.renderToken) return;
    migrationState.batches = Array.isArray(batchData.batches) ? batchData.batches : [];
    migrationState.endpoints = Array.isArray(endpointData.endpoints) ? endpointData.endpoints : [];
    const reportBatches = migrationState.batches.filter((batch) => ["completed", "failed", "cancelled"].includes(batch.status));
    const draft = migrationWizardLoadDraft();
    const draftBanner = draft ? `<div class="migration-draft-banner"><span class="migration-draft-icon">${icon("refresh")}</span><div><b>${esc(draft.wizard.name || "Migration draft")}</b><small>${esc(migrationWizardSteps()[Number(draft.wizard.step) || 0] || "Draft")} · saved ${esc(migrationFormatTime(draft.savedAt))} · passwords are not saved</small></div><span class="spacer"></span><button class="btn small primary" type="button" data-migration-draft-resume>Resume draft</button><button class="btn small ghost" type="button" data-migration-draft-discard>Discard</button></div>` : "";
    const tabTitle = migrationState.tab === "endpoints" ? "Endpoints" : migrationState.tab === "reports" ? "Migration reports" : "Migration";
    $("#viewRoot").innerHTML = `
      <div class="view-head"><div><h1>${esc(tabTitle)}</h1><p>${migrationState.batches.length} batch${migrationState.batches.length === 1 ? "" : "es"} <span class="sep">·</span> ${migrationState.endpoints.length} endpoint${migrationState.endpoints.length === 1 ? "" : "s"} <span class="sep">·</span> ${esc(state.activeTenant.name)}</p></div>${can("users.create") ? `<div class="view-actions"><button class="btn primary" data-migration-new>${icon("plus")}New migration</button></div>` : ""}</div>
      <div class="page-purpose">${icon("info", "icon-sm")}<span>Move mailboxes from IMAP, POP3, Gmail and Microsoft 365 into ${esc(state.activeTenant.name)}. Batches are resumable and credentials stay sealed.</span></div>
      <div class="migration-tabs">
        <button class="migration-tab ${migrationState.tab === "batches" ? "active" : ""}" data-migration-tab="batches">Batches <span>${migrationState.batches.length}</span></button>
        <button class="migration-tab ${migrationState.tab === "endpoints" ? "active" : ""}" data-migration-tab="endpoints">Endpoints <span>${migrationState.endpoints.length}</span></button>
        <button class="migration-tab ${migrationState.tab === "reports" ? "active" : ""}" data-migration-tab="reports">Reports <span>${reportBatches.length}</span></button>
      </div>
      ${draftBanner}
      ${migrationState.tab === "endpoints" ? migrationEndpointPanel() : migrationState.tab === "reports" ? migrationReportPanel(reportBatches) : migrationBatchPanel()}`;
    $$("[data-migration-tab]").forEach((button) => button.addEventListener("click", () => {
      migrationState.tab = button.dataset.migrationTab;
      renderMigration();
    }));
    $("[data-migration-new]")?.addEventListener("click", () => openMigrationWizard());
    $("[data-migration-draft-resume]")?.addEventListener("click", () => openMigrationWizard(draft.wizard));
    $("[data-migration-draft-discard]")?.addEventListener("click", () => { migrationWizardClearDraft(); renderMigration(); });
    $$("[data-migration-report-row]").forEach((button) => button.addEventListener("click", () => openMigrationReport(button.dataset.migrationReportRow)));
    bindMigrationPanels();
  } catch (error) { if (token === state.renderToken) viewError(error); }
}

function renderMigrationEndpoints() {
  migrationState.tab = "endpoints";
  renderMigration();
}

function renderMigrationReports() {
  migrationState.tab = "reports";
  renderMigration();
}

function migrationReportPanel(batches) {
  return `<div class="group-toolbar"><span class="group-count">${batches.length} completed or closed batch${batches.length === 1 ? "" : "es"}</span></div>
  <div class="card card-pad"><div class="table-wrap"><div class="table-scroll"><table class="table">
    <thead><tr><th>Batch</th><th>Type</th><th>Status</th><th>Mailboxes</th><th>Messages</th><th>Started</th><th></th></tr></thead>
    <tbody>${batches.length ? batches.map((batch) => `<tr>
      <td><div class="group-table-name"><span class="entity-icon">${icon("list")}</span><div><b>${esc(batch.name || batch.host)}</b><small>${esc(batch.endpointName || "Inline source")}</small></div></div></td>
      <td>${esc(migrationTypeLabel(batch.migrationType))}</td>
      <td>${migrationStatusBadge(batch.status)}</td>
      <td>${Number(batch.completed || 0)} / ${Number(batch.total || 0)}</td>
      <td>${Number(batch.importedMessages || 0)}</td>
      <td>${esc(migrationFormatTime(batch.startedAt || batch.createdAt))}</td>
      <td class="migration-row-actions"><button class="btn small secondary" type="button" data-migration-report-row="${esc(batch.id)}">${icon("list")}Open report</button></td>
    </tr>`).join("") : `<tr><td colspan="7"><div class="empty">${icon("list")}<h3>No migration reports yet</h3><p>Reports appear after a migration batch completes, fails or is cancelled.</p></div></td></tr>`}</tbody>
  </table></div></div></div>`;
}

function migrationBatchPanel() {
  return `<div class="group-toolbar">
    <select class="input" id="migrationStatusFilter" aria-label="Filter migration batches">
      ${[["active", "Active"], ["scheduled", "Scheduled"], ["completed", "Completed"], ["failed", "Failed"], ["all", "All"]].map(([value, label]) => `<option value="${value}" ${migrationState.status === value ? "selected" : ""}>${label}</option>`).join("")}
    </select>
    <span class="spacer"></span><span class="group-count">${migrationState.batches.length} batch${migrationState.batches.length === 1 ? "" : "es"}</span>
  </div>
  <div class="card card-pad"><div class="table-wrap"><div class="table-scroll"><table class="table">
    <thead><tr><th>Batch</th><th>Type</th><th>Endpoint</th><th>Status</th><th>Progress</th><th>Mailboxes</th><th>Messages</th><th>Started / scheduled</th><th>Duration</th></tr></thead>
    <tbody>${migrationState.batches.length ? migrationState.batches.map(migrationBatchRow).join("") : `<tr><td colspan="9"><div class="empty">${icon("refresh")}<h3>No migration batches</h3><p>Start a migration to copy mailboxes from another provider.</p>${can("users.create") ? `<button class="btn primary" type="button" data-migration-new-empty>${icon("plus")}New migration</button>` : ""}</div></td></tr>`}</tbody>
  </table></div></div></div>`;
}

function migrationBatchRow(batch) {
  const started = batch.scheduledStartAt && batch.status === "scheduled" ? migrationFormatTime(batch.scheduledStartAt) : batch.startedAt || batch.createdAt;
  return `<tr class="clickable" data-migration-batch="${esc(batch.id)}">
    <td><div class="group-table-name"><span class="entity-icon">${icon("refresh")}</span><div><b>${esc(batch.name || batch.host)}</b><small>${esc(batch.host)}</small></div></div></td>
    <td>${esc(migrationTypeLabel(batch.migrationType))}</td>
    <td>${esc(batch.endpointName || "Inline source")}</td>
    <td>${migrationStatusBadge(batch.status)}</td>
    <td><div class="migration-progress" title="${Number(batch.progress || 0)}%"><span style="width:${Math.max(0, Math.min(100, Number(batch.progress || 0)))}%"></span></div></td>
    <td>${Number(batch.completed || 0)} / ${Number(batch.total || 0)}</td>
    <td>${Number(batch.importedMessages || 0)}</td>
    <td>${esc(migrationFormatTime(started))}</td>
    <td>${migrationDuration(batch.durationSeconds)}</td>
  </tr>`;
}

function migrationDuration(seconds) {
  const total = Number(seconds || 0);
  if (!total) return "—";
  if (total < 60) return `${total}s`;
  const minutes = Math.floor(total / 60);
  if (minutes < 60) return `${minutes}m ${total % 60}s`;
  return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}

function migrationEndpointPanel() {
  return `<div class="group-toolbar"><span class="spacer"></span>${can("users.create") ? `<button class="btn primary" type="button" data-endpoint-new>${icon("plus")}New endpoint</button>` : ""}</div>
  <div class="card card-pad"><div class="table-wrap"><div class="table-scroll"><table class="table">
    <thead><tr><th>Endpoint</th><th>Type</th><th>Server</th><th>Concurrency</th><th>Validation</th><th>Last test</th><th></th></tr></thead>
    <tbody>${migrationState.endpoints.length ? migrationState.endpoints.map(migrationEndpointRow).join("") : `<tr><td colspan="7"><div class="empty">${icon("globe")}<h3>No endpoints yet</h3><p>Save a source server once and reuse it for future batches.</p>${can("users.create") ? `<button class="btn primary" type="button" data-endpoint-new-empty>${icon("plus")}New endpoint</button>` : ""}</div></td></tr>`}</tbody>
  </table></div></div></div>`;
}

function migrationEndpointRow(endpoint) {
  return `<tr data-endpoint-id="${esc(endpoint.id)}">
    <td><div class="group-table-name"><span class="entity-icon">${icon("globe")}</span><div><b>${esc(endpoint.name)}</b><small>${esc(endpoint.username || "No account set")}${endpoint.hasSecret ? " · credential sealed" : ""}</small></div></div></td>
    <td>${esc(migrationTypeLabel(endpoint.type))}</td>
    <td>${esc(endpoint.host || "—")}:${Number(endpoint.port || 0)} · ${esc(endpoint.security)}</td>
    <td>${Number(endpoint.maxConcurrent || 0)} / ${Number(endpoint.maxIncremental || 0)}</td>
    <td>${endpoint.validationState === "valid" ? `<span class="badge active">${icon("check")}Valid</span>` : endpoint.validationState === "invalid" ? `<span class="badge suspended">${icon("alert")}Invalid</span>` : `<span class="badge neutral">Untested</span>`}${endpoint.lastError ? `<small class="cell-sub">${esc(endpoint.lastError)}</small>` : ""}</td>
    <td>${esc(migrationFormatTime(endpoint.lastTestedAt))}</td>
    <td class="migration-row-actions">${can("users.update") ? `<button class="icon-button" type="button" data-endpoint-test="${esc(endpoint.id)}" aria-label="Test ${esc(endpoint.name)}">${icon("shield")}</button><button class="icon-button" type="button" data-endpoint-edit="${esc(endpoint.id)}" aria-label="Edit ${esc(endpoint.name)}">${icon("sliders")}</button><button class="icon-button" type="button" data-endpoint-delete="${esc(endpoint.id)}" aria-label="Delete ${esc(endpoint.name)}">${icon("trash")}</button>` : ""}</td>
  </tr>`;
}

function bindMigrationPanels() {
  $("#migrationStatusFilter")?.addEventListener("change", (event) => { migrationState.status = event.target.value; renderMigration(); });
  $("[data-migration-new-empty]")?.addEventListener("click", () => openMigrationWizard());
  $("[data-endpoint-new]")?.addEventListener("click", () => openMigrationEndpointModal(null));
  $("[data-endpoint-new-empty]")?.addEventListener("click", () => openMigrationEndpointModal(null));
  $$("[data-migration-batch]").forEach((row) => row.addEventListener("click", () => openMigrationDetail(row.dataset.migrationBatch)));
  $$("[data-endpoint-edit]").forEach((button) => button.addEventListener("click", (event) => {
    event.stopPropagation();
    const endpoint = migrationState.endpoints.find((item) => item.id === button.dataset.endpointEdit);
    if (endpoint) openMigrationEndpointModal(endpoint);
  }));
  $$("[data-endpoint-test]").forEach((button) => button.addEventListener("click", async (event) => {
    event.stopPropagation();
    try {
      const result = await api(`migration/endpoints/${encodeURIComponent(button.dataset.endpointTest)}/test`, { method: "POST" });
      toast(result.state === "valid" ? "Endpoint connection verified" : result.message, result.state === "valid" ? "success" : "error");
      await renderMigration();
    } catch (error) { showError(error); }
  }));
  $$("[data-endpoint-delete]").forEach((button) => button.addEventListener("click", async (event) => {
    event.stopPropagation();
    const endpoint = migrationState.endpoints.find((item) => item.id === button.dataset.endpointDelete);
    if (!endpoint) return;
    if (!(await confirmDialog("Delete endpoint", `Delete “${endpoint.name}”? Batches using it must be removed first.`, "Delete endpoint", true))) return;
    try { await api(`migration/endpoints/${encodeURIComponent(endpoint.id)}`, { method: "DELETE" }); toast("Endpoint deleted"); await renderMigration(); } catch (error) { showError(error); }
  }));
}

async function openMigrationDetail(id) {
  try {
    const data = await api(`migration/batches/${encodeURIComponent(id)}`);
    migrationState.detail = data;
    const batch = data.batch;
    const items = data.items || [];
    const events = data.events || [];
    const actions = [];
    if (["queued", "scheduled"].includes(batch.status) && can("users.update")) actions.push(`<button class="btn primary" data-migration-start>${icon("play")}Start now</button>`);
    if (["queued", "running"].includes(batch.status) && can("users.update")) actions.push(`<button class="btn secondary" data-migration-pause>${icon("pause")}Pause</button>`);
    if (batch.status === "paused" && can("users.update")) actions.push(`<button class="btn primary" data-migration-resume>${icon("play")}Resume</button>`);
    if (batch.status === "awaiting_completion" && can("users.update")) actions.push(`<button class="btn primary" data-migration-complete>${icon("check")}Complete batch</button>`);
    const retryable = batch.status === "cancelled"
      ? Number(batch.completed || 0) < Number(batch.total || 0) || Number(batch.failed || 0) > 0
      : ["failed", "awaiting_completion"].includes(batch.status) || (batch.status === "completed" && Number(batch.failed || 0) > 0);
    if (retryable && can("users.update")) actions.push(`<button class="btn secondary" data-migration-retry>${icon("refresh")}${batch.status === "cancelled" ? "Resume batch" : "Retry failed"}</button>`);
    if (["validating", "awaiting_mapping", "scheduled", "queued", "running", "awaiting_completion"].includes(batch.status) && can("users.update")) actions.push(`<button class="btn danger" data-migration-cancel>${icon("x")}Cancel</button>`);
    actions.push(`<a class="btn secondary" href="./api/migration/batches/export.csv?id=${encodeURIComponent(batch.id)}">${icon("download")}Export CSV</a>`);
    if (["completed", "failed", "cancelled"].includes(batch.status)) actions.push(`<button class="btn secondary" data-migration-report>${icon("list")}Report</button>`);
    openModal({
      title: batch.name || batch.host, subtitle: `${migrationTypeLabel(batch.migrationType)} · ${batch.endpointName || batch.host}`,
      wide: true,
      body: `<div class="migration-metrics">
          <div class="migration-metric"><span>Status</span><b>${migrationStatusBadge(batch.status)}</b></div>
          <div class="migration-metric"><span>Mailboxes</span><b>${Number(batch.completed || 0)} / ${Number(batch.total || 0)}</b></div>
          <div class="migration-metric"><span>Messages</span><b>${Number(batch.importedMessages || 0)}</b></div>
          <div class="migration-metric"><span>Progress</span><b>${Number(batch.progress || 0)}%</b></div>
        </div>
        <div class="detail-list" style="margin-top:14px">
          <div class="detail-row"><span>Schedule</span><b>${esc(batch.scheduleMode)} · ${esc(batch.timezone || "UTC")}${batch.scheduledStartAt ? " · " + esc(migrationFormatTime(batch.scheduledStartAt)) : ""}</b></div>
          <div class="detail-row"><span>End mode</span><b>${esc(batch.endMode)}${batch.scheduledEndAt ? " · " + esc(migrationFormatTime(batch.scheduledEndAt)) : ""}</b></div>
          <div class="detail-row"><span>Report recipients</span><b>${esc((batch.reportRecipients || []).join(", ") || "—")}</b></div>
          <div class="detail-row"><span>Last error</span><b>${esc(batch.lastError || "—")}</b></div>
        </div>
        <div class="mini-section"><h3>Mailboxes</h3><div class="table-wrap"><div class="table-scroll"><table class="table"><thead><tr><th>Source</th><th>Destination</th><th>Status</th><th>Messages</th><th>Error</th></tr></thead><tbody>${items.map((item) => `<tr><td>${esc(item.sourceEmail)}</td><td>${esc(item.targetEmail || "—")} <small class="cell-sub">· ${item.targetMode === "existing" ? "Existing mailbox" : item.targetMode === "new" ? "New mailbox" : esc(item.targetMode || "")}</small></td><td>${migrationStatusBadge(item.status)}</td><td>${Number(item.importedMessages || 0)} / ${Number(item.totalMessages || 0)}</td><td>${esc(item.error || item.authError || "—")}</td></tr>`).join("") || `<tr><td colspan="5"><div class="empty-mini">No mailboxes in this batch.</div></td></tr>`}</tbody></table></div></div></div>
        <div class="mini-section"><h3>Activity</h3><div class="migration-events">${events.slice(-80).map((event) => `<div class="migration-event ${event.level === "error" ? "error" : event.level === "warn" ? "warn" : ""}"><span>${esc(migrationFormatTime(event.createdAt))}</span><b>${esc(event.stage || "event")}</b><p>${esc(event.message)}${event.detail ? ` · ${esc(event.detail)}` : ""}</p></div>`).join("") || `<div class="empty-mini">No activity yet.</div>`}</div></div>`,
      footer: `<button class="btn ghost" type="button" data-migration-refresh>${icon("refresh")}Refresh</button><span class="spacer"></span>${actions.join("")}<button class="btn secondary" data-modal-close>Close</button>`
    });
    $("[data-migration-refresh]")?.addEventListener("click", () => openMigrationDetail(id));
    $("[data-migration-start]")?.addEventListener("click", () => migrationBatchAction(id, "start", "Migration started"));
    $("[data-migration-pause]")?.addEventListener("click", () => migrationBatchAction(id, "pause", "Migration paused"));
    $("[data-migration-resume]")?.addEventListener("click", () => migrationBatchAction(id, "resume", "Migration resumed"));
    $("[data-migration-complete]")?.addEventListener("click", () => migrationBatchAction(id, "complete", "Migration completed"));
    $("[data-migration-retry]")?.addEventListener("click", () => migrationBatchAction(id, "retry-failed", batch.status === "cancelled" ? "Migration resumed" : "Failed mailboxes queued"));
    $("[data-migration-cancel]")?.addEventListener("click", async () => {
      if (!(await confirmDialog("Cancel migration", "Stop after the current mailbox. Existing copied mail stays in place.", "Cancel migration", true))) return;
      await migrationBatchAction(id, "cancel", "Migration cancelled");
    });
    $("[data-migration-report]")?.addEventListener("click", () => openMigrationReport(id));
  } catch (error) { showError(error); }
}

async function migrationBatchAction(id, action, message) {
  try {
    await api(`migration/batches/${encodeURIComponent(id)}/${action}`, { method: "POST" });
    toast(message);
    closeModal();
    await renderMigration();
    await openMigrationDetail(id);
  } catch (error) { showError(error); }
}

async function openMigrationReport(id) {
  try {
    const report = await api(`migration/batches/${encodeURIComponent(id)}/report`);
    openModal({
      title: "Migration report", subtitle: `Generated ${migrationFormatTime(report.generatedAt)}`, wide: true,
      body: `<div class="migration-metrics">${Object.entries(report.fidelity?.totals || {}).map(([key, value]) => `<div class="migration-metric"><span>${esc(key.replace(/([A-Z])/g, " $1"))}</span><b>${Number(value || 0)}</b></div>`).join("")}</div><pre class="migration-report-json">${esc(JSON.stringify(report.fidelity, null, 2))}</pre>`,
      footer: `<a class="btn secondary" href="./api/migration/batches/export.csv?id=${encodeURIComponent(id)}">${icon("download")}Export items</a><button class="btn primary" data-modal-close>Close</button>`
    });
  } catch (error) { showError(error); }
}

function openMigrationEndpointModal(endpoint = null, onSaved = null, options = {}) {
  const editing = endpoint || {};
  openModal({
    title: endpoint ? "Edit migration endpoint" : "New migration endpoint",
    subtitle: "Store the source server once; credentials are sealed and never shown again.",
    iconName: "plug", wide: true, stack: options.stack === true,
    body: `<form id="migrationEndpointForm">
      <div class="field-row"><label class="field"><span>Name</span><input class="input" data-endpoint-field="name" value="${esc(editing.name || "")}" placeholder="Old mail server" required maxlength="100"></label><label class="field"><span>Type</span><select class="input" data-endpoint-field="type">${Object.entries(migrationTypeLabels).map(([value, label]) => `<option value="${value}" ${editing.type === value || (!editing.type && value === "imap") ? "selected" : ""}>${label}</option>`).join("")}</select></label></div>
      <div class="field-row"><label class="field"><span>Server</span><input class="input" data-endpoint-field="host" value="${esc(editing.host || "")}" placeholder="mail.old-provider.com"></label><label class="field"><span>Port</span><input class="input" data-endpoint-field="port" type="number" min="1" max="65535" value="${Number(editing.port || 993)}"></label><label class="field"><span>Security</span><select class="input" data-endpoint-field="security">${[["ssl", "SSL / TLS"], ["starttls", "STARTTLS"], ["none", "Unencrypted"]].map(([value, label]) => `<option value="${value}" ${(editing.security || "ssl") === value ? "selected" : ""}>${label}</option>`).join("")}</select></label></div>
      <div class="field-row"><label class="field"><span>Account username</span><input class="input" data-endpoint-field="username" value="${esc(editing.username || "")}" placeholder="migration-admin@old-provider.com"></label><label class="field"><span>Credential</span><input class="input" data-endpoint-field="secret" type="password" autocomplete="new-password" placeholder="${editing.hasSecret ? "Leave blank to keep the saved credential" : "Password, app password or OAuth refresh token"}"></label></div>
      <div class="field-row"><label class="field"><span>Max concurrent batches</span><input class="input" data-endpoint-field="maxConcurrent" type="number" min="1" max="200" value="${Number(editing.maxConcurrent || 20)}"></label><label class="field"><span>Max concurrent incremental syncs</span><input class="input" data-endpoint-field="maxIncremental" type="number" min="0" max="200" value="${Number(editing.maxIncremental ?? 10)}"></label></div>
      <label class="check-field"><input type="checkbox" data-endpoint-skip-verify ${editing.settings?.skipVerify ? "checked" : ""}> Accept an untrusted TLS certificate for this endpoint (only when the certificate cannot be fixed)</label>
      <div data-endpoint-test-result class="wizard-note" style="margin-top:12px">${editing.lastTestedAt ? `Last test ${esc(migrationFormatTime(editing.lastTestedAt))}: ${esc(editing.lastError || "valid")}` : "This endpoint has not been tested yet."}</div>
    </form>`,
    footer: `<button class="btn ghost" type="button" data-endpoint-test-save ${endpoint ? "" : "disabled"}>${icon("shield")}Test connection</button><span class="spacer"></span><button class="btn secondary" data-modal-close>Cancel</button><button class="btn primary" data-endpoint-save>${endpoint ? "Save endpoint" : "Create endpoint"}</button>`
  });
  let saved = endpoint;
  const save = async () => {
    const form = $("#migrationEndpointForm");
    const body = {};
    $$("[data-endpoint-field]", form).forEach((input) => {
      const key = input.dataset.endpointField;
      if (key === "port" || key === "maxConcurrent" || key === "maxIncremental") body[key] = Number(input.value || 0);
      else if (key !== "secret" || input.value.trim()) body[key] = input.value;
    });
    body.settings = { skipVerify: Boolean($("[data-endpoint-skip-verify]", form)?.checked) };
    if (!body.host && ["gmail", "graph"].includes(body.type)) delete body.host;
    return api(endpoint ? `migration/endpoints/${encodeURIComponent(endpoint.id)}` : "migration/endpoints", { method: endpoint ? "PATCH" : "POST", body });
  };
  $("[data-endpoint-save]")?.addEventListener("click", async () => {
    try {
      const result = await save();
      saved = result.endpoint;
      toast(endpoint ? "Endpoint updated" : "Endpoint created");
      closeModal();
      await renderMigration();
      if (onSaved) onSaved(saved);
    } catch (error) { showError(error); }
  });
  $("[data-endpoint-test-save]")?.addEventListener("click", async () => {
    try {
      if (!saved?.id) return;
      const result = await api(`migration/endpoints/${encodeURIComponent(saved.id)}/test`, { method: "POST" });
      const box = $("[data-endpoint-test-result]");
      if (box) box.textContent = `${result.state === "valid" ? "Connection verified" : "Connection failed"}: ${result.message} (${result.latencyMs} ms)`;
      toast(result.state === "valid" ? "Connection verified" : result.message, result.state === "valid" ? "success" : "error");
    } catch (error) { showError(error); }
  });
}
