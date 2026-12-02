"use strict";

/* Alt8Mail Lens — paid cross-cutting analytics. The server owns every number;
   this file only formats, drills and links to an action. */

const lensState = {
  tab: "security",
  window: "7d",
  groupBy: "domain",
  loading: false,
  data: null,
  teaser: null,
  error: null,
  locks: {},
  benchmarks: null,
  forecasts: null,
  reports: null,
  apiKeys: null
};

const LENS_TABS = [
  ["security", "Security", "shield"],
  ["deliverability", "Deliverability", "send"],
  ["cost", "Cost & capacity", "chart"],
  ["compliance", "Compliance", "lock"],
  ["reports", "Reports", "list"]
];

function lensEsc(value) { return esc(value == null ? "" : String(value)); }

function lensHasFeature(key) {
  const features = state.license?.features;
  if (!Array.isArray(features) || !features.length) return true;
  return features.includes("all") || features.includes("*") || features.includes(key);
}

const LENS_FEATURE_NAMES = {
  analytics_compliance: "Lens compliance pack",
  analytics_benchmarks: "Lens benchmarks",
  analytics_warehouse: "Lens warehouse"
};

function lensLockTeaser(error) {
  const teaser = error?.details?.teaser;
  if (error?.code === "ANALYTICS_PLAN_REQUIRED" && teaser?.reason === "feature_required" && teaser?.feature) return teaser;
  return null;
}

function lensWindowLabel() {
  return { "24h": "Last 24 hours", "7d": "Last 7 days", "30d": "Last 30 days", "90d": "Last 90 days", "13m": "Last 13 months" }[lensState.window] || lensState.window;
}

function lensNumber(value, unit) {
  const n = Number(value || 0);
  if (unit === "percent") return `${n.toFixed(n >= 10 ? 0 : 1)}%`;
  if (unit === "usd") return `$${n.toFixed(2)}`;
  if (unit === "bytes") return formatBytes(n);
  if (unit === "minutes") return `${n.toFixed(1)} min`;
  if (unit === "hours") return `${n.toFixed(1)} h`;
  if (unit === "ratio") return n.toLocaleString(undefined, { maximumFractionDigits: 1 });
  return n.toLocaleString();
}

function lensSource(metric) {
  const source = metric?.sourceTooltip || metric?.source || {};
  const label = `Source: ${(source.eventTypes || []).join(", ") || "analytics rollups"} · ${source.rollupTable || "analytics"} · ${source.window || lensWindowLabel()} · ${Number(source.sampleCount || 0).toLocaleString()} samples · ${source.generatedAt || ""}`;
  return `<span class="lens-source" title="${lensEsc(label)}" aria-label="${lensEsc(label)}">${icon("info", "icon-sm")}</span>`;
}

function lensKpi(metric) {
  return `<article class="lens-kpi">
    <span class="lens-kpi-label">${lensEsc(metric.name)}${lensSource(metric)}</span>
    <strong>${lensEsc(lensNumber(metric.value, metric.unit))}</strong>
    <small>${metric.estimated ? "Estimated · " : ""}${Number(metric.sampleCount || 0).toLocaleString()} samples</small>
  </article>`;
}

function lensKpis(metrics) {
  if (!metrics || !metrics.length) return "";
  return `<div class="lens-kpi-grid">${metrics.map(lensKpi).join("")}</div>`;
}

function lensStage(stage, index, stages) {
  const first = stages[0]?.count || 0;
  const previous = index > 0 ? stages[index - 1].count : 0;
  const fromStart = first > 0 ? Math.round((stage.count / first) * 100) : 0;
  const fromPrevious = previous > 0 ? Math.round((stage.count / previous) * 100) : 0;
  return `<button class="lens-funnel-stage" type="button" data-lens-stage="${lensEsc(stage.id)}" aria-current="${index === 0 ? "stage" : "false"}">
    <span class="lens-funnel-bar" style="width:${Math.max(4, fromStart)}%"></span>
    <span class="lens-funnel-copy"><b>${lensEsc(stage.label)}</b><small>${Number(stage.count).toLocaleString()} · ${fromStart}% from delivered${index > 0 ? ` · ${fromPrevious}% from previous` : ""}</small></span>
    <span class="lens-funnel-value">${lensNumber(stage.count, "count")}</span>
  </button>`;
}

function lensTeaserPage(teaser) {
  const kpis = teaser?.preview?.kpis || [];
  const domain = teaser?.preview?.domain || state.activeTenant?.name || "your organization";
  const licensed = Boolean(state.license && state.license.edition && state.license.edition !== "community");
  const unseated = state.license?.seatsEnabled === true && state.license?.seatActive === false;
  const edition = state.license?.editionLabel || "Community Edition";
  const badge = licensed ? edition : "Community Edition";
  const previewCopy = unseated
    ? "Your account does not hold a Lens license seat. Ask an administrator to assign one, or use an owner, postmaster, administrator or admin mailbox."
    : licensed
      ? `Your ${edition} license does not include the analytics key. The preview shows 30 days for one domain; Lens adds 13 months, cross-domain correlation, benchmarks, signed evidence and exports.`
      : "The Community Edition shows a 30-day, single-domain preview. Lens adds 13 months, cross-domain correlation, benchmarks, signed evidence and exports.";
  return `<div class="lens-page lens-teaser-page">
    <header class="lens-head">
      <div><span class="eyebrow">Analytics</span><h1 class="page-title">Alt8Mail Lens</h1>
      <p class="page-sub">Security, deliverability, cost and compliance — one connected story for ${lensEsc(domain)}.</p></div>
      <div class="head-actions"><span class="badge neutral">${icon("lock")}${lensEsc(badge)}</span>${teaser?.upgradeUrl ? `<a class="btn primary" href="${lensEsc(teaser.upgradeUrl)}" target="_blank" rel="noopener noreferrer">${icon("sparkles")}Upgrade to Lens</a>` : ""}</div>
    </header>
    <p class="page-purpose">${icon("info", "icon-sm")}<span>${lensEsc(previewCopy)}</span></p>
    ${lensKpis(kpis)}
    <div class="lens-teaser">
      <div class="lens-teaser-peek" aria-hidden="true">
        <div class="lens-panel-head"><b>Security funnel</b><span>Last 30 days</span></div>
        <div class="lens-funnel-peek"><span style="width:96%"></span><span style="width:62%"></span><span style="width:38%"></span><span style="width:22%"></span></div>
        <div class="lens-teaser-grid"><div></div><div></div><div></div></div>
      </div>
      <div class="lens-lock-overlay">
        <span class="lens-lock-mark">${icon("lock")}</span>
        <h2>The full story is in Lens</h2>
        <p>Unlock 13-month history, cross-domain threat correlation, change stories, forecasted cost, benchmark cohorts, signed evidence packs and exports.</p>
        <div class="lens-lock-list">
          <span>${icon("shield")}Security funnel + containment</span>
          <span>${icon("send")}Deliverability + change correlation</span>
          <span>${icon("chart")}Cost and capacity forecasts</span>
          <span>${icon("lock")}Signed compliance evidence</span>
        </div>
        <div class="lens-lock-actions">${teaser?.upgradeUrl ? `<a class="btn primary" href="${lensEsc(teaser.upgradeUrl)}" target="_blank" rel="noopener noreferrer">${icon("sparkles")}Upgrade to Lens</a><a class="btn secondary" href="#/enterprise-features">Compare editions</a>` : `<button class="btn primary" type="button" disabled>${icon("lock")}Upgrade unavailable</button>`}</div>
      </div>
    </div>
  </div>`;
}

function lensFeatureLock(teaser, title) {
  const feature = teaser?.feature || "analytics";
  const name = LENS_FEATURE_NAMES[feature] || "Alt8Mail Lens";
  const locks = (teaser?.locks || []).join(", ").replace(/-/g, " ");
  return `<section class="lens-panel lens-feature-lock">
    <span class="lens-lock-mark">${icon("lock")}</span>
    <div>
      <span class="eyebrow">${lensEsc(title || "Licensed section")}</span>
      <h2>${lensEsc(name)} is not in this license</h2>
      <p>${lensEsc(locks ? `This section includes ${locks}. Ask your administrator to add the ${feature} key to the ${state.license?.editionLabel || "Alt8Mail"} license.` : `Ask your administrator to add the ${feature} key to the active license.`)}</p>
      <div class="lens-lock-actions">${teaser?.upgradeUrl ? `<a class="btn primary small" href="${lensEsc(teaser.upgradeUrl)}" target="_blank" rel="noopener noreferrer">${icon("sparkles")}Upgrade license</a>` : ""}<a class="btn secondary small" href="#/enterprise-features">Compare editions</a></div>
    </div>
  </section>`;
}

function lensLoading() {
  return `<div class="lens-page"><header class="lens-head"><div><span class="eyebrow">Analytics</span><h1 class="page-title">Alt8Mail Lens</h1><p class="page-sub">Connecting mail, security, cost and compliance signals…</p></div></header>
    <div class="lens-kpi-grid">${Array.from({ length: 5 }, () => `<div class="lens-kpi lens-skeleton"></div>`).join("")}</div>
    <div class="lens-grid"><div class="lens-panel lens-skeleton tall"></div><div class="lens-panel lens-skeleton tall"></div></div></div>`;
}

function lensErrorPage(message) {
  return `<div class="lens-page"><header class="lens-head"><div><span class="eyebrow">Analytics</span><h1 class="page-title">Alt8Mail Lens</h1></div></header>
    <div class="lens-panel lens-empty"><span class="lens-empty-mark">${icon("alert")}</span><h2>Could not load Lens</h2><p>${lensEsc(message || "The analytics service did not respond.")}</p><button class="btn secondary" type="button" data-lens-retry>${icon("refresh")}Try again</button></div></div>`;
}

function lensTabLocked(key) {
  if (key === "compliance") return !lensHasFeature("analytics_compliance");
  if (key === "reports") return !lensHasFeature("analytics_warehouse") || !lensHasFeature("analytics_benchmarks");
  return false;
}

function lensTabs() {
  return `<nav class="lens-tabs" aria-label="Analytics sections">
    ${LENS_TABS.map(([key, label, iconName]) => `<button class="lens-tab ${lensState.tab === key ? "is-active" : ""}" type="button" data-lens-tab="${key}">${icon(iconName)}${esc(label)}${lensTabLocked(key) ? `<span class="lens-tab-lock" title="Part of a separate Lens key">${icon("lock")}</span>` : ""}</button>`).join("")}
  </nav>`;
}

function lensToolbar() {
  return `<div class="lens-toolbar">
    <label class="lens-inline-field"><span>Window</span><select id="lensWindow" class="input">${[["24h","24h"],["7d","7 days"],["30d","30 days"],["90d","90 days"],["13m","13 months"]].map(([value,label]) => `<option value="${value}" ${lensState.window === value ? "selected" : ""}>${label}</option>`).join("")}</select></label>
    <label class="lens-inline-field"><span>Group by</span><select id="lensGroupBy" class="input">${[["domain","Domain"],["org_unit","Org unit"]].map(([value,label]) => `<option value="${value}" ${lensState.groupBy === value ? "selected" : ""}>${label}</option>`).join("")}</select></label>
    <span class="spacer"></span>
    ${lensHasFeature("analytics_warehouse") ? `<button class="btn secondary small" type="button" data-lens-export>${icon("download")}Export</button>` : ""}
    <button class="btn secondary small" type="button" data-lens-refresh>${icon("refresh")}Refresh</button>
  </div>`;
}

function lensSectionHead(title, note, action) {
  return `<div class="lens-panel-head"><div><h2>${lensEsc(title)}</h2>${note ? `<p>${lensEsc(note)}</p>` : ""}</div>${action || ""}</div>`;
}

function lensFunnelCard(stages) {
  return `<section class="lens-panel">${lensSectionHead("Security funnel", "Delivered → reported → confirmed → blocked")}<div class="lens-funnel">${(stages || []).map((stage, index, list) => lensStage(stage, index, list)).join("")}</div><p class="lens-footnote">Select a stage to inspect its source events.</p></section>`;
}

function lensAlertsCard(alerts) {
  const items = alerts || [];
  return `<section class="lens-panel">${lensSectionHead("Needs attention", "Ranked by current risk")}${items.length ? `<ul class="lens-alert-list">${items.map((alert) => `<li><button type="button" data-lens-alert="${lensEsc(alert.id)}" class="lens-alert severity-${lensEsc(alert.severity)}"><span class="lens-alert-mark">${icon("alert")}</span><span><b>${lensEsc(alert.title)}</b><small>${lensEsc(alert.summary)}</small></span></button></li>`).join("")}</ul>` : `<div class="lens-empty-mini">${icon("check")}No anomalies or open security alerts in this window.</div>`}</section>`;
}

function lensSendersCard(senders) {
  const rows = senders || [];
  return `<section class="lens-panel">${lensSectionHead("Top senders", "Reported and confirmed activity")}${rows.length ? `<div class="table-wrap"><div class="table-scroll"><table class="data lens-table"><thead><tr><th>Sender domain</th><th>Reports</th><th>Confirmed</th><th>Trust</th></tr></thead><tbody>${rows.map((row) => `<tr tabindex="0" data-lens-sender="${lensEsc(row.senderDomain)}"><td><b>${lensEsc(row.senderDomain || "Unknown")}</b></td><td>${Number(row.reports || 0).toLocaleString()}</td><td>${Number(row.confirmed || 0).toLocaleString()}</td><td><span class="badge ${row.trustScore >= 60 ? "pending" : "active"}">${Math.round(row.trustScore || 0)}</span></td></tr>`).join("")}</tbody></table></div></div>` : `<div class="lens-empty-mini">No sender reports in this window.</div>`}</section>`;
}

function lensSecurityView(data) {
  return `${lensKpis(data.kpis)}<div class="lens-grid cols-7-5">${lensFunnelCard(data.stages)}${lensAlertsCard(data.alerts)}</div><div class="lens-grid cols-7-5">${lensSendersCard(data.senders)}<section class="lens-panel">${lensSectionHead("Control health", "DLP, blocklist and delivery signals")}<dl class="detail-list"><div class="detail-row"><span>Blocklist hits</span><b>${Number(data.blocklistHits?.value || 0).toLocaleString()}</b></div><div class="detail-row"><span>DLP efficacy</span><b>${Number(data.dlpEfficacy || 0).toFixed(0)}%</b></div><div class="detail-row"><span>SIEM delivery</span><b>${Number(data.siemHealth || 0).toFixed(0)}%</b></div></dl></section></div>`;
}

function lensDeliverabilityView(data) {
  const scorecard = data.scorecard || [];
  return `<div class="lens-kpi-grid">
      <article class="lens-kpi"><span class="lens-kpi-label">Delivery rate</span><strong>${Number(data.deliveryRate || 0).toFixed(1)}%</strong><small>${Number(data.delivered || 0).toLocaleString()} delivered / ${Number(data.accepted || 0).toLocaleString()} accepted</small></article>
      <article class="lens-kpi"><span class="lens-kpi-label">Deferred</span><strong>${Number(data.deferred || 0).toLocaleString()}</strong><small>Waiting for the next delivery attempt</small></article>
      <article class="lens-kpi"><span class="lens-kpi-label">Bounced</span><strong>${Number(data.bounced || 0).toLocaleString()}</strong><small>Permanent delivery failures</small></article>
      <article class="lens-kpi"><span class="lens-kpi-label">Queue p95</span><strong>${lensNumber(data.queue?.p95AgeMinutes || 0, "minutes")}</strong><small>${Number(data.queue?.depth || 0).toLocaleString()} deferred events · ${Number(data.queue?.distinctQueues || 0)} queues</small></article>
    </div>
    <div class="lens-grid cols-7-5">
      <section class="lens-panel">${lensSectionHead("Domain scorecard", "Top domains by delivered volume")}<div class="table-wrap"><div class="table-scroll"><table class="data lens-table"><thead><tr><th>Domain</th><th>Delivered</th><th>Deferred</th><th>Bounced</th><th>Rejected</th><th>Rate</th></tr></thead><tbody>${scorecard.length ? scorecard.map((row) => `<tr tabindex="0" data-lens-domain="${lensEsc(row.domain)}"><td><b>${lensEsc(row.domain || "Unknown")}</b></td><td>${Number(row.delivered || 0).toLocaleString()}</td><td>${Number(row.deferred || 0).toLocaleString()}</td><td>${Number(row.bounced || 0).toLocaleString()}</td><td>${Number(row.rejected || 0).toLocaleString()}</td><td>${Number(row.deliveryRate || 0).toFixed(1)}%</td></tr>`).join("") : `<tr><td colspan="6"><div class="lens-empty-mini">No delivery events in this window.</div></td></tr>`}</tbody></table></div></div></section>
      <section class="lens-panel">${lensSectionHead("Auth record health", "Verified hosted domains")}<div class="lens-auth-grid">${(data.authHealth || []).map((metric) => `<div><span>${lensEsc(metric.name)}</span><b>${Number(metric.value || 0).toFixed(0)}%</b><span class="lens-meter"><i style="width:${Math.max(2, Number(metric.value || 0))}%"></i></span></div>`).join("") || `<div class="lens-empty-mini">No hosted domains.</div>`}</div></section>
    </div>
    ${lensHealthCard(lensState.data?.health)}
    ${lensChangesView(lensState.data?.changes)}`;
}

function lensHealthCard(health) {
  const metrics = health?.metrics || [];
  return `<section class="lens-panel">${lensSectionHead("Service health", "Workers, add-ons and resource headroom")}${metrics.length ? `<div class="lens-auth-grid">${metrics.map((metric) => `<div><span>${lensEsc(metric.name)}</span><b>${lensNumber(metric.value, metric.unit)}</b><small>${Number(metric.sampleCount || 0).toLocaleString()} samples</small></div>`).join("")}</div>` : `<div class="lens-empty-mini">No worker, add-on or resource observations in this window.</div>`}</section>`;
}

function lensChangesView(changes) {
  const stories = changes?.stories || [];
  return `<section class="lens-panel">${lensSectionHead("Change stories", "Events within ±60 minutes of a control-plane change")}${stories.length ? `<ul class="lens-change-list">${stories.map((story) => `<li><button type="button" class="lens-change" data-lens-change="${lensEsc(story.correlationId)}"><span class="lens-change-mark">${icon("refresh")}</span><span><b>${lensEsc(story.title)}</b><small>${lensEsc(story.occurredAt)} · ${lensEsc(story.confidence)} · ${Number(story.events || 0)} events</small></span></button></li>`).join("")}</ul>` : `<div class="lens-empty-mini">No correlated changes in this window.</div>`}</section>`;
}

function lensCostView(data) {
  const cost = data.cost || {};
  const metrics = [...(cost.perMailbox || []), ...(cost.utilization || []), ...(cost.storageForecast || []), ...(cost.budgetBurn || []), ...(cost.quotaNear || [])];
  const domainRows = cost.perDomain || [];
  const saved = (cost.aiSavedTime || [])[0];
  return `${lensKpis(metrics)}
    <div class="lens-grid cols-7-5">
      <section class="lens-panel">${lensSectionHead("Cost allocation", "Per-domain mailbox cost · estimated")}<div class="table-wrap"><div class="table-scroll"><table class="data lens-table"><thead><tr><th>Domain</th><th>Cost / mailbox</th><th>Samples</th></tr></thead><tbody>${domainRows.length ? domainRows.map((metric) => `<tr tabindex="0" data-lens-domain="${lensEsc(metric.dimensions?.domain || "")}"><td><b>${lensEsc(metric.dimensions?.domain || "Unknown")}</b></td><td>${lensNumber(metric.value, "usd")}</td><td>${Number(metric.sampleCount || 0).toLocaleString()}</td></tr>`).join("") : `<tr><td colspan="3"><div class="lens-empty-mini">No mailbox cost data in this window.</div></td></tr>`}</tbody></table></div></div></section>
      <section class="lens-panel">${lensSectionHead("AI cost and value", "Estimated saved time is labelled as an estimate")}<dl class="detail-list">${(cost.aiSpend || []).map((metric) => `<div class="detail-row"><span>${lensEsc(metric.dimensions?.feature || "AI")}</span><b>${lensNumber(metric.value, "usd")}</b></div>`).join("") || `<div class="lens-empty-mini">No AI usage this month.</div>`}${saved ? `<div class="detail-row"><span>Estimated time saved</span><b>${lensNumber(saved.value, "hours")}</b></div>` : ""}</dl></section>
    </div>`;
}

function lensComplianceView(data) {
  if (lensState.locks?.compliance) return lensFeatureLock(lensState.locks.compliance, "Compliance coverage");
  const coverage = data.coverage || [];
  return `<div class="lens-grid cols-7-5">
    <section class="lens-panel">${lensSectionHead("Coverage", "What is protected, and what is excluded")}<div class="lens-coverage-list">${coverage.map((item) => `<div class="lens-coverage"><div><b>${lensEsc(item.label)}</b><small>${lensEsc(item.source)}${item.excluded ? ` · ${Number(item.excluded).toLocaleString()} excluded` : ""}</small></div><span class="lens-coverage-value">${item.unit === "percent" ? `${Number(item.value || 0).toFixed(0)}%` : Number(item.value || 0).toLocaleString()}</span><button class="btn small secondary" type="button" data-lens-drill="${lensEsc(item.drill)}">Open</button></div>`).join("")}</div></section>
    <section class="lens-panel">${lensSectionHead("Evidence pack", "Signed JSON with source, window and digest")}<p class="muted lens-copy">Generate a signed compliance evidence pack from the current coverage. Every pack records its SHA-256, signature and key id.</p>${can("analytics.export") ? `<button class="btn primary" type="button" data-lens-evidence>${icon("lock")}Generate evidence pack</button>` : ""}<div id="lensEvidenceResult" class="lens-evidence-result"></div></section>
  </div>`;
}

function lensReportsView(data) {
  const reports = data.reports || [];
  const benchmarks = data.benchmark;
  const forecasts = data.forecasts || [];
  const locks = lensState.locks || {};
  const reportsPanel = locks.reports
    ? lensFeatureLock(locks.reports, "Scheduled digests")
    : `<section class="lens-panel">${lensSectionHead("Scheduled digests", "Signed CSV/JSON reports delivered on a cadence", can("analytics.manage") ? `<button class="btn primary small" type="button" data-lens-new-report>${icon("plus")}New report</button>` : "")}
      ${reports.length ? `<div class="table-wrap"><div class="table-scroll"><table class="data lens-table"><thead><tr><th>Name</th><th>Cadence</th><th>Format</th><th>Next run</th><th>Status</th></tr></thead><tbody>${reports.map((report) => `<tr><td><b>${lensEsc(report.name)}</b></td><td>${lensEsc(report.cadence)}</td><td>${lensEsc(report.format)}</td><td>${lensEsc(report.nextRunAt ? formatDate(report.nextRunAt, { time: true }) : "—")}</td><td><span class="badge ${report.lastStatus === "sent" ? "active" : report.lastStatus === "failed" ? "danger" : "neutral"}">${lensEsc(report.lastStatus || "scheduled")}</span></td></tr>`).join("")}</tbody></table></div></div>` : `<div class="lens-empty"><span class="lens-empty-mark">${icon("list")}</span><h2>No scheduled digests</h2><p>Create a signed summary for leadership or auditors.</p></div>`}
    </section>`;
  const benchmarkPanel = locks.benchmarks
    ? lensFeatureLock(locks.benchmarks, "Benchmarks")
    : `<section class="lens-panel">${lensSectionHead("Benchmarks", "Anonymous cohort percentiles · opt-in")}${benchmarks && !benchmarks.suppressed ? `<div class="lens-benchmark"><span class="lens-benchmark-number">${Number(benchmarks.percentile || 0).toFixed(0)}<small>th</small></span><p>Your percentile in a cohort of ${Number(benchmarks.cohort?.tenants || 0)} tenants.</p></div>` : `<div class="lens-empty-mini">${icon("chart")}${benchmarks?.suppressionReason === "opt_in_required" ? "Benchmarks are opt-in. Enable them to compare against a k-anonymised cohort." : "The cohort is still forming (20 tenants required)."}</div>${can("analytics.manage") ? `<button class="btn secondary small" type="button" data-lens-benchmark-consent>${icon("check")}Enable benchmarks</button>` : ""}`}</section>`;
  return `<div class="lens-grid cols-7-5">${reportsPanel}${benchmarkPanel}</div>
  <section class="lens-panel">${lensSectionHead("Forecasts", "Linear projection · 30 and 90 days")}${forecasts.length ? `<div class="lens-forecast-grid">${forecasts.map((point) => `<div class="lens-forecast"><span>${point.horizonDays} days</span><b>${Math.round(point.projectedValue || 0).toLocaleString()}</b><small>Estimate · ±${Math.round((point.upperBound || 0) - (point.projectedValue || 0)).toLocaleString()}</small></div>`).join("")}</div>` : `<div class="lens-empty-mini">Need at least three daily observations to forecast.</div>`}${(data.forecastAccuracy || []).map((metric) => `<p class="lens-footnote">${lensEsc(metric.name)}: ${lensNumber(metric.value, metric.unit)} · ${Number(metric.sampleCount || 0)} evaluated forecasts</p>`).join("")}</section>
  ${locks.apiKeys ? lensFeatureLock(locks.apiKeys, "Analytics API") : lensApiKeysCard(data.apiKeys || [])}`;
}

function lensApiKeysCard(keys) {
  return `<section class="lens-panel">${lensSectionHead("Analytics API", "Scoped read keys for warehouse and BI jobs", can("analytics.manage") ? `<button class="btn primary small" type="button" data-lens-new-key>${icon("plus")}New key</button>` : "")}
    ${keys.length ? `<div class="table-wrap"><div class="table-scroll"><table class="data lens-table"><thead><tr><th>Name</th><th>Prefix</th><th>Last used</th><th></th></tr></thead><tbody>${keys.map((key) => `<tr><td><b>${lensEsc(key.name)}</b></td><td class="mono">${lensEsc(key.prefix)}…</td><td>${lensEsc(key.lastUsedAt ? formatDate(key.lastUsedAt, { time: true }) : "Never")}</td><td>${key.revokedAt ? `<span class="badge neutral">Revoked</span>` : can("analytics.manage") ? `<button class="btn small ghost" type="button" data-lens-revoke-key="${lensEsc(key.id)}">Revoke</button>` : ""}</td></tr>`).join("")}</tbody></table></div></div>` : `<div class="lens-empty-mini">${icon("key")}No analytics API keys yet.</div>`}</section>`;
}

function lensView() {
  const data = lensState.data || {};
  if (lensState.tab === "security") return lensSecurityView(data);
  if (lensState.tab === "deliverability") return lensDeliverabilityView(data);
  if (lensState.tab === "cost") return lensCostView(data);
  if (lensState.tab === "compliance") return lensComplianceView(data);
  return lensReportsView(data);
}

function lensPage() {
  return `<div class="lens-page">
    <header class="lens-head">
      <div><span class="eyebrow">Analytics</span><h1 class="page-title">Alt8Mail Lens</h1>
      <p class="page-sub">The connected story behind mail, security, cost and compliance for ${lensEsc(state.activeTenant?.name || "your organization")}.</p></div>
      <div class="head-actions"><span class="badge active">${icon("sparkles")}${lensEsc(state.license?.editionLabel || "Enterprise Edition")}</span></div>
    </header>
    <p class="page-purpose">${icon("info", "icon-sm")}<span>Every number has a source. Every chart opens a drill-through and a next action.</span></p>
    ${lensTabs()}
    ${lensToolbar()}
    <div id="lensContent">${lensView()}</div>
  </div>`;
}

async function renderLensAnalytics() {
  loading("Alt8Mail Lens");
  lensState.teaser = null;
  lensState.error = null;
  lensState.locks = {};
  try {
    await loadLensData();
    drawLens();
  } catch (error) {
    const lock = lensLockTeaser(error);
    if (lock) {
      lensState.locks[lensState.tab] = lock;
      lensState.data = lensState.data || {};
      drawLens();
      return;
    }
    if (error && error.code === "ANALYTICS_PLAN_REQUIRED" && error.details?.teaser) {
      lensState.teaser = error.details.teaser;
      $("#viewRoot").innerHTML = lensTeaserPage(lensState.teaser);
      bindLensTeaser();
      return;
    }
    lensState.error = error;
    $("#viewRoot").innerHTML = lensErrorPage(error?.message);
    bindLensCommon();
  }
}

async function loadLensData() {
  const query = `?window=${encodeURIComponent(lensState.window)}&group_by=${encodeURIComponent(lensState.groupBy)}`;
  if (lensState.tab === "security") {
    const [funnel, senders, anomalies] = await Promise.all([
      api("analytics/security/funnel" + query),
      api("analytics/security/senders" + query),
      api("analytics/security/anomalies" + query)
    ]);
    lensState.data = { ...funnel, senders: senders.senders || [], alerts: anomalies.alerts || funnel.alerts || [] };
    return;
  }
  if (lensState.tab === "deliverability") {
    const [data, changes, health] = await Promise.all([
      api("analytics/deliverability" + query),
      api("analytics/changes" + query),
      api("analytics/health" + query).catch(() => null)
    ]);
    lensState.data = { ...data, changes, health };
    return;
  }
  if (lensState.tab === "cost") {
    lensState.data = await api("analytics/cost" + query);
    return;
  }
  if (lensState.tab === "compliance") {
    try {
      lensState.data = await api("analytics/compliance/coverage" + query);
    } catch (error) {
      const lock = lensLockTeaser(error);
      if (!lock) throw error;
      lensState.locks.compliance = lock;
      lensState.data = {};
    }
    return;
  }
  const [reportsResult, benchmarkResult, forecastsResult, apiKeysResult] = await Promise.allSettled([
    api("analytics/reports"),
    api("analytics/benchmarks" + query),
    api("analytics/forecasts?metric=mail.delivered"),
    api("analytics/api-keys")
  ]);
  if (reportsResult.status === "rejected") {
    const lock = lensLockTeaser(reportsResult.reason);
    if (!lock) throw reportsResult.reason;
    lensState.locks.reports = lock;
  }
  const benchmarkLock = benchmarkResult.status === "rejected" ? lensLockTeaser(benchmarkResult.reason) : null;
  if (benchmarkLock) lensState.locks.benchmarks = benchmarkLock;
  const apiKeyLock = apiKeysResult.status === "rejected" ? lensLockTeaser(apiKeysResult.reason) : null;
  if (apiKeyLock) lensState.locks.apiKeys = apiKeyLock;
  const reports = reportsResult.status === "fulfilled" ? reportsResult.value : { reports: [] };
  const benchmark = benchmarkResult.status === "fulfilled" ? benchmarkResult.value : null;
  const forecasts = forecastsResult.status === "fulfilled" ? forecastsResult.value : null;
  const apiKeys = apiKeysResult.status === "fulfilled" ? apiKeysResult.value : { keys: [] };
  lensState.data = { reports: reports.reports || [], benchmark, forecasts: forecasts?.points || [], forecastAccuracy: forecasts?.accuracy || [], apiKeys: apiKeys.keys || [] };
}

function drawLens() {
  $("#viewRoot").innerHTML = lensPage();
  bindLensCommon();
  const content = $("#lensContent");
  if (!content) return;
  content.querySelectorAll("[data-lens-stage]").forEach((button) => {
    button.addEventListener("click", () => openLensStage(button.dataset.lensStage));
  });
  content.querySelectorAll("[data-lens-alert]").forEach((button) => {
    button.addEventListener("click", () => openLensAlert(button.dataset.lensAlert));
  });
  content.querySelectorAll("[data-lens-sender], [data-lens-domain]").forEach((row) => {
    row.addEventListener("click", () => openLensSender(row.dataset.lensSender || row.dataset.lensDomain));
  });
  content.querySelector("[data-lens-evidence]")?.addEventListener("click", generateLensEvidence);
  content.querySelector("[data-lens-new-report]")?.addEventListener("click", openLensReportModal);
  content.querySelector("[data-lens-benchmark-consent]")?.addEventListener("click", enableLensBenchmarks);
  content.querySelector("[data-lens-new-key]")?.addEventListener("click", openLensApiKeyModal);
  content.querySelectorAll("[data-lens-revoke-key]").forEach((button) => {
    button.addEventListener("click", () => revokeLensApiKey(button.dataset.lensRevokeKey));
  });
  content.querySelectorAll("[data-lens-drill]").forEach((button) => {
    button.addEventListener("click", () => {
      const route = { policies: "#/policies", compliance: "#/compliance", users: "#/users", audit: "#/audit" }[button.dataset.lensDrill] || "#/overview";
      location.hash = route;
    });
  });
}

function bindLensCommon() {
  $$("[data-lens-tab]").forEach((button) => {
    button.addEventListener("click", () => {
      lensState.tab = button.dataset.lensTab;
      lensState.data = null;
      lensState.locks = {};
      renderLensAnalytics();
    });
  });
  $("#lensWindow")?.addEventListener("change", (event) => {
    lensState.window = event.target.value;
    lensState.data = null;
    renderLensAnalytics();
  });
  $("#lensGroupBy")?.addEventListener("change", (event) => {
    lensState.groupBy = event.target.value;
    lensState.data = null;
    renderLensAnalytics();
  });
  $("[data-lens-refresh]")?.addEventListener("click", renderLensAnalytics);
  $("[data-lens-export]")?.addEventListener("click", exportLens);
}

function bindLensTeaser() {
  $$("[data-lens-tab]").forEach((button) => button.remove());
}

function openLensStage(stageID) {
  const stages = lensState.data?.stages || [];
  const stage = stages.find((item) => item.id === stageID) || stages[0];
  if (!stage) return;
  openLensDrawer({
    kicker: "S1 · Security funnel",
    title: stage.label,
    rows: [["Events", Number(stage.count || 0).toLocaleString()], ["From delivered", `${Math.round((stage.rateFromStart || 0) * 100)}%`], ["From previous stage", `${Math.round((stage.rateFromPrevious || 0) * 100)}%`]],
    source: "Event: security funnel · Rollup: analytics_events · " + lensWindowLabel(),
    actions: [["Open message trace", "#/trace"], ["Review reports", "#/compliance"]]
  });
}

function openLensAlert(alertID) {
  const alert = (lensState.data?.alerts || []).find((item) => item.id === alertID);
  if (!alert) return;
  openLensDrawer({
    kicker: `${alert.metricId || "Lens"} · Anomaly`,
    title: alert.title,
    rows: [["Severity", alert.severity], ["Summary", alert.summary], ["Status", alert.status || "open"]],
    source: "Event: analytics_events · Alert derived from a 28-day baseline",
    actions: [["Open audit log", "#/audit"], ["Review security", "#/compliance"]]
  });
}

function openLensSender(domain) {
  openLensDrawer({
    kicker: "S5/S6 · Sender intelligence",
    title: domain || "Unknown sender",
    rows: [["Sender domain", domain || "Unknown"], ["Window", lensWindowLabel()], ["Next step", "Review reports and blocklist membership"]],
    source: "Event: security.report.created / security.block.added · Rollup: analytics_events",
    actions: [["Open message trace", "#/trace"], ["Review blocklist", "#/compliance"]]
  });
}

function openLensDrawer({ kicker, title, rows, source, actions }) {
  closeLensDrawer();
  const root = document.getElementById("lensDrawerRoot");
  root.innerHTML = `<div class="lens-drawer-backdrop" data-lens-close></div>
    <aside class="lens-drawer" role="dialog" aria-modal="true" aria-labelledby="lensDrawerTitle">
      <header class="lens-drawer-head"><div><span class="eyebrow">${lensEsc(kicker)}</span><h2 id="lensDrawerTitle">${lensEsc(title)}</h2></div><button class="icon-button" type="button" data-lens-close aria-label="Close drawer">${icon("x")}</button></header>
      <div class="lens-drawer-body"><dl class="detail-list">${rows.map(([label, value]) => `<div class="detail-row"><span>${lensEsc(label)}</span><b>${lensEsc(value)}</b></div>`).join("")}</dl><p class="lens-source-line">${icon("info", "icon-sm")}${lensEsc(source)}</p></div>
      <footer class="lens-drawer-foot"><button class="btn secondary" type="button" data-lens-close>Close</button>${actions.map(([label, href]) => `<a class="btn primary" href="${href}">${lensEsc(label)}</a>`).join("")}</footer>
    </aside>`;
  root.hidden = false;
  const focusables = root.querySelectorAll("button, a[href]");
  focusables[1]?.focus();
  root.querySelectorAll("[data-lens-close]").forEach((button) => button.addEventListener("click", closeLensDrawer));
  root.onkeydown = (event) => {
    if (event.key === "Escape") closeLensDrawer();
    if (event.key !== "Tab") return;
    const list = root.querySelectorAll("button, a[href]");
    if (!list.length) return;
    const first = list[0];
    const last = list[list.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
  };
}

function closeLensDrawer() {
  const root = document.getElementById("lensDrawerRoot");
  if (!root) return;
  root.hidden = true;
  root.innerHTML = "";
  root.onkeydown = null;
}

async function exportLens() {
  try {
    const result = await api("analytics/export", { method: "POST", body: { dataset: lensState.tab === "cost" ? "cost" : lensState.tab, format: "csv", window: lensState.window } });
    const link = document.createElement("a");
    link.href = "./api" + result.downloadUrl.replace("/admin/api", "");
    link.download = "";
    document.body.appendChild(link);
    link.click();
    link.remove();
    toast(`Export ready · ${Number(result.rows || 0).toLocaleString()} rows`);
  } catch (error) { showError(error); }
}

async function generateLensEvidence() {
  try {
    const result = await api("analytics/compliance/evidence-pack", { method: "POST", body: { packType: "compliance", window: lensState.window } });
    const host = document.getElementById("lensEvidenceResult");
    if (host) host.innerHTML = `<div class="lens-evidence-ready">${icon("check")}Evidence pack ready · SHA-256 ${lensEsc((result.sha256 || "").slice(0, 16))}…<a class="btn small secondary" href="./api${result.downloadUrl.replace("/admin/api", "")}" download>Download</a></div>`;
    toast("Signed evidence pack ready");
  } catch (error) { showError(error); }
}

function openLensReportModal() {
  openModal({
    title: "New Lens digest",
    subtitle: "Schedule a signed CSV or JSON summary for leadership or auditors.",
    body: `<form id="lensReportForm"><div class="field-row"><label class="field"><span>Name</span><input id="lensReportName" placeholder="Weekly security brief" required></label><label class="field"><span>Cadence</span><select id="lensReportCadence"><option value="weekly">Weekly</option><option value="daily">Daily</option><option value="monthly">Monthly</option></select></label></div><label class="field"><span>Recipients</span><input id="lensReportRecipients" placeholder="ciso@example.com, ops@example.com" required></label><div class="field-row"><label class="field"><span>Format</span><select id="lensReportFormat"><option value="csv">CSV</option><option value="json">JSON</option></select></label><label class="field"><span>Sign digest</span><select id="lensReportSigned"><option value="true">Yes</option><option value="false">No</option></select></label></div></form>`,
    footer: `<button class="btn secondary" data-modal-close>Cancel</button><button class="btn primary" id="lensReportSubmit">Create schedule</button>`,
    onMount: () => {
      $("#lensReportSubmit")?.addEventListener("click", async (event) => {
        const recipients = ($("#lensReportRecipients")?.value || "").split(",").map((value) => value.trim()).filter(Boolean);
        setBusy(event.currentTarget, true, "Saving…");
        try {
          await api("analytics/reports", { method: "POST", body: { name: $("#lensReportName").value.trim(), cadence: $("#lensReportCadence").value, format: $("#lensReportFormat").value, recipients, sections: ["security", "deliverability", "cost", "compliance"], signed: $("#lensReportSigned").value === "true" } });
          closeModal();
          toast("Lens digest scheduled");
          renderLensAnalytics();
        } catch (error) { showError(error); setBusy(event.currentTarget, false); }
      });
    }
  });
}

function openLensApiKeyModal() {
  openModal({
    title: "New analytics API key",
    subtitle: "The key is shown once. It can only read the 30-day analytics summary.",
    body: `<label class="field"><span>Key name</span><input id="lensApiKeyName" placeholder="Warehouse sync" required></label>`,
    footer: `<button class="btn secondary" data-modal-close>Cancel</button><button class="btn primary" id="lensApiKeySubmit">Create key</button>`,
    onMount: () => {
      $("#lensApiKeySubmit")?.addEventListener("click", async (event) => {
        setBusy(event.currentTarget, true, "Creating…");
        try {
          const result = await api("analytics/api-keys", { method: "POST", body: { name: $("#lensApiKeyName").value.trim() } });
          closeModal();
          await openModal({
            title: "Copy the analytics API key",
            subtitle: "This token will not be shown again.",
            body: `<label class="field"><span>Token</span><input class="input mono" readonly value="${lensEsc(result.token)}"></label>`,
            footer: `<button class="btn primary" data-modal-close>Done</button>`
          });
          renderLensAnalytics();
        } catch (error) { showError(error); setBusy(event.currentTarget, false); }
      });
    }
  });
}

async function revokeLensApiKey(id) {
  if (!(await confirmDialog("Revoke analytics key", "Warehouse and BI jobs using this key will stop immediately.", "Revoke key"))) return;
  try {
    await api("analytics/api-keys/" + encodeURIComponent(id), { method: "DELETE" });
    toast("Analytics key revoked");
    renderLensAnalytics();
  } catch (error) { showError(error); }
}

async function enableLensBenchmarks() {
  try {
    await api("analytics/benchmarks/consent", { method: "POST", body: { enabled: true } });
    toast("Benchmarks enabled · cohort results suppress below 20 tenants");
    renderLensAnalytics();
  } catch (error) { showError(error); }
}

window.renderLensAnalytics = renderLensAnalytics;
