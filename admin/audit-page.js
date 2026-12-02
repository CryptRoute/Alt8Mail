/* Audit log: server-side filters, facets, pagination and event detail. */

const auditViewState = {
  filters: { q: "", actor: "", action: "", ip: "", from: "", to: "" },
  page: 1,
  limit: 50,
  entries: [],
  actions: [],
  total: 0,
  pages: 0,
  advanced: false,
  loading: false,
  focusSearch: false
};

function auditSource() {
  return state.auditSource === "office" || state.auditSource === "users" ? state.auditSource : "admin";
}

function auditEndpoint(extension = "") {
  const source = auditSource();
  if (source === "office") return `audit/office${extension}`;
  if (source === "users") return `audit/users${extension}`;
  return `audit${extension}`;
}

function auditParams({ includePage = true } = {}) {
  const params = new URLSearchParams();
  if (includePage) {
    params.set("page", String(auditViewState.page));
    params.set("limit", String(auditViewState.limit));
  }
  Object.entries(auditViewState.filters).forEach(([key, value]) => {
    if (String(value || "").trim()) params.set(key, String(value).trim());
  });
  params.set("tzOffset", String(-new Date().getTimezoneOffset()));
  return params;
}

function auditExportHref() {
  const params = auditParams({ includePage: false });
  return "./api/" + auditEndpoint(".csv") + (params.toString() ? "?" + params.toString() : "");
}

function auditFilterCount() {
  return Object.values(auditViewState.filters).filter((value) => String(value || "").trim()).length;
}

function auditActionLabel(action) {
  return window.A8M_I18N?.t(action) || action || "—";
}

function auditFilterChips() {
  const labels = [
    ["q", "Context"], ["actor", "Actor"], ["action", "Action"], ["ip", "IP"], ["from", "From"], ["to", "To"]
  ];
  return labels.filter(([key]) => auditViewState.filters[key]).map(([key, label]) =>
    `<button class="audit-chip" type="button" data-audit-chip="${key}" title="Remove this filter">${esc(label)}: ${esc(auditViewState.filters[key])}<span aria-hidden="true">×</span></button>`
  ).join("");
}

function auditStatCard(label, value, meta, iconName) {
  return `<div class="audit-stat"><span class="audit-stat-label">${icon(iconName)}${esc(label)}</span><span class="audit-stat-value">${esc(String(value))}</span><span class="audit-stat-meta">${esc(meta)}</span></div>`;
}

function auditRowMarkup(entry, index, source) {
  const isUser = source === "users";
  const userEmail = isUser && entry.userEmail && entry.userEmail !== entry.actor ? entry.userEmail : "";
  const actorSub = isUser
    ? (userEmail || entry.location?.label || "User activity")
    : (entry.location?.label || "Recorded actor");
  return `<tr class="audit-row" data-audit-entry="${index}" tabindex="0">
    <td class="audit-time"><b>${formatDate(entry.createdAt, { time: true })}</b><small>${relativeTime(entry.createdAt)}</small></td>
    <td><div class="audit-actor"><span class="audit-avatar">${esc(initials(entry.actor || "System"))}</span><span><b>${esc(entry.actor || "System")}</b><small>${esc(actorSub)}</small></span></div></td>
    <td><span class="audit-action">${esc(auditActionLabel(entry.action))}</span></td>
    <td><span class="audit-target" title="${esc(entry.target || "")}">${esc(entry.target || "—")}</span></td>
    <td><span class="audit-detail" title="${esc(entry.detail || "")}">${esc(entry.detail || "—")}</span></td>
    <td class="audit-ip"><code>${esc(entry.ip || "—")}</code>${entry.location?.label ? `<small>${esc(entry.location.label)}</small>` : ""}</td>
  </tr>`;
}

async function renderAudit() {
  const viewRoot = $("#viewRoot");
  if (!auditViewState.loading) loading("Audit log");
  auditViewState.loading = true;
  try {
    const endpoint = auditEndpoint();
    const params = auditParams();
    const data = await api(endpoint + "?" + params.toString());
    auditViewState.entries = data.entries || [];
    auditViewState.actions = data.actions || [];
    auditViewState.total = Number(data.total || 0);
    auditViewState.pages = Number(data.pages || Math.ceil(auditViewState.total / auditViewState.limit) || 0);
    const entries = auditViewState.entries;
    const source = auditSource();
    const sourceCopy = source === "office"
      ? "Office document, sharing and AI activity"
      : source === "users"
        ? "User sign-ins, account and mailbox activity"
        : "Immutable administrative activity";
    const sourcePurpose = source === "office"
      ? "Document, sharing and AI events are recorded with actor, target, detail and source IP. Filter the trail before exporting evidence."
      : source === "users"
        ? "Sign-ins, password changes, mailbox actions and client activity for people in this organization. Filter by user, IP or action before exporting evidence."
        : "Every administrator change is recorded with actor, target, detail and source IP. Filter the trail before exporting evidence.";
    const start = auditViewState.total ? (auditViewState.page - 1) * auditViewState.limit + 1 : 0;
    const end = Math.min(auditViewState.page * auditViewState.limit, auditViewState.total);
    const actions = auditViewState.actions;
    const actionOptions = actions.map((item) => `<option value="${esc(item.action)}" ${auditViewState.filters.action === item.action ? "selected" : ""}>${esc(item.action)} (${Number(item.count || 0).toLocaleString()})</option>`).join("");
    const chips = auditFilterChips();
    viewRoot.innerHTML = `<section class="audit-hero">
      <div>
        <span class="audit-eyebrow">${icon("shield")}Governance · audit trail</span>
        <h1 class="page-title">Audit log</h1>
        <p class="page-sub">${sourceCopy} for ${esc(state.activeTenant.name)}.</p>
        <p class="page-purpose">${icon("info", "icon-sm")}<span>${sourcePurpose}</span></p>
      </div>
      <div class="head-actions"><a class="btn secondary" href="./api/audit/export?download=1" download>${icon("download")}Signed bundle</a><a class="btn secondary" href="${auditExportHref()}" download>${icon("download")}Export CSV</a></div>
    </section>
    <div class="audit-stat-grid">
      ${auditStatCard("Events matched", auditViewState.total.toLocaleString(), auditFilterCount() ? `${auditFilterCount()} active filter${auditFilterCount() === 1 ? "" : "s"}` : "Whole audit trail", "list")}
      ${auditStatCard("On this page", entries.length.toLocaleString(), `Page ${auditViewState.page || 1} of ${auditViewState.pages || 1}`, "layers")}
      ${auditStatCard("Action types", actions.length.toLocaleString(), "Distinct actions in this tenant", "sliders")}
      ${auditStatCard("Source", source === "office" ? "Office" : source === "users" ? "Users" : "Admin", source === "office" ? "Documents and sharing" : source === "users" ? "Accounts and mailboxes" : "Console and mail policy", source === "office" ? "layers" : source === "users" ? "users" : "shield")}
    </div>
    <div class="audit-panel">
      <div class="audit-panel-head">
        <div class="audit-source-tabs" role="tablist" aria-label="Audit source">
          <button class="audit-source-tab ${source === "admin" ? "is-active" : ""}" type="button" data-audit-source="admin" role="tab" aria-selected="${source === "admin"}">${icon("shield")}Administrator actions</button>
          <button class="audit-source-tab ${source === "users" ? "is-active" : ""}" type="button" data-audit-source="users" role="tab" aria-selected="${source === "users"}">${icon("users")}User activity</button>
          <button class="audit-source-tab ${source === "office" ? "is-active" : ""}" type="button" data-audit-source="office" role="tab" aria-selected="${source === "office"}">${icon("layers")}Office activity</button>
        </div>
        <div class="audit-panel-actions"><button class="btn secondary small" type="button" data-audit-advanced aria-expanded="${auditViewState.advanced}">${icon("search")}${auditViewState.advanced ? "Hide filters" : "Advanced filters"}${auditFilterCount() ? ` · ${auditFilterCount()}` : ""}</button></div>
      </div>
      <div class="audit-quick-filter">
        <div class="audit-search">${icon("search")}<input id="auditSearch" type="search" placeholder="Search actor, target, detail, IP or metadata…" value="${esc(auditViewState.filters.q)}" aria-label="Search audit events"></div>
        <button class="btn secondary" type="button" data-audit-advanced-toggle>${icon("sliders")}Filters</button>
        <span class="audit-result-count"><b>${auditViewState.total.toLocaleString()}</b> event${auditViewState.total === 1 ? "" : "s"}</span>
      </div>
      <div class="audit-advanced" ${auditViewState.advanced ? "" : "hidden"}>
        <div class="audit-filter-grid">
          <label class="field"><span>From date</span><input id="auditFrom" type="date" value="${esc(auditViewState.filters.from)}"></label>
          <label class="field"><span>To date</span><input id="auditTo" type="date" value="${esc(auditViewState.filters.to)}"></label>
          <label class="field"><span>Actor</span><input id="auditActor" placeholder="owner@company.com" value="${esc(auditViewState.filters.actor)}"></label>
          <label class="field"><span>Action</span><select id="auditAction"><option value="">All actions</option>${actionOptions}</select></label>
          <label class="field"><span>Source IP</span><input id="auditIp" placeholder="203.0.113.10" value="${esc(auditViewState.filters.ip)}"></label>
          <label class="field"><span>Extra context</span><input id="auditContext" placeholder="target, detail or metadata" value="${esc(auditViewState.filters.q)}"></label>
        </div>
        <div class="audit-filter-actions"><button class="btn ghost" type="button" data-audit-clear>Clear all</button><button class="btn primary" type="button" data-audit-apply>${icon("check")}Apply filters</button></div>
      </div>
      ${chips ? `<div class="audit-chips">${chips}<button class="audit-chip audit-chip-clear" type="button" data-audit-clear>Clear all</button></div>` : ""}
      <div class="audit-table-wrap">
        <div class="table-scroll"><table class="data audit-table audit-table-pro"><thead><tr><th>Time</th><th>${source === "users" ? "User / actor" : "Actor"}</th><th>Action</th><th>Target</th><th>Detail</th><th>IP / location</th></tr></thead><tbody>${entries.map((entry, index) => auditRowMarkup(entry, index, source)).join("") || `<tr><td colspan="6"><div class="empty">${icon("search")}<h3>No events match these filters</h3><p>Clear a filter or widen the date range to see more of the audit trail.</p><button class="btn secondary small" type="button" data-audit-clear>Clear filters</button></div></td></tr>`}</tbody></table></div>
      </div>
      <div class="audit-pager">
        <span>${auditViewState.total ? `Showing <b>${start}–${end}</b> of <b>${auditViewState.total.toLocaleString()}</b>` : "No matching events"}</span>
        <span class="audit-pager-controls">
          <label>Rows <select id="auditPageSize">${[25, 50, 100].map((value) => `<option value="${value}" ${auditViewState.limit === value ? "selected" : ""}>${value}</option>`).join("")}</select></label>
          <button class="btn secondary small" type="button" data-audit-page="prev" ${auditViewState.page <= 1 ? "disabled" : ""}>${icon("chevron-left")}Previous</button>
          <span class="audit-page-number">Page ${auditViewState.page || 1} of ${auditViewState.pages || 1}</span>
          <button class="btn secondary small" type="button" data-audit-page="next" ${auditViewState.page >= auditViewState.pages ? "disabled" : ""}>Next${icon("chevron-right")}</button>
        </span>
      </div>
    </div>`;
    bindAuditPage();
  } catch (error) {
    viewError(error);
  } finally {
    auditViewState.loading = false;
  }
}

function bindAuditPage() {
  $$("[data-audit-source]").forEach((button) => button.addEventListener("click", () => {
    if (state.auditSource === button.dataset.auditSource) return;
    state.auditSource = button.dataset.auditSource;
    auditViewState.page = 1;
    auditViewState.filters.action = "";
    renderAudit();
  }));
  const setAdvanced = (open) => {
    auditViewState.advanced = open;
    renderAudit();
  };
  $$("[data-audit-advanced], [data-audit-advanced-toggle]").forEach((button) => button.addEventListener("click", () => setAdvanced(!auditViewState.advanced)));
  let searchTimer;
  if (auditViewState.focusSearch) {
    auditViewState.focusSearch = false;
    const search = $("#auditSearch");
    if (search) {
      search.focus();
      search.setSelectionRange(search.value.length, search.value.length);
    }
  }
  $("#auditSearch")?.addEventListener("input", (event) => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      auditViewState.filters.q = event.target.value.trim();
      auditViewState.page = 1;
      auditViewState.focusSearch = true;
      renderAudit();
    }, 300);
  });
  $("[data-audit-apply]")?.addEventListener("click", () => {
    auditViewState.filters = {
      q: $("#auditContext")?.value.trim() || $("#auditSearch")?.value.trim() || "",
      actor: $("#auditActor")?.value.trim() || "",
      action: $("#auditAction")?.value || "",
      ip: $("#auditIp")?.value.trim() || "",
      from: $("#auditFrom")?.value || "",
      to: $("#auditTo")?.value || ""
    };
    auditViewState.page = 1;
    renderAudit();
  });
  $$("[data-audit-clear]").forEach((button) => button.addEventListener("click", () => {
    auditViewState.filters = { q: "", actor: "", action: "", ip: "", from: "", to: "" };
    auditViewState.page = 1;
    renderAudit();
  }));
  $$("[data-audit-chip]").forEach((button) => button.addEventListener("click", () => {
    auditViewState.filters[button.dataset.auditChip] = "";
    auditViewState.page = 1;
    renderAudit();
  }));
  $("#auditPageSize")?.addEventListener("change", (event) => {
    auditViewState.limit = Number(event.target.value) || 50;
    auditViewState.page = 1;
    renderAudit();
  });
  $$("[data-audit-page]").forEach((button) => button.addEventListener("click", () => {
    auditViewState.page += button.dataset.auditPage === "next" ? 1 : -1;
    renderAudit();
  }));
  $$("[data-audit-entry]").forEach((row) => {
    const open = () => {
      const entry = auditViewState.entries[Number(row.dataset.auditEntry)];
      if (entry) openAuditEvent(entry, auditSource());
    };
    row.addEventListener("click", open);
    row.addEventListener("keydown", (event) => { if (event.key === "Enter" || event.key === " ") { event.preventDefault(); open(); } });
  });
}

function openAuditEvent(entry, source = "admin") {
  const metadata = entry.metadata ? JSON.stringify(entry.metadata, null, 2) : "";
  const userRow = entry.userEmail ? `<div><span>User email</span><b>${esc(entry.userEmail)}</b></div>` : "";
  openModal({
    title: source === "users" ? "User activity event" : "Audit event",
    subtitle: `${auditActionLabel(entry.action)} · ${formatDate(entry.createdAt, { time: true })}`,
    iconName: "shield",
    wide: true,
    body: `<div class="audit-detail-grid">
      <div><span>Actor</span><b>${esc(entry.actor || "System")}</b></div>
      <div><span>Action</span><b><code>${esc(entry.action || "—")}</code></b></div>
      <div><span>Target</span><b>${esc(entry.target || "—")}</b></div>
      <div><span>Time</span><b>${formatDate(entry.createdAt, { time: true })}</b></div>
      <div><span>Source IP</span><b><code>${esc(entry.ip || "—")}</code></b></div>
      <div><span>Location</span><b>${esc(entry.location?.label || "Not resolved")}</b></div>
      ${userRow}
    </div>
    <div class="audit-detail-section"><h3>What happened</h3><p>${esc(entry.detail || "No additional detail was recorded.")}</p></div>
    <div class="audit-detail-section"><h3>Client</h3><p class="mono" style="font-size:10px;overflow-wrap:anywhere">${esc(entry.userAgent || "No user agent recorded")}</p></div>
    ${metadata ? `<div class="audit-detail-section"><h3>Recorded context</h3><pre>${esc(metadata)}</pre></div>` : ""}`,
    footer: `<button class="btn secondary" data-modal-close>Close</button>`
  });
}
