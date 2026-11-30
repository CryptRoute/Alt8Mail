/* Mail reports 1.0: catalog, artifact runs, downloads and scheduled reports. */

const reportsState = {
  catalog: [],
  categories: [],
  tab: "catalog",
  query: "",
  category: "all",
  runs: [],
  total: 0,
  page: 1,
  limit: 20,
  filterReport: "",
  filterStatus: "",
  schedules: [],
  retentionDays: 30,
  maxRows: 1000000,
  openSpec: "",
  pollTimer: null
};

function reportSpec(key) {
  return reportsState.catalog.find((spec) => spec.key === key) || null;
}

function reportCategoryIcon(category) {
  return { Delivery: "send", Access: "key", Security: "shield", Usage: "grid", "Mail flow": "shield" }[category] || "list";
}

function reportStatusLabel(status) {
  return { completed: "Completed", failed: "Failed", expired: "Expired", queued: "Queued", running: "Running" }[status] || status || "Unknown";
}

function reportStatusBadge(status) {
  const classes = { completed: "active", failed: "suspended", expired: "neutral", queued: "invited", running: "invited" };
  return `<span class="badge ${classes[status] || "neutral"}">${esc(reportStatusLabel(status))}</span>`;
}

function reportLocalInput(date) {
  const copy = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
  return copy.toISOString().slice(0, 19);
}

async function renderReports() {
  const token = state.renderToken;
  loading("Mail reports");
  try {
    const [catalogData, runsData, schedulesData] = await Promise.all([
      api("reports"),
      api("reports/runs?page=" + reportsState.page + "&limit=" + reportsState.limit),
      api("reports/schedules").catch(() => ({ schedules: [] }))
    ]);
    if (token !== state.renderToken) return;
    reportsState.catalog = catalogData.reports || [];
    reportsState.categories = catalogData.categories || [];
    reportsState.retentionDays = Number(catalogData.retentionDays || 30);
    reportsState.maxRows = Number(catalogData.maxRows || 1000000);
    reportsState.runs = runsData.runs || [];
    reportsState.total = Number(runsData.total || 0);
    reportsState.schedules = schedulesData.schedules || [];
    bindReportsDelegation();
    paintReports();
    scheduleReportsPoll();
  } catch (error) {
    if (token === state.renderToken) viewError(error);
  }
}

function paintReports() {
  if (state.view !== "reports") return;
  if (!["catalog", "history", "schedules"].includes(reportsState.tab)) reportsState.tab = "catalog";
  const activeRuns = reportsState.runs.filter((run) => ["queued", "running"].includes(run.status)).length;
  $("#viewRoot").innerHTML = `
    <div class="view-head">
      <div>
        <h1>Mail reports</h1>
        <p>Tenant-scoped operational and security reports. Run a report with filters, then download the CSV or JSON artifact from the run history.</p>
      </div>
      <div class="view-actions">
        <button class="btn secondary" type="button" data-report-tab-jump="history">${icon("list")}Run history</button>
        ${can("reports.run") ? `<button class="btn primary" type="button" data-report-schedule-new>${icon("clock")}Schedule report</button>` : ""}
      </div>
    </div>
    <div class="report-summary">
      <span class="report-summary-chip">${icon("grid")}<b>${reportsState.catalog.length}</b> reports</span>
      <span class="report-summary-chip">${icon("list")}<b>${reportsState.total}</b> runs</span>
      <span class="report-summary-chip ${activeRuns ? "is-live" : ""}" id="reportActiveCount">${icon("refresh")}<b>${activeRuns}</b> active</span>
      <span class="report-summary-note">Artifacts are retained for ${reportsState.retentionDays} day${reportsState.retentionDays === 1 ? "" : "s"}.</span>
    </div>
    <div class="tabs report-tabs" role="tablist" aria-label="Mail reports sections">
      <button type="button" class="${reportsState.tab === "catalog" ? "active" : ""}" data-report-tab="catalog" role="tab" aria-selected="${reportsState.tab === "catalog"}">Report catalog</button>
      <button type="button" class="${reportsState.tab === "history" ? "active" : ""}" data-report-tab="history" role="tab" aria-selected="${reportsState.tab === "history"}">Run history <span id="reportHistoryTabCount">${reportsState.total}</span></button>
      <button type="button" class="${reportsState.tab === "schedules" ? "active" : ""}" data-report-tab="schedules" role="tab" aria-selected="${reportsState.tab === "schedules"}">Scheduled <span>${reportsState.schedules.length}</span></button>
    </div>
    <div id="reportsPanelBody">${reportsPanelBody()}</div>`;
  filterReportCards();
}

function reportsPanelBody() {
  if (reportsState.tab === "history") return reportsHistoryHTML();
  if (reportsState.tab === "schedules") return reportsSchedulesHTML();
  return reportsCatalogHTML();
}

function reportsCatalogHTML() {
  const cards = reportsState.catalog.map((spec) => `
    <article class="report-card" data-report-card data-report-search="${esc((spec.name + " " + spec.description + " " + spec.category).toLowerCase())}" data-report-category="${esc(spec.category)}">
      <div class="report-card-head">
        <span class="report-icon">${icon(reportCategoryIcon(spec.category))}</span>
        <span class="badge neutral">${esc(spec.category)}</span>
      </div>
      <h3>${esc(spec.name)}</h3>
      <p>${esc(spec.description)}</p>
      <div class="report-card-meta">${spec.columns.length} columns · ${spec.defaultDays} day default window</div>
      <div class="report-card-foot">
        <button class="btn secondary small" type="button" data-report-open="${esc(spec.key)}" ${can("reports.run") ? "" : "disabled"}>${icon("play")}Run report</button>
        <span class="muted">${esc(spec.key)}</span>
      </div>
    </article>`).join("");
  const categories = ["all", ...reportsState.categories].map((category) => `
    <button class="report-category ${reportsState.category === category ? "active" : ""}" type="button" data-report-category-filter="${esc(category)}">${category === "all" ? "All reports" : esc(category)}</button>`).join("");
  return `
    <div class="toolbar report-toolbar">
      <div class="search-box">${icon("search")}<input id="reportSearch" type="search" placeholder="Search reports by name or description…" value="${esc(reportsState.query)}" aria-label="Search reports"></div>
      <div class="report-categories">${categories}</div>
      <span class="spacer"></span>
      <span class="muted" id="reportCatalogCount">${reportsState.catalog.length} reports</span>
    </div>
    <div class="report-grid" id="reportGrid">${cards || `<div class="card card-pad"><div class="empty">${icon("grid")}<h3>No reports in the catalog</h3><p>The mail report catalog is empty.</p></div></div>`}</div>
    <div class="empty report-empty" id="reportCatalogEmpty" hidden>${icon("search")}<h3>No matching reports</h3><p>Clear the search or choose another category.</p></div>`;
}

function reportsHistoryHTML() {
  const reportOptions = reportsState.catalog.map((spec) => `<option value="${esc(spec.key)}" ${reportsState.filterReport === spec.key ? "selected" : ""}>${esc(spec.name)}</option>`).join("");
  const statuses = [["", "All statuses"], ["queued", "Queued"], ["running", "Running"], ["completed", "Completed"], ["failed", "Failed"], ["expired", "Expired"]]
    .map(([value, label]) => `<option value="${value}" ${reportsState.filterStatus === value ? "selected" : ""}>${label}</option>`).join("");
  return `
    <div class="toolbar report-toolbar">
      <select id="reportHistoryReport" aria-label="Filter by report"><option value="">All reports</option>${reportOptions}</select>
      <select id="reportHistoryStatus" aria-label="Filter by status">${statuses}</select>
      <button class="btn small secondary" type="button" data-report-refresh>${icon("refresh")}Refresh</button>
      <span class="spacer"></span>
      <span class="muted" id="reportHistoryCount">${reportsState.total} run${reportsState.total === 1 ? "" : "s"}</span>
    </div>
    <div class="table-wrap">
      <div class="table-scroll">
        <table class="data report-runs-table">
          <thead><tr><th>Report</th><th>Status</th><th>Rows</th><th>Requested by</th><th>Created</th><th>Expires</th><th></th></tr></thead>
          <tbody id="reportHistoryRows">${reportHistoryRows()}</tbody>
        </table>
      </div>
      <div id="reportHistoryPager">${reportHistoryPager()}</div>
    </div>`;
}

function reportHistoryRows() {
  if (!reportsState.runs.length) {
    return `<tr><td colspan="7"><div class="empty">${icon("list")}<h3>No report runs yet</h3><p>Run a report from the catalog. Queued and running reports update here automatically.</p></div></td></tr>`;
  }
  return reportsState.runs.map((run) => `
    <tr class="clickable" tabindex="0" data-report-view="${esc(run.id)}">
      <td><b>${esc(run.reportName)}</b><div class="cell-sub">${esc(String(run.format || "").toUpperCase())}${run.scheduleId ? " · scheduled" : ""}</div></td>
      <td>${reportStatusBadge(run.status)}${run.error ? `<div class="cell-sub" title="${esc(run.error)}">${esc(run.error.length > 60 ? run.error.slice(0, 60) + "…" : run.error)}</div>` : ""}</td>
      <td>${run.status === "completed" ? Number(run.rowCount || 0).toLocaleString() : "—"}${run.artifactBytes ? `<div class="cell-sub">${formatBytes(run.artifactBytes)}</div>` : ""}</td>
      <td>${esc(run.requestedBy || "—")}</td>
      <td>${formatDate(run.createdAt, { time: true })}</td>
      <td>${run.expiresAt ? formatDate(run.expiresAt) : "—"}</td>
      <td class="report-row-actions">
        ${run.downloadable && can("reports.run") ? `<a class="btn small secondary" href="./api/reports/runs/${encodeURIComponent(run.id)}/download" download>${icon("download")}Download</a>` : ""}
        <button class="btn small ghost" type="button" data-report-view="${esc(run.id)}">Details</button>
      </td>
    </tr>`).join("");
}

function reportHistoryPager() {
  const pages = Math.max(1, Math.ceil(reportsState.total / reportsState.limit));
  return `<div class="pagination"><span>Page ${reportsState.page} of ${pages} · ${reportsState.total} total</span><span style="display:flex;gap:5px"><button class="btn small secondary" type="button" data-report-page="prev" ${reportsState.page <= 1 ? "disabled" : ""}>Previous</button><button class="btn small secondary" type="button" data-report-page="next" ${reportsState.page >= pages ? "disabled" : ""}>Next</button></span></div>`;
}

function reportsSchedulesHTML() {
  if (!reportsState.schedules.length) {
    return `<div class="card card-pad"><div class="empty">${icon("clock")}<h3>No scheduled reports</h3><p>Schedule a report to generate a fresh artifact on a daily, weekly or monthly cadence.</p>${can("reports.run") ? `<button class="btn primary" type="button" data-report-schedule-new>${icon("plus")}Schedule a report</button>` : ""}</div></div>`;
  }
  const rows = reportsState.schedules.map((schedule) => `
    <tr>
      <td><b>${esc(schedule.reportName)}</b><div class="cell-sub">${esc(String(schedule.format || "").toUpperCase())} · created by ${esc(schedule.createdBy || "—")}</div></td>
      <td><span class="badge neutral">${esc(schedule.cadence)}</span></td>
      <td>${formatDate(schedule.nextRunAt, { time: true })}</td>
      <td>${schedule.lastRunAt ? formatDate(schedule.lastRunAt, { time: true }) : "Never"}</td>
      <td>${(schedule.recipients || []).length ? esc((schedule.recipients || []).join(", ")) : `<span class="muted">No email delivery</span>`}</td>
      <td><span class="badge ${schedule.enabled ? "active" : "neutral"}">${schedule.enabled ? "Enabled" : "Paused"}</span></td>
      <td class="report-row-actions">
        ${can("reports.run") ? `<button class="btn small ghost" type="button" data-report-schedule-edit="${esc(schedule.id)}">Edit</button>
        <button class="btn small ghost" type="button" data-report-schedule-toggle="${esc(schedule.id)}">${schedule.enabled ? "Pause" : "Resume"}</button>
        <button class="btn small ghost danger-text" type="button" data-report-schedule-delete="${esc(schedule.id)}">Delete</button>` : ""}
      </td>
    </tr>`).join("");
  return `
    <div class="toolbar report-toolbar">
      <span class="muted">Scheduled artifacts use each report's default date window unless you set filters. Email delivery attaches artifacts up to 20 MB.</span>
      <span class="spacer"></span>
      ${can("reports.run") ? `<button class="btn primary small" type="button" data-report-schedule-new>${icon("plus")}New schedule</button>` : ""}
    </div>
    <div class="table-wrap"><div class="table-scroll"><table class="data report-runs-table"><thead><tr><th>Report</th><th>Cadence</th><th>Next run</th><th>Last run</th><th>Recipients</th><th>Status</th><th></th></tr></thead><tbody>${rows}</tbody></table></div></div>`;
}

function filterReportCards() {
  const query = reportsState.query.trim().toLowerCase();
  let shown = 0;
  $$("[data-report-card]").forEach((card) => {
    const categoryMatch = reportsState.category === "all" || card.dataset.reportCategory === reportsState.category;
    const searchMatch = !query || (card.dataset.reportSearch || "").includes(query);
    const visible = categoryMatch && searchMatch;
    card.hidden = !visible;
    if (visible) shown++;
  });
  const empty = $("#reportCatalogEmpty");
  if (empty) empty.hidden = shown > 0 || !reportsState.catalog.length;
  const count = $("#reportCatalogCount");
  if (count) count.textContent = `${shown} report${shown === 1 ? "" : "s"}`;
  $$("[data-report-category-filter]").forEach((button) => button.classList.toggle("active", button.dataset.reportCategoryFilter === reportsState.category));
}

function bindReportsDelegation() {
  const root = $("#viewRoot");
  if (root.dataset.reportsBound === "1") return;
  root.dataset.reportsBound = "1";
  root.addEventListener("click", (event) => {
    if (state.view !== "reports") return;
    const tab = event.target.closest("[data-report-tab], [data-report-tab-jump]");
    if (tab) {
      reportsState.tab = tab.dataset.reportTab || tab.dataset.reportTabJump;
      paintReports();
      return;
    }
    if (event.target.closest("[data-report-refresh]")) {
      refreshReportRuns(false);
      return;
    }
    const open = event.target.closest("[data-report-open]");
    if (open) {
      openReportRunPanel(open.dataset.reportOpen);
      return;
    }
    const page = event.target.closest("[data-report-page]");
    if (page) {
      const pages = Math.max(1, Math.ceil(reportsState.total / reportsState.limit));
      const next = page.dataset.reportPage === "next" ? reportsState.page + 1 : reportsState.page - 1;
      reportsState.page = Math.min(pages, Math.max(1, next));
      refreshReportRuns(false);
      return;
    }
    if (event.target.closest("[data-report-schedule-new]")) {
      openReportScheduleModal(null);
      return;
    }
    const edit = event.target.closest("[data-report-schedule-edit]");
    if (edit) {
      const schedule = reportsState.schedules.find((item) => item.id === edit.dataset.reportScheduleEdit);
      if (schedule) openReportScheduleModal(schedule);
      return;
    }
    const toggle = event.target.closest("[data-report-schedule-toggle]");
    if (toggle) {
      toggleReportSchedule(toggle.dataset.reportScheduleToggle);
      return;
    }
    const remove = event.target.closest("[data-report-schedule-delete]");
    if (remove) {
      deleteReportSchedule(remove.dataset.reportScheduleDelete);
      return;
    }
    const category = event.target.closest("[data-report-category-filter]");
    if (category) {
      reportsState.category = category.dataset.reportCategoryFilter;
      filterReportCards();
      return;
    }
    const viewButton = event.target.closest("button[data-report-view]");
    if (viewButton) {
      openReportRunDetail(viewButton.dataset.reportView);
      return;
    }
    if (event.target.closest("a, button")) return;
    const row = event.target.closest("[data-report-view]");
    if (row) openReportRunDetail(row.dataset.reportView);
  });
  root.addEventListener("input", (event) => {
    if (state.view !== "reports" || event.target.id !== "reportSearch") return;
    reportsState.query = event.target.value || "";
    filterReportCards();
  });
  root.addEventListener("change", (event) => {
    if (state.view !== "reports") return;
    if (event.target.id === "reportHistoryReport") {
      reportsState.filterReport = event.target.value || "";
      reportsState.page = 1;
      refreshReportRuns(false);
    } else if (event.target.id === "reportHistoryStatus") {
      reportsState.filterStatus = event.target.value || "";
      reportsState.page = 1;
      refreshReportRuns(false);
    }
  });
}

async function refreshReportRuns(silent) {
  const params = new URLSearchParams({ page: String(reportsState.page), limit: String(reportsState.limit) });
  if (reportsState.filterReport) params.set("report", reportsState.filterReport);
  if (reportsState.filterStatus) params.set("status", reportsState.filterStatus);
  try {
    const data = await api("reports/runs?" + params.toString());
    reportsState.runs = data.runs || [];
    reportsState.total = Number(data.total || 0);
    if (state.view === "reports") {
      const tbody = $("#reportHistoryRows");
      if (tbody) tbody.innerHTML = reportHistoryRows();
      const pager = $("#reportHistoryPager");
      if (pager) pager.innerHTML = reportHistoryPager();
      const count = $("#reportHistoryCount");
      if (count) count.textContent = `${reportsState.total} run${reportsState.total === 1 ? "" : "s"}`;
      const tabCount = $("#reportHistoryTabCount");
      if (tabCount) tabCount.textContent = String(reportsState.total);
      const active = reportsState.runs.filter((run) => ["queued", "running"].includes(run.status)).length;
      const activeCount = $("#reportActiveCount");
      if (activeCount) {
        activeCount.innerHTML = `${icon("refresh")}<b>${active}</b> active`;
        activeCount.classList.toggle("is-live", active > 0);
      }
    }
    scheduleReportsPoll();
  } catch (error) {
    if (!silent) showError(error);
  }
}

function scheduleReportsPoll() {
  clearTimeout(reportsState.pollTimer);
  const active = reportsState.runs.some((run) => ["queued", "running"].includes(run.status));
  if (!active) return;
  reportsState.pollTimer = setTimeout(() => {
    if (state.view === "reports") refreshReportRuns(true);
  }, 2500);
}

function reportField(name, label, options = {}) {
  const { type = "text", placeholder = "", value = "", id = "", max = 1000000 } = options;
  return `<label class="field"><span>${esc(label)}</span><input ${id ? `id="${esc(id)}"` : ""} type="${esc(type)}" value="${esc(value)}" placeholder="${esc(placeholder)}" ${type === "number" ? `min="1" max="${esc(String(max))}"` : ""}${type === "datetime-local" ? ` step="1"` : ""} autocomplete="off"></label>`;
}

function openReportRunPanel(key) {
  const spec = reportSpec(key);
  if (!spec) return;
  reportsState.openSpec = key;
  const filters = new Set(spec.filters || []);
  const now = new Date();
  const from = new Date(now.getTime() - Number(spec.defaultDays || 7) * 86400000);
  const statusPlaceholder = key === "smtp_auth_clients" ? "permit, reject" : "sent, deferred, bounced";
  $("#drawerRoot").innerHTML = `
    <div class="drawer-backdrop" data-report-panel-close></div>
    <aside class="drawer report-run-drawer" role="dialog" aria-modal="true" aria-label="Run ${esc(spec.name)}">
      <div class="drawer-head">
        <div style="flex:1">
          <div class="avatar-block">
            <span class="avatar" style="background:var(--brand-soft);color:var(--brand)">${icon(reportCategoryIcon(spec.category))}</span>
            <div><h2>${esc(spec.name)}</h2><p>${esc(spec.category)} · ${spec.columns.length} columns</p></div>
          </div>
        </div>
        <button class="icon-button" type="button" data-report-panel-close aria-label="Close">${icon("x")}</button>
      </div>
      <div class="drawer-body">
        <p class="report-run-description">${esc(spec.description)}</p>
        <div class="report-run-note">${icon("shield")}<span>Filters are recorded with the artifact and the run history. Results always stay inside ${esc(state.activeTenant?.name || "this organization")}.</span></div>
        <div class="report-filter-grid">
          ${filters.has("from") ? reportField("from", "From", { type: "datetime-local", id: "reportRunFrom", value: reportLocalInput(from) }) : ""}
          ${filters.has("to") ? reportField("to", "To", { type: "datetime-local", id: "reportRunTo", value: reportLocalInput(now) }) : ""}
          ${filters.has("sender") ? reportField("sender", "Sender contains", { id: "reportRunSender", placeholder: "owner@example.com or *@example.com" }) : ""}
          ${filters.has("recipient") ? reportField("recipient", "Recipient contains", { id: "reportRunRecipient", placeholder: "person@example.com" }) : ""}
          ${filters.has("domain") ? reportField("domain", "Domain", { id: "reportRunDomain", placeholder: "example.com" }) : ""}
          ${filters.has("status") ? reportField("status", "Status or action", { id: "reportRunStatus", placeholder: statusPlaceholder }) : ""}
          ${filters.has("client") ? reportField("client", "Client address", { id: "reportRunClient", placeholder: "203.0.113.10" }) : ""}
          ${filters.has("direction") ? `<label class="field"><span>Direction</span><select id="reportRunDirection"><option value="">Any direction</option><option value="inbound">Inbound</option><option value="outbound">Outbound</option><option value="internal">Internal</option><option value="unknown">Unknown</option></select></label>` : ""}
          ${filters.has("q") ? reportField("q", "Search text", { id: "reportRunQuery", placeholder: "Subject, address or queue id" }) : ""}
          ${reportField("limit", "Maximum rows", { type: "number", id: "reportRunLimit", value: "10000", max: reportsState.maxRows })}
          <label class="field"><span>Output format</span><select id="reportRunFormat"><option value="csv">CSV</option><option value="json">JSON</option></select></label>
        </div>
        <p class="muted report-run-footnote">Reports stream to a private artifact on the server. Large limits never load the full result into browser memory.</p>
      </div>
      <div class="drawer-foot">
        <button class="btn secondary" type="button" data-report-panel-reset>Reset</button>
        <span class="spacer"></span>
        <button class="btn ghost" type="button" data-report-panel-close>Cancel</button>
        <button class="btn primary" type="button" data-report-panel-run ${can("reports.run") ? "" : "disabled"}>${icon("play")}Run report</button>
      </div>
    </aside>`;
  $$("[data-report-panel-close]").forEach((button) => button.addEventListener("click", closeReportRunPanel));
  $("[data-report-panel-reset]")?.addEventListener("click", () => openReportRunPanel(key));
  $("[data-report-panel-run]")?.addEventListener("click", submitReportRun);
  setTimeout(() => $("#reportRunFrom, #reportRunSender")?.focus(), 50);
}

function closeReportRunPanel() {
  $("#drawerRoot").innerHTML = "";
  reportsState.openSpec = "";
}

function reportFilterValues() {
  const filters = {};
  const set = (key, id) => {
    const element = $("#" + id);
    if (!element) return;
    const value = String(element.value || "").trim();
    if (value) filters[key] = value;
  };
  for (const [key, id] of [["sender", "reportRunSender"], ["recipient", "reportRunRecipient"], ["domain", "reportRunDomain"], ["status", "reportRunStatus"], ["client", "reportRunClient"], ["direction", "reportRunDirection"], ["q", "reportRunQuery"]]) set(key, id);
  const from = $("#reportRunFrom")?.value;
  const to = $("#reportRunTo")?.value;
  if (from) filters.from = new Date(from).toISOString();
  if (to) filters.to = new Date(to).toISOString();
  const limit = Number($("#reportRunLimit")?.value || 10000);
  filters.limit = Number.isFinite(limit) ? Math.max(1, Math.min(1000000, Math.floor(limit))) : 10000;
  return filters;
}

async function submitReportRun() {
  const spec = reportSpec(reportsState.openSpec);
  if (!spec) return;
  const button = $("[data-report-panel-run]");
  setBusy(button, true, "Queuing…");
  try {
    await api(`reports/${encodeURIComponent(spec.key)}/run`, {
      method: "POST",
      body: { filters: reportFilterValues(), format: $("#reportRunFormat")?.value || "csv" }
    });
    closeReportRunPanel();
    toast("Report queued. It will appear in run history when the artifact is ready.");
    reportsState.tab = "history";
    reportsState.page = 1;
    paintReports();
    await refreshReportRuns(true);
  } catch (error) {
    showError(error);
    setBusy(button, false);
  }
}

function openReportRunDetail(id) {
  const run = reportsState.runs.find((item) => item.id === id);
  if (!run) return;
  const filters = run.filters && Object.keys(run.filters).length ? JSON.stringify(run.filters, null, 2) : "{}";
  const rows = [
    ["Report", run.reportName],
    ["Status", reportStatusLabel(run.status)],
    ["Format", String(run.format || "").toUpperCase()],
    ["Rows", run.status === "completed" ? Number(run.rowCount || 0).toLocaleString() : "—"],
    ["Artifact size", run.artifactBytes ? formatBytes(run.artifactBytes) : "—"],
    ["Requested by", run.requestedBy || "—"],
    ["Created", formatDate(run.createdAt, { time: true })],
    ["Completed", run.completedAt ? formatDate(run.completedAt, { time: true }) : "—"],
    ["Expires", run.expiresAt ? formatDate(run.expiresAt, { time: true }) : "—"]
  ].map(([label, value]) => `<div class="detail-row"><span>${esc(label)}</span><b>${esc(String(value))}</b></div>`).join("");
  openModal({
    title: run.reportName || "Report run",
    subtitle: run.scheduleId ? "Scheduled report run" : "Report run details",
    wide: true,
    body: `<div class="detail-list">${rows}</div>${run.error ? `<div class="wizard-error" style="margin-top:14px">${esc(run.error)}</div>` : ""}<h3 class="report-json-title">Filters</h3><pre class="report-json">${esc(filters)}</pre>`,
    footer: `${run.downloadable && can("reports.run") ? `<a class="btn primary" href="./api/reports/runs/${encodeURIComponent(run.id)}/download" download>${icon("download")}Download ${esc(String(run.format || "csv").toUpperCase())}</a>` : ""}<button class="btn secondary" data-modal-close>Close</button>`
  });
}

function reportScheduleFilterValues(schedule) {
  const filters = schedule && schedule.filters && typeof schedule.filters === "object" ? schedule.filters : {};
  const value = (key) => filters[key] == null ? "" : String(filters[key]);
  return {
    sender: value("sender"), recipient: value("recipient"), domain: value("domain"),
    status: value("status"), client: value("client"), direction: value("direction"), q: value("q"),
    limit: Number(filters.limit || 10000)
  };
}

function reportScheduleFilterFields(spec, values) {
  const filters = new Set(spec?.filters || []);
  const field = (key, label, id, placeholder) => `<label class="field"><span>${esc(label)}</span><input id="${esc(id)}" value="${esc(values[key] || "")}" placeholder="${esc(placeholder)}" autocomplete="off"></label>`;
  return `<div class="report-filter-grid">
    ${filters.has("sender") ? field("sender", "Sender contains", "reportScheduleSender", "Any sender") : ""}
    ${filters.has("recipient") ? field("recipient", "Recipient contains", "reportScheduleRecipient", "Any recipient") : ""}
    ${filters.has("domain") ? field("domain", "Domain", "reportScheduleDomain", "Any domain") : ""}
    ${filters.has("status") ? field("status", "Status or action", "reportScheduleStatus", "Any status") : ""}
    ${filters.has("client") ? field("client", "Client address", "reportScheduleClient", "Any client address") : ""}
    ${filters.has("direction") ? `<label class="field"><span>Direction</span><select id="reportScheduleDirection"><option value="">Any direction</option><option value="inbound" ${values.direction === "inbound" ? "selected" : ""}>Inbound</option><option value="outbound" ${values.direction === "outbound" ? "selected" : ""}>Outbound</option><option value="internal" ${values.direction === "internal" ? "selected" : ""}>Internal</option><option value="unknown" ${values.direction === "unknown" ? "selected" : ""}>Unknown</option></select></label>` : ""}
    ${filters.has("q") ? field("q", "Search text", "reportScheduleQuery", "Subject, address or queue id") : ""}
  </div>`;
}

function openReportScheduleModal(schedule) {
  const editing = Boolean(schedule);
  const selectedKey = editing ? schedule.reportKey : (reportsState.catalog[0]?.key || "");
  const values = reportScheduleFilterValues(schedule);
  const reportOptions = reportsState.catalog.map((spec) => `<option value="${esc(spec.key)}" ${spec.key === selectedKey ? "selected" : ""}>${esc(spec.name)}</option>`).join("");
  openModal({
    title: editing ? "Edit scheduled report" : "Schedule a report",
    subtitle: "Scheduled reports create a fresh artifact on each cadence. Add recipients to email a copy after completion.",
    wide: true,
    body: `
      <form id="reportScheduleForm">
        <div class="field-row">
          <label class="field"><span>Report</span><select id="reportScheduleReport" ${editing ? "disabled" : ""}>${reportOptions}</select></label>
          <label class="field"><span>Cadence</span><select id="reportScheduleCadence">
            <option value="daily" ${schedule?.cadence === "daily" ? "selected" : ""}>Daily</option>
            <option value="weekly" ${(!schedule || schedule?.cadence === "weekly") ? "selected" : ""}>Weekly</option>
            <option value="monthly" ${schedule?.cadence === "monthly" ? "selected" : ""}>Monthly</option>
          </select></label>
        </div>
        <div class="field-row">
          <label class="field"><span>Format</span><select id="reportScheduleFormat"><option value="csv" ${schedule?.format !== "json" ? "selected" : ""}>CSV</option><option value="json" ${schedule?.format === "json" ? "selected" : ""}>JSON</option></select></label>
          <label class="field"><span>Maximum rows</span><input id="reportScheduleLimit" type="number" min="1" max="${esc(String(reportsState.maxRows))}" value="${esc(String(values.limit || 10000))}"></label>
        </div>
        <label class="field"><span>Email recipients (optional, comma separated)</span><input id="reportScheduleRecipients" type="text" value="${esc((schedule?.recipients || []).join(", "))}" placeholder="ops@example.com, security@example.com" autocomplete="off"></label>
        <div id="reportScheduleFilterFields">${reportScheduleFilterFields(reportSpec(selectedKey), values)}</div>
        <label class="report-check"><input id="reportScheduleEnabled" type="checkbox" ${!schedule || schedule.enabled ? "checked" : ""}><span>Enabled</span></label>
        <p class="muted" style="font-size:11px;margin:4px 0 0">The date window follows the selected report's default each time it runs. Email delivery attaches artifacts up to 20 MB.</p>
      </form>`,
    footer: `<button class="btn secondary" data-modal-close>Cancel</button><button class="btn primary" id="reportScheduleSave">${icon("check")}${editing ? "Save schedule" : "Create schedule"}</button>`
  });
  $("#reportScheduleSave")?.addEventListener("click", () => saveReportSchedule(schedule));
  $("#reportScheduleReport")?.addEventListener("change", () => {
    const spec = reportSpec($("#reportScheduleReport").value);
    if (!spec) return;
    $("#reportScheduleFilterFields").innerHTML = reportScheduleFilterFields(spec, {});
    $("#reportScheduleLimit").value = "10000";
  });
}

async function saveReportSchedule(schedule) {
  const button = $("#reportScheduleSave");
  const reportKey = schedule ? schedule.reportKey : $("#reportScheduleReport")?.value;
  if (!reportKey) {
    showError(new Error("Choose a report"));
    return;
  }
  const filters = {};
  if (schedule?.filters?.from) filters.from = schedule.filters.from;
  if (schedule?.filters?.to) filters.to = schedule.filters.to;
  const set = (key, id) => {
    const value = String($("#" + id)?.value || "").trim();
    if (value) filters[key] = value;
  };
  set("sender", "reportScheduleSender");
  set("recipient", "reportScheduleRecipient");
  set("domain", "reportScheduleDomain");
  set("status", "reportScheduleStatus");
  set("client", "reportScheduleClient");
  set("direction", "reportScheduleDirection");
  set("q", "reportScheduleQuery");
  const limit = Number($("#reportScheduleLimit")?.value || 10000);
  filters.limit = Number.isFinite(limit) ? Math.max(1, Math.min(1000000, Math.floor(limit))) : 10000;
  const recipients = String($("#reportScheduleRecipients")?.value || "").split(",").map((value) => value.trim()).filter(Boolean);
  const payload = {
    filters,
    format: $("#reportScheduleFormat")?.value || "csv",
    cadence: $("#reportScheduleCadence")?.value || "weekly",
    recipients,
    enabled: Boolean($("#reportScheduleEnabled")?.checked)
  };
  setBusy(button, true, "Saving…");
  try {
    if (schedule) {
      await api("reports/schedules/" + encodeURIComponent(schedule.id), { method: "PATCH", body: payload });
      toast("Scheduled report updated");
    } else {
      await api("reports/schedules", { method: "POST", body: { reportKey, ...payload } });
      toast("Scheduled report created");
    }
    closeModal();
    await reloadReportSchedules();
  } catch (error) {
    showError(error);
    setBusy(button, false);
  }
}

async function reloadReportSchedules() {
  try {
    const data = await api("reports/schedules");
    reportsState.schedules = data.schedules || [];
    if (state.view === "reports") paintReports();
  } catch (error) {
    showError(error);
  }
}

async function toggleReportSchedule(id) {
  const schedule = reportsState.schedules.find((item) => item.id === id);
  if (!schedule) return;
  try {
    await api("reports/schedules/" + encodeURIComponent(id), { method: "PATCH", body: { enabled: !schedule.enabled } });
    toast(schedule.enabled ? "Scheduled report paused" : "Scheduled report resumed");
    await reloadReportSchedules();
  } catch (error) {
    showError(error);
  }
}

async function deleteReportSchedule(id) {
  const schedule = reportsState.schedules.find((item) => item.id === id);
  if (!schedule) return;
  if (!(await confirmDialog("Delete scheduled report", `Stop generating ${schedule.reportName} on this schedule? Existing artifacts remain in run history.`, "Delete schedule", true))) return;
  try {
    await api("reports/schedules/" + encodeURIComponent(id), { method: "DELETE" });
    toast("Scheduled report deleted");
    await reloadReportSchedules();
  } catch (error) {
    showError(error);
  }
}
