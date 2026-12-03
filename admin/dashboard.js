/*
 * Alt8Mail Admin Portal — tenant dashboards.
 *
 * Three dashboard intents share one widget registry. Widgets read the tenant
 * statistics already loaded by admin.js plus the additive /dashboard and
 * /me/dashboard endpoints. Layout choices persist per administrator and
 * tenant; no sample numbers are used.
 */
(function () {
  "use strict";

  var PRESETS = {
    essentials: {
      tier: "Pro",
      title: "Essentials",
      description: "Mailbox health, setup and the numbers a small team checks first.",
      widgets: ["essentials-health", "setup", "usage", "signins", "top-mailboxes", "activity"]
    },
    operations: {
      tier: "Business",
      title: "Mail operations",
      description: "The daily operating view: work, flow, domains and quarantine.",
      widgets: ["signal", "open-work", "activity", "mail-flow", "coverage", "domain-health", "quarantine"]
    },
    security: {
      tier: "Enterprise",
      title: "Security & compliance",
      description: "Identity coverage, sign-in volume, audit and compliance capability.",
      widgets: ["security-signal", "risk-queue", "mfa-coverage", "audit-trail", "auth-volume", "retention"]
    }
  };

  var WIDGETS = [
    { id: "essentials-health", title: "Mailbox health", category: "Mailbox", span: 12, bare: true, render: healthBand },
    { id: "setup", title: "Setup checklist", category: "Mailbox", span: 7, note: "Next steps", render: setupBody, action: link("#/policies", "Review policies") },
    { id: "usage", title: "Edition usage", category: "Edition", span: 5, note: "Current license", render: usageBody, action: link("#/settings", "License") },
    { id: "signins", title: "Recent sign-ins", category: "Identity", span: 5, note: "Latest", render: signInsBody, action: link("#/audit", "Audit log") },
    { id: "top-mailboxes", title: "Top mailboxes", category: "Mailbox", span: 7, note: "By storage", render: topMailboxesBody, action: link("#/users", "All users") },
    { id: "activity", title: "Recent activity", category: "Audit", span: 4, note: "Live", render: auditBody, action: link("#/audit", "Audit log") },
    { id: "signal", title: "Tenant signals", category: "Mail", span: 12, bare: true, render: signalStrip },
    { id: "open-work", title: "Open work", category: "Operations", span: 8, note: "Derived from tenant state", render: workTable, action: link("#/trace", "Trace") },
    { id: "mail-flow", title: "Mail flow", category: "Mail", span: 8, note: "Last 14 days · daily", render: mailFlowBody, action: link("#/trace", "Open trace") },
    { id: "coverage", title: "Policy coverage", category: "Governance", span: 4, render: coverageBody, action: link("#/policies", "Manage") },
    { id: "domain-health", title: "Domain health", category: "Domains", span: 7, note: "Live DNS state", render: domainHealthBody, action: link("#/domains", "Open domains") },
    { id: "quarantine", title: "Quarantine", category: "Security", span: 5, note: "Held mail", render: quarantineBody, action: link("#/quarantine", "Review") },
    { id: "security-signal", title: "Security posture", category: "Security", span: 12, bare: true, render: securityStrip },
    { id: "risk-queue", title: "Risk queue", category: "Security", span: 8, note: "Derived from tenant state", render: riskQueueBody, action: link("#/audit", "Audit log") },
    { id: "mfa-coverage", title: "MFA coverage", category: "Identity", span: 4, note: "Target 95%", render: mfaBody },
    { id: "auth-volume", title: "Sign-in volume", category: "Identity", span: 8, note: "Successful sign-ins · 14 days", render: authVolumeBody, action: link("#/audit", "Audit log") },
    { id: "audit-trail", title: "Audit trail", category: "Audit", span: 4, note: "Live", render: auditBody, action: link("#/audit", "Open audit") },
    { id: "retention", title: "Compliance capabilities", category: "Compliance", span: 12, note: "License entitlements", feature: "ediscovery", render: complianceBody, action: link("#/compliance", "Compliance") }
  ];

  var dashboard = {
    data: null,
    pref: {},
    custom: false,
    preset: "essentials",
    layout: [],
    builder: [],
    defaultTab: "auto",
    effectiveTab: "essentials",
    setup: null,
    builderDefaultTab: "auto"
  };

  var fmt;
  var shortDate;
  var timeFmt;
  function appLocale() { return window.A8M_I18N?.currentLocale?.() || undefined; }
  function rebuildFormatters() {
    var locale = appLocale();
    fmt = new Intl.NumberFormat(locale);
    shortDate = new Intl.DateTimeFormat(locale, { month: "short", day: "numeric" });
    timeFmt = new Intl.DateTimeFormat(locale, { hour: "2-digit", minute: "2-digit" });
  }
  rebuildFormatters();
  document.addEventListener("a8m:i18n", rebuildFormatters);

  function stateRef() { return state; }
  function tenant() { return stateRef().activeTenant || {}; }
  function stats() { return stateRef().stats || {}; }
  function license() { return stateRef().license || {}; }
  function q(selector) { return document.querySelector(selector); }
  function qa(selector) { return Array.from(document.querySelectorAll(selector)); }
  function num(value) { return fmt.format(Number(value || 0)); }
  function pct(value, digits) { var n = Number(value || 0); return (digits ? n.toFixed(digits) : String(Math.round(n))) + "%"; }
  function bytes(value) { return typeof formatBytes === "function" ? formatBytes(Number(value || 0)) : num(value) + " B"; }
  function planLabel() {
    var current = license();
    if (current.editionLabel) return current.editionLabel;
    var edition = String(current.edition || "community").toLowerCase();
    if (edition === "oss" || edition === "community") return "Community Edition";
    if (edition === "business") return "Business Edition";
    if (edition === "enterprise") return "Enterprise Edition";
    return edition.charAt(0).toUpperCase() + edition.slice(1) + " Edition";
  }
  function featureEnabled(key) {
    if (!key) return true;
    var state = stateRef();
    if (state.enterprise && Array.isArray(license().features) && license().features.indexOf(key) !== -1) return true;
    return Array.isArray(license().features) && license().features.indexOf(key) !== -1;
  }
  function link(href, label) {
    return '<a class="link-action" href="' + href + '">' + label + ' <svg class="icon-sm" aria-hidden="true"><use href="#i-chevron-right"></use></svg></a>';
  }
  function icon(name, cls) {
    return '<svg class="icon ' + (cls || "") + '" aria-hidden="true"><use href="#i-' + name + '"></use></svg>';
  }
  function warnState(ok, warn) {
    if (ok) return "good";
    return warn ? "warn" : "danger";
  }

  /* ---------- data ---------- */

  async function load() {
    if (typeof loadBootstrap === "function") await loadBootstrap();
    var dash = await api("dashboard?days=14");
    dashboard.data = dash || {};
    var pref = {};
    var stored = {};
    try {
      stored = await api("me/dashboard") || {};
      pref = stored.dashboard || {};
    } catch (error) { pref = {}; }
    dashboard.pref = pref;
    dashboard.custom = pref.preset === "custom" && Array.isArray(pref.layout) && pref.layout.length > 0;
    dashboard.layout = Array.isArray(pref.layout) && pref.layout.length ? pref.layout.slice() : [];
    dashboard.setup = stored.setup || null;
    dashboard.defaultTab = stored.defaultTab || "auto";
    dashboard.effectiveTab = stored.effectiveTab || "";
    var setupComplete = Boolean(dashboard.setup && dashboard.setup.complete);
    var fallbackTab = dashboard.defaultTab === "auto"
      ? (setupComplete ? "operations" : "essentials")
      : dashboard.defaultTab;
    dashboard.preset = dashboard.effectiveTab || fallbackTab;
    if (dashboard.preset === "custom" && !dashboard.custom) dashboard.preset = "operations";
    if (dashboard.preset !== "custom" && !PRESETS[dashboard.preset]) dashboard.preset = dashboard.effectiveTab || "essentials";
    dashboard.builderDefaultTab = dashboard.defaultTab;
  }

  function widgetById(id) {
    return WIDGETS.find(function (widget) { return widget.id === id; });
  }

  function currentIds() {
    var ids;
    if (dashboard.preset === "custom" && dashboard.layout.length) ids = dashboard.layout.slice();
    else ids = (PRESETS[dashboard.preset] || PRESETS.operations).widgets.slice();
    return ids.filter(function (id) {
      var widget = widgetById(id);
      return widget && featureEnabled(widget.feature);
    });
  }

  /* ---------- shared markup ---------- */

  function pageHead() {
    var date = new Intl.DateTimeFormat(appLocale(), { day: "numeric", month: "long", year: "numeric" }).format(new Date());
    var actions = (typeof can === "function" && can("users.create") ? '<button class="btn primary" type="button" data-action="new-user">' + icon("plus") + 'Add user</button>' : "") +
      '<button class="btn ghost" type="button" data-customize-dashboard title="Choose widgets, order them and save the default view.">' + icon("sliders") + 'Customize</button>';
    return '<header class="page-head"><div><h1 class="page-title">Dashboard</h1>' +
      '<p class="page-sub">' + escape(tenant().name || "Organization") + ' <span class="sep">·</span> ' + (window.A8M_I18N?.t(planLabel()) || planLabel()) + ' <span class="sep">·</span> ' + date + '</p>' +
      '<p class="page-purpose">' + icon("info", "icon-sm") + '<span>Choose the view that matches your day, then shape the widgets and save it as your default.</span></p>' +
      '</div><div class="head-actions">' + actions + '</div></header>';
  }

  function escape(value) {
    return String(value == null ? "" : value).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  }

  function presetIcon(id) {
    return { essentials: "sparkles", operations: "chart", security: "shield", custom: "sliders" }[id] || "grid";
  }

  function presetBadge(id) {
    if (id === "essentials") {
      if (!dashboard.setup) return "";
      if (dashboard.setup.complete) return '<span class="dash-tab-badge is-good">' + icon("check", "icon-sm") + '</span>';
      return '<span class="dash-tab-badge">' + Number(dashboard.setup.completed || 0) + " / " + Number(dashboard.setup.total || 0) + '</span>';
    }
    if (id === "operations") {
      var work = deriveWork(false).length;
      return work ? '<span class="dash-tab-badge is-warn">' + work + '</span>' : "";
    }
    if (id === "security") {
      var risks = deriveWork(true).length;
      return risks ? '<span class="dash-tab-badge is-danger">' + risks + '</span>' : "";
    }
    return "";
  }

  function tabMarkup(id, preset) {
    var active = dashboard.preset === id;
    return '<button class="dash-tab" type="button" role="tab" aria-selected="' + active + '" data-dash-preset="' + id + '" aria-label="' +
      escape((preset ? preset.tier + " " + preset.title : "My dashboard")) + '">' +
      '<span class="dash-tab-icon">' + icon(presetIcon(id), "icon-sm") + '</span>' +
      '<span class="dash-tab-copy"><span class="dash-tier">' + (preset ? preset.tier : "Saved") + '</span><span class="dash-name">' + (preset ? preset.title : "My dashboard") + '</span></span>' +
      presetBadge(id) + '</button>';
  }

  function widgetMarkup(widget) {
    if (!widget) return "";
    if (widget.bare) {
      return '<section class="dash-widget is-bare" data-widget-id="' + widget.id + '" style="grid-column:span ' + widget.span + '" aria-label="' + escape(widget.title) + '">' + widget.render() + '</section>';
    }
    return '<section class="dash-widget" data-widget-id="' + widget.id + '" style="grid-column:span ' + widget.span + '" aria-labelledby="widget-' + widget.id + '">' +
      '<header class="widget-head"><div class="widget-title"><h2 id="widget-' + widget.id + '">' + escape(widget.title) + '</h2>' +
      (widget.note ? '<span class="widget-note">' + escape(widget.note) + '</span>' : '') + '</div>' +
      (widget.action ? '<div class="section-actions">' + widget.action + '</div>' : '') + '</header>' +
      '<div class="widget-body">' + widget.render() + '</div></section>';
  }

  function markup() {
    var ids = currentIds();
    if (!ids.length) ids = PRESETS.operations.widgets;
    var preset = PRESETS[dashboard.preset];
    var customTab = dashboard.custom || dashboard.preset === "custom";
    var defaultLabel = dashboard.defaultTab === "auto"
      ? "Default · Auto"
      : "Default · " + (PRESETS[dashboard.defaultTab] ? PRESETS[dashboard.defaultTab].tier + " " + PRESETS[dashboard.defaultTab].title : "My dashboard");
    var defaultHint = dashboard.defaultTab === "auto"
      ? "Auto · Pro until setup is complete, then Business"
      : (preset ? preset.description : "Your saved widget layout.");
    return '<div class="dash-page">' + pageHead() +
      '<div class="dash-switcher"><div class="dash-tabs" role="tablist" aria-label="Dashboard presets">' +
      Object.keys(PRESETS).map(function (key) { return tabMarkup(key, PRESETS[key]); }).join("") +
      (customTab ? tabMarkup("custom", null) : "") +
      '</div><span class="dash-switcher-hint">' + escape(preset ? preset.description : "Your saved widget layout.") + '</span><span class="dash-default" title="' + escape(defaultHint) + '">' + icon("info", "icon-sm") + escape(defaultLabel) + '</span></div>' +
      '<div class="dashboard-grid">' + ids.map(function (id) { return widgetMarkup(widgetById(id)); }).join("") + '</div></div>';
  }

  function bind() {
    qa("[data-dash-preset]").forEach(function (button) {
      button.addEventListener("click", function () {
        dashboard.preset = button.dataset.dashPreset;
        paint();
      });
    });
    q("[data-customize-dashboard]")?.addEventListener("click", openBuilder);
    q("[data-setup-guide]")?.addEventListener("click", function () { setSetupGuide("reset"); });
  }

  function paint() {
    q("#viewRoot").innerHTML = markup();
    bind();
    mountSetupCoach();
  }

  async function render() {
    if (typeof loading === "function") loading("Dashboard");
    try {
      await load();
      paint();
    } catch (error) {
      if (typeof viewError === "function") viewError(error);
      else q("#viewRoot").innerHTML = '<div class="error-panel">Could not load the dashboard.</div>';
    }
  }

  /* ---------- widgets ---------- */

  function healthBand() {
    var s = stats();
    var users = s.users || {};
    var domains = s.domains || {};
    var posture = s.posture || {};
    var storage = s.storage || {};
    var healthy = Number(domains.total || 0) - Number(domains.pending || 0);
    return '<div class="health-band"><div class="health-lead"><span class="eyebrow">Mailbox health</span>' +
      '<h2><b>' + num(users.total) + '</b> <span>mailboxes</span>, <b>' + pct(posture.mfaCoverage) + '</b> <span>MFA coverage</span></h2>' +
      '<p>' + (Number(users.mfa || 0) ? num(Math.max(0, Number(posture.mfaTarget || 0) - Number(posture.mfaUsers || 0))) + ' active users still need an authenticator.' : 'No active users yet.') + '</p>' +
      link("#/users", "Open users") + '</div><div class="health-metrics">' +
      '<div class="health-metric"><span class="metric-kicker">Active</span><strong>' + num(users.active) + '</strong><span class="metric-foot"><span>of</span> ' + num(users.total) + '</span></div>' +
      '<div class="health-metric"><span class="metric-kicker">Storage</span><strong>' + bytes(storage.usedBytes) + '</strong><span class="metric-foot"><span>of</span> ' + bytes(storage.quotaBytes) + '</span></div>' +
      '<div class="health-metric"><span class="metric-kicker">Domains</span><strong>' + num(healthy) + ' / ' + num(domains.total) + '</strong><span class="metric-foot">healthy</span></div>' +
      '<div class="health-metric"><span class="metric-kicker">MFA</span><strong>' + pct(posture.mfaCoverage) + '</strong><span class="metric-foot">enrolled</span></div></div></div>';
  }

  function setupFallbackSteps() {
    var s = stats();
    var domains = s.domains || {};
    var users = s.users || {};
    var posture = s.posture || {};
    var totalDomains = Number(domains.total || 0);
    var pending = Number(domains.pending || 0);
    var totalUsers = Number(users.total || 0);
    return [
      { key: "domain", label: "Add a verified domain", description: "Add a domain you own so mail can be routed to this organization.", meta: num(totalDomains) + " configured", done: totalDomains > 0, href: "#/domains", action: "Open domains" },
      { key: "dns", label: "Verify DNS and DMARC", description: "Publish MX, SPF, DKIM and DMARC, then recheck the domain.", meta: pending ? num(pending) + " pending" : "All verified", done: totalDomains > 0 && pending === 0, href: "#/domains", action: "Review DNS" },
      { key: "team", label: "Invite your team", description: "Create a second account or send an invitation.", meta: num(totalUsers) + " accounts", done: totalUsers > 1, href: "#/users", action: "Invite people" },
      { key: "mfa", label: "Reach 90% MFA coverage", description: "Enroll at least 90% of active users in an authenticator.", meta: pct(posture.mfaCoverage) + " enrolled", done: Number(posture.mfaCoverage) >= 90, href: "#/policies", action: "Review policies" },
      { key: "delegate", label: "Delegate administration", description: "Add another owner or administrator, or assign a delegated role.", meta: num(posture.adminAccounts) + " administrators", done: Number(posture.adminAccounts) > 1, href: "#/roles", action: "Review roles" }
    ];
  }

  function setupSteps() {
    if (dashboard.setup && Array.isArray(dashboard.setup.steps) && dashboard.setup.steps.length) return dashboard.setup.steps;
    return setupFallbackSteps();
  }

  function setupBody() {
    var steps = setupSteps();
    var completed = dashboard.setup ? Number(dashboard.setup.completed || 0) : steps.filter(function (step) { return step.done; }).length;
    var total = steps.length || 1;
    var percent = dashboard.setup && Number.isFinite(Number(dashboard.setup.percent)) ? Number(dashboard.setup.percent) : Math.round((completed / total) * 100);
    var nextKey = dashboard.setup && dashboard.setup.next ? dashboard.setup.next : (steps.find(function (step) { return !step.done; }) || {}).key;
    var complete = completed === steps.length;
    return '<div class="setup-shell">' +
      '<div class="setup-progress-head"><div class="setup-ring" style="--setup-value:' + Math.max(0, Math.min(100, percent)) + '" role="img" aria-label="' + percent + '% complete"><span>' + percent + '%</span></div>' +
      '<div class="setup-progress-copy"><b>' + completed + ' of ' + steps.length + ' complete</b><small>' + (complete ? "Setup complete. Business Mail Operations is now your default view." : "Finish setup to unlock Business Mail Operations as your default.") + '</small></div></div>' +
      '<div class="setup-track"><span style="width:' + percent + '%"></span></div>' +
      '<ul class="checklist">' + steps.map(function (step) {
        var done = Boolean(step.done);
        var isNext = !done && step.key === nextKey;
        return '<li class="check-item ' + (done ? "is-done" : isNext ? "is-next" : "") + '">' +
          '<a class="check-link" href="' + escape(step.href || "#/overview") + '">' +
          '<span class="check-mark">' + (done ? icon("check", "icon-sm") : isNext ? icon("chevron-right", "icon-sm") : "") + '</span>' +
          '<span class="check-copy"><b>' + escape(step.label) + '</b><small>' + escape(step.description || "") + '</small><span class="check-meta">' + escape(step.meta || "") + '</span></span>' +
          '<span class="check-state">' + (done ? "Done" : isNext ? "Next" : "Pending") + '</span>' +
          '<span class="check-go">' + icon("chevron-right", "icon-sm") + '</span></a></li>';
      }).join("") + '</ul>' +
      '<div class="setup-foot"><span>' + icon("sparkles", "icon-sm") + (complete ? "Setup complete" : "Need a nudge?") + '</span>' + (complete ? "" : '<button class="link-action" type="button" data-setup-guide>Show setup guide</button>') + '</div>' +
      '</div>';
  }

  function setupCoachVisible() {
    var setup = dashboard.setup;
    return Boolean(setup && !setup.complete && setup.reminder && setup.reminder.visible);
  }

  function setupNextStep() {
    if (!dashboard.setup) return null;
    var steps = setupSteps();
    var key = dashboard.setup.next;
    return steps.find(function (step) { return step.key === key; }) || steps.find(function (step) { return !step.done; }) || null;
  }

  function removeSetupCoach() {
    qa(".setup-coach").forEach(function (node) { node.remove(); });
  }

  function mountSetupCoach() {
    removeSetupCoach();
    var view = q("#viewRoot");
    var widget = q('[data-widget-id="setup"]');
    if (!view || !widget || !setupCoachVisible()) return;
    var next = setupNextStep();
    if (!next) return;
    var percent = Number(dashboard.setup.percent || 0);
    var coach = document.createElement("aside");
    coach.className = "setup-coach";
    coach.dataset.placement = "right";
    coach.setAttribute("role", "complementary");
    coach.setAttribute("aria-label", "Setup guide");
    coach.innerHTML = '<button class="setup-coach-close" type="button" data-setup-dismiss aria-label="Dismiss setup guide">' + icon("x", "icon-sm") + '</button>' +
      '<span class="setup-coach-eyebrow">' + icon("sparkles", "icon-sm") + 'Setup guide</span>' +
      '<h3>You&rsquo;re ' + percent + '% set up</h3>' +
      '<p>' + Number(dashboard.setup.completed || 0) + ' of ' + Number(dashboard.setup.total || 0) + ' steps done. Finish setup to make Business Mail Operations your default view.</p>' +
      '<div class="setup-coach-next"><span>Next step</span><b>' + escape(next.label) + '</b><small>' + escape(next.description || "") + '</small></div>' +
      '<div class="setup-coach-progress"><span style="width:' + Math.max(6, Math.min(100, percent)) + '%"></span></div>' +
      '<div class="setup-coach-actions"><a class="btn primary small" href="' + escape(next.href || "#/overview") + '">Do this next ' + icon("chevron-right", "icon-sm") + '</a><button class="btn secondary small" type="button" data-setup-remind>Remind me later</button><button class="btn ghost small" type="button" data-setup-dismiss>Dismiss</button></div>';
    document.body.appendChild(coach);
    qa("[data-setup-dismiss]", coach).forEach(function (button) {
      button.addEventListener("click", function () { setSetupGuide("dismiss"); });
    });
    qa("[data-setup-remind]", coach).forEach(function (button) {
      button.addEventListener("click", function () { setSetupGuide("remind_later"); });
    });
    requestAnimationFrame(positionSetupCoach);
    setTimeout(positionSetupCoach, 120);
  }

  function positionSetupCoach() {
    var coach = q(".setup-coach");
    var widget = q('[data-widget-id="setup"]');
    if (!coach || !widget) return;
    var rect = widget.getBoundingClientRect();
    var viewport = document.documentElement.clientWidth || window.innerWidth;
    if (viewport < 900) {
      coach.classList.add("is-fixed");
      coach.dataset.placement = "bottom";
      coach.style.position = "fixed";
      coach.style.left = "16px";
      coach.style.right = "16px";
      coach.style.bottom = "16px";
      coach.style.top = "auto";
      coach.style.width = "auto";
      return;
    }
    coach.classList.remove("is-fixed");
    coach.style.position = "absolute";
    coach.style.right = "auto";
    coach.style.bottom = "auto";
    var width = Math.min(320, Math.max(240, viewport - 32));
    coach.style.width = width + "px";
    var left, top, placement = "right";
    if (viewport >= 1180) {
      left = rect.right + window.scrollX + 18;
      top = rect.top + window.scrollY + 18;
      if (left + width > window.scrollX + viewport - 16) {
        placement = "bottom";
        left = rect.right + window.scrollX - width;
        top = rect.bottom + window.scrollY + 14;
      }
    } else {
      placement = "bottom";
      left = Math.max(16 + window.scrollX, Math.min(rect.left + window.scrollX, window.scrollX + viewport - width - 16));
      top = rect.bottom + window.scrollY + 14;
    }
    coach.dataset.placement = placement;
    coach.style.left = left + "px";
    coach.style.top = top + "px";
  }

  async function setSetupGuide(action) {
    try {
      var result = await api("me/dashboard/setup", { method: "POST", body: { action: action } });
      if (result && result.setup) dashboard.setup = result.setup;
      if (action === "reset") {
        mountSetupCoach();
        window.toast?.("Setup guide restored.");
      } else {
        removeSetupCoach();
        window.toast?.(action === "dismiss" ? "Setup guide dismissed. You can reopen it from the checklist." : "We’ll remind you tomorrow.");
      }
    } catch (error) {
      window.toast?.(error.message || "Could not update the setup guide.", "error");
    }
  }

  window.addEventListener("resize", positionSetupCoach);
  window.addEventListener("scroll", positionSetupCoach, { passive: true });
  window.addEventListener("hashchange", removeSetupCoach);

  function usageBody() {
    var s = stats();
    var lic = license();
    var storage = s.storage || {};
    var seats = Number(lic.usedSeats || 0);
    var seatLimit = Number(lic.seats || 0);
    var seatPct = seatLimit > 0 ? Math.min(100, Math.round((seats / seatLimit) * 100)) : 0;
    var storagePct = Number(storage.quotaBytes) > 0 ? Math.min(100, Math.round((Number(storage.usedBytes) / Number(storage.quotaBytes)) * 100)) : 0;
    var flow = dashboard.data?.mailFlow?.totals || {};
    var totalFlow = Math.max(1, Number(flow.inbound || 0) + Number(flow.outbound || 0));
    var outboundShare = Math.round((Number(flow.outbound || 0) / totalFlow) * 100);
    return '<div class="usage-list">' +
      usageRow("Assigned seats", seatLimit > 0 ? num(seats) + " / " + num(seatLimit) : num(seats) + " / unlimited", seatLimit > 0 ? seatPct : 0, seatLimit > 0 ? seatPct + "% of assigned seats" : "No seat limit") +
      usageRow("Storage", bytes(storage.usedBytes) + " / " + bytes(storage.quotaBytes), storagePct, storagePct + "% of quota") +
      usageRow("Outbound · 14d", num(flow.outbound), outboundShare, outboundShare + "% of captured mail flow") +
      usageRow("Domains", num((s.domains || {}).total), Number((s.domains || {}).total) ? 100 : 0, num((s.domains || {}).pending) + " pending DNS") +
      '</div>';
  }
  function usageRow(label, value, percent, foot) {
    return '<div class="usage-row"><div class="usage-copy"><span>' + escape(label) + '</span><b>' + escape(value) + '</b></div><div class="usage-track"><span style="width:' + Math.max(0, Math.min(100, percent)) + '%"></span></div><small>' + escape(foot) + '</small></div>';
  }

  function signInsBody() {
    var rows = dashboard.data?.recentSignIns || [];
    if (!rows.length) return emptyState("shield", "No sign-ins recorded", "Successful sign-ins appear here after the first webmail session.");
    return '<div class="mini-table-wrap"><table class="mini-table" aria-label="Recent sign-ins"><thead><tr><th>Time</th><th>User</th><th>Device</th><th>Location</th><th>IP</th><th>Result</th></tr></thead><tbody>' +
      rows.map(function (row) {
        return '<tr><td class="mono">' + escape(timeFmt.format(new Date(row.createdAt))) + '</td><td>' + escape(row.actor || "User") + '</td><td class="muted">' + escape(row.device || "Unknown device") + '</td><td class="muted">' + escape(row.location?.label || "Unavailable") + '</td><td class="mono">' + escape(row.ip || "—") + '</td><td><span class="status good"><span class="dot good"></span>Allowed</span></td></tr>';
      }).join("") + '</tbody></table></div>';
  }

  function topMailboxesBody() {
    var rows = dashboard.data?.topMailboxes || [];
    if (!rows.length) return emptyState("users", "No mailboxes yet", "Create the first mailbox to start collecting usage.");
    return '<div class="mini-table-wrap"><table class="mini-table" aria-label="Top mailboxes"><thead><tr><th>Mailbox</th><th class="num">Storage</th><th class="num">Quota</th></tr></thead><tbody>' +
      rows.map(function (row) {
        var used = Number(row.usedBytes || 0);
        var quota = Number(row.quotaBytes || 0);
        var percent = quota > 0 ? Math.round((used / quota) * 100) : 0;
        return '<tr><td><a class="mini-identity" href="#/users/' + encodeURIComponent(row.id) + '"><span class="avatar">' + escape(row.initials || "") + '</span><span><b>' + escape(row.name) + '</b><small>' + escape(row.email) + '</small></span></a></td><td class="num">' + bytes(used) + '</td><td class="num">' + (quota > 0 ? percent + "%" : "—") + '</td></tr>';
      }).join("") + '</tbody></table></div>';
  }

  function auditBody() {
    var rows = (dashboard.data?.recentAudit || stats().recentAudit || []).slice(0, 6);
    if (!rows.length) return emptyState("list", "No administrative activity", "Changes to users, policy and security are recorded here.");
    return '<ol class="activity-list">' + rows.map(function (row) {
      var action = String(row.detail || row.action || "changed a setting").replace(/^admin\./, "").replace(/_/g, " ");
      return '<li class="activity-item"><span class="activity-time">' + escape(shortTime(row.createdAt)) + '</span><span class="activity-text"><b>' + escape(row.actor || "System") + '</b> ' + escape(action) + '<span class="activity-target">' + escape(row.target || "—") + '</span></span></li>';
    }).join("") + '</ol>';
  }
  function shortTime(value) {
    try { return timeFmt.format(new Date(value)); } catch (error) { return "—"; }
  }

  function signals() {
    var dash = dashboard.data || {};
    var flow = dash.mailFlow?.totals || {};
    var posture = stats().posture || {};
    var domains = stats().domains || {};
    var lic = license();
    var storage = stats().storage || {};
    var verified = Math.max(0, Number(domains.total || 0) - Number(domains.pending || 0));
    var seats = Number(lic.usedSeats || 0);
    var seatLimit = Number(lic.seats || 0);
    var seatPct = seatLimit > 0 ? Math.min(100, Math.round((seats / seatLimit) * 100)) : 0;
    var rate = Number(flow.deliveryRate ?? 100);
    return '<div class="signal" aria-label="Tenant signal summary">' +
      signalCell({ icon: "send", label: "Mail flow", value: rate.toFixed(2), unit: "%", detail: num(flow.inbound) + " in · " + num(flow.outbound) + " out", stateName: rate >= 99 ? "good" : rate >= 95 ? "warn" : "danger", progress: Math.min(100, rate), href: "#/trace" }) +
      signalCell({ icon: "shield", label: "Identity", value: pct(posture.mfaCoverage), detail: num(Math.max(0, Number(posture.mfaTarget || 0) - Number(posture.mfaUsers || 0))) + " users below MFA policy", stateName: Number(posture.mfaCoverage) >= 90 ? "good" : "warn", progress: Number(posture.mfaCoverage || 0), href: "#/users" }) +
      signalCell({ icon: "globe", label: "Domains", value: verified + " / " + num(domains.total), detail: Number(domains.pending) ? num(domains.pending) + " need DNS attention" : "All verified", stateName: Number(domains.pending) ? "warn" : "good", progress: Number(domains.total) ? Math.round((verified / Number(domains.total)) * 100) : 0, href: "#/domains" }) +
      signalCell({ icon: "key", label: "License", value: seatLimit > 0 ? String(seatPct) : num(seats), unit: seatLimit > 0 ? "%" : "", detail: seatLimit > 0 ? num(seats) + " of " + num(seatLimit) + " seats" : "No seat limit", stateName: lic.overLimit ? "danger" : seatLimit > 0 && seatPct >= 90 ? "warn" : "good", progress: seatLimit > 0 ? seatPct : 100, href: "#/settings" }) +
      '</div>';
  }
  function signalStrip() { return signals(); }
  function securityStrip() {
    var posture = stats().posture || {};
    var q = dashboard.data?.quarantine || {};
    var blocks = stats().blocklist || {};
    return '<div class="signal" aria-label="Security posture">' +
      signalCell({ icon: "shield", label: "MFA coverage", value: pct(posture.mfaCoverage), detail: num(posture.mfaUsers) + " of " + num(posture.mfaTarget) + " active users", stateName: Number(posture.mfaCoverage) >= 90 ? "good" : "warn", progress: Number(posture.mfaCoverage || 0), href: "#/users" }) +
      signalCell({ icon: "inbox", label: "Held mail", value: num(q.held), detail: num(q.reportsPending) + " threat reports pending", stateName: Number(q.held) ? "warn" : "good", progress: Math.min(100, Number(q.held || 0) * 5), href: "#/quarantine" }) +
      signalCell({ icon: "lock", label: "Blocked · 7d", value: num(blocks.blocksWeek ?? q.blocksWeek), detail: num(blocks.confirmed) + " confirmed threats", stateName: Number(blocks.blocksWeek ?? q.blocksWeek) ? "good" : "good", progress: 100, href: "#/quarantine" }) +
      signalCell({ icon: "users", label: "Administrators", value: num(posture.adminAccounts), detail: Number(posture.adminAccounts) > 1 ? "Delegated roles configured" : "One administrator account", stateName: Number(posture.adminAccounts) > 1 ? "good" : "warn", progress: Math.min(100, Number(posture.adminAccounts || 0) * 20), href: "#/roles" }) +
      '</div>';
  }
  function signalCell(options) {
    return '<a class="signal-cell" data-state="' + options.stateName + '" href="' + options.href + '" aria-label="' + escape(options.label + ": " + options.detail) + '">' +
      '<span class="signal-top"><span class="signal-icon">' + icon(options.icon || "chart", "icon-sm") + '</span><span class="signal-label">' + escape(options.label) + '</span><span class="dot ' + options.stateName + '"></span></span>' +
      '<svg class="icon-sm signal-arrow" aria-hidden="true"><use href="#i-chevron-right"></use></svg>' +
      '<span class="signal-value">' + escape(options.value) + (options.unit ? '<span class="unit">' + escape(options.unit) + '</span>' : '') + '</span>' +
      '<span class="signal-detail">' + escape(options.detail) + '</span>' +
      '<span class="signal-track" aria-hidden="true"><span class="signal-fill" style="width:' + Math.max(0, Math.min(100, options.progress)) + '%"></span></span></a>';
  }

  function deriveWork(securityOnly) {
    var items = [];
    var s = stats();
    var domains = s.domains || {};
    var posture = s.posture || {};
    var lic = license();
    var q = dashboard.data?.quarantine || {};
    var imports = s.mailImports || {};
    if (Number(domains.pending) > 0) items.push({ severity: "high", title: num(domains.pending) + " domain" + (Number(domains.pending) === 1 ? "" : "s") + " need DNS verification", scope: "Mail · domains", owner: "Domains", age: "live", action: "Review domains", href: "#/domains" });
    if (!securityOnly && Number(posture.mfaCoverage) < 90) items.push({ severity: "high", title: "MFA coverage below policy target", scope: num(Math.max(0, Number(posture.mfaTarget || 0) - Number(posture.mfaUsers || 0))) + " users · Identity", owner: "Identity", age: "live", action: "View users", href: "#/users" });
    if (Number(q.held) > 0) items.push({ severity: "high", title: "Quarantine has held messages", scope: num(q.held) + " messages · mail", owner: "Security", age: "live", action: "Open quarantine", href: "#/quarantine" });
    if (Number(q.reportsPending) > 0) items.push({ severity: "medium", title: "Threat reports awaiting review", scope: num(q.reportsPending) + " reports · security", owner: "Security", age: "live", action: "Review reports", href: "#/quarantine" });
    if (lic.overLimit) items.push({ severity: "high", title: "Assigned seat count exceeded", scope: num(lic.usedSeats) + " of " + num(lic.seats) + " seats", owner: "Finance", age: "live", action: "Manage license", href: "#/settings" });
    if (Number(imports.active) || Number(imports.awaitingMapping)) items.push({ severity: "low", title: "Mailbox migration in progress", scope: num(imports.active) + " running · " + num(imports.awaitingMapping) + " awaiting mapping", owner: "IT operations", age: "live", action: "Open migration", href: "#/migration" });
    if (!securityOnly && Number(posture.adminAccounts) <= 1) items.push({ severity: "medium", title: "Only one administrator account", scope: "Governance · delegation", owner: "Governance", age: "live", action: "Review roles", href: "#/roles" });
    return items.slice(0, 6);
  }

  function workRows(items) {
    if (!items.length) return '<tr><td colspan="4"><div class="empty-mini" style="padding:18px">No open work. Tenant state is within target.</div></td></tr>';
    return items.map(function (item) {
      return '<tr><td class="work-main"><div class="work-line"><span class="severity ' + item.severity + '"><span class="dot ' + (item.severity === "high" ? "danger" : item.severity === "medium" ? "warn" : "") + '"></span>' + item.severity + '</span><span class="work-title">' + escape(item.title) + '</span></div><div class="work-scope">' + escape(item.scope) + '</div></td>' +
        '<td class="work-owner">' + escape(item.owner) + '</td><td class="work-age">' + escape(item.age) + '</td><td class="work-action"><a class="link-action" href="' + item.href + '">' + escape(item.action) + ' ' + icon("chevron-right", "icon-sm") + '</a></td></tr>';
    }).join("");
  }

  function workTable() {
    return '<table class="work-table" aria-label="Open work"><thead><tr><th scope="col">Open work</th><th scope="col">Owner</th><th scope="col">Age</th><th scope="col" style="text-align:right">Action</th></tr></thead><tbody>' + workRows(deriveWork(false)) + '</tbody></table>';
  }

  function riskQueueBody() {
    return '<div class="mini-table-wrap"><table class="mini-table risk-table" aria-label="Security risk queue"><thead><tr><th>Risk</th><th>Owner</th><th>Age</th><th></th></tr></thead><tbody>' +
      (deriveWork(true).map(function (item) {
        return '<tr><td><div class="risk-line"><span class="severity ' + item.severity + '"><span class="dot ' + (item.severity === "high" ? "danger" : "warn") + '"></span>' + item.severity + '</span><span><b>' + escape(item.title) + '</b><small>' + escape(item.scope) + '</small></span></div></td><td class="muted">' + escape(item.owner) + '</td><td class="mono muted">' + escape(item.age) + '</td><td class="row-action"><a class="link-action" href="' + item.href + '">' + escape(item.action) + '</a></td></tr>';
      }).join("") || '<tr><td colspan="4"><div class="empty-mini" style="padding:18px">No security findings derived from current tenant state.</div></td></tr>') + '</tbody></table></div>';
  }

  function mailFlowBody() {
    var series = dashboard.data?.mailFlow?.series || [];
    var totals = dashboard.data?.mailFlow?.totals || {};
    if (!series.length || !(Number(totals.inbound || 0) + Number(totals.outbound || 0))) return emptyState("chart", "No mail flow recorded", "Message events appear once the mail service has processed mail for this tenant.");
    var max = Math.max.apply(null, series.map(function (day) { return Number(day.delivered || 0); }).concat([1]));
    var bars = series.map(function (day) {
      var delivered = Math.max(0, Math.min(100, (Number(day.delivered || 0) / max) * 100));
      var deferred = Math.max(0, Math.min(100, (Number(day.deferred || 0) / max) * 100));
      var failed = Math.max(0, Math.min(100, (Number(day.failed || 0) / max) * 100));
      var label = day.date + " — " + num(day.delivered) + " delivered, " + num(day.deferred) + " deferred, " + num(day.failed) + " failed";
      return '<div class="bar" title="' + escape(label) + '"><div class="bar-bounced" style="height:' + Math.max(failed, failed ? 0.4 : 0) + '%"></div><div class="bar-deferred" style="height:' + Math.max(deferred, deferred ? 0.4 : 0) + '%"></div><div class="bar-delivered" style="height:' + delivered + '%"></div></div>';
    }).join("");
    var settled = Number(totals.delivered || 0) + Number(totals.failed || 0);
    var deliveredRate = settled ? (Number(totals.delivered || 0) / settled) * 100 : 100;
    return '<div class="chart-summary"><div class="chart-metric"><span class="chart-metric-label">Delivered</span><span class="chart-metric-value">' + num(totals.delivered) + '</span></div>' +
      '<div class="chart-metric"><span class="chart-metric-label">Deferred</span><span class="chart-metric-value small">' + (Number(totals.inbound || 0) + Number(totals.outbound || 0) ? ((Number(totals.deferred || 0) / Math.max(1, Number(totals.inbound || 0) + Number(totals.outbound || 0))) * 100).toFixed(2) : "0.00") + '%</span></div>' +
      '<div class="chart-metric"><span class="chart-metric-label">Failed</span><span class="chart-metric-value small">' + (100 - deliveredRate).toFixed(2) + '%</span></div>' +
      '<div class="chart-legend" aria-label="Chart legend"><span class="legend-item"><span class="legend-swatch"></span>Delivered</span><span class="legend-item"><span class="legend-swatch deferred"></span>Deferred</span><span class="legend-item"><span class="legend-swatch bounced"></span>Failed</span></div></div>' +
      '<div class="chart-frame"><div class="chart-y" aria-hidden="true"><span>' + compact(max) + '</span><span>' + compact(max / 2) + '</span><span>0</span></div><div class="chart-plot" role="img" aria-label="Daily mail delivery volume over the last 14 days."><div class="chart-bars" aria-hidden="true">' + bars + '</div></div></div>' +
      '<div class="chart-frame"><span></span><div class="chart-x"><span>' + shortDate.format(new Date(series[0].date + "T00:00:00Z")) + '</span><span>' + shortDate.format(new Date(series[Math.floor(series.length / 2)].date + "T00:00:00Z")) + '</span><span>Today</span></div></div>' +
      '<details class="chart-data"><summary>View daily data</summary><table><thead><tr><th>Date</th><th>Inbound</th><th>Outbound</th><th>Delivered</th><th>Deferred</th><th>Failed</th></tr></thead><tbody>' +
      series.map(function (day) { return '<tr><td>' + escape(day.date) + '</td><td>' + num(day.inbound) + '</td><td>' + num(day.outbound) + '</td><td>' + num(day.delivered) + '</td><td>' + num(day.deferred) + '</td><td>' + num(day.failed) + '</td></tr>'; }).join("") +
      '</tbody></table></details>';
  }
  function compact(value) {
    var n = Number(value || 0);
    if (n >= 1000000) return (n / 1000000).toFixed(1) + "M";
    if (n >= 1000) return (n / 1000).toFixed(0) + "k";
    return String(Math.round(n));
  }

  function coverageBody() {
    var posture = stats().posture || {};
    var lic = license();
    var catalog = Array.isArray(lic.featureCatalog) ? lic.featureCatalog : [];
    var catalogKeys = catalog.map(function (item) { return item.key; });
    var enabled = Array.isArray(lic.features) ? lic.features.filter(function (key) {
      return key === "all" || key === "*" || !catalogKeys.length || catalogKeys.indexOf(key) !== -1;
    }) : [];
    var features = enabled.length;
    var available = Array.isArray(lic.availableFeatures) ? lic.availableFeatures.length : catalogKeys.length;
    var rows = [
      ["MFA enrollment", pct(posture.mfaCoverage), Number(posture.mfaCoverage) >= 90 ? "good" : "warn"],
      ["Domain DNS health", pct(posture.domainHealth), Number(posture.domainHealth) >= 100 ? "good" : "warn"],
      ["Administrator accounts", num(posture.adminAccounts), Number(posture.adminAccounts) > 1 ? "good" : "warn"],
      ["Licensed features", available ? features + " of " + available : planLabel(), available ? (features >= available ? "good" : "warn") : "neutral"]
    ];
    return '<ul class="coverage-list">' + rows.map(function (row) {
      return '<li class="coverage-item ' + row[2] + '"><span class="coverage-dot"><span class="dot ' + row[2] + '"></span></span><span class="coverage-label">' + escape(row[0]) + '</span><span class="coverage-state">' + escape(row[1]) + '</span></li>';
    }).join("") + '</ul>';
  }

  function domainHealthBody() {
    var rows = dashboard.data?.domains || [];
    if (!rows.length) return emptyState("globe", "No domains configured", "Add and verify a domain before creating mailboxes.");
    return '<div class="mini-table-wrap"><table class="mini-table" aria-label="Domain health"><thead><tr><th>Domain</th><th>Status</th><th>DNS</th><th>DMARC</th></tr></thead><tbody>' +
      rows.map(function (row) {
        var dns = [row.mx, row.spf, row.dkim, row.dmarc].filter(Boolean).length;
        var state = String(row.status) === "verified" || String(row.status) === "manual" ? "good" : "warn";
        return '<tr><td class="mono">' + escape(row.domain) + (row.isPrimary ? ' <span class="badge neutral">Primary</span>' : '') + '</td><td><span class="status ' + state + '"><span class="dot ' + state + '"></span>' + escape(row.status || "pending") + '</span></td><td class="mono">' + dns + ' / 4</td><td class="mono">' + escape(row.dmarcPolicy || "none") + '</td></tr>';
      }).join("") + '</tbody></table></div>';
  }

  function quarantineBody() {
    var q = dashboard.data?.quarantine || {};
    var items = dashboard.data?.quarantineItems || [];
    return '<div class="quarantine-band"><div><span class="metric-kicker">Held</span><strong>' + num(q.held) + '</strong></div><div><span class="metric-kicker">Reports</span><strong class="' + (Number(q.reportsPending) ? "danger-text" : "") + '">' + num(q.reportsPending) + '</strong></div><div><span class="metric-kicker">Blocked · 7d</span><strong>' + num(q.blocksWeek) + '</strong></div></div>' +
      (items.length ? '<ul class="plain-list">' + items.map(function (item) {
        return '<li><span class="dot warn"></span><span><b>' + escape(item.subject) + '</b><small>' + escape((item.fromName || item.fromEmail || "Unknown sender") + " · " + shortTime(item.sentAt)) + '</small></span><a class="link-action" href="#/quarantine">Review</a></li>';
      }).join("") + '</ul>' : '<p class="widget-note">No held messages in the quarantine folder.</p>');
  }

  function mfaBody() {
    var posture = stats().posture || {};
    var coverage = Number(posture.mfaCoverage || 0);
    var target = 95;
    var below = Math.max(0, Number(posture.mfaTarget || 0) - Number(posture.mfaUsers || 0));
    return '<div class="bar-list"><div class="bar-row"><span class="bar-label">Coverage</span><div class="bar-track"><span class="bar-fill ' + (coverage >= 90 ? "good" : coverage >= 75 ? "warn" : "danger") + '" style="width:' + Math.min(100, coverage) + '%"></span></div><span class="bar-value">' + coverage + '%</span></div>' +
      '<div class="bar-row"><span class="bar-label">Target</span><div class="bar-track"><span class="bar-fill good" style="width:' + target + '%"></span></div><span class="bar-value">' + target + '%</span></div></div>' +
      '<p class="widget-note">' + num(posture.mfaUsers) + ' of ' + num(posture.mfaTarget) + ' active users enrolled · ' + num(below) + ' users below target.</p>';
  }

  function authVolumeBody() {
    var series = dashboard.data?.signIns?.series || [];
    var total = Number(dashboard.data?.signIns?.total || 0);
    if (!total) return emptyState("shield", "No sign-in history", "Successful sign-ins are recorded in the audit log and appear here.");
    var max = Math.max.apply(null, series.map(function (day) { return Number(day.count || 0); }).concat([1]));
    var bars = series.map(function (day) {
      return '<div class="bar" title="' + escape(day.date + " — " + num(day.count) + " sign-ins") + '"><div class="bar-delivered" style="height:' + Math.max(0, (Number(day.count || 0) / max) * 100) + '%"></div></div>';
    }).join("");
    var peak = Math.max.apply(null, series.map(function (day) { return Number(day.count || 0); }).concat([0]));
    var average = series.length ? total / series.length : 0;
    return '<div class="chart-summary"><div class="chart-metric"><span class="chart-metric-label">Sign-ins</span><span class="chart-metric-value">' + num(total) + '</span></div>' +
      '<div class="chart-metric"><span class="chart-metric-label">Daily average</span><span class="chart-metric-value small">' + average.toFixed(1) + '</span></div>' +
      '<div class="chart-metric"><span class="chart-metric-label">Peak</span><span class="chart-metric-value small">' + num(peak) + '</span></div>' +
      '<div class="chart-legend"><span class="legend-item"><span class="legend-swatch"></span>Allowed sign-ins</span></div></div>' +
      '<div class="chart-frame"><div class="chart-y" aria-hidden="true"><span>' + compact(max) + '</span><span>' + compact(max / 2) + '</span><span>0</span></div><div class="chart-plot" role="img" aria-label="Successful sign-ins per day over the last 14 days."><div class="chart-bars" aria-hidden="true">' + bars + '</div></div></div>' +
      '<div class="chart-frame"><span></span><div class="chart-x"><span>' + shortDate.format(new Date(series[0].date + "T00:00:00Z")) + '</span><span>' + shortDate.format(new Date(series[Math.floor(series.length / 2)].date + "T00:00:00Z")) + '</span><span>Today</span></div></div>';
  }

  function complianceBody() {
    var lic = license();
    var catalog = Array.isArray(lic.featureCatalog) ? lic.featureCatalog : [];
    var enabled = Array.isArray(lic.features) ? lic.features : [];
    var wanted = ["ediscovery", "dlp_advanced", "byok"];
    var rows = wanted.map(function (key) {
      var meta = catalog.find(function (item) { return item.key === key; }) || {};
      var active = enabled.indexOf(key) !== -1;
      return { label: meta.label || key.replace(/_/g, " "), state: active ? "good" : "warn", value: active ? "Included" : "Not included" };
    });
    return '<ul class="coverage-list">' + rows.map(function (row) {
      return '<li class="coverage-item ' + row.state + '"><span class="dot ' + row.state + '"></span><span>' + escape(row.label) + '</span><span class="coverage-state">' + escape(row.value) + '</span></li>';
    }).join("") + '</ul><p class="widget-note">' + (lic.edition || lic.plan ? "License edition: " + escape(planLabel()) + "." : "No paid license is active.") + (lic.portalUrl ? ' <a href="' + escape(lic.portalUrl) + '/pricing" target="_blank" rel="noopener noreferrer">View editions</a>' : "") + '</p>';
  }

  function emptyState(iconName, title, body) {
    return '<div class="empty">' + icon(iconName) + '<h3>' + escape(title) + '</h3><p>' + escape(body) + '</p></div>';
  }

  /* ---------- builder ---------- */

  function openBuilder() {
    var base = dashboard.preset === "custom" && dashboard.layout.length ? dashboard.layout.slice() : currentIds().slice();
    dashboard.builder = base;
    dashboard.builderDefaultTab = dashboard.defaultTab || "auto";
    var root = q("#overlayRoot");
    if (!root) return;
    root.innerHTML = '<div class="scrim" data-close-builder></div><aside class="builder-drawer" role="dialog" aria-modal="true" aria-labelledby="builderTitle">' +
      '<header class="builder-head"><div><h2 id="builderTitle">Customize dashboard</h2><p>Pick what you see first. The order here is the order on the page.</p></div><button class="icon-btn" type="button" aria-label="Close dashboard customizer" data-close-builder>' + icon("x") + '</button></header>' +
      '<div class="builder-body" id="builderBody">' + builderBody() + '</div>' +
      '<footer class="builder-foot"><span class="builder-tip">' + icon("info", "icon-sm") + ' Saved as your default for this organization.</span><div><button class="btn small secondary" type="button" data-builder-reset>Reset</button><button class="btn small primary" type="button" data-builder-save>Save dashboard</button></div></footer></aside>';
    var close = function () {
      root.innerHTML = "";
      document.removeEventListener("keydown", onKey);
    };
    var onKey = function (event) { if (event.key === "Escape") close(); };
    document.addEventListener("keydown", onKey);
    qa("[data-close-builder]", root).forEach(function (button) { button.addEventListener("click", close); });
    q("[data-builder-reset]")?.addEventListener("click", function () {
      dashboard.builder = (PRESETS[dashboard.preset] || PRESETS.operations).widgets.slice();
      refreshBuilder();
    });
    q("[data-builder-save]")?.addEventListener("click", async function () {
      if (!dashboard.builder.length) { window.toast?.("Add at least one widget before saving.", "error"); return; }
      var save = q("[data-builder-save]");
      save.disabled = true;
      try {
        await api("me/dashboard", {
          method: "PUT",
          body: { preset: "custom", layout: dashboard.builder.slice(), hidden: [], defaultTab: dashboard.builderDefaultTab }
        });
        close();
        await render();
        window.toast?.("Default view saved.");
      } catch (error) {
        window.toast?.(error.message || "Could not save the dashboard.", "error");
        save.disabled = false;
      }
    });
    bindBuilder(close);
    q(".builder-head .icon-btn")?.focus();
  }

  function builderBody() {
    var selected = dashboard.builder.map(widgetById).filter(Boolean);
    var available = WIDGETS.filter(function (widget) { return dashboard.builder.indexOf(widget.id) === -1; });
    var defaultTabs = [
      { key: "auto", tier: "Auto", title: "Recommended", description: "Pro Essentials until setup is complete, then Business Mail Operations." },
      { key: "essentials", tier: "Pro", title: "Essentials", description: "Mailbox health, setup and the numbers a small team checks first." },
      { key: "operations", tier: "Business", title: "Mail operations", description: "The daily operating view: work, flow, domains and quarantine." },
      { key: "security", tier: "Enterprise", title: "Security & compliance", description: "Identity coverage, risk, audit and compliance capability." }
    ];
    if (dashboard.custom || dashboard.builderDefaultTab === "custom") {
      defaultTabs.push({ key: "custom", tier: "Saved", title: "My dashboard", description: "The custom widget layout saved below." });
    }
    return '<div class="builder-tip">' + icon("info", "icon-sm") + '<span>Widgets are scoped to this organization and your permissions. Enterprise capabilities stay locked when the license does not include them.</span></div>' +
      '<section class="builder-section"><h3>Default tab</h3><div class="builder-defaults">' + defaultTabs.map(function (tab) {
        return '<button class="builder-default" type="button" data-builder-default="' + tab.key + '" aria-pressed="' + (dashboard.builderDefaultTab === tab.key) + '"><span class="dash-tier">' + tab.tier + '</span><b>' + tab.title + '</b><small>' + tab.description + '</small></button>';
      }).join("") + '</div><p class="builder-hint">This is the tab that opens every time you visit the dashboard.</p></section>' +
      '<section class="builder-section"><h3>Start from a preset</h3><div class="builder-presets">' + Object.keys(PRESETS).map(function (key) {
        var preset = PRESETS[key];
        return '<button class="builder-preset" type="button" data-builder-preset="' + key + '"><span class="dash-tier">' + preset.tier + '</span><b>' + preset.title + '</b><small>' + preset.description + '</small></button>';
      }).join("") + '</div></section>' +
      '<section class="builder-section"><h3>Your widgets <span class="section-count">' + selected.length + '</span></h3>' +
      (selected.length ? '<ol class="builder-selected">' + selected.map(function (widget, index) {
        return '<li><span class="builder-index">' + String(index + 1).padStart(2, "0") + '</span><span class="builder-widget-copy"><b>' + escape(widget.title) + '</b><small>' + escape(widget.category) + '</small></span><span class="builder-order"><button class="icon-btn" type="button" aria-label="Move ' + escape(widget.title) + ' up" data-move-widget="' + widget.id + '" data-direction="-1"' + (index === 0 ? " disabled" : "") + '>' + icon("arrow-up", "icon-sm") + '</button><button class="icon-btn" type="button" aria-label="Move ' + escape(widget.title) + ' down" data-move-widget="' + widget.id + '" data-direction="1"' + (index === selected.length - 1 ? " disabled" : "") + '>' + icon("arrow-down", "icon-sm") + '</button></span><button class="icon-btn" type="button" aria-label="Remove ' + escape(widget.title) + '" data-remove-widget="' + widget.id + '">' + icon("x", "icon-sm") + '</button></li>';
      }).join("") + '</ol>' : '<p class="builder-empty">Add at least one widget to save a dashboard.</p>') + '</section>' +
      '<section class="builder-section"><h3>Add widgets</h3><div class="builder-library">' + (available.length ? available.map(function (widget) {
        var locked = !featureEnabled(widget.feature);
        return '<div class="builder-library-row"><span class="builder-widget-copy"><b>' + escape(widget.title) + '</b><small>' + escape(widget.description || "") + '</small></span><button class="btn small secondary" type="button" data-add-widget="' + widget.id + '"' + (locked ? " disabled" : "") + '>' + (locked ? icon("lock", "icon-sm") + " Enterprise" : icon("plus", "icon-sm") + " Add") + '</button></div>';
      }).join("") : '<p class="builder-empty">Every available widget is already on your dashboard.</p>') + '</div></section>';
  }

  function refreshBuilder() {
    var body = q("#builderBody");
    if (!body) return;
    body.innerHTML = builderBody();
    bindBuilder(function () {});
  }

  function bindBuilder() {
    var body = q("#builderBody");
    if (!body) return;
    qa("[data-builder-default]", body).forEach(function (button) {
      button.addEventListener("click", function () {
        dashboard.builderDefaultTab = button.dataset.builderDefault;
        refreshBuilder();
      });
    });
    qa("[data-builder-preset]", body).forEach(function (button) {
      button.addEventListener("click", function () {
        var preset = PRESETS[button.dataset.builderPreset];
        if (!preset) return;
        dashboard.builder = preset.widgets.slice();
        refreshBuilder();
      });
    });
    qa("[data-add-widget]", body).forEach(function (button) {
      button.addEventListener("click", function () {
        if (dashboard.builder.indexOf(button.dataset.addWidget) === -1) dashboard.builder.push(button.dataset.addWidget);
        refreshBuilder();
      });
    });
    qa("[data-remove-widget]", body).forEach(function (button) {
      button.addEventListener("click", function () {
        dashboard.builder = dashboard.builder.filter(function (id) { return id !== button.dataset.removeWidget; });
        refreshBuilder();
      });
    });
    qa("[data-move-widget]", body).forEach(function (button) {
      button.addEventListener("click", function () {
        var index = dashboard.builder.indexOf(button.dataset.moveWidget);
        var next = index + Number(button.dataset.direction);
        if (index < 0 || next < 0 || next >= dashboard.builder.length) return;
        var copy = dashboard.builder[index];
        dashboard.builder[index] = dashboard.builder[next];
        dashboard.builder[next] = copy;
        refreshBuilder();
      });
    });
  }

  window.A8M_DASHBOARD = { render: render };
})();
