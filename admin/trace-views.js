/* Message trace 1.0: tenant-scoped mail event search, saved queries and detail timeline. */

const traceState = {
  tab: "default",
  queries: { default: [], custom: [], autosaved: [], downloadable: [] },
  events: [], total: 0, page: 1, limit: 50,
  settings: { retentionDays: 10, defaultDays: 10, maxDays: 90 },
  filters: {
    preset: "", sender: [], recipient: [], subject: "", status: "", direction: "",
    messageId: "", traceId: "", clientIp: "", q: "",
    timePreset: "custom", timezone: traceCurrentTimezone(), from: "", to: ""
  },
  detail: null,
  panel: null
};

function traceCurrentTimezone() {
  try { return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC"; } catch { return "UTC"; }
}

function traceTimezones() {
  return typeof migrationTimezones !== "undefined" ? migrationTimezones : ["UTC", "America/New_York", "Europe/London", "Africa/Lagos", "Asia/Dubai", "Asia/Tokyo"];
}

function traceTimeZoneOffset(date, timeZone) {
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

function traceZonedToISO(value, timeZone) {
  if (!value) return "";
  const [datePart, timePart = "00:00"] = String(value).split("T");
  const [year, month, day] = datePart.split("-").map(Number);
  const [hour, minute] = timePart.split(":").map(Number);
  const guess = Date.UTC(year, month - 1, day, hour || 0, minute || 0, 0);
  const base = traceTimeZoneOffset(new Date(guess), timeZone);
  const offsets = new Set([base]);
  for (const delta of [-120, -60, -30, 30, 60, 120]) offsets.add(base + delta);
  let earliest = null;
  for (const offset of offsets) {
    const stamp = guess - offset * 60000;
    if (traceTimeZoneOffset(new Date(stamp), timeZone) === offset && (earliest === null || stamp < earliest)) earliest = stamp;
  }
  if (earliest !== null) return new Date(earliest).toISOString();
  let stamp = guess - base * 60000;
  stamp = guess - traceTimeZoneOffset(new Date(stamp), timeZone) * 60000;
  return new Date(stamp).toISOString();
}

function traceTimeInput(date) {
  if (!date) return "";
  return new Date(date).toISOString().slice(0, 16);
}

function traceFiltersQuery(filters) {
  const params = new URLSearchParams();
  const add = (key, value) => { if (value !== undefined && value !== null && String(value) !== "") params.set(key, String(value)); };
  add("preset", filters.preset);
  add("sender", (filters.sender || []).join(","));
  add("recipient", (filters.recipient || []).join(","));
  add("subject", filters.subject);
  add("status", filters.status);
  add("direction", filters.direction);
  add("messageId", filters.messageId);
  add("traceId", filters.traceId);
  add("clientIp", filters.clientIp);
  add("q", filters.q);
  add("from", filters.from);
  add("to", filters.to);
  return params;
}

function traceFilterLabel(filters) {
  const parts = [];
  if (filters.preset) parts.push("Preset: " + filters.preset.replaceAll("_", " "));
  if ((filters.sender || []).length) parts.push("From: " + filters.sender.join(", "));
  if ((filters.recipient || []).length) parts.push("To: " + filters.recipient.join(", "));
  if (filters.subject) parts.push("Subject: " + filters.subject);
  if (filters.status) parts.push("Status: " + filters.status);
  if (filters.direction) parts.push("Direction: " + filters.direction);
  if (filters.messageId) parts.push("Message ID: " + filters.messageId);
  if (filters.traceId) parts.push("Trace ID: " + filters.traceId);
  if (filters.clientIp) parts.push("Client IP: " + filters.clientIp);
  if (filters.from || filters.to) parts.push("Time: " + (filters.from || "…") + " → " + (filters.to || "now"));
  return parts.join(" · ") || "All retained events";
}

function traceStatusBadge(status) {
  const cls = status === "sent" || status === "received" ? "active" : ["deferred", "expired"].includes(status) ? "invited" : ["bounced", "rejected"].includes(status) ? "suspended" : "neutral";
  return `<span class="badge ${cls}">${esc(status || "unknown")}</span>`;
}

function traceDirectionLabel(value) {
  return { inbound: "Inbound", outbound: "Outbound", internal: "Internal", unknown: "Unknown" }[value] || value || "Unknown";
}

async function renderTrace() {
  const token = state.renderToken;
  loading("Message trace");
  try {
    const [settings, defaults, custom, autosaved] = await Promise.all([
      api("mail-flow/trace/settings").catch(() => ({ retentionDays: 10, defaultDays: 10, maxDays: 90 })),
      api("mail-flow/queries?scope=default").catch(() => ({ queries: [] })),
      api("mail-flow/queries?scope=custom").catch(() => ({ queries: [] })),
      api("mail-flow/queries?scope=autosaved").catch(() => ({ queries: [] }))
    ]);
    if (token !== state.renderToken) return;
    traceState.settings = settings || traceState.settings;
    traceState.queries.default = defaults.queries || [];
    traceState.queries.custom = custom.queries || [];
    traceState.queries.autosaved = autosaved.queries || [];
    traceState.queries.downloadable = [];
    traceState.tab = traceState.tab || "default";
    paintTraceView();
  } catch (error) { if (token === state.renderToken) viewError(error); }
}

function paintTraceView() {
  if (state.view !== "trace") return;
  const settings = traceState.settings || {};
  $("#viewRoot").innerHTML = `
    <div class="view-head"><div><h1>Message trace</h1><p>Follow every message from receipt through policies, queueing and delivery.</p></div>
      ${can("mailflow.trace") ? `<div class="view-actions"><button class="btn primary" type="button" data-trace-start>${icon("search")}Start a trace</button></div>` : ""}
    </div>
    <div class="trace-tabs" role="tablist">
      ${traceTabButton("default", "Default queries")}${traceTabButton("custom", "Custom queries")}${traceTabButton("autosaved", "Autosaved queries")}${traceTabButton("downloadable", "Downloadable reports")}
    </div>
    <div class="trace-retention">
      <span>${icon("clock")}Retention: ${Number(settings.retentionDays || 10)} days · events older than ${esc(settings.retentionCutoff || "the retention cutoff")} are removed</span>
      ${can("mailflow.manage") ? `<button class="link-btn" type="button" data-trace-retention>Change</button>` : ""}
    </div>
    <div id="traceQueryPanel"></div>
    <div class="trace-results-head">
      <div><b>Results</b><small id="traceFilterSummary">${esc(traceFilterLabel(traceState.filters))}</small></div>
      <div class="trace-results-actions">
        ${can("mailflow.trace") ? `<a class="btn secondary small" data-trace-export="csv" href="#">${icon("download")}CSV</a><a class="btn secondary small" data-trace-export="json" href="#">${icon("download")}JSON</a>` : ""}
      </div>
    </div>
    <div class="card card-pad">
      <div class="table-wrap"><div class="table-scroll">
        <table class="data"><thead><tr><th>Time</th><th>Sender</th><th>Recipient</th><th>Subject</th><th>Direction</th><th>Status</th><th>Size</th><th>Queue / trace ID</th></tr></thead>
        <tbody id="traceRows"></tbody></table>
      </div></div>
      <div class="trace-pagination" id="tracePagination"></div>
    </div>`;
  $$("[data-trace-tab]").forEach((button) => button.addEventListener("click", () => {
    traceState.tab = button.dataset.traceTab;
    paintTraceView();
  }));
  $("[data-trace-start]")?.addEventListener("click", openTraceSearchPanel);
  $("[data-trace-retention]")?.addEventListener("click", openTraceRetentionDialog);
  $$("[data-trace-export]").forEach((link) => {
    const params = traceFiltersQuery(traceState.filters);
    link.href = `./api/mail-flow/trace/export.${link.dataset.traceExport}?${params.toString()}`;
  });
  renderTraceQueries();
  renderTraceRows();
}

function traceTabButton(value, label) {
  return `<button class="trace-tab ${traceState.tab === value ? "active" : ""}" type="button" data-trace-tab="${value}" role="tab">${esc(label)}</button>`;
}

function traceQueryCard(query, scope) {
  const canEdit = query.canEdit && scope !== "default";
  return `<div class="trace-query-card" data-trace-query-card="${esc(query.id)}">
    <div class="trace-query-card-head"><span class="entity-icon">${icon(query.isDefault ? "sparkles" : "list")}</span><div><b>${esc(query.name)}</b><small>${query.isDefault ? "Default query" : esc(query.visibility === "shared" ? "Shared with the organization" : "Private")}${query.lastRunAt ? ` · last run ${esc(formatDate(query.lastRunAt, { time: true }))}` : ""}</small></div></div>
    <div class="trace-query-card-actions">${can("mailflow.trace") ? `<button class="btn secondary small" type="button" data-trace-run-query="${esc(query.id)}">${icon("play")}Run</button>` : ""}${canEdit ? `<button class="icon-button" type="button" data-trace-delete-query="${esc(query.id)}" aria-label="Delete ${esc(query.name)}">${icon("trash")}</button>` : ""}</div>
  </div>`;
}

function renderTraceQueries() {
  const panel = $("#traceQueryPanel");
  if (!panel) return;
  if (traceState.tab === "downloadable") {
    panel.innerHTML = `<div class="trace-download-note">${icon("download")}<div><b>Enhanced and Extended reports are not available in this release.</b><p>Summary trace results can be exported as CSV or JSON from the results toolbar. Report artifacts will appear here when the enhanced report pipeline is enabled.</p></div></div>`;
    return;
  }
  const queries = traceState.queries[traceState.tab] || [];
  if (!queries.length) {
    panel.innerHTML = `<div class="trace-query-empty">${icon("search")}<b>${traceState.tab === "custom" ? "No custom queries yet" : traceState.tab === "autosaved" ? "No autosaved queries yet" : "No default queries were seeded"}</b><span>${traceState.tab === "default" ? "Refresh the page to seed the default queries." : "Start a trace and use Save query to keep it here."}</span></div>`;
  } else {
    panel.innerHTML = `<div class="trace-query-grid">${queries.map((query) => traceQueryCard(query, traceState.tab)).join("")}</div>`;
  }
  $$("[data-trace-run-query]").forEach((button) => button.addEventListener("click", () => runTraceQuery(button.dataset.traceRunQuery)));
  $$("[data-trace-delete-query]").forEach((button) => button.addEventListener("click", () => deleteTraceQuery(button.dataset.traceDeleteQuery)));
}

async function runTraceQuery(id) {
  try {
    const query = [...traceState.queries.default, ...traceState.queries.custom, ...traceState.queries.autosaved].find((item) => item.id === id);
    const result = await api(`mail-flow/queries/${encodeURIComponent(id)}/run`, { method: "POST" });
    traceState.events = result.events || [];
    traceState.total = Number(result.total || 0);
    traceState.page = Number(result.page || 1);
    traceState.limit = Number(result.limit || 50);
    if (query?.query) traceState.filters = traceFiltersFromStoredQuery(query.query);
    renderTraceResultsOnly();
    toast(`Trace returned ${traceState.total} event${traceState.total === 1 ? "" : "s"}`);
  } catch (error) { showError(error); }
}

function traceFiltersFromStoredQuery(query) {
  return {
    preset: query.preset || "", sender: Array.isArray(query.sender) ? query.sender : [],
    recipient: Array.isArray(query.recipient) ? query.recipient : [],
    subject: query.subject || "", status: query.status || "", direction: query.direction || "",
    messageId: query.messageId || "", traceId: query.traceId || "", clientIp: query.clientIp || "",
    q: query.q || "", timePreset: "custom", timezone: traceState.filters.timezone,
    from: query.from || "", to: query.to || ""
  };
}

async function deleteTraceQuery(id) {
  const query = [...traceState.queries.custom, ...traceState.queries.autosaved].find((item) => item.id === id);
  if (!(await confirmDialog("Delete saved query", `“${query?.name || "This query"}” will be removed for everyone who can see it.`, "Delete query", true))) return;
  try {
    await api(`mail-flow/queries/${encodeURIComponent(id)}`, { method: "DELETE" });
    await refreshTraceQueries();
    toast("Saved query deleted");
  } catch (error) { showError(error); }
}

async function refreshTraceQueries() {
  const [custom, autosaved] = await Promise.all([
    api("mail-flow/queries?scope=custom").catch(() => ({ queries: [] })),
    api("mail-flow/queries?scope=autosaved").catch(() => ({ queries: [] }))
  ]);
  traceState.queries.custom = custom.queries || [];
  traceState.queries.autosaved = autosaved.queries || [];
  renderTraceQueries();
}

async function runTrace(filters, page = 1) {
  traceState.filters = filters;
  traceState.page = page;
  const params = traceFiltersQuery(filters);
  params.set("page", String(page));
  params.set("limit", String(traceState.limit));
  try {
    const result = await api(`mail-flow/trace?${params.toString()}`);
    traceState.events = result.events || [];
    traceState.total = Number(result.total || 0);
    traceState.page = Number(result.page || page);
    traceState.settings = { ...traceState.settings, retentionDays: result.retentionDays || traceState.settings.retentionDays, retentionCutoff: result.retentionCutoff || traceState.settings.retentionCutoff };
    renderTraceResultsOnly();
    const summary = $("#traceFilterSummary");
    if (summary) summary.textContent = traceFilterLabel(filters);
    $$("[data-trace-export]").forEach((link) => { link.href = `./api/mail-flow/trace/export.${link.dataset.traceExport}?${traceFiltersQuery(filters).toString()}`; });
  } catch (error) { showError(error); }
}

function renderTraceRows() {
  const body = $("#traceRows");
  if (!body) return;
  const events = traceState.events || [];
  if (!events.length) {
    body.innerHTML = `<tr><td colspan="8"><div class="empty">${icon("search")}<h3>No trace results yet</h3><p>${can("mailflow.trace") ? "Start a trace to find what happened to a message." : "Your role can view trace results but cannot run new traces."}</p>${can("mailflow.trace") ? `<button class="btn primary" type="button" data-trace-empty-start>${icon("search")}Start a trace</button>` : ""}</div></td></tr>`;
    $("[data-trace-empty-start]")?.addEventListener("click", openTraceSearchPanel);
    renderTracePagination();
    return;
  }
  body.innerHTML = events.map((event) => `<tr class="clickable" tabindex="0" data-trace-row="${esc(event.id)}">
    <td class="trace-time">${esc(formatDate(event.eventAt, { time: true }))}</td>
    <td><span class="trace-address">${esc(event.sender || "—")}</span></td>
    <td><span class="trace-address">${esc(event.recipient || "—")}</span></td>
    <td class="trace-subject">${esc(event.subject || "—")}</td>
    <td>${esc(traceDirectionLabel(event.direction))}</td>
    <td>${traceStatusBadge(event.status)}</td>
    <td>${escapeTraceSize(event.sizeBytes)}</td>
    <td><span class="trace-id">${esc(event.queueId || event.traceId || "—")}</span>${event.traceId && event.queueId && event.traceId !== event.queueId ? `<small class="cell-sub">${esc(event.traceId)}</small>` : ""}</td>
  </tr>`).join("");
  $$("[data-trace-row]").forEach((row) => row.addEventListener("click", () => openTraceDetail(row.dataset.traceRow)));
  renderTracePagination();
}

function escapeTraceSize(value) {
  const bytes = Number(value || 0);
  if (!bytes) return "—";
  return formatBytes(bytes);
}

function renderTracePagination() {
  const holder = $("#tracePagination");
  if (!holder) return;
  const pages = Math.max(1, Math.ceil(traceState.total / traceState.limit));
  holder.innerHTML = traceState.total ? `<span>${traceState.total} event${traceState.total === 1 ? "" : "s"} · page ${traceState.page} of ${pages}</span><span class="spacer"></span><button class="btn secondary small" type="button" data-trace-page="${traceState.page - 1}" ${traceState.page <= 1 ? "disabled" : ""}>Previous</button><button class="btn secondary small" type="button" data-trace-page="${traceState.page + 1}" ${traceState.page >= pages ? "disabled" : ""}>Next</button>` : "";
  $$("[data-trace-page]").forEach((button) => button.addEventListener("click", () => {
    const page = Number(button.dataset.tracePage);
    if (page > 0) runTrace(traceState.filters, page);
  }));
}

function renderTraceResultsOnly() {
  renderTraceRows();
  const count = $("#traceFilterSummary");
  if (count) count.textContent = traceFilterLabel(traceState.filters);
}

/* ---------- New trace side panel ---------- */

function openTraceSearchPanel() {
  const filters = traceState.filters || {};
  const timezone = filters.timezone || traceCurrentTimezone();
  $("#drawerRoot").innerHTML = `<div class="drawer-backdrop" data-trace-panel-close></div><aside class="drawer trace-search-drawer" role="dialog" aria-modal="true">
    <div class="drawer-head"><div><h2>New message trace</h2><p>Choose one or more filters. Empty fields include all retained events.</p></div><button class="icon-button" data-trace-panel-close aria-label="Close">${icon("x")}</button></div>
    <div class="drawer-body">
      <div class="trace-form-section"><h3>Senders</h3><div class="trace-chip-list" id="traceSenderChips">${(filters.sender || []).map((value, index) => traceChip("sender", value, index)).join("") || `<span class="empty-mini">Any sender</span>`}</div><div class="trace-chip-add"><input class="input" id="traceSenderInput" type="text" placeholder="user@example.com"><button class="btn secondary" type="button" data-trace-add-chip="sender">Add</button></div></div>
      <div class="trace-form-section"><h3>Recipients</h3><div class="trace-chip-list" id="traceRecipientChips">${(filters.recipient || []).map((value, index) => traceChip("recipient", value, index)).join("") || `<span class="empty-mini">Any recipient</span>`}</div><div class="trace-chip-add"><input class="input" id="traceRecipientInput" type="text" placeholder="user@example.com"><button class="btn secondary" type="button" data-trace-add-chip="recipient">Add</button></div></div>
      <div class="trace-form-section"><h3>Time range</h3>
        <div class="field-row"><label class="field"><span>Preset</span><select class="input" id="traceTimePreset">${[["last24", "Last 24 hours"], ["last7", "Last 7 days"], ["last30", "Last 30 days"], ["custom", "Custom"]].map(([value, label]) => `<option value="${value}" ${(filters.timePreset || "custom") === value ? "selected" : ""}>${label}</option>`).join("")}</select></label><label class="field"><span>Time zone</span><select class="input" id="traceTimezone">${traceTimezones().map((zone) => `<option value="${esc(zone)}" ${zone === timezone ? "selected" : ""}>${esc(zone)}</option>`).join("")}</select></label></div>
        <div class="field-row"><label class="field"><span>From</span><input class="input" id="traceFrom" type="datetime-local" value="${esc(traceTimeInput(filters.from))}"></label><label class="field"><span>To</span><input class="input" id="traceTo" type="datetime-local" value="${esc(traceTimeInput(filters.to))}"></label></div>
      </div>
      <div class="trace-form-section"><h3>Detailed options</h3>
        <div class="field-row"><label class="field"><span>Subject contains</span><input class="input" id="traceSubject" value="${esc(filters.subject || "")}" placeholder="Invoice"></label><label class="field"><span>Delivery status</span><select class="input" id="traceStatus">${[["", "Any status"], ["sent", "Sent"], ["received", "Received"], ["deferred", "Deferred"], ["bounced", "Bounced"], ["rejected", "Rejected"], ["expired", "Expired"]].map(([value, label]) => `<option value="${value}" ${(filters.status || "") === value ? "selected" : ""}>${label}</option>`).join("")}</select></label></div>
        <div class="field-row"><label class="field"><span>Direction</span><select class="input" id="traceDirection">${[["", "Any direction"], ["inbound", "Inbound"], ["outbound", "Outbound"], ["internal", "Internal"]].map(([value, label]) => `<option value="${value}" ${(filters.direction || "") === value ? "selected" : ""}>${label}</option>`).join("")}</select></label><label class="field"><span>Client IP</span><input class="input" id="traceClientIp" value="${esc(filters.clientIp || "")}" placeholder="203.0.113.10"></label></div>
        <div class="field-row"><label class="field"><span>Message ID</span><input class="input" id="traceMessageId" value="${esc(filters.messageId || "")}" placeholder="&lt;message@example.com&gt;"></label><label class="field"><span>Trace ID</span><input class="input" id="traceTraceId" value="${esc(filters.traceId || "")}" placeholder="Queue or trace ID"></label></div>
        <label class="field"><span>Report type</span><select class="input" id="traceReportType"><option value="summary">Summary (instant)</option><option value="enhanced" disabled>Enhanced summary — not available in this release</option><option value="extended" disabled>Extended — not available in this release</option></select><small class="muted">Enhanced and Extended reports require the report artifact pipeline and are not available in this release.</small></label>
        <label class="field"><span>Search text</span><input class="input" id="traceSearchText" value="${esc(filters.q || "")}" placeholder="Sender, recipient, subject, queue or message ID"></label>
      </div>
      <div class="wizard-error" id="tracePanelError" hidden></div>
    </div>
    <div class="drawer-foot"><button class="btn secondary" type="button" data-trace-panel-reset>Reset</button><span class="spacer"></span><button class="btn ghost" type="button" data-trace-panel-close>Cancel</button><button class="btn secondary" type="button" data-trace-save-query>Save query</button><button class="btn primary" type="button" data-trace-panel-search>${icon("search")}Search</button></div>
  </aside>`;
  $$("[data-trace-panel-close]").forEach((button) => button.addEventListener("click", closeTracePanel));
  $$("[data-trace-add-chip]").forEach((button) => button.addEventListener("click", () => addTraceChip(button.dataset.traceAddChip)));
  $$("[data-trace-chip-remove]").forEach((button) => button.addEventListener("click", () => removeTraceChip(button.dataset.traceChipRemove, Number(button.dataset.traceChipIndex))));
  $("#traceTimePreset")?.addEventListener("change", () => applyTraceTimePreset());
  $("[data-trace-panel-reset]")?.addEventListener("click", () => { closeTracePanel(); openTraceSearchPanel(); });
  $("[data-trace-panel-search]")?.addEventListener("click", () => submitTracePanel());
  $("[data-trace-save-query]")?.addEventListener("click", () => { const filters = captureTracePanel(); if (filters) { closeTracePanel(); openTraceSaveDialog(filters); } });
}

function traceChip(kind, value, index) {
  return `<span class="trace-chip">${esc(value)}<button type="button" data-trace-chip-remove="${kind}" data-trace-chip-index="${index}" aria-label="Remove ${esc(value)}">${icon("x")}</button></span>`;
}

function addTraceChip(kind) {
  const input = $(`#trace${kind === "sender" ? "Sender" : "Recipient"}Input`);
  const value = String(input?.value || "").trim().toLowerCase();
  if (!value) return;
  const filters = captureTracePanel();
  if (!filters) return;
  filters[kind] = [...(filters[kind] || []), value];
  if (input) input.value = "";
  paintTracePanelChips(filters);
}

function removeTraceChip(kind, index) {
  const filters = captureTracePanel();
  if (!filters) return;
  filters[kind] = (filters[kind] || []).filter((_, itemIndex) => itemIndex !== index);
  paintTracePanelChips(filters);
}

function paintTracePanelChips(filters) {
  const sender = $("#traceSenderChips");
  const recipient = $("#traceRecipientChips");
  if (sender) sender.innerHTML = (filters.sender || []).map((value, index) => traceChip("sender", value, index)).join("") || `<span class="empty-mini">Any sender</span>`;
  if (recipient) recipient.innerHTML = (filters.recipient || []).map((value, index) => traceChip("recipient", value, index)).join("") || `<span class="empty-mini">Any recipient</span>`;
  $$("[data-trace-chip-remove]").forEach((button) => button.addEventListener("click", () => removeTraceChip(button.dataset.traceChipRemove, Number(button.dataset.traceChipIndex))));
  traceState.panel = filters;
}

function captureTracePanel() {
  const sender = [];
  const recipient = [];
  $$("#traceSenderChips .trace-chip").forEach((chip) => sender.push(chip.firstChild?.textContent?.trim() || ""));
  $$("#traceRecipientChips .trace-chip").forEach((chip) => recipient.push(chip.firstChild?.textContent?.trim() || ""));
  const timezone = $("#traceTimezone")?.value || traceCurrentTimezone();
  const fromLocal = $("#traceFrom")?.value || "";
  const toLocal = $("#traceTo")?.value || "";
  const filters = {
    preset: "", sender: sender.filter(Boolean), recipient: recipient.filter(Boolean),
    subject: $("#traceSubject")?.value.trim() || "", status: $("#traceStatus")?.value || "",
    direction: $("#traceDirection")?.value || "", clientIp: $("#traceClientIp")?.value.trim() || "",
    messageId: $("#traceMessageId")?.value.trim() || "", traceId: $("#traceTraceId")?.value.trim() || "",
    q: $("#traceSearchText")?.value.trim() || "", timePreset: $("#traceTimePreset")?.value || "custom",
    timezone, from: fromLocal ? traceZonedToISO(fromLocal, timezone) : "", to: toLocal ? traceZonedToISO(toLocal, timezone) : ""
  };
  traceState.panel = filters;
  return filters;
}

function applyTraceTimePreset() {
  const preset = $("#traceTimePreset")?.value || "custom";
  if (preset === "custom") return;
  const hours = preset === "last24" ? 24 : preset === "last7" ? 24 * 7 : 24 * 30;
  const now = new Date();
  const from = new Date(now.getTime() - hours * 3600000);
  const timezone = $("#traceTimezone")?.value || traceCurrentTimezone();
  const local = (date) => new Intl.DateTimeFormat("en-CA", { timeZone: timezone, year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }).formatToParts(date);
  const format = (parts) => { const map = Object.fromEntries(parts.map((part) => [part.type, part.value])); return `${map.year}-${map.month}-${map.day}T${map.hour === "24" ? "00" : map.hour}:${map.minute}`; };
  const fromInput = $("#traceFrom"); const toInput = $("#traceTo");
  if (fromInput) fromInput.value = format(local(from));
  if (toInput) toInput.value = format(local(now));
}

function submitTracePanel() {
  const filters = captureTracePanel();
  if (filters.clientIp && !/^[0-9a-fA-F:.]+$/.test(filters.clientIp)) {
    const error = $("#tracePanelError"); if (error) { error.textContent = "Enter a valid client IP address."; error.hidden = false; }
    return;
  }
  closeTracePanel();
  runTrace(filters, 1);
}

function closeTracePanel() {
  $("#drawerRoot").innerHTML = "";
  traceState.panel = null;
}

function openTraceSaveDialog(filters) {
  const sharedAllowed = can("mailflow.manage");
  openModal({
    title: "Save trace query", subtitle: traceFilterLabel(filters), wide: false,
    body: `<label class="field"><span>Query name</span><input class="input" id="traceSaveName" maxlength="160" placeholder="Failed invoices last week"></label>
      <div class="field-row"><label class="field"><span>Visibility</span><select class="input" id="traceSaveVisibility"><option value="private">Private to me</option>${sharedAllowed ? `<option value="shared">Shared with the organization</option>` : ""}</select></label><label class="field"><span>Save as</span><select class="input" id="traceSaveKind"><option value="custom">Custom query</option><option value="autosaved">Autosaved query</option></select></label></div>
      ${sharedAllowed ? "" : `<p class="muted" style="font-size:11px">Shared queries require the mailflow.manage permission.</p>`}<div class="wizard-error" id="traceSaveError" hidden></div>`,
    footer: `<button class="btn ghost" type="button" data-modal-close>Cancel</button><button class="btn primary" type="button" id="traceSaveSubmit">Save query</button>`
  });
  $("#traceSaveSubmit")?.addEventListener("click", async () => {
    const name = $("#traceSaveName")?.value.trim() || "";
    const error = $("#traceSaveError");
    if (!name) { if (error) { error.textContent = "Give the query a name."; error.hidden = false; } return; }
    const query = { ...filters };
    delete query.timePreset; delete query.timezone;
    try {
      await api("mail-flow/queries", { method: "POST", body: { name, visibility: $("#traceSaveVisibility")?.value || "private", kind: $("#traceSaveKind")?.value || "custom", query } });
      closeModal();
      traceState.tab = $("#traceSaveKind")?.value === "autosaved" ? "autosaved" : "custom";
      await refreshTraceQueries();
      paintTraceView();
      toast("Trace query saved");
    } catch (saveError) { showError(saveError); }
  });
}

function openTraceRetentionDialog() {
  openModal({
    title: "Trace retention", subtitle: "Tenant events older than this are removed from the trace and its exports.",
    body: `<label class="field"><span>Retention days</span><input class="input" id="traceRetentionDays" type="number" min="1" max="${Number(traceState.settings.maxDays || 90)}" value="${Number(traceState.settings.retentionDays || 10)}"></label><p class="muted" style="font-size:11px">The current cutoff is ${esc(traceState.settings.retentionCutoff || "calculated from the retention setting")}.</p><div class="wizard-error" id="traceRetentionError" hidden></div>`,
    footer: `<button class="btn ghost" type="button" data-modal-close>Cancel</button><button class="btn primary" type="button" id="traceRetentionSave">Save retention</button>`
  });
  $("#traceRetentionSave")?.addEventListener("click", async () => {
    const days = Number($("#traceRetentionDays")?.value || 0);
    const error = $("#traceRetentionError");
    if (days < 1 || days > Number(traceState.settings.maxDays || 90)) {
      if (error) { error.textContent = `Choose between 1 and ${Number(traceState.settings.maxDays || 90)} days.`; error.hidden = false; }
      return;
    }
    try {
      await api("mail-flow/trace/settings", { method: "PATCH", body: { retentionDays: days } });
      closeModal();
      await renderTrace();
      toast("Trace retention updated");
    } catch (saveError) { showError(saveError); }
  });
}

/* ---------- Trace detail ---------- */

async function openTraceDetail(id) {
  try {
    const data = await api("mail-flow/trace/" + encodeURIComponent(id));
    traceState.detail = data.event;
    renderTraceDetail(data.event);
  } catch (error) { showError(error); }
}

function renderTraceDetail(event) {
  const headers = Object.entries(event.headers || {});
  const auth = event.authResults && Object.keys(event.authResults).length ? JSON.stringify(event.authResults, null, 2) : "No authentication result recorded.";
  const timeline = event.timeline || [];
  $("#drawerRoot").innerHTML = `<div class="drawer-backdrop" data-trace-detail-close></div><aside class="drawer" role="dialog" aria-modal="true">
    <div class="drawer-head"><div style="flex:1"><div class="avatar-block"><span class="avatar" style="background:var(--brand-soft);color:var(--brand)">${icon("search")}</span><div><h2>${esc(event.subject || "Untitled message")}</h2><p>${esc(event.sender || "—")} → ${esc(event.recipient || "—")}</p></div></div><div class="trace-detail-badges">${traceStatusBadge(event.status)}${badge(event.direction || "unknown")}</div></div><button class="icon-button" data-trace-detail-close aria-label="Close">${icon("x")}</button></div>
    <div class="drawer-body">
      <div class="trace-detail-metrics"><div><span>Time</span><b>${esc(formatDate(event.eventAt, { time: true }))}</b></div><div><span>Size</span><b>${escapeTraceSize(event.sizeBytes)}</b></div><div><span>Delay</span><b>${Number(event.delaySeconds || 0)}s</b></div><div><span>Recipients</span><b>${Number(event.recipientCount || 1)}</b></div></div>
      <div class="detail-list"><div class="detail-row"><span>Queue ID</span><b>${esc(event.queueId || "—")}</b></div><div class="detail-row"><span>Message ID</span><b>${esc(event.messageId || "—")}</b></div><div class="detail-row"><span>Trace ID</span><b>${esc(event.traceId || "—")}</b></div><div class="detail-row"><span>Relay</span><b>${esc(event.relay || "—")}</b></div><div class="detail-row"><span>Connector</span><b>${esc(event.connectorId || "—")}</b></div><div class="detail-row"><span>Matched rules</span><b>${(event.ruleIds || []).length ? event.ruleIds.map(esc).join(", ") : "None"}</b></div></div>
      <div class="mini-section"><h3>Timeline</h3><div class="trace-timeline">${timeline.map((item, index) => `<div class="trace-timeline-item"><span class="trace-timeline-dot ${esc(item.status)}"></span><div><b>${esc(item.status || "event")}</b><small>${esc(formatDate(item.eventAt, { time: true }))} · ${esc(item.direction || "")}${item.relay ? ` · ${esc(item.relay)}` : ""}</small><p>${esc(item.detail || "")}</p></div></div>`).join("") || `<div class="empty-mini">No related events.</div>`}</div></div>
      <div class="mini-section"><h3>Headers</h3>${headers.length ? `<div class="trace-headers">${headers.map(([key, value]) => `<div><b>${esc(key)}</b><span>${esc(value)}</span></div>`).join("")}</div>` : `<div class="empty-mini">No message headers were retained.</div>`}</div>
      <div class="mini-section"><h3>Authentication results</h3><pre class="trace-raw">${esc(auth)}</pre></div>
      <div class="mini-section"><h3>Raw event lines</h3><pre class="trace-raw">${esc(event.rawEvent || "—")}</pre></div>
    </div>
    <div class="drawer-foot"><button class="btn secondary" type="button" data-trace-download>${icon("download")}Download JSON</button><span class="spacer"></span><button class="btn secondary" type="button" data-trace-detail-close>Close</button></div>
  </aside>`;
  $$("[data-trace-detail-close]").forEach((button) => button.addEventListener("click", () => { $("#drawerRoot").innerHTML = ""; traceState.detail = null; }));
  $("[data-trace-download]")?.addEventListener("click", () => {
    const blob = new Blob([JSON.stringify(event, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url; link.download = `trace-${event.id}.json`;
    document.body.appendChild(link); link.click(); link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  });
}
