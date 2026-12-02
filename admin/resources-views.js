/* Resources 1.0: admin-managed rooms and equipment with booking policy. */

const RESOURCE_DEFAULT_POLICY = { allowRecurring: true, bookingWindowDays: 0, maxDurationMinutes: 0, bufferMinutes: 0, conflictBehavior: "reject" };

const resourceState = {
  resources: [], total: 0, page: 1, limit: 50,
  filter: { q: "", type: "", status: "active" },
  selected: new Set(),
  detail: null,
  wizard: null,
  users: [],
  domains: []
};

function resourceLabel(kind) {
  return { room: "Room", equipment: "Equipment", other: "Other" }[kind] || "Resource";
}

function resourceIcon(kind) {
  return kind === "room" ? "building" : kind === "equipment" ? "grid" : "list";
}

function resourcePolicy(policy) {
  return { ...RESOURCE_DEFAULT_POLICY, ...(policy || {}) };
}

function resourcePolicySummary(policy) {
  const value = resourcePolicy(policy);
  const parts = [];
  parts.push(value.bookingWindowDays > 0 ? `${value.bookingWindowDays} day booking window` : "No booking window limit");
  parts.push(value.maxDurationMinutes > 0 ? `max ${value.maxDurationMinutes} min` : "no duration limit");
  parts.push(value.allowRecurring ? "recurring allowed" : "recurring blocked");
  if (value.bufferMinutes > 0) parts.push(`${value.bufferMinutes} min buffer`);
  return parts.join(" · ");
}

function resourceQuery() {
  const params = new URLSearchParams();
  if (resourceState.filter.q) params.set("q", resourceState.filter.q);
  if (resourceState.filter.type) params.set("type", resourceState.filter.type);
  if (resourceState.filter.status) params.set("status", resourceState.filter.status);
  params.set("page", String(resourceState.page));
  params.set("limit", String(resourceState.limit));
  return params.toString();
}

async function loadResourceList() {
  const data = await api("resources?" + resourceQuery());
  resourceState.resources = Array.isArray(data.resources) ? data.resources : [];
  resourceState.total = Number(data.total || 0);
  const pages = Math.max(1, Math.ceil(resourceState.total / resourceState.limit));
  if (resourceState.page > pages) resourceState.page = pages;
}

async function renderResources() {
  const token = state.renderToken;
  loading("Resources");
  try {
    await loadResourceList();
    if (token !== state.renderToken) return;
    paintResourceView();
  } catch (error) { if (token === state.renderToken) viewError(error); }
}

function paintResourceView() {
  if (state.view !== "resources") return;
  const total = Number(resourceState.total || 0);
  $("#viewRoot").innerHTML = `
    <header class="page-head"><div>
      <h1 class="page-title">Resources</h1>
      <p class="page-sub"><b id="resourceSubCount">${total.toLocaleString()}</b> <span id="resourceSubLabel">resource${total === 1 ? "" : "s"}</span> <span class="sep">·</span> <span id="resourceSubScope">${resourceState.filter.status === "archived" ? "Archived" : resourceState.filter.status === "" ? "All statuses" : "Active"}</span></p>
    </div>${can("resources.manage") ? `<div class="head-actions"><button class="btn primary" type="button" data-resource-new="room">${icon("plus")}Add resource</button></div>` : ""}</header>
    <div class="view-tabs" role="tablist" aria-label="Resource types">
      ${[["", "All resources"], ["room", "Rooms"], ["equipment", "Equipment"], ["other", "Other"]].map(([value, label]) => `<button class="tab" role="tab" type="button" aria-selected="${resourceState.filter.type === value}" data-resource-type="${value}">${label}</button>`).join("")}
    </div>
    <div class="toolbar" id="resourceToolbar">
      <div class="toolbar-search">${icon("search")}<input class="input" id="resourceSearch" type="search" placeholder="Search name, location or owner" aria-label="Search resources" value="${esc(resourceState.filter.q)}"></div>
      <select class="select" id="resourceStatusFilter" aria-label="Filter by status">
        <option value="active" ${resourceState.filter.status === "active" ? "selected" : ""}>Active</option>
        <option value="archived" ${resourceState.filter.status === "archived" ? "selected" : ""}>Archived</option>
        <option value="" ${resourceState.filter.status === "" ? "selected" : ""}>All statuses</option>
      </select>
      <span class="toolbar-spacer"></span>
      <span class="toolbar-count" id="resourceCount"></span>
      <button class="btn secondary" type="button" id="resourceRefresh">${icon("refresh")}Refresh</button>
      <a class="btn secondary" id="resourceExport" href="./api/resources/export.csv?${esc(resourceQuery())}">${icon("download")}Export</a>
    </div>
    <div class="table-wrap">
      <table class="table" aria-label="Resources">
        <thead><tr><th class="check-cell"><input id="resourceSelectAll" type="checkbox" aria-label="Select all resources"></th><th>Resource</th><th>Type</th><th>Location</th><th class="num">Capacity</th><th>Approval</th><th>Status</th><th>Utilization (30 days)</th><th>Owner</th></tr></thead>
        <tbody id="resourceRows"></tbody>
      </table>
    </div>
    <div class="table-foot"><span id="resourceFootCount"></span><span class="pagination" id="resourcePagination"></span></div>`;
  $("#resourceSearch")?.addEventListener("input", (event) => {
    resourceState.filter.q = event.target.value;
    resourceState.page = 1;
    clearTimeout(resourceState.searchTimer);
    resourceState.searchTimer = setTimeout(() => refreshResourceRows(), 240);
  });
  $("#resourceStatusFilter")?.addEventListener("change", (event) => {
    resourceState.filter.status = event.target.value;
    resourceState.page = 1;
    refreshResourceRows();
  });
  $$("[data-resource-type]").forEach((button) => button.addEventListener("click", () => {
    resourceState.filter.type = button.dataset.resourceType;
    resourceState.page = 1;
    syncResourceTabs();
    refreshResourceRows();
  }));
  $("#resourceRefresh")?.addEventListener("click", async () => {
    try { await loadResourceList(); renderResourceRows(); } catch (error) { showError(error); }
  });
  $$("[data-resource-new]").forEach((button) => button.addEventListener("click", () => openResourceWizard(null, button.dataset.resourceNew)));
  renderResourceRows();
}

function syncResourceTabs() {
  $$("[data-resource-type]").forEach((tab) => tab.setAttribute("aria-selected", String(tab.dataset.resourceType === (resourceState.filter.type || ""))));
}

async function refreshResourceRows() {
  try {
    await loadResourceList();
    const exportLink = $("#resourceExport");
    if (exportLink) exportLink.href = "./api/resources/export.csv?" + resourceQuery();
    renderResourceRows();
  } catch (error) { showError(error); }
}

function resourceRowsEmptyMarkup() {
  if ((resourceState.filter.q || resourceState.filter.type || resourceState.filter.status !== "active") && resourceState.total === 0) {
    return `<tr><td colspan="9"><div class="empty">${icon("search")}<h3>No resources match these filters</h3><p>Clear the search or filters to see the rest of the resources.</p><button class="btn secondary" type="button" data-resource-clear>${icon("refresh")}Clear filters</button></div></td></tr>`;
  }
  return `<tr><td colspan="9"><div class="empty">${icon("building")}<h3>No resources available to show</h3><p>Add a room or equipment resource so people can book it from their calendar.</p>
    ${can("resources.manage") ? `<button class="btn primary" type="button" data-resource-empty-new="room">${icon("plus")}Add resource</button>` : ""}
  </div></td></tr>`;
}

function resourceRowMarkup(resource) {
  const usage = resource.utilization || {};
  const percent = Math.max(0, Math.min(100, Number(usage.percent || 0)));
  return `<tr class="is-clickable" tabindex="0" data-resource-row="${esc(resource.id)}">
    <td class="check-cell"><input type="checkbox" data-resource-select="${esc(resource.id)}" ${resourceState.selected.has(resource.id) ? "checked" : ""} aria-label="Select ${esc(resource.name)}"></td>
    <td data-i18n-ignore><div class="resource-name"><span class="entity-icon">${icon(resourceIcon(resource.kind))}</span><div><b>${esc(resource.name)}</b><small>${esc(resource.email)}</small></div></div></td>
    <td>${esc(resourceLabel(resource.kind))}</td>
    <td data-i18n-ignore>${esc(resource.location || "—")}</td>
    <td>${resource.kind === "room" && Number(resource.capacity) ? `${Number(resource.capacity)} seats` : "—"}</td>
    <td>${resource.requiresApproval ? `<span class="badge neutral">Approval</span> <small class="cell-sub">${esc(resource.approverEmail || "Unassigned")}</small>` : `<span class="badge active">Auto-accept</span>`}</td>
    <td>${badge(resource.status)}</td>
    <td><div class="resource-util"><div class="resource-util-track"><span style="width:${percent}%"></span></div><b>${percent}%</b></div><small class="cell-sub">${Number(usage.bookings || 0)} booking${Number(usage.bookings || 0) === 1 ? "" : "s"} · ${Number(usage.bookedMinutes || 0)} min</small></td>
    <td${resource.ownerName ? " data-i18n-ignore" : ""}>${esc(resource.ownerName || (resource.managedByTenant ? "Organization" : "—"))}</td>
  </tr>`;
}

function renderResourceRows() {
  const body = $("#resourceRows");
  if (!body) return;
  const resources = resourceState.resources || [];
  body.innerHTML = resources.length ? resources.map(resourceRowMarkup).join("") : resourceRowsEmptyMarkup();
  const pages = Math.max(1, Math.ceil(resourceState.total / resourceState.limit));
  const count = $("#resourceCount");
  if (count) count.innerHTML = `<b>${resourceState.total.toLocaleString()}</b> <span>resource${resourceState.total === 1 ? "" : "s"}</span>`;
  const foot = $("#resourceFootCount");
  if (foot) foot.textContent = resourceState.total ? `Page ${resourceState.page} of ${pages} · ${resourceState.total.toLocaleString()} total` : "No resources in this view";
  const subCount = $("#resourceSubCount");
  if (subCount) {
    subCount.textContent = resourceState.total.toLocaleString();
    const subLabel = $("#resourceSubLabel");
    if (subLabel) subLabel.textContent = `resource${resourceState.total === 1 ? "" : "s"}`;
    const subScope = $("#resourceSubScope");
    if (subScope) subScope.textContent = resourceState.filter.status === "archived" ? "Archived" : resourceState.filter.status === "" ? "All statuses" : "Active";
  }
  syncResourceTabs();
  $$("[data-resource-row]").forEach((row) => {
    const open = () => openResourceDetail(row.dataset.resourceRow);
    row.addEventListener("click", (event) => {
      if (event.target.closest("input, button, a, select, textarea")) return;
      open();
    });
    row.addEventListener("keydown", (event) => {
      if (event.key !== "Enter" && event.key !== " ") return;
      if (event.target.closest("input, button, a, select, textarea")) return;
      event.preventDefault();
      open();
    });
  });
  $$("[data-resource-select]").forEach((input) => input.addEventListener("change", () => {
    if (input.checked) resourceState.selected.add(input.dataset.resourceSelect);
    else resourceState.selected.delete(input.dataset.resourceSelect);
    updateResourceBulkBar();
    const all = $("#resourceSelectAll");
    if (all) all.checked = resources.length > 0 && resources.every((resource) => resourceState.selected.has(resource.id));
  }));
  const selectAll = $("#resourceSelectAll");
  if (selectAll) {
    selectAll.checked = resources.length > 0 && resources.every((resource) => resourceState.selected.has(resource.id));
    selectAll.onchange = () => {
      if (selectAll.checked) resources.forEach((resource) => resourceState.selected.add(resource.id));
      else resources.forEach((resource) => resourceState.selected.delete(resource.id));
      renderResourceRows();
    };
  }
  $("[data-resource-empty-new]")?.addEventListener("click", (event) => openResourceWizard(null, event.currentTarget.dataset.resourceEmptyNew || "room"));
  $$("[data-resource-clear]").forEach((button) => button.addEventListener("click", () => {
    resourceState.filter = { q: "", type: "", status: "active" };
    resourceState.page = 1;
    renderResources();
  }));
  renderResourcePagination();
  updateResourceBulkBar();
}

function renderResourcePagination() {
  const holder = $("#resourcePagination");
  if (!holder) return;
  const pages = Math.max(1, Math.ceil(resourceState.total / resourceState.limit));
  holder.innerHTML = resourceState.total ? `<button class="pager-btn" type="button" data-resource-page="${resourceState.page - 1}" ${resourceState.page <= 1 ? "disabled" : ""} aria-label="Previous page">‹</button><button class="pager-btn" type="button" aria-current="page">${resourceState.page}</button><button class="pager-btn" type="button" data-resource-page="${resourceState.page + 1}" ${resourceState.page >= pages ? "disabled" : ""} aria-label="Next page">›</button>` : "";
  $$("[data-resource-page]").forEach((button) => button.addEventListener("click", async () => {
    const page = Number(button.dataset.resourcePage);
    if (!page || page === resourceState.page) return;
    resourceState.page = page;
    await refreshResourceRows();
  }));
}

function updateResourceBulkBar() {
  let bar = $("#resourceBulkBar");
  if (!bar) {
    bar = document.createElement("div");
    bar.id = "resourceBulkBar";
    bar.className = "bulkbar";
    $("#resourceToolbar")?.after(bar);
  }
  const count = resourceState.selected.size;
  bar.hidden = count === 0;
  bar.innerHTML = count ? `<strong>${count} selected</strong><span class="bulk-actions"><button type="button" data-resource-bulk="restore">Restore</button><button type="button" data-resource-bulk="archive">Archive</button></span><button class="bulk-clear" type="button" data-resource-clear-selection>Clear</button>` : "";
  $$("[data-resource-bulk]").forEach((button) => button.addEventListener("click", () => resourceBulkAction(button.dataset.resourceBulk)));
  $("[data-resource-clear-selection]")?.addEventListener("click", () => { resourceState.selected.clear(); renderResourceRows(); });
}

async function resourceBulkAction(action) {
  if (!resourceState.selected.size) return;
  const verb = action === "archive" ? "archive" : "restore";
  if (!(await confirmDialog(`${action === "archive" ? "Archive" : "Restore"} resources`, `${resourceState.selected.size} selected resource${resourceState.selected.size === 1 ? "" : "s"} will be ${action === "archive" ? "removed from the calendar picker" : "returned to the calendar picker"}.`, `${action === "archive" ? "Archive" : "Restore"} selected`, action === "archive"))) return;
  try {
    const data = await api("resources/bulk", { method: "POST", body: { action, ids: Array.from(resourceState.selected) } });
    toast(`${data.affected} resource${data.affected === 1 ? "" : "s"} ${verb}d`);
    resourceState.selected.clear();
    await renderResources();
  } catch (error) { showError(error); }
}

async function openResourceDetail(id) {
  try {
    const data = await api("resources/" + encodeURIComponent(id));
    resourceState.detail = data.resource;
    renderResourceDetail(data.resource);
  } catch (error) { showError(error); }
}

function resourcePolicyRows(policy) {
  const value = resourcePolicy(policy);
  return `<div class="detail-row"><span>Booking window</span><b>${value.bookingWindowDays > 0 ? `${value.bookingWindowDays} days ahead` : "No limit"}</b></div>
    <div class="detail-row"><span>Maximum duration</span><b>${value.maxDurationMinutes > 0 ? `${value.maxDurationMinutes} minutes` : "No limit"}</b></div>
    <div class="detail-row"><span>Recurring bookings</span><b>${value.allowRecurring ? "Allowed" : "Blocked"}</b></div>
    <div class="detail-row"><span>Buffer between bookings</span><b>${value.bufferMinutes > 0 ? `${value.bufferMinutes} minutes` : "None"}</b></div>
    <div class="detail-row"><span>Conflicts</span><b>${value.conflictBehavior === "allow" ? "Allowed (double booking)" : "Rejected"}</b></div>`;
}

function renderResourceDetail(resource) {
  const manage = can("resources.manage");
  const usage = resource.utilization || {};
  const percent = Math.max(0, Math.min(100, Number(usage.percent || 0)));
  const delegates = resource.delegates || [];
  const upcoming = resource.upcomingBookings || [];
  const recent = resource.recentBookings || [];
  $("#drawerRoot").innerHTML = `<div class="drawer-backdrop" data-resource-drawer-close></div><aside class="drawer" role="dialog" aria-modal="true">
    <div class="drawer-head"><div style="flex:1"><div class="avatar-block"><span class="avatar" style="background:var(--brand-soft);color:var(--brand)">${icon(resourceIcon(resource.kind))}</span><div><h2>${esc(resource.name)}</h2><p>${esc(resource.email)} · ${esc(resourceLabel(resource.kind))}</p></div></div>${badge(resource.status)}</div><button class="icon-button" data-resource-drawer-close aria-label="Close">${icon("x")}</button></div>
    <div class="drawer-body">
      <div class="detail-list">
        <div class="detail-row"><span>Description</span><b>${esc(resource.description || "—")}</b></div>
        <div class="detail-row"><span>Location</span><b>${esc(resource.location || "—")}</b></div>
        ${resource.kind === "room" ? `<div class="detail-row"><span>Capacity</span><b>${Number(resource.capacity) || "Not set"}</b></div>` : ""}
        <div class="detail-row"><span>Approval</span><b>${resource.requiresApproval ? `Required${resource.approverEmail ? ` · ${esc(resource.approverEmail)}` : ""}` : "Auto-accept"}</b></div>
        <div class="detail-row"><span>Owner</span><b>${esc(resource.ownerName || (resource.managedByTenant ? "Organization" : "—"))}${resource.managedByTenant ? ` <small class="muted">Organization-managed</small>` : ""}</b></div>
        <div class="detail-row"><span>Created</span><b>${esc(formatDate(resource.createdAt))}</b></div>
        <div class="detail-row"><span>Last booked</span><b>${esc(resource.lastBookedAt ? formatDate(resource.lastBookedAt, { time: true }) : "—")}</b></div>
      </div>
      <div class="mini-section"><h3>Utilization · ${adminResourceWindowLabel(usage)}</h3>
        <div class="resource-util resource-util-large"><div class="resource-util-track"><span style="width:${percent}%"></span></div><b>${percent}%</b></div>
        <div class="detail-list" style="margin-top:8px"><div class="detail-row"><span>Accepted bookings</span><b>${Number(usage.bookings || 0)}</b></div><div class="detail-row"><span>Booked time</span><b>${Number(usage.bookedMinutes || 0)} minutes</b></div></div>
      </div>
      <div class="mini-section"><h3>Booking policy</h3><div class="detail-list">${resourcePolicyRows(resource.bookingPolicy)}</div></div>
      <div class="mini-section"><h3>Delegates</h3>
        ${delegates.length ? delegates.map((delegate) => `<div class="detail-row"><span><b>${esc(delegate.name || delegate.email)}</b><small class="muted" style="display:block">${esc(delegate.email)}</small></span><b>${manage ? `<button class="icon-button" data-resource-delegate-remove="${esc(delegate.id)}" aria-label="Remove ${esc(delegate.name || delegate.email)}">${icon("x")}</button>` : ""}</b></div>`).join("") : `<div class="empty-mini">No delegates. ${resource.requiresApproval ? "The approver handles requests alone." : ""}</div>`}
        ${manage ? `<form id="resourceDelegateForm" class="inline-form" style="margin-top:12px"><label class="field"><span>Add delegate by email</span><input id="resourceDelegateEmail" type="email" list="resourceUserOptions" placeholder="colleague@company.com"></label><button class="btn secondary" type="submit">${icon("plus")}Add</button></form><datalist id="resourceUserOptions">${resourceState.users.map((user) => `<option value="${esc(user.email)}">${esc(user.name)}</option>`).join("")}</datalist>` : ""}
      </div>
      <div class="mini-section"><h3>Upcoming bookings</h3>${upcoming.length ? `<div class="resource-booking-list">${upcoming.map((booking) => `<div class="resource-booking"><div><b>${esc(booking.title || "Untitled event")}</b><small>${esc(formatDate(booking.startsAt, { time: true }))} – ${esc(formatDate(booking.endsAt, { time: true }))} · ${esc(booking.organizerName || booking.organizerEmail || "Organizer")}</small></div>${badge(booking.status)}</div>`).join("")}</div>` : `<div class="empty-mini">No upcoming bookings.</div>`}</div>
      <div class="mini-section"><h3>Recent activity</h3>${recent.length ? `<div class="resource-booking-list">${recent.map((event) => `<div class="resource-booking"><div><b>${esc(event.status)}</b><small>${esc(formatDate(event.createdAt, { time: true }))}${event.actorName ? ` · ${esc(event.actorName)}` : ""}${event.eventId ? ` · ${esc(event.eventId)}` : ""}</small></div></div>`).join("")}</div>` : `<div class="empty-mini">No booking activity yet.</div>`}</div>
    </div>
    <div class="drawer-foot">
      ${manage ? `<button class="btn secondary" type="button" data-resource-edit>${icon("sliders")}Edit resource</button>` : ""}
      ${manage ? (resource.status === "active" ? `<button class="btn danger" type="button" data-resource-archive>${icon("trash")}Archive</button>` : `<button class="btn primary" type="button" data-resource-restore>${icon("refresh")}Restore</button>`) : ""}
    </div>
  </aside>`;
  $$("[data-resource-drawer-close]").forEach((button) => button.addEventListener("click", closeResourceDrawer));
  $("[data-resource-edit]")?.addEventListener("click", () => openResourceWizard(resource));
  $("[data-resource-archive]")?.addEventListener("click", () => archiveResource(resource));
  $("[data-resource-restore]")?.addEventListener("click", () => restoreResource(resource));
  $("#resourceDelegateForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const email = String($("#resourceDelegateEmail")?.value || "").trim();
    if (!email) return;
    const button = event.target.querySelector("button");
    setBusy(button, true, "Adding…");
    try {
      await api("resources/" + encodeURIComponent(resource.id) + "/delegates", { method: "POST", body: { email } });
      toast("Delegate added");
      await openResourceDetail(resource.id);
    } catch (error) { showError(error); setBusy(button, false); }
  });
  $$("[data-resource-delegate-remove]").forEach((button) => button.addEventListener("click", async () => {
    try {
      await api("resources/" + encodeURIComponent(resource.id) + "/delegates/" + encodeURIComponent(button.dataset.resourceDelegateRemove), { method: "DELETE" });
      toast("Delegate removed");
      await openResourceDetail(resource.id);
    } catch (error) { showError(error); }
  }));
  if (!resourceState.users.length) {
    api("users?limit=200").then((data) => {
      resourceState.users = data.users || [];
      const list = $("#resourceUserOptions");
      if (list) list.innerHTML = resourceState.users.map((user) => `<option value="${esc(user.email)}">${esc(user.name)}</option>`).join("");
    }).catch(() => {});
  }
}

function adminResourceWindowLabel(usage) {
  return `${Number(usage.windowDays || 30)} days`;
}

function closeResourceDrawer() {
  $("#drawerRoot").innerHTML = "";
  resourceState.detail = null;
}

async function archiveResource(resource) {
  if (!(await confirmDialog("Archive resource", `${resource.name} will be removed from the calendar picker. Historical bookings stay intact.`, "Archive resource", true))) return;
  try {
    await api("resources/" + encodeURIComponent(resource.id), { method: "DELETE" });
    resourceState.selected.delete(resource.id);
    toast("Resource archived");
    closeResourceDrawer();
    await renderResources();
  } catch (error) { showError(error); }
}

async function restoreResource(resource) {
  try {
    await api("resources/" + encodeURIComponent(resource.id), { method: "PATCH", body: { status: "active" } });
    resourceState.selected.delete(resource.id);
    toast("Resource restored");
    closeResourceDrawer();
    await renderResources();
  } catch (error) { showError(error); }
}

/* ---------- Resource wizard ---------- */

function resourceWizardSteps() {
  return ["Type", "Basics", "Booking policy", "Review"];
}

function resourceWizardDefaults(kind = "room") {
  return {
    step: 0, editing: null, error: "", kind,
    name: "", emailLocal: "", emailDomain: "", description: "", location: "", capacity: 0,
    approvalMode: "auto", approver: "", delegates: "",
    policy: { ...RESOURCE_DEFAULT_POLICY }
  };
}

async function openResourceWizard(resource = null, presetKind = "room") {
  if (resource) closeResourceDrawer();
  try {
    const [users, domains] = await Promise.all([
      api("users?limit=200").then((data) => data.users || []).catch(() => resourceState.users || []),
      api("domains").then((data) => data.domains || []).catch(() => resourceState.domains || [])
    ]);
    resourceState.users = users;
    resourceState.domains = domains;
  } catch { /* The server validates approver and domain choices. */ }
  if (resource) {
    const at = String(resource.email || "").lastIndexOf("@");
    const domain = at > 0 ? resource.email.slice(at + 1) : "";
    if (domain && !resourceState.domains.some((item) => item.domain === domain)) {
      resourceState.domains = [...resourceState.domains, { domain, status: "manual" }];
    }
    const policy = resourcePolicy(resource.bookingPolicy);
    resourceState.wizard = {
      ...resourceWizardDefaults(resource.kind),
      editing: resource,
      name: resource.name || "",
      emailLocal: at > 0 ? resource.email.slice(0, at) : resource.email || "",
      emailDomain: domain,
      description: resource.description || "",
      location: resource.location || "",
      capacity: Number(resource.capacity || 0),
      approvalMode: resource.requiresApproval ? "approval" : "auto",
      approver: resource.approverEmail || resource.approverName || "",
      delegates: (resource.delegates || []).map((delegate) => delegate.email).join(", "),
      policy
    };
  } else {
    const wizard = resourceWizardDefaults(presetKind);
    const domain = (resourceState.domains || []).find((item) => ["verified", "manual"].includes(item.status));
    wizard.emailDomain = domain?.domain || "";
    resourceState.wizard = wizard;
  }
  showResourceWizardModal();
}

function showResourceWizardModal() {
  const editing = resourceState.wizard?.editing;
  openModal({
    title: editing ? "Edit resource" : "Add a resource",
    subtitle: editing ? "Update booking rules and availability for this resource." : "Create a room or equipment resource for the organization calendar.",
    wide: true,
    body: `<div id="resourceWizardPanel"></div>`,
    footer: `<div id="resourceWizardFoot"></div>`
  });
  renderResourceWizard();
}

function renderResourceWizard() {
  const wizard = resourceState.wizard;
  const panel = $("#resourceWizardPanel");
  const foot = $("#resourceWizardFoot");
  if (!wizard || !panel || !foot) return;
  const steps = resourceWizardSteps();
  panel.innerHTML = `<div class="wizard-layout"><div class="wizard-steps">${steps.map((label, index) => `<div class="wizard-step ${index === wizard.step ? "current" : index < wizard.step ? "done" : ""}"><span class="wizard-dot">${index < wizard.step ? "✓" : index + 1}</span>${label}</div>`).join("")}</div><div>${resourceWizardStepPanel()}${wizard.error ? `<div class="wizard-error">${esc(wizard.error)}</div>` : ""}</div></div>`;
  foot.innerHTML = `<button class="btn secondary" type="button" data-resource-wizard-back ${wizard.step === 0 ? "hidden" : ""}>Back</button><span class="spacer"></span><button class="btn ghost" type="button" data-modal-close>Cancel</button><button class="btn primary" type="button" data-resource-wizard-next>${wizard.step === steps.length - 1 ? (wizard.editing ? "Save resource" : "Create resource") : "Next"}</button>`;
  $("[data-modal-close]", foot)?.addEventListener("click", () => closeModal());
  $$("[data-resource-wizard-type]").forEach((input) => input.addEventListener("change", () => {
    resourceState.wizard.kind = input.value;
    renderResourceWizard();
  }));
  $$("[data-resource-wizard-edit]").forEach((button) => button.addEventListener("click", () => {
    resourceState.wizard.step = Number(button.dataset.resourceWizardEdit) || 0;
    resourceState.wizard.error = "";
    renderResourceWizard();
  }));
  $("[data-resource-wizard-back]")?.addEventListener("click", () => {
    captureResourceWizard();
    if (resourceState.wizard.step > 0) resourceState.wizard.step -= 1;
    resourceState.wizard.error = "";
    renderResourceWizard();
  });
  $("#resourceApprovalMode")?.addEventListener("change", () => {
    captureResourceWizard();
    renderResourceWizard();
  });
  $("[data-resource-wizard-next]")?.addEventListener("click", async () => {
    captureResourceWizard();
    const error = validateResourceWizard();
    if (error) { resourceState.wizard.error = error; renderResourceWizard(); return; }
    resourceState.wizard.error = "";
    if (resourceState.wizard.step < steps.length - 1) {
      resourceState.wizard.step += 1;
      renderResourceWizard();
      return;
    }
    await submitResourceWizard();
  });
  const focus = $(".wizard-panel input, .wizard-panel select, .wizard-panel textarea");
  if (focus) setTimeout(() => focus.focus(), 30);
}

function resourceWizardStepPanel() {
  const step = resourceState.wizard.step;
  if (step === 0) return resourceWizardTypeStep();
  if (step === 1) return resourceWizardBasicsStep();
  if (step === 2) return resourceWizardPolicyStep();
  return resourceWizardReviewStep();
}

function resourceWizardTypeStep() {
  const wizard = resourceState.wizard;
  const types = [
    ["room", "Room", "A physical space people reserve for meetings. Capacity and location apply."],
    ["equipment", "Equipment", "A projector, vehicle or other bookable item. Capacity does not apply."]
  ];
  return `<div class="wizard-panel"><h3>What are you adding?</h3><p>Rooms and equipment are calendar identities, not mailboxes. Their addresses never receive email.</p>
    <div class="type-choice-grid">${types.map(([value, label, copy]) => `<label class="type-choice ${wizard.kind === value ? "selected" : ""}"><input type="radio" name="resourceWizardType" value="${value}" data-resource-wizard-type ${wizard.kind === value ? "checked" : ""}><span><b>${label}</b><small>${copy}</small></span></label>`).join("")}</div>
    <div class="wizard-note" style="margin-top:14px">Resources appear in the webmail calendar picker. Approval and booking limits are enforced server-side for every organizer.</div></div>`;
}

function resourceWizardDomainOptions(selected) {
  const values = (resourceState.domains || []).filter((item) => ["verified", "manual"].includes(item.status));
  if (selected && !values.some((item) => item.domain === selected)) values.push({ domain: selected, status: "manual" });
  return values.map((item) => `<option value="${esc(item.domain)}">${esc(item.domain)}</option>`).join("");
}

function resourceWizardBasicsStep() {
  const wizard = resourceState.wizard;
  return `<div class="wizard-panel"><h3>Name and address</h3><p>Use a verified organization domain. The address is a calendar identity and never receives SMTP mail.</p>
    <div class="field-row"><label class="field"><span>Display name</span><input class="input" id="resourceWizardName" maxlength="120" value="${esc(wizard.name)}" placeholder="Board room"></label><label class="field"><span>Location</span><input class="input" id="resourceWizardLocation" maxlength="160" value="${esc(wizard.location)}" placeholder="2nd floor, east wing"></label></div>
    <div class="field-row"><label class="field"><span>Email local part</span><input class="input" id="resourceWizardEmailLocal" maxlength="64" value="${esc(wizard.emailLocal)}" placeholder="board-room"></label><label class="field"><span>Domain</span><input class="input" id="resourceWizardEmailDomain" list="resourceWizardDomainList" value="${esc(wizard.emailDomain)}" placeholder="company.com"><datalist id="resourceWizardDomainList">${resourceWizardDomainOptions(wizard.emailDomain)}</datalist><small class="muted">Use a verified organization domain.</small></label></div>
    <label class="field"><span>Description</span><textarea class="input" id="resourceWizardDescription" rows="3" maxlength="1000" placeholder="Large room with a video wall and whiteboard.">${esc(wizard.description)}</textarea></label>
    ${wizard.kind === "room" ? `<label class="field"><span>Capacity <small class="muted">people, including the organizer. 0 means no limit.</small></span><input class="input" id="resourceWizardCapacity" type="number" min="0" max="10000" value="${Number(wizard.capacity || 0)}"></label>` : ""}
    ${!(resourceState.domains || []).some((item) => ["verified", "manual"].includes(item.status)) ? `<div class="wizard-note">No verified domain is available yet. Verify a domain in Domains before creating organization resources.</div>` : ""}</div>`;
}

function resourceWizardPolicyStep() {
  const wizard = resourceState.wizard;
  const policy = resourcePolicy(wizard.policy);
  return `<div class="wizard-panel"><h3>Booking policy</h3><p>Choose whether requests are accepted automatically, who can approve them, and the limits every organizer must follow.</p>
    <label class="field"><span>Approval</span><select class="input" id="resourceApprovalMode"><option value="auto" ${wizard.approvalMode !== "approval" ? "selected" : ""}>Auto-accept non-conflicting bookings</option><option value="approval" ${wizard.approvalMode === "approval" ? "selected" : ""}>Require approval</option></select><small class="muted">Conflicts are always rejected, even for auto-accept resources.</small></label>
    ${wizard.approvalMode === "approval" ? `<div class="field-row"><label class="field"><span>Approver</span><input class="input" id="resourceWizardApprover" list="resourceUserOptions" value="${esc(wizard.approver)}" placeholder="Defaults to you"><small class="muted">The approver receives a notification for each request.</small></label><label class="field"><span>Delegates <small class="muted">comma-separated emails</small></span><input class="input" id="resourceWizardDelegates" value="${esc(wizard.delegates)}" placeholder="colleague@company.com"><small class="muted">Delegates can also approve or deny requests.</small></label></div><datalist id="resourceUserOptions">${resourceState.users.map((user) => `<option value="${esc(user.email)}">${esc(user.name)}</option>`).join("")}</datalist>` : ""}
    <label class="field"><span>Conflicts</span><select class="input" id="resourceConflictBehavior"><option value="reject" ${policy.conflictBehavior !== "allow" ? "selected" : ""}>Reject conflicting bookings</option><option value="allow" ${policy.conflictBehavior === "allow" ? "selected" : ""}>Allow double booking</option></select><small class="muted">Reject is recommended. Allow permits overlapping accepted bookings for this resource.</small></label>
    <div class="field-row"><label class="field"><span>Booking window <small class="muted">days ahead, 0 = no limit</small></span><input class="input" id="resourceWizardWindow" type="number" min="0" max="3650" value="${Number(policy.bookingWindowDays || 0)}"></label><label class="field"><span>Maximum duration <small class="muted">minutes, 0 = no limit</small></span><input class="input" id="resourceWizardDuration" type="number" min="0" max="10080" value="${Number(policy.maxDurationMinutes || 0)}"></label><label class="field"><span>Buffer <small class="muted">minutes between bookings</small></span><input class="input" id="resourceWizardBuffer" type="number" min="0" max="1440" value="${Number(policy.bufferMinutes || 0)}"></label></div>
    <div class="setting-row"><div class="setting-copy"><b>Allow recurring bookings</b><small>Let organizers attach a recurring event to this resource.</small></div><div class="setting-control"><input type="checkbox" id="resourceWizardRecurring" ${policy.allowRecurring ? "checked" : ""}></div></div>
    <div class="wizard-note">Booking rules are evaluated when an event is created or its time changes. Existing historical bookings are preserved when a resource is archived.</div></div>`;
}

function resourceWizardReviewStep() {
  const wizard = resourceState.wizard;
  const policy = resourcePolicy(wizard.policy);
  const section = (title, step, rows) => `<div class="wizard-review-section"><div class="wizard-review-head"><b>${title}</b><button type="button" data-resource-wizard-edit="${step}">Edit</button></div><dl>${rows.map(([label, value]) => `<dt>${label}</dt><dd>${esc(value || "—")}</dd>`).join("")}</dl></div>`;
  return `<div class="wizard-panel"><h3>Review and create</h3><p>Check the address and booking rules before the resource appears in the calendar.</p><div class="wizard-review">
    ${section("Type", 0, [["Resource type", resourceLabel(wizard.kind)]])}
    ${section("Basics", 1, [["Name", wizard.name], ["Address", `${wizard.emailLocal}@${wizard.emailDomain}`], ["Location", wizard.location], ["Description", wizard.description], ...(wizard.kind === "room" ? [["Capacity", String(wizard.capacity || 0)]] : [])])}
    ${section("Booking policy", 2, [["Approval", wizard.approvalMode === "approval" ? `Required${wizard.approver ? ` · ${wizard.approver}` : " · defaults to you"}` : "Auto-accept"], ["Delegates", wizard.delegates], ["Booking window", policy.bookingWindowDays > 0 ? `${policy.bookingWindowDays} days` : "No limit"], ["Maximum duration", policy.maxDurationMinutes > 0 ? `${policy.maxDurationMinutes} minutes` : "No limit"], ["Recurring", policy.allowRecurring ? "Allowed" : "Blocked"], ["Buffer", policy.bufferMinutes > 0 ? `${policy.bufferMinutes} minutes` : "None"], ["Conflicts", policy.conflictBehavior === "allow" ? "Allowed (double booking)" : "Rejected"]])}
  </div></div>`;
}

function captureResourceWizard() {
  const wizard = resourceState.wizard;
  if (!wizard) return;
  if (wizard.step === 0) {
    const selected = $('input[name="resourceWizardType"]:checked');
    if (selected) wizard.kind = selected.value;
  } else if (wizard.step === 1) {
    wizard.name = $("#resourceWizardName")?.value.trim() || "";
    wizard.emailLocal = $("#resourceWizardEmailLocal")?.value.trim().toLowerCase() || "";
    wizard.emailDomain = $("#resourceWizardEmailDomain")?.value || "";
    wizard.description = $("#resourceWizardDescription")?.value.trim() || "";
    wizard.location = $("#resourceWizardLocation")?.value.trim() || "";
    wizard.capacity = Math.max(0, Math.min(10000, Number($("#resourceWizardCapacity")?.value) || 0));
  } else if (wizard.step === 2) {
    wizard.approvalMode = $("#resourceApprovalMode")?.value === "approval" ? "approval" : "auto";
    wizard.approver = $("#resourceWizardApprover")?.value.trim() || "";
    wizard.delegates = $("#resourceWizardDelegates")?.value.trim() || "";
    wizard.policy = {
      ...resourcePolicy(wizard.policy),
      bookingWindowDays: Math.max(0, Math.min(3650, Number($("#resourceWizardWindow")?.value) || 0)),
      maxDurationMinutes: Math.max(0, Math.min(10080, Number($("#resourceWizardDuration")?.value) || 0)),
      bufferMinutes: Math.max(0, Math.min(1440, Number($("#resourceWizardBuffer")?.value) || 0)),
      allowRecurring: Boolean($("#resourceWizardRecurring")?.checked),
      conflictBehavior: $("#resourceConflictBehavior")?.value === "allow" ? "allow" : "reject"
    };
  }
}

function resourceEmailList(value) {
  return String(value || "").split(/[\s,;]+/).map((item) => item.trim()).filter(Boolean);
}

function validateResourceWizard() {
  const wizard = resourceState.wizard;
  if (wizard.step === 1) {
    if (!wizard.name) return "Give the resource a display name.";
    if (!/^[a-z0-9][a-z0-9._+-]*$/i.test(wizard.emailLocal)) return "Enter a valid email local part.";
    if (!wizard.emailDomain) return "Choose a verified organization domain.";
    const address = `${wizard.emailLocal}@${wizard.emailDomain}`;
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(address)) return "Enter a valid resource address.";
    if (wizard.capacity < 0 || wizard.capacity > 10000) return "Capacity must be between 0 and 10000.";
  }
  if (wizard.step === 2) {
    if (wizard.approvalMode === "approval" && wizard.approver && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(wizard.approver)) {
      return "Enter a valid approver email or leave it blank to use yourself.";
    }
    const invalid = resourceEmailList(wizard.delegates).find((email) => !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email));
    if (invalid) return `Enter a valid delegate email: ${invalid}.`;
    if (wizard.policy.bookingWindowDays < 0 || wizard.policy.bookingWindowDays > 3650) return "Booking window must be between 0 and 3650 days.";
    if (wizard.policy.maxDurationMinutes < 0 || wizard.policy.maxDurationMinutes > 10080) return "Maximum duration must be between 0 and 10080 minutes.";
    if (wizard.policy.bufferMinutes < 0 || wizard.policy.bufferMinutes > 1440) return "Buffer must be between 0 and 1440 minutes.";
  }
  return "";
}

async function submitResourceWizard() {
  const wizard = resourceState.wizard;
  const button = $("[data-resource-wizard-next]");
  if (button) { button.disabled = true; button.textContent = wizard.editing ? "Saving…" : "Creating…"; }
  const body = {
    name: wizard.name,
    email: `${wizard.emailLocal}@${wizard.emailDomain}`,
    kind: wizard.kind,
    description: wizard.description,
    location: wizard.location,
    capacity: wizard.kind === "room" ? wizard.capacity : 0,
    requiresApproval: wizard.approvalMode === "approval",
    approverEmail: wizard.approver,
    delegates: resourceEmailList(wizard.delegates),
    bookingPolicy: resourcePolicy(wizard.policy)
  };
  try {
    const result = wizard.editing
      ? await api("resources/" + encodeURIComponent(wizard.editing.id), { method: "PATCH", body })
      : await api("resources", { method: "POST", body });
    closeModal();
    toast(wizard.editing ? "Resource updated" : "Resource created");
    await renderResources();
    if (result?.resource?.id) await openResourceDetail(result.resource.id);
  } catch (error) {
    if (button) { button.disabled = false; button.textContent = wizard.editing ? "Save resource" : "Create resource"; }
    wizard.error = error.message || "Could not save the resource.";
    renderResourceWizard();
  }
}
