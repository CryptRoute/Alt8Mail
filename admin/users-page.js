"use strict";

/* Dedicated user page: profile, aliases, signatures, vacation responder and
   delegated mailbox access. Replaces the old drawer with a full workspace. */
let userPageState = null;

async function renderUserPage(id) {
  loading("User");
  try {
    const [detail, signatures, vacation, delegates, candidates, mailActivity, adminAudit, signIns] = await Promise.all([
      api("users/" + encodeURIComponent(id)),
      api("users/" + encodeURIComponent(id) + "/signatures"),
      api("users/" + encodeURIComponent(id) + "/vacation"),
      api("users/" + encodeURIComponent(id) + "/delegates"),
      loadUserPageCandidates(),
      api("users/" + encodeURIComponent(id) + "/mail-activity?days=14").catch(() => null),
      api("users/" + encodeURIComponent(id) + "/audit?limit=20").catch(() => ({ entries: [] })),
      api("users/" + encodeURIComponent(id) + "/sign-in-history?limit=20").catch(() => ({ entries: [] }))
    ]);
    const user = detail.user;
    userPageState = {
      user,
      signatures: signatures.signatures || [],
      signatureDefaults: signatures.defaults || {},
      identities: [],
      vacation: vacation.vacation || {},
      delegates: delegates.delegates || [],
      groupDelegates: delegates.groupDelegates || [],
      delegations: delegates.delegations || [],
      candidates: candidates.users || [],
      groupCandidates: candidates.groups || [],
      mailActivity: mailActivity || { series: [], recent: [], inbound: 0, outbound: 0, delivered: 0, failed: 0, deliveryRate: 100, storage: { usedBytes: user.usedBytes, quotaBytes: user.quotaBytes } },
      adminAudit: adminAudit.entries || [],
      signIns: signIns.entries || []
    };
    try {
      const identityData = await api("users/" + encodeURIComponent(id) + "/identity-signatures");
      userPageState.identities = identityData.identities || [];
    } catch {}
    renderUserPageShell();
  } catch (error) {
    viewError(error);
  }
}

async function loadUserPageCandidates() {
  if (Array.isArray(state.userCandidates) && Array.isArray(state.groupCandidates)) {
    return { users: state.userCandidates, groups: state.groupCandidates };
  }
  try {
    const [usersData, groupsData] = await Promise.all([
      api("users?limit=200&status=active").catch(() => ({ users: [] })),
      api("groups?limit=200").catch(() => ({ groups: [] }))
    ]);
    state.userCandidates = (usersData.users || []).filter((user) => !user.deletedAt);
    state.groupCandidates = (groupsData.groups || []).filter((group) => group.status !== "archived");
  } catch {
    state.userCandidates = state.userCandidates || [];
    state.groupCandidates = state.groupCandidates || [];
  }
  return { users: state.userCandidates, groups: state.groupCandidates };
}

function renderUserPageShell(activeTab) {
  const data = userPageState;
  if (!data) return;
  if (activeTab) data.activeUserTab = activeTab;
  const user = data.user;
  const status = user.deletedAt ? "deleted" : user.status;
  const activity = data.mailActivity || {};
  const storage = activity.storage || { usedBytes: user.usedBytes, quotaBytes: user.quotaBytes };
  const usedPercent = Number(storage.quotaBytes) > 0 ? Math.round((Number(storage.usedBytes) / Number(storage.quotaBytes)) * 100) : 0;
  $("#viewRoot").innerHTML = `
    <div class="user-head">
      <div class="user-head-identity">
        <button class="btn secondary small user-page-back" data-action="back-users" title="Back to users" aria-label="Back to users">${icon("chevron-left")}<span>Back</span></button>
        <span class="avatar lg user-page-avatar-icon">${icon("user", "user-glyph")}</span>
        <div>
          <div class="eyebrow">User account</div>
          <h1 class="page-title">${esc(user.name)}</h1>
          <p class="page-sub">${esc(user.email)} <span class="sep">·</span> ${esc(roleLabel(user.role))}${user.orgUnitName ? ` <span class="sep">·</span> ${esc(user.orgUnitName)}` : ""}</p>
          <div class="user-status-line">${badge(status)}${user.mfaEnabled ? `<span class="badge system">${icon("shield")} MFA</span>` : `<span class="badge neutral">MFA not enrolled</span>`}${user.isSystemAdmin ? `<span class="badge system">System administrator</span>` : ""}${user.forcePasswordChange ? `<span class="badge pending">Password change required</span>` : ""}</div>
        </div>
      </div>
      <div class="head-actions">
        ${can("users.update") && status !== "deleted" ? `<button class="btn secondary" data-user-page-action="edit">${icon("sliders")}Edit profile</button>` : ""}
        ${can("users.reset_password") ? `<button class="btn secondary" data-user-page-action="reset-password">${icon("key")}Reset password</button>` : ""}
        ${can("users.update") && status !== "deleted" ? `<button class="btn ${status === "active" ? "secondary" : "primary"}" data-user-page-action="${status === "active" ? "suspend" : "activate"}">${icon(status === "active" ? "pause" : "play")}${status === "active" ? "Suspend" : "Activate"}</button>` : ""}
        ${can("users.delete") && status !== "deleted" ? `<button class="btn secondary" data-user-page-action="offboard">${icon("logout")}Offboard</button>` : ""}
        ${can("users.delete") && status !== "deleted" ? `<button class="btn danger" data-user-page-action="delete">${icon("trash")}Close account</button>` : ""}
        ${can("users.delete") && status === "deleted" ? `<button class="btn primary" data-user-page-action="restore">${icon("refresh")}Restore account</button>` : ""}
      </div>
    </div>
    <p class="page-purpose">${icon("info", "icon-sm")}<span>Account settings, mailbox activity, sign-ins and audit for this user.</span></p>

    <div class="user-kpis">
      <div class="user-kpi"><span class="metric-kicker">Inbound · 14d</span><strong>${Number(activity.inbound || 0).toLocaleString()}</strong><span class="metric-foot">Messages received</span></div>
      <div class="user-kpi"><span class="metric-kicker">Outbound · 14d</span><strong>${Number(activity.outbound || 0).toLocaleString()}</strong><span class="metric-foot">Messages sent</span></div>
      <div class="user-kpi"><span class="metric-kicker">Delivered</span><strong>${Number(activity.deliveryRate ?? 100).toFixed(1)}%</strong><span class="metric-foot">${Number(activity.failed || 0).toLocaleString()} failed</span></div>
      <div class="user-kpi"><span class="metric-kicker">Storage</span><strong>${usedPercent}%</strong><span class="metric-foot">${esc(formatBytes(storage.usedBytes))} of ${esc(formatBytes(storage.quotaBytes))}</span></div>
    </div>

    <div class="user-dash-grid">
      <section class="user-panel">
        <div class="widget-head"><div><h2>Mail activity</h2><span class="widget-note">Inbound and outbound · last 14 days</span></div><a class="link-action" href="#/trace">Open trace ${icon("chevron-right", "icon-sm")}</a></div>
        ${userActivityChart(activity)}
      </section>
      <section class="user-panel">
        <div class="widget-head"><div><h2>Mailbox</h2><span class="widget-note">Account</span></div><a class="link-action" href="#/policies">Tenant policy ${icon("chevron-right", "icon-sm")}</a></div>
        <dl class="detail-list">
          <div><dt>Quota</dt><dd>${esc(formatBytes(storage.usedBytes))} of ${esc(formatBytes(storage.quotaBytes))}</dd></div>
          <div><dt>Mailbox</dt><dd>${user.mailboxStatus === "ready" ? "Provisioned" : user.mailboxStatus === "error" ? "Error" : "Provisioning"}</dd></div>
          <div><dt>Aliases</dt><dd>${(user.aliases || []).length}</dd></div>
          <div><dt>Groups</dt><dd>${(user.groups || []).length}</dd></div>
          <div><dt>Last sign-in</dt><dd>${user.lastLoginAt ? relativeTime(user.lastLoginAt) : "Never"}</dd></div>
        </dl>
      </section>
    </div>

    <div class="user-page-grid">
      <aside class="card user-page-summary">
        <div class="user-page-summary-head">${icon("mail")}<div><b>${esc(user.email)}</b><small>Primary mailbox</small></div></div>
        <div class="detail-list">
          <div class="detail-row"><span>Role</span><b>${esc(roleLabel(user.role))}</b></div>
          <div class="detail-row"><span>Status</span><b>${badge(status)}</b></div>
          <div class="detail-row"><span>Org unit</span><b>${esc(user.orgUnitName || "Unassigned")}</b></div>
          <div class="detail-row"><span>Department</span><b>${esc(user.department || "—")}</b></div>
          <div class="detail-row"><span>Storage</span><b>${esc(formatBytes(user.usedBytes))} / ${esc(formatBytes(user.quotaBytes))}</b></div>
          <div class="detail-row"><span>Mailbox</span><b>${user.mailboxStatus === "ready" ? "Provisioned" : user.mailboxStatus === "error" ? "Error" : "Provisioning"}</b></div>
          <div class="detail-row"><span>Last sign-in</span><b>${user.lastLoginAt ? relativeTime(user.lastLoginAt) : "Never"}</b></div>
          <div class="detail-row"><span>Created</span><b>${formatDate(user.createdAt)}</b></div>
        </div>
        <div class="user-page-summary-foot">
          <span>${(data.delegates || []).length + (data.groupDelegates || []).length} delegate${((data.delegates || []).length + (data.groupDelegates || []).length) === 1 ? "" : "s"} · ${(data.signatures || []).length} signature${(data.signatures || []).length === 1 ? "" : "s"}</span>
          <span class="badge ${data.vacation?.enabled ? "active" : "neutral"}">${data.vacation?.enabled ? "Away" : "Available"}</span>
        </div>
      </aside>
      <section class="card user-page-main">
        <div class="tabs user-page-tabs" role="tablist">
          <button class="active" data-user-page-tab="overview" role="tab">Overview</button>
          <button data-user-page-tab="mail" role="tab">Mail activity</button>
          <button data-user-page-tab="mailbox" role="tab">Settings</button>
          <button data-user-page-tab="delegates" role="tab">Delegates</button>
          <button data-user-page-tab="license-seat" role="tab">License seat</button>
          <button data-user-page-tab="security" role="tab">Security &amp; audit</button>
        </div>
        <div class="user-page-panels">
          <section class="tab-panel active" data-user-page-panel="overview">${userPageOverview(user)}</section>
          <section class="tab-panel" data-user-page-panel="mail">${userPageMailActivity(data)}</section>
          <section class="tab-panel" data-user-page-panel="mailbox">${userPageMailbox(data)}</section>
          <section class="tab-panel" data-user-page-panel="delegates">${userPageDelegates(data)}</section>
          <section class="tab-panel" data-user-page-panel="license-seat">${userPageLicenseSeat(data)}</section>
          <section class="tab-panel" data-user-page-panel="security">${userPageSecurityAudit(data)}</section>
        </div>
      </section>
    </div>`;
  bindUserPage();
  if (data.activeUserTab) activateUserPageTab(data.activeUserTab);
}

function userActivityChart(activity) {
  const series = Array.isArray(activity.series) ? activity.series : [];
  if (!series.length) {
    return `<div class="empty-mini">No mail events for this user in the selected period.</div>`;
  }
  const max = Math.max(...series.map((day) => Math.max(Number(day.inbound || 0), Number(day.outbound || 0))), 1);
  const bars = series.map((day) => {
    const label = `${day.date}: ${Number(day.inbound || 0)} inbound, ${Number(day.outbound || 0)} outbound`;
    return `<div class="user-bar-group" title="${esc(label)}"><span class="user-bar in" style="height:${(Number(day.inbound || 0) / max) * 100}%"></span><span class="user-bar out" style="height:${(Number(day.outbound || 0) / max) * 100}%"></span></div>`;
  }).join("");
  return `<div class="chart-summary"><div class="chart-metric"><span class="chart-metric-label">Inbound</span><span class="chart-metric-value">${Number(activity.inbound || 0).toLocaleString()}</span></div><div class="chart-metric"><span class="chart-metric-label">Outbound</span><span class="chart-metric-value">${Number(activity.outbound || 0).toLocaleString()}</span></div><div class="chart-legend"><span class="legend-item"><span class="legend-swatch"></span>Inbound</span><span class="legend-item"><span class="legend-swatch outbound"></span>Outbound</span></div></div><div class="user-chart" role="img" aria-label="Inbound and outbound mail volume for the last 14 days">${bars}</div><div class="user-chart-axis"><span>14 days ago</span><span>Today</span></div>`;
}

function userPageMailActivity(data) {
  const activity = data.mailActivity || {};
  const rows = Array.isArray(activity.recent) ? activity.recent : [];
  return `<div class="section--first">
    <div class="section-head"><h2>Message log</h2><span class="section-note">Inbound and outbound · last 14 days</span><div class="section-actions"><a class="link-action" href="#/trace">Open trace ${icon("chevron-right", "icon-sm")}</a></div></div>
    ${rows.length ? `<div class="table-wrap"><table class="table mini-table" aria-label="User message log"><thead><tr><th>Direction</th><th>Subject</th><th>Correspondent</th><th>Status</th><th>Time</th></tr></thead><tbody>${rows.map((row) => {
      const inbound = row.direction === "inbound";
      const direction = inbound ? "Inbound" : row.direction === "outbound" ? "Outbound" : row.direction;
      const other = inbound ? row.sender : row.recipient;
      return `<tr><td><span class="badge ${inbound ? "neutral" : "system"}">${esc(direction)}</span></td><td>${esc(row.subject || "(no subject)")}</td><td class="mono">${esc(other || "—")}</td><td><span class="status ${row.status === "sent" || row.status === "received" ? "good" : row.status === "deferred" ? "warn" : "danger"}"><span class="dot ${row.status === "sent" || row.status === "received" ? "good" : row.status === "deferred" ? "warn" : "danger"}"></span>${esc(row.status)}</span></td><td class="mono">${esc(formatDate(row.eventAt, { time: true }))}</td></tr>`;
    }).join("")}</tbody></table></div>` : `<div class="empty">${icon("mail")}<h3>No mail activity</h3><p>This mailbox has no captured inbound or outbound events in the selected period.</p></div>`}
  </div>`;
}

function userPageSecurityAudit(data) {
  const user = data.user;
  const signIns = Array.isArray(data.signIns) ? data.signIns : [];
  const audit = Array.isArray(data.adminAudit) ? data.adminAudit : [];
  return `${userPageSecurity(user)}
    <div class="section"><div class="section-head"><h2>Sign-in history</h2><span class="section-note">Successful sign-ins</span></div>
      ${signIns.length ? `<div class="mini-table-wrap"><table class="mini-table" aria-label="Sign-in history"><thead><tr><th>Time</th><th>Device</th><th>Location</th><th>IP</th><th>Result</th></tr></thead><tbody>${signIns.map((entry) => `<tr><td class="mono">${esc(formatDate(entry.createdAt, { time: true }))}</td><td>${esc(entry.device || "Unknown device")}</td><td class="muted">${esc(entry.location?.label || "Unavailable")}</td><td class="mono">${esc(entry.ip || "—")}</td><td><span class="status good"><span class="dot good"></span>Allowed</span></td></tr>`).join("")}</tbody></table></div>` : `<div class="empty-mini">No sign-in history recorded for this user.</div>`}
    </div>
    <div class="section"><div class="section-head"><h2>Administrator activity</h2><span class="section-note">This user</span></div>
      ${audit.length ? `<ol class="activity-list wide">${audit.map((entry) => `<li class="activity-item"><span class="activity-time">${esc(relativeTime(entry.createdAt))}</span><span class="activity-text"><b>${esc(entry.actor || "System")}</b> ${esc(entry.detail || entry.action)}<span class="activity-target">${esc(entry.target || "—")}</span></span></li>`).join("")}</ol>` : `<div class="empty-mini">No administrator activity recorded for this user.</div>`}
    </div>
    <div class="section"><div class="section-head"><h2>Active sessions</h2></div><div id="userPageSessions"><div class="empty-mini">Loading sessions…</div></div></div>`;
}

function userPageOverview(user) {
  return `<div class="mini-section" style="margin-top:0"><h3>Profile</h3><div class="detail-list">
      <div class="detail-row"><span>Full name</span><b>${esc(user.name)}</b></div>
      <div class="detail-row"><span>Title</span><b>${esc(user.title || "—")}</b></div>
      <div class="detail-row"><span>Employee ID</span><b>${esc(user.employeeId || "—")}</b></div>
      <div class="detail-row"><span>Manager</span><b>${esc(user.managerEmail || "—")}</b></div>
      <div class="detail-row"><span>Mailbox path</span><b class="mono-cell">${esc(user.maildirPath || "—")}</b></div>
      <div class="detail-row"><span>Password expires</span><b>${user.passwordExpiresAt ? formatDate(user.passwordExpiresAt) : "Never"}</b></div>
    </div></div>
    <div class="mini-section"><h3>Organization roles</h3>${user.isSystemAdmin ? `<div class="detail-row"><span>Platform</span><b>System administrator</b></div>` : ""}${(user.adminRoles || []).length ? (user.adminRoles || []).map((role) => `<div class="detail-row"><span>${esc(role.name)}</span><b>${(role.permissions || []).length} permissions</b></div>`).join("") : `<div class="empty-mini">No custom admin roles assigned.</div>`}${can("roles.manage") ? `<button class="btn secondary small" data-user-page-action="assign-role" style="margin-top:10px">${icon("plus")}Assign a role</button>` : ""}</div>
    <div class="mini-section"><h3>Groups</h3>${(user.groups || []).length ? (user.groups || []).map((group) => `<div class="detail-row"><span>${esc(group.name)}</span><b>${esc(group.memberRole)}</b></div>`).join("") : `<div class="empty-mini">Not a member of any group.</div>`}</div>`;
}

function userPageMailbox(data) {
  const user = data.user;
  return `<div class="mini-section" style="margin-top:0">
      <div class="mini-section-head"><h3>Email aliases</h3><span class="badge neutral">${(user.aliases || []).length}</span></div>
      <p class="mini-help">Secondary addresses that deliver to this mailbox. Aliases can send from compose when allowed.</p>
      <div class="user-alias-list">${(user.aliases || []).map((alias) => `<div class="user-alias-row"><div><b>${esc(alias.email)}</b><small>${alias.kind === "primary" ? "Primary address" : alias.canSend ? "Can send and receive" : "Receive only"}</small></div><div class="row-actions">${alias.kind === "primary" ? `<span class="badge neutral">Primary</span>` : can("users.aliases") ? `<button class="icon-button" data-alias-edit="${esc(alias.id)}" aria-label="Edit alias">${icon("sliders")}</button><button class="icon-button" data-alias-delete="${esc(alias.id)}" aria-label="Remove alias">${icon("trash")}</button>` : ""}</div></div>`).join("") || `<div class="empty-mini">No aliases yet.</div>`}</div>
      ${can("users.aliases") ? `<form id="userPageAliasForm" class="inline-form" style="margin-top:12px"><label class="field grow"><span>New alias</span><input id="userPageAliasEmail" type="email" placeholder="sales@${esc((user.email || "").split("@")[1] || "company.com")}" required></label><label class="field"><span>Label</span><input id="userPageAliasLabel" placeholder="Sales"></label><button class="btn primary" type="submit">${icon("plus")}Add alias</button></form>` : ""}
    </div>
    <div class="mini-section">
      <div class="mini-section-head"><h3>Signature library</h3><button class="btn secondary small" data-signature-new>${icon("plus")}New signature</button></div>
      <p class="mini-help">Named signatures with optional New, Reply and Forward defaults. HTML is sanitized before it is stored.</p>
      <div class="signature-grid">${(data.signatures || []).map((signature) => userSignatureCard(signature)).join("") || `<div class="empty-mini">No signatures yet.</div>`}</div>
    </div>
    <div class="mini-section">
      <div class="mini-section-head"><h3>Per-address signatures</h3></div>
      <p class="mini-help">Each sending address can carry its own signature. Empty means the named defaults apply.</p>
      <div class="user-alias-list">${(data.identities || []).map((identity) => `<div class="user-alias-row"><div><b>${esc(identity.email)}</b><small>${identity.bodyText ? esc(identity.bodyText.slice(0, 110)) : "No dedicated signature"}</small></div><div class="row-actions"><button class="btn small secondary" data-identity-signature="${esc(identity.email)}">Edit</button></div></div>`).join("") || `<div class="empty-mini">No sending addresses.</div>`}</div>
    </div>
    <div class="mini-section">
      <div class="mini-section-head"><h3>Vacation responder</h3><span class="badge ${data.vacation?.enabled ? "active" : "neutral"}">${data.vacation?.enabled ? "Enabled" : "Off"}</span></div>
      <p class="mini-help">Dovecot sends the automatic reply on the scheduled dates. Internal and external replies can say different things.</p>
      <form id="userPageVacationForm" class="vacation-form">
        <label class="switch-row"><input type="checkbox" id="vacationEnabled" ${data.vacation?.enabled ? "checked" : ""}><span><b>Enable vacation responder</b><small>Pause automatic replies any time by switching this off.</small></span></label>
        <div class="field-row"><label class="field"><span>Start date</span><input type="date" id="vacationStart" value="${esc(data.vacation?.start || "")}"></label><label class="field"><span>End date</span><input type="date" id="vacationEnd" value="${esc(data.vacation?.end || "")}"></label><label class="field"><span>Reply interval (days)</span><input type="number" id="vacationDays" min="1" max="30" value="${Number(data.vacation?.days) || 7}"></label></div>
        <div class="vacation-columns">
          <div class="vacation-block"><h4>Internal replies</h4><label class="field"><span>Subject</span><input id="vacationInternalSubject" value="${esc(data.vacation?.internal?.subject || "Out of office")}"></label><label class="field"><span>Message</span><textarea id="vacationInternalMessage" rows="4">${esc(data.vacation?.internal?.message || "")}</textarea></label></div>
          <div class="vacation-block"><h4>External replies <label class="switch-inline"><input type="checkbox" id="vacationExternalEnabled" ${data.vacation?.external?.enabled ? "checked" : ""}><span>Send</span></label></h4><label class="field"><span>Subject</span><input id="vacationExternalSubject" value="${esc(data.vacation?.external?.subject || "Away from the office")}"></label><label class="field"><span>Message</span><textarea id="vacationExternalMessage" rows="4">${esc(data.vacation?.external?.message || "")}</textarea></label></div>
        </div>
        <div class="form-actions"><button class="btn primary" type="submit">${icon("check")}Save vacation responder</button></div>
      </form>
    </div>`;
}

function userSignatureCard(signature) {
  const badges = [
    signature.defaultNew ? "New" : "",
    signature.defaultReply ? "Reply" : "",
    signature.defaultForward ? "Forward" : ""
  ].filter(Boolean);
  return `<article class="signature-card"><div class="signature-card-head"><div><b>${esc(signature.name)}</b><small>${badges.length ? "Default for " + badges.join(", ") : "No default selected"}</small></div><div class="row-actions"><button class="icon-button" data-signature-edit="${esc(signature.id)}" aria-label="Edit signature">${icon("sliders")}</button><button class="icon-button" data-signature-delete="${esc(signature.id)}" aria-label="Delete signature">${icon("trash")}</button></div></div><pre class="signature-preview">${esc(signature.bodyText || signature.bodyHtml || "")}</pre></article>`;
}

function userPageDelegates(data) {
  const user = data.user;
  const directDelegates = data.delegates || [];
  const groupDelegates = data.groupDelegates || [];
  const candidates = (data.candidates || []).filter((candidate) => candidate.id !== user.id && !directDelegates.some((delegate) => delegate.userId === candidate.id));
  const groupCandidates = (data.groupCandidates || []).filter((group) => !groupDelegates.some((delegate) => delegate.groupId === group.id));
  const totalDelegates = directDelegates.length + groupDelegates.length;
  const personCards = directDelegates.map((delegate) => `<div class="delegate-card"><span class="avatar" style="background:${esc(delegate.color || "#34557a")}">${esc(delegate.initials || initials(delegate.name))}</span><div class="delegate-copy"><b>${esc(delegate.name)}</b><small>${esc(delegate.email)}</small><div class="delegate-perms"><label class="switch-inline"><input type="checkbox" data-delegate-read="${esc(delegate.userId)}" ${delegate.canRead ? "checked" : ""}><span>Read</span></label><label class="switch-inline"><input type="checkbox" data-delegate-send="${esc(delegate.userId)}" ${delegate.canSend ? "checked" : ""}><span>Reply</span></label></div></div><button class="icon-button" data-delegate-remove="${esc(delegate.userId)}" aria-label="Remove delegate">${icon("trash")}</button></div>`);
  const groupCards = groupDelegates.map((delegate) => `<div class="delegate-card"><span class="avatar" style="background:#5b4a7e">${esc(initials(delegate.name))}</span><div class="delegate-copy"><b>${esc(delegate.name)} <span class="badge neutral">Group</span></b><small>${esc(delegate.email)}</small><div class="delegate-perms"><label class="switch-inline"><input type="checkbox" data-delegate-read="group:${esc(delegate.groupId)}" ${delegate.canRead ? "checked" : ""}><span>Read</span></label><label class="switch-inline"><input type="checkbox" data-delegate-send="group:${esc(delegate.groupId)}" ${delegate.canSend ? "checked" : ""}><span>Reply</span></label></div></div><button class="icon-button" data-delegate-remove="group:${esc(delegate.groupId)}" aria-label="Remove group delegate">${icon("trash")}</button></div>`);
  const choices = [
    candidates.length ? `<optgroup label="People">${candidates.map((candidate) => `<option value="${esc(candidate.id)}">${esc(candidate.name)} · ${esc(candidate.email)}</option>`).join("")}</optgroup>` : "",
    groupCandidates.length ? `<optgroup label="Groups">${groupCandidates.map((group) => `<option value="group:${esc(group.id)}">${esc(group.name)} · ${esc(group.email)}</option>`).join("")}</optgroup>` : ""
  ].filter(Boolean).join("");
  return `<div class="mini-section" style="margin-top:0">
      <div class="mini-section-head"><h3>People and groups who can access this mailbox</h3><span class="badge neutral">${totalDelegates}</span></div>
      <p class="mini-help">Delegates can open this mailbox in its own window from their webmail header. Read access lets them read and organise; send access lets them send from the mailbox.</p>
      <div class="delegate-list">${personCards.join("")}${groupCards.join("") || (personCards.length ? "" : `<div class="empty-mini">No one else can open this mailbox.</div>`)}</div>
      ${can("users.update") && choices ? `<form id="userPageDelegateForm" class="inline-form" style="margin-top:12px"><label class="field grow"><span>Add a delegate</span><select id="delegateUserId">${choices}</select></label><label class="switch-inline"><input type="checkbox" id="delegateCanRead" checked><span>Read</span></label><label class="switch-inline"><input type="checkbox" id="delegateCanSend"><span>Reply</span></label><button class="btn primary" type="submit">${icon("plus")}Grant access</button></form>` : ""}
    </div>
    <div class="mini-section">
      <div class="mini-section-head"><h3>Mailboxes ${esc(user.name)} can access</h3></div>
      <div class="delegate-list">${(data.delegations || []).map((delegation) => `<div class="delegate-card"><span class="avatar" style="background:${esc(delegation.color || "#34557a")}">${esc(delegation.initials || initials(delegation.name))}</span><div class="delegate-copy"><b>${esc(delegation.name)}</b><small>${esc(delegation.email)} · ${delegation.canSend ? "read and send" : "read only"}</small></div><a class="btn small secondary" href="#/users/${encodeURIComponent(delegation.userId)}">Open</a></div>`).join("") || `<div class="empty-mini">This user cannot access another mailbox.</div>`}</div>
    </div>`;
}

function userPageSecurity(user) {
  const security = user.security || {};
  const summary = security.summary || {};
  return `<div class="detail-list">
      <div class="detail-row"><span>Authenticator</span><b>${summary.twoFactor?.totpEnabled ? "Enabled" : "Not enrolled"}</b></div>
      <div class="detail-row"><span>Passkeys</span><b>${summary.twoFactor?.passkeys?.length || 0}</b></div>
      <div class="detail-row"><span>Recovery codes remaining</span><b>${summary.twoFactor?.recoveryCodesRemaining || 0}</b></div>
      <div class="detail-row"><span>Active web sessions</span><b>${security.activeSessions || 0}</b></div>
      <div class="detail-row"><span>Trusted devices</span><b>${security.trustedDevices || 0}</b></div>
    </div>
    <div style="display:flex;flex-wrap:wrap;gap:7px;margin-top:16px">
      ${can("users.security") ? `<button class="btn secondary" data-user-page-action="reset-mfa">${icon("shield")}Reset MFA</button>` : ""}
      ${can("sessions.manage") ? `<button class="btn secondary" data-user-page-action="revoke-sessions">${icon("devices")}Revoke sessions</button>` : ""}
    </div>`;
}

function activateUserPageTab(name) {
  $$("[data-user-page-tab]").forEach((tab) => tab.classList.toggle("active", tab.dataset.userPageTab === name));
  $$("[data-user-page-panel]").forEach((panel) => panel.classList.toggle("active", panel.dataset.userPagePanel === name));
}

function userPageLicenseSeat(data) {
  const seat = data.user?.licenseSeat || {};
  const enabled = seat.enabled === true;
  const exempt = seat.exempt === true;
  const assigned = seat.assigned === true;
  const active = seat.active === true && (assigned || exempt);
  const limit = Number(seat.seatLimit || 0);
  const used = Number(seat.usedSeats || 0);
  const remaining = Number(seat.remainingSeats ?? Math.max(limit - used, 0));
  const stateLabel = !enabled ? "Community Edition" : exempt ? "Reserved mailbox" : assigned ? "Seat assigned" : "Community feature set";
  const stateTone = active ? "active" : enabled && !exempt ? "pending" : "neutral";
  const copy = !enabled
    ? "License seats unlock paid Business and Enterprise capabilities. This deployment has no active paid license, so everyone uses the Community feature set."
    : exempt
      ? "This operational mailbox always receives licensed benefits without consuming an assignable seat. It cannot be assigned or revoked."
      : assigned
        ? "Paid capabilities included in the active license are unlocked for this user. Revoke the seat to return the account to the Community feature set."
        : "This user falls back to the Community feature set. Assign a seat to unlock the paid capabilities included in the active license.";
  const capacity = limit > 0 ? `${used} / ${limit}` : `${used} / ∞`;
  return `<div class="section--first license-seat-panel">
    <div class="section-head"><h2>License seat</h2><span class="badge ${stateTone}">${icon(active ? "check" : "info")}${esc(stateLabel)}</span></div>
    <p class="muted" style="margin:0 0 14px;max-width:68ch">${esc(copy)}</p>
    <div class="detail-list">
      <div class="detail-row"><span>License edition</span><b>${esc(state.license?.editionLabel || "Community Edition")}</b></div>
      <div class="detail-row"><span>Seat status</span><b>${esc(stateLabel)}</b></div>
      <div class="detail-row"><span>Seats assigned</span><b>${esc(capacity)}</b></div>
      ${assigned && seat.assignedAt ? `<div class="detail-row"><span>Assigned</span><b>${esc(formatDate(seat.assignedAt, { time: true }))}</b></div>` : ""}
      ${assigned && remaining >= 0 && limit > 0 ? `<div class="detail-row"><span>Remaining</span><b>${remaining} seat${remaining === 1 ? "" : "s"}</b></div>` : ""}
    </div>
    ${enabled && !exempt && data.user?.deletedAt == null ? `<div class="license-seat-actions">
      ${assigned
        ? `<button class="btn secondary" data-user-page-action="revoke-seat"${can("users.update") ? "" : " disabled"}>${icon("minus")}Revoke seat</button>`
        : `<button class="btn primary" data-user-page-action="assign-seat"${can("users.update") && (limit <= 0 || remaining > 0) ? "" : " disabled"}>${icon("plus")}Assign seat</button>`}
      <small class="muted">${limit > 0 && remaining <= 0 && !assigned ? "All seats are assigned. Revoke a seat elsewhere or upgrade the license." : "Seat changes take effect on the user's next request. Reserved operational mailboxes are never charged a seat."}</small>
    </div>` : ""}
  </div>`;
}

function bindUserPage() {
  const user = userPageState?.user;
  if (!user) return;
  $$("[data-user-page-tab]").forEach((button) => button.addEventListener("click", () => {
    activateUserPageTab(button.dataset.userPageTab);
    if (button.dataset.userPageTab === "security") loadUserPageSessions(user.id);
  }));
  $$("[data-user-page-action]").forEach((button) => button.addEventListener("click", () => userPageAction(button.dataset.userPageAction)));
  $("#userPageAliasForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const email = $("#userPageAliasEmail").value.trim();
    const label = $("#userPageAliasLabel").value.trim();
    if (!email) return;
    try {
      await api(`users/${encodeURIComponent(user.id)}/aliases`, { method: "POST", body: { email, label } });
      toast("Alias added");
      await renderUserPage(user.id);
    } catch (error) { showError(error); }
  });
  $$("[data-alias-delete]").forEach((button) => button.addEventListener("click", async () => {
    if (!(await confirmDialog("Remove alias", "This address will stop routing to the user.", "Remove alias"))) return;
    try {
      await api(`users/${encodeURIComponent(user.id)}/aliases/${encodeURIComponent(button.dataset.aliasDelete)}`, { method: "DELETE" });
      toast("Alias removed");
      await renderUserPage(user.id);
    } catch (error) { showError(error); }
  }));
  $$("[data-alias-edit]").forEach((button) => button.addEventListener("click", () => {
    const alias = (userPageState.user.aliases || []).find((item) => item.id === button.dataset.aliasEdit);
    if (alias) openAliasEditor(user.id, alias);
  }));
  $$("[data-signature-new]").forEach((button) => button.addEventListener("click", () => openSignatureEditor(user.id, null)));
  $$("[data-signature-edit]").forEach((button) => button.addEventListener("click", () => openSignatureEditor(user.id, (userPageState.signatures || []).find((item) => item.id === button.dataset.signatureEdit))));
  $$("[data-signature-delete]").forEach((button) => button.addEventListener("click", async () => {
    if (!(await confirmDialog("Delete signature", "This signature will no longer be available in compose.", "Delete signature"))) return;
    try {
      await api(`users/${encodeURIComponent(user.id)}/signatures/${encodeURIComponent(button.dataset.signatureDelete)}`, { method: "DELETE" });
      toast("Signature deleted");
      await renderUserPage(user.id);
    } catch (error) { showError(error); }
  }));
  $$("[data-identity-signature]").forEach((button) => button.addEventListener("click", () => openIdentitySignatureEditor(user.id, button.dataset.identitySignature)));
  $("#userPageVacationForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const button = event.target.querySelector("button[type=submit]");
    setBusy(button, true, "Saving…");
    try {
      await api(`users/${encodeURIComponent(user.id)}/vacation`, {
        method: "PUT",
        body: {
          enabled: $("#vacationEnabled").checked,
          start: $("#vacationStart").value,
          end: $("#vacationEnd").value,
          days: Number($("#vacationDays").value) || 7,
          internal: { subject: $("#vacationInternalSubject").value, message: $("#vacationInternalMessage").value },
          external: { enabled: $("#vacationExternalEnabled").checked, subject: $("#vacationExternalSubject").value, message: $("#vacationExternalMessage").value }
        }
      });
      toast("Vacation responder saved");
      await renderUserPage(user.id);
    } catch (error) { showError(error); setBusy(button, false); }
  });
  $("#userPageDelegateForm")?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const chosen = $("#delegateUserId").value;
    const body = {
      canRead: $("#delegateCanRead").checked,
      canSend: $("#delegateCanSend").checked
    };
    if (chosen.startsWith("group:")) body.groupId = chosen.slice(6);
    else body.userId = chosen;
    try {
      await api(`users/${encodeURIComponent(user.id)}/delegates`, {
        method: "POST",
        body
      });
      toast("Mailbox access granted");
      await renderUserPage(user.id);
    } catch (error) { showError(error); }
  });
  $$("[data-delegate-remove]").forEach((button) => button.addEventListener("click", async () => {
    if (!(await confirmDialog("Remove delegate", "This person will immediately lose access to the mailbox.", "Remove access"))) return;
    try {
      await api(`users/${encodeURIComponent(user.id)}/delegates/${encodeURIComponent(button.dataset.delegateRemove)}`, { method: "DELETE" });
      toast("Mailbox access removed");
      await renderUserPage(user.id);
    } catch (error) { showError(error); }
  }));
  $$("[data-delegate-read], [data-delegate-send]").forEach((checkbox) => checkbox.addEventListener("change", async () => {
    const delegateId = checkbox.dataset.delegateRead || checkbox.dataset.delegateSend;
    const groupKey = delegateId.startsWith("group:") ? delegateId.slice(6) : "";
    const delegate = groupKey
      ? (userPageState.groupDelegates || []).find((item) => item.groupId === groupKey)
      : (userPageState.delegates || []).find((item) => item.userId === delegateId);
    try {
      await api(`users/${encodeURIComponent(user.id)}/delegates/${encodeURIComponent(delegateId)}`, {
        method: "PATCH",
        body: {
          canRead: delegateId === checkbox.dataset.delegateRead ? checkbox.checked : Boolean(delegate?.canRead),
          canSend: delegateId === checkbox.dataset.delegateSend ? checkbox.checked : Boolean(delegate?.canSend)
        }
      });
      toast("Delegate permissions updated");
      await renderUserPage(user.id);
    } catch (error) { showError(error); }
  }));
}

async function loadUserPageSessions(userId) {
  try {
    const data = await api(`users/${encodeURIComponent(userId)}/sessions`);
    const target = $("#userPageSessions");
    if (!target) return;
    target.innerHTML = (data.sessions || []).length ? (data.sessions || []).map((session) => `<div class="detail-row"><span>${esc(session.device)}<br><small class="muted">${esc(session.ip || "Unknown IP")}</small></span><b>${relativeTime(session.lastSeenAt)}</b></div>`).join("") : `<div class="empty-mini">No active web sessions.</div>`;
  } catch (error) { showError(error); }
}

async function userPageAction(action) {
  const user = userPageState?.user;
  if (!user) return;
  if (action === "edit") { state.drawerUser = user; return editUserModal(user); }
  if (action === "assign-role") { state.assignmentUser = user; return assignRoleModal(user); }
  if (action === "reset-password") {
    await resetPasswordModal(user.id, user);
    return;
  }
  if (action === "reset-mfa") {
    await resetMfaModal(user.id);
    if (state.view === "user-detail") await renderUserPage(user.id);
    return;
  }
  if (action === "revoke-sessions") {
    await revokeSessionsModal(user.id);
    if (state.view === "user-detail") await renderUserPage(user.id);
    return;
  }
  if (action === "delete") {
    await deleteUserModal(user.id);
    location.hash = "#/users";
    return;
  }
  if (action === "offboard") {
    openOffboardModal(user);
    return;
  }
  if (action === "restore") {
    await restoreUserModal(user.id);
    await renderUserPage(user.id);
    return;
  }
  if (action === "suspend" || action === "activate") {
    await toggleUserStatus(user.id, action);
    await renderUserPage(user.id);
    return;
  }
  if (action === "assign-seat") {
    if (!(await confirmDialog("Assign license seat", `${user.name} will unlock the paid capabilities included in this license.`, "Assign seat"))) return;
    try {
      const result = await api(`users/${encodeURIComponent(user.id)}/seat`, { method: "PUT" });
      user.licenseSeat = result.seat || { ...(user.licenseSeat || {}), assigned: true, active: true, reason: "assigned" };
      toast("License seat assigned");
      renderUserPageShell("license-seat");
    } catch (error) { showError(error); }
    return;
  }
  if (action === "revoke-seat") {
    if (!(await confirmDialog("Revoke license seat", `${user.name} will fall back to the Community feature set until a seat is assigned again.`, "Revoke seat"))) return;
    try {
      const result = await api(`users/${encodeURIComponent(user.id)}/seat`, { method: "DELETE" });
      user.licenseSeat = result.seat || { ...(user.licenseSeat || {}), assigned: false, active: false, reason: "unassigned" };
      toast("License seat revoked");
      renderUserPageShell("license-seat");
    } catch (error) { showError(error); }
  }
}

function openOffboardModal(user) {
  const candidates = (state.userCandidates || []).filter((candidate) => candidate.id !== user.id && !candidate.deletedAt);
  const transferOptions = candidates.map((candidate) => `<option value="${esc(candidate.id)}">${esc(candidate.name)} · ${esc(candidate.email)}</option>`).join("");
  openModal({
    title: `Offboard ${user.name}`,
    subtitle: "Close the account, preserve its mail and hand the mailbox to a colleague in one step.",
    wide: true,
    body: `<form id="offboardForm">
      <div class="import-alert" style="margin-bottom:14px"><span class="import-alert-icon">${icon("shield")}</span><div><b>What happens immediately</b><small>Sign-in sessions and trusted devices are revoked, the mailbox password is rotated, the account is suspended and the mailbox is retained for review. An optional legal hold prevents retention from removing messages.</small></div></div>
      <label class="field"><span>Transfer mailbox access to</span><select id="offboardTransfer"><option value="">No delegate — retain for administrators only</option>${transferOptions}</select><small class="muted">The delegate receives read and send access to the mailbox without changing ownership.</small></label>
      <div style="display:grid;gap:10px;margin:14px 0">
        <label style="display:flex;gap:8px;align-items:flex-start;font-size:12px"><input type="checkbox" id="offboardRetain" checked><span><b>Retain mailbox and mail data</b><br><small class="muted">Keep the mailbox active for the delegate. When off, the mailbox is deactivated but its messages remain available to administrators and eDiscovery.</small></span></label>
        <label style="display:flex;gap:8px;align-items:flex-start;font-size:12px"><input type="checkbox" id="offboardHold"><span><b>Place a legal hold</b><br><small class="muted">Preserve all messages and prevent permanent deletion until the hold is released from Compliance.</small></span></label>
        <label class="field" id="offboardHoldNameField" style="display:none"><span>Matter name</span><input id="offboardHoldName" placeholder="Offboarding hold · ${esc(user.name)}"></label>
        <label style="display:flex;gap:8px;align-items:flex-start;font-size:12px"><input type="checkbox" id="offboardAutoReply"><span><b>Enable an automatic reply</b><br><small class="muted">Tell senders the person has left and who to contact.</small></span></label>
        <label class="field" id="offboardAutoReplyField" style="display:none"><span>Automatic reply message</span><textarea id="offboardAutoReplyMessage" rows="3" placeholder="This person has left the organization. Please contact the team for assistance."></textarea></label>
      </div>
      <label style="display:flex;gap:8px;align-items:flex-start;font-size:12px;padding:10px;border:1px solid var(--line);border-radius:8px"><input type="checkbox" id="offboardConfirm"><span><b>I confirm this account should be closed.</b><br><small class="muted">The user will be signed out and cannot sign in again until an administrator restores the account.</small></span></label>
    </form>`,
    footer: `<button class="btn secondary" data-modal-close>Cancel</button><button class="btn danger" id="offboardSubmit">${icon("logout")}Offboard account</button>`,
    onMount: () => {
      $("#offboardTransfer")?.addEventListener("change", () => {
        if ($("#offboardTransfer")?.value) $("#offboardRetain").checked = true;
      });
      $("#offboardHold")?.addEventListener("change", () => { const field = $("#offboardHoldNameField"); if (field) field.style.display = $("#offboardHold").checked ? "" : "none"; });
      $("#offboardAutoReply")?.addEventListener("change", () => { const field = $("#offboardAutoReplyField"); if (field) field.style.display = $("#offboardAutoReply").checked ? "" : "none"; });
      $("#offboardSubmit")?.addEventListener("click", async (event) => {
        if (!$("#offboardConfirm")?.checked) { showError(new Error("Confirm the offboarding action before continuing")); return; }
        const button = event.currentTarget;
        setBusy(button, true, "Offboarding…");
        try {
          const result = await api(`users/${encodeURIComponent(user.id)}/offboard`, {
            method: "POST",
            body: {
              transferTo: $("#offboardTransfer")?.value || "",
              retainMailbox: $("#offboardRetain")?.checked !== false,
              createLegalHold: Boolean($("#offboardHold")?.checked),
              legalHoldName: $("#offboardHoldName")?.value.trim() || "",
              autoReply: Boolean($("#offboardAutoReply")?.checked),
              autoReplyMessage: $("#offboardAutoReplyMessage")?.value.trim() || "",
              confirm: true
            }
          });
          closeModal();
          toast("Account offboarded");
          if (Array.isArray(result.warnings) && result.warnings.length) {
            openModal({ title: "Offboarding complete", subtitle: "Review the retention note below.", body: `<div class="detail-list">${result.warnings.map((warning) => `<div class="detail-row"><span>${esc(warning)}</span></div>`).join("")}</div>`, footer: `<button class="btn primary" data-modal-close>Done</button>` });
          }
          await renderUserPage(user.id);
        } catch (error) { showError(error); setBusy(button, false); }
      });
    }
  });
}

function openAliasEditor(userId, alias) {
  openModal({
    title: "Edit alias",
    subtitle: alias.email,
    body: `<form id="aliasEditorForm"><label class="field"><span>Label</span><input id="aliasEditorLabel" value="${esc(alias.label || "")}" maxlength="80"></label><div class="field-row alias-editor-flags"><label class="switch-inline"><input type="checkbox" id="aliasEditorSend" ${alias.canSend ? "checked" : ""}><span>Can send from this address</span></label><label class="switch-inline"><input type="checkbox" id="aliasEditorActive" ${alias.active !== false ? "checked" : ""}><span>Active</span></label></div></form>`,
    footer: `<button class="btn secondary" data-modal-close>Cancel</button><button class="btn primary" id="aliasEditorSave">${icon("check")}Save alias</button>`,
    onMount: () => {
      $("#aliasEditorSave").addEventListener("click", async (event) => {
        const button = event.currentTarget;
        setBusy(button, true, "Saving…");
        try {
          await api(`users/${encodeURIComponent(userId)}/aliases/${encodeURIComponent(alias.id)}`, {
            method: "PATCH",
            body: { label: $("#aliasEditorLabel").value, canSend: $("#aliasEditorSend").checked, active: $("#aliasEditorActive").checked }
          });
          closeModal();
          toast("Alias updated");
          await renderUserPage(userId);
        } catch (error) { showError(error); setBusy(button, false); }
      });
    }
  });
}

function openSignatureEditor(userId, signature) {
  const editing = Boolean(signature);
  openModal({
    title: editing ? "Edit signature" : "New signature",
    subtitle: "The signature is available in compose and can be the default for new mail, replies and forwards.",
    wide: true,
    body: `<form id="signatureEditorForm">
      <label class="field"><span>Name</span><input id="signatureName" value="${esc(signature?.name || "Signature")}" required maxlength="80"></label>
      <label class="field"><span>Plain text</span><textarea id="signatureText" rows="4" placeholder="Avery Chen&#10;Product Lead · Alt8Mail">${esc(signature?.bodyText || "")}</textarea></label>
      <label class="field"><span>HTML <small class="muted">optional</small></span><textarea id="signatureHtml" rows="5" placeholder="<p><strong>Avery Chen</strong><br>Product Lead</p>">${esc(signature?.bodyHtml || "")}</textarea><small class="muted">Scripts, event handlers and unsafe styles are removed when saved.</small></label>
      <div class="field-row signature-defaults">
        <label class="switch-inline"><input type="checkbox" id="signatureDefaultNew" ${signature?.defaultNew ? "checked" : ""}><span>Default for new mail</span></label>
        <label class="switch-inline"><input type="checkbox" id="signatureDefaultReply" ${signature?.defaultReply ? "checked" : ""}><span>Default for replies</span></label>
        <label class="switch-inline"><input type="checkbox" id="signatureDefaultForward" ${signature?.defaultForward ? "checked" : ""}><span>Default for forwards</span></label>
      </div>
    </form>`,
    footer: `<button class="btn secondary" data-modal-close>Cancel</button><button class="btn primary" id="signatureEditorSave">${icon("check")}Save signature</button>`,
    onMount: () => {
      $("#signatureEditorSave").addEventListener("click", async (event) => {
        const button = event.currentTarget;
        setBusy(button, true, "Saving…");
        try {
          const body = {
            name: $("#signatureName").value.trim(),
            bodyText: $("#signatureText").value,
            bodyHtml: $("#signatureHtml").value,
            defaultNew: $("#signatureDefaultNew").checked,
            defaultReply: $("#signatureDefaultReply").checked,
            defaultForward: $("#signatureDefaultForward").checked
          };
          const path = editing ? `users/${encodeURIComponent(userId)}/signatures/${encodeURIComponent(signature.id)}` : `users/${encodeURIComponent(userId)}/signatures`;
          await api(path, { method: editing ? "PATCH" : "POST", body });
          closeModal();
          toast(editing ? "Signature updated" : "Signature created");
          await renderUserPage(userId);
        } catch (error) { showError(error); setBusy(button, false); }
      });
    }
  });
}

function openIdentitySignatureEditor(userId, email) {
  const current = (userPageState.identities || []).find((item) => item.email === email) || { email, bodyText: "", bodyHtml: "" };
  openModal({
    title: "Signature for " + email,
    subtitle: "This signature is used when the address is selected in compose. Leave both fields empty to remove it.",
    wide: true,
    body: `<form id="identitySignatureForm"><label class="field"><span>Plain text</span><textarea id="identitySignatureText" rows="4">${esc(current.bodyText || "")}</textarea></label><label class="field"><span>HTML <small class="muted">optional</small></span><textarea id="identitySignatureHtml" rows="5">${esc(current.bodyHtml || "")}</textarea></label></form>`,
    footer: `<button class="btn secondary" data-modal-close>Cancel</button><button class="btn primary" id="identitySignatureSave">${icon("check")}Save signature</button>`,
    onMount: () => {
      $("#identitySignatureSave").addEventListener("click", async (event) => {
        const button = event.currentTarget;
        setBusy(button, true, "Saving…");
        try {
          await api(`users/${encodeURIComponent(userId)}/identity-signatures`, {
            method: "PUT",
            body: { email, bodyText: $("#identitySignatureText").value, bodyHtml: $("#identitySignatureHtml").value }
          });
          closeModal();
          toast("Address signature saved");
          await renderUserPage(userId);
        } catch (error) { showError(error); setBusy(button, false); }
      });
    }
  });
}
