/*
 * Alt8Mail Admin Portal shell.
 *
 * Keeps the existing admin API/view modules intact and layers the approved
 * grouped rail, flyouts, organization menu, plan context and active state on
 * top. Loaded after admin.js.
 */
(function () {
  "use strict";

  var NAV_KEY = "a8m_admin_nav_collapsed";
  var railCollapsed = true;
  var flyout = null;
  var flyoutTimer = null;
  var orgPopover = null;
  var pinnedViews = [];
  var pinIdentity = "";

  function store(key, value) {
    try { localStorage.setItem(key, value); } catch (error) { /* private mode */ }
  }
  function read(key) {
    try { return localStorage.getItem(key); } catch (error) { return null; }
  }
  function isDesktop() { return window.matchMedia("(min-width: 981px)").matches; }
  function t(value) { return window.A8M_I18N?.t(value) || value; }
  function qs(selector, root) { return (root || document).querySelector(selector); }
  function qsa(selector, root) { return Array.from((root || document).querySelectorAll(selector)); }
  function seed() { return (adminState().activeTenant) || {}; }
  function adminState() {
    try { return state; } catch (error) { return window.state || {}; }
  }
  function planName() {
    var state = adminState();
    return String(state.license?.edition || state.license?.plan || seed().plan || "community").toLowerCase();
  }
  function editionName() {
    var state = adminState();
    if (state.license?.editionLabel) return state.license.editionLabel;
    var edition = planName();
    if (edition === "oss") edition = "community";
    return edition.charAt(0).toUpperCase() + edition.slice(1) + " Edition";
  }
  function safeToast(message, type) {
    try { if (typeof window.toast === "function") window.toast(message, type); } catch (error) { /* noop */ }
  }
  function initials(value) {
    if (typeof window.initials === "function") return window.initials(value);
    return String(value || "?").split(/\s+/).filter(Boolean).slice(0, 2).map(function (part) { return part[0]; }).join("").toUpperCase();
  }
  function orgInitial(value) { return String(value || "?").trim().charAt(0).toUpperCase() || "?"; }
  function rel(value) {
    if (typeof window.relativeTime === "function") return window.relativeTime(value);
    return value || "";
  }

  /* ---------- pre-paint state ---------- */
  function initialCollapsed() {
    var stored = read(NAV_KEY);
    return stored !== "false";
  }
  railCollapsed = initialCollapsed();

  function applyCollapsed() {
    document.body.classList.toggle("nav-collapsed", railCollapsed);
    var button = qs("#navCollapse");
    if (button) {
      button.setAttribute("aria-expanded", String(!railCollapsed));
      button.setAttribute("aria-label", railCollapsed ? "Expand navigation" : "Collapse navigation");
      button.title = railCollapsed ? "Expand navigation" : "Collapse navigation";
      button.innerHTML = '<svg class="icon-sm" aria-hidden="true"><use href="#i-' + (railCollapsed ? "chevron-right" : "chevron-left") + '"></use></svg>';
    }
    document.querySelectorAll(".nav-group-btn").forEach(function (groupButton) {
      var section = groupButton.closest(".nav-group");
      groupButton.setAttribute("aria-haspopup", railCollapsed ? "menu" : "false");
      groupButton.setAttribute("aria-expanded", railCollapsed ? "false" : String(section?.dataset.open !== "false"));
    });
    closeFlyout();
  }

  function toggleRail() {
    railCollapsed = !railCollapsed;
    store(NAV_KEY, String(railCollapsed));
    applyCollapsed();
    syncNav();
  }

  /* ---------- grouped nav ---------- */
  function buildGroups() {
    qsa("#nav .nav-group").forEach(function (group) {
      if (group.dataset.built === "1") return;
      var label = group.dataset.label || "";
      var iconName = group.dataset.icon || "grid";
      var button = document.createElement("button");
      button.type = "button";
      button.className = "nav-group-btn nav-group-toggle";
      button.dataset.navGroup = group.dataset.group;
      button.setAttribute("aria-label", label);
      button.setAttribute("aria-haspopup", railCollapsed ? "menu" : "false");
      button.setAttribute("aria-expanded", railCollapsed ? "false" : String(group.dataset.open !== "false"));
      button.innerHTML = '<svg class="icon nav-group-icon" aria-hidden="true"><use href="#i-' + iconName + '"></use></svg>' +
        '<span class="nav-group-label">' + label + '</span>' +
        '<svg class="icon-sm nav-group-chevron" aria-hidden="true"><use href="#i-chevron-down"></use></svg>';
      group.insertBefore(button, group.firstChild);
      group.dataset.built = "1";
      button.addEventListener("click", function () {
        if (railCollapsed && isDesktop()) {
          openFlyout(group, button);
          return;
        }
        var next = group.dataset.open === "false" ? "true" : "false";
        group.dataset.open = next;
        button.setAttribute("aria-expanded", next);
      });
    });
  }

  function visibleLinks(group) {
    return qsa(".nav-link[data-view]", group).filter(function (link) { return !link.hidden; });
  }

  /* ---------- pinned navigation / Quick Access ---------- */
  function pinIdentityKey() {
    var state = adminState();
    var admin = state.admin || {};
    var tenantId = (state.activeTenant && state.activeTenant.id) || "tenant";
    var adminId = admin.id || admin.email || "admin";
    return "a8m_admin_nav_pins:" + String(tenantId) + ":" + String(adminId);
  }

  function readPinned(key) {
    try {
      var parsed = JSON.parse(read(key) || "[]");
      if (!Array.isArray(parsed)) return [];
      return parsed.filter(function (value) { return typeof value === "string" && value; });
    } catch (error) {
      return [];
    }
  }

  function storePinned() {
    store(pinIdentity, JSON.stringify(pinnedViews));
  }

  function navLinkFor(view) {
    return qsa(".nav-link[data-view]").find(function (link) {
      return link.dataset.view === view && !link.classList.contains("nav-pin-clone");
    });
  }

  function pinLabel(view) {
    var link = navLinkFor(view);
    var label = link && link.querySelector("span");
    return label ? String(label.textContent || "").trim() || view : view;
  }

  function pinControl(view) {
    var pinned = pinnedViews.indexOf(view) >= 0;
    var label = String(t(pinned ? "Unpin from Quick Access" : "Pin to Quick Access")).trim() + ": " + pinLabel(view);
    return '<span class="nav-pin-btn' + (pinned ? " is-pinned" : "") + '" role="button" tabindex="0" data-nav-pin="' +
      escapeHtml(view) + '" title="' + escapeHtml(label) + '" aria-label="' + escapeHtml(label) +
      '" aria-pressed="' + pinned + '"><svg class="icon-sm" aria-hidden="true"><use href="#i-pin"></use></svg></span>';
  }

  function updatePinControl(control, view) {
    var pinned = pinnedViews.indexOf(view) >= 0;
    var label = String(t(pinned ? "Unpin from Quick Access" : "Pin to Quick Access")).trim() + ": " + pinLabel(view);
    control.classList.toggle("is-pinned", pinned);
    control.setAttribute("aria-pressed", String(pinned));
    control.title = label;
    control.setAttribute("aria-label", label);
  }

  function ensurePinControls() {
    qsa(".nav-link[data-view]").forEach(function (link) {
      if (link.closest('[data-group="home"]') || link.classList.contains("nav-pin-clone")) return;
      var view = link.dataset.view;
      var control = Array.from(link.children).find(function (child) { return child.classList && child.classList.contains("nav-pin-btn"); });
      // Locked enterprise items are upgrade entry points, not destinations an
      // administrator can keep in Quick Access. Hidden items are also skipped
      // so a stale pin cannot survive a permission or edition change.
      if (link.hidden || link.classList.contains("nav-locked")) {
        if (control) control.remove();
        return;
      }
      if (control) {
        updatePinControl(control, view);
        return;
      }
      link.insertAdjacentHTML("beforeend", pinControl(view));
    });
  }

  function renderQuickAccess() {
    var home = qs('.nav-group[data-group="home"]');
    var items = home && qs(".nav-items", home);
    if (!items) return;
    var dashboard = qs('.nav-link[data-view="overview"]', items);
    var available = pinnedViews.filter(function (view) {
      var link = navLinkFor(view);
      return Boolean(link && !link.hidden && !link.classList.contains("nav-locked") && !link.closest('[data-group="home"]'));
    });
    var signature = available.map(function (view) { return view + ":" + pinLabel(view); }).join("|");
    var quick = qs("[data-nav-quick]", items);
    if (quick && quick.dataset.signature === signature) return;
    if (quick) quick.remove();
    if (!available.length) return;
    var container = document.createElement("div");
    container.className = "nav-quick";
    container.dataset.navQuick = "1";
    container.dataset.signature = signature;
    var head = document.createElement("div");
    head.className = "nav-quick-head";
    head.dataset.navQuickHead = "1";
    head.textContent = String(t("Quick Access")).trim();
    container.appendChild(head);
    var list = document.createElement("div");
    list.className = "nav-quick-items";
    available.forEach(function (view) {
      var source = navLinkFor(view);
      if (!source) return;
      var clone = source.cloneNode(true);
      clone.classList.add("nav-pin-clone");
      clone.dataset.navPinned = "1";
      qsa("[id]", clone).forEach(function (node) { node.removeAttribute("id"); });
      qsa("[data-nav-pin]", clone).forEach(function (control) { updatePinControl(control, view); });
      list.appendChild(clone);
    });
    container.appendChild(list);
    if (dashboard) dashboard.insertAdjacentElement("afterend", container);
    else items.insertBefore(container, items.firstChild);
  }

  function refreshPins() {
    var key = pinIdentityKey();
    if (key !== pinIdentity) {
      pinIdentity = key;
      pinnedViews = readPinned(key);
    }
    ensurePinControls();
    renderQuickAccess();
  }

  function togglePin(view) {
    var link = navLinkFor(view);
    if (!link || link.hidden || link.classList.contains("nav-locked")) return;
    var index = pinnedViews.indexOf(view);
    if (index >= 0) pinnedViews.splice(index, 1);
    else pinnedViews.push(view);
    storePinned();
    closeFlyout();
    refreshPins();
    syncNav();
  }

  function openFlyout(group, anchor) {
    if (flyout && flyout.dataset.group === group.dataset.group) {
      closeFlyout();
      return;
    }
    closeFlyout();
    closeOrgPopover();
    var links = visibleLinks(group);
    if (!links.length) return;
    var panel = document.createElement("div");
    panel.className = "nav-flyout";
    panel.dataset.group = group.dataset.group;
    panel.setAttribute("role", "menu");
    panel.setAttribute("aria-label", (group.dataset.label || "Section") + " menu");
    var seenQuick = false;
    var items = links.map(function (link) {
      var prefix = "";
      if (group.dataset.group === "home" && link.dataset.navPinned === "1" && !seenQuick) {
        seenQuick = true;
        prefix = '<div class="nav-flyout-sub">' + escapeHtml(String(t("Quick Access")).trim()) + '</div>';
      }
      var clone = link.cloneNode(true);
      clone.classList.remove("active");
      if (link.classList.contains("active")) clone.setAttribute("aria-current", "page");
      else clone.removeAttribute("aria-current");
      clone.setAttribute("role", "menuitem");
      return prefix + clone.outerHTML;
    }).join("");
    panel.innerHTML = '<div class="nav-flyout-head"><svg class="icon" aria-hidden="true"><use href="#i-' + (group.dataset.icon || "grid") + '"></use></svg><b>' + (group.dataset.label || "") + '</b><span class="nav-flyout-count">' + links.length + '</span></div><div class="nav-flyout-items" role="none">' + items + '</div>';
    document.body.appendChild(panel);
    anchor.setAttribute("aria-expanded", "true");
    var rect = anchor.getBoundingClientRect();
    var width = panel.offsetWidth;
    var height = panel.offsetHeight;
    var rtl = document.documentElement.dir === "rtl";
    var left = rtl ? rect.left - width - 6 : rect.right + 6;
    left = Math.max(8, Math.min(left, window.innerWidth - width - 8));
    var top = Math.max(8, Math.min(rect.top - 2, window.innerHeight - height - 8));
    panel.style.left = left + "px";
    panel.style.top = top + "px";
    flyout = panel;
    panel.addEventListener("mouseenter", cancelClose);
    panel.addEventListener("mouseleave", scheduleClose);
    anchor.addEventListener("mouseenter", cancelClose);
    anchor.addEventListener("mouseleave", scheduleClose);
    panel.addEventListener("click", function (event) {
      if (event.target.closest("[data-nav-pin]")) return;
      if (event.target.closest("a, button")) setTimeout(closeFlyout, 0);
    });
    var first = panel.querySelector(".nav-item:not([hidden])");
    if (first && document.documentElement.dataset.keyboard === "1") first.focus();
  }

  function scheduleClose() {
    clearTimeout(flyoutTimer);
    flyoutTimer = setTimeout(closeFlyout, 220);
  }
  function cancelClose() { clearTimeout(flyoutTimer); }

  function closeFlyout() {
    clearTimeout(flyoutTimer);
    if (!flyout) return;
    var group = flyout.dataset.group;
    flyout.remove();
    flyout = null;
    qsa('.nav-group-btn[data-nav-group="' + group + '"]').forEach(function (button) {
      button.setAttribute("aria-expanded", "false");
    });
  }

  var PAGE_TIPS = {
    groups: "Create distribution and security groups; membership changes are audited.",
    resources: "Rooms, equipment and shared resources users can book.",
    "team-inboxes": "Shared mailboxes with owners, assignment and a single audit trail.",
    "org-units": "The directory tree used for policy scope and reporting.",
    domains: "Add the domains you send and receive mail on. DNS checks drive authentication and delivery health.",
    "domain-detail": "Domain analytics, accepted-domain routing and the exact DNS records for this domain.",
    "remote-domains": "Control replies, reports and formatting for mail sent to external domains. Remote domains do not route outbound mail.",
    "mail-flow": "Organization-wide addressing, SMTP AUTH, reply-all storm protection and message recall.",
    trace: "Follow a message through every delivery hop and filter by sender, recipient, status or queue.",
    quarantine: "Review held messages and release only what you trust.",
    rules: "Transport rules run in order; every match and action is logged.",
    connectors: "Route mail to and from another mail system through a validated connector.",
    migration: "Move mailboxes from another provider. Batches are resumable and credentials stay sealed.",
    "migration-endpoints": "Save source servers once and reuse them across migration batches.",
    "migration-reports": "Open the report for a completed, failed or cancelled migration batch.",
    reports: "Choose a mail report, filter the window and export the result.",
    audit: "Every administrator change is recorded here with actor, target, detail and IP.",
    policies: "These guardrails apply to the whole organization and are enforced at sign-in where applicable.",
    roles: "Compose delegated roles from permissions; privileged actions stay guarded.",
    provisioning: "SCIM tokens let your identity provider create and update users.",
    compliance: "Legal holds, eDiscovery and retention controls for this organization.",
    integrations: "Send audit and security events to your SIEM or webhook.",
    analytics: "Usage trends across mail, storage and collaboration.",
    crm: "Link mail activity to CRM records and sync contacts.",
    workspace: "Control workspace features available to users.",
    mcp: "Approve MCP tools and scopes before agents can act.",
    identity: "Configure OIDC, SAML and SCIM for your organization.",
    backup: "Back up mailboxes and restore folders with preview.",
    addons: "Install and govern workspace add-ons.",
    storage: "Set mailbox and storage policy for the organization, domains and individual users.",
    ai: "Configure AI assistance, retention and budget controls.",
    settings: "Organization profile, billing contact, branding and admin security.",
    tenants: "Create, suspend and inspect every organization on this deployment."
  };

  function decoratePage() {
    var head = qs("#viewRoot .view-head, #viewRoot .page-head");
    if (!head || qs("#viewRoot .page-purpose")) return;
    var view = (adminState().view || "").replace("user-detail", "users");
    var tip = PAGE_TIPS[view];
    if (!tip) return;
    var note = document.createElement("p");
    note.className = "page-purpose";
    note.innerHTML = '<svg class="icon-sm" aria-hidden="true"><use href="#i-info"></use></svg><span>' + escapeHtml(t(tip)) + '</span>';
    head.insertAdjacentElement("afterend", note);
  }

  /* ---------- active state ---------- */
  function syncNav() {
    refreshPins();
    var links = qsa(".nav-link[data-view]");
    var active = links.find(function (link) { return link.classList.contains("active"); });
    var activeView = active ? active.dataset.view : "";
    if (!activeView) {
      var raw = (location.hash || "#/overview").replace(/^#\//, "").split("?")[0];
      var parts = raw.split("/").filter(Boolean);
      activeView = parts[0] || "overview";
      if (activeView === "dashboard") activeView = "overview";
      if (["user-detail", "import-users", "import-mailboxes"].indexOf(activeView) >= 0) activeView = "users";
      if (activeView === "domain-detail") activeView = "domains";
      active = links.find(function (link) { return link.dataset.view === activeView; });
      if (active) active.classList.add("active");
    }
    links.forEach(function (link) {
      if (link.dataset.view === activeView) link.setAttribute("aria-current", "page");
      else link.removeAttribute("aria-current");
    });
    qsa(".nav-group").forEach(function (group) {
      var current = Boolean(activeView && qsa(".nav-link[data-view]", group).some(function (link) {
        return !link.classList.contains("nav-pin-clone") && link.dataset.view === activeView;
      }));
      group.classList.toggle("is-current-group", current);
      var button = qs(".nav-group-btn", group);
      if (button) {
        button.classList.toggle("is-current-group", current);
        if (!railCollapsed) button.setAttribute("aria-expanded", String(group.dataset.open !== "false"));
      }
    });
    decoratePage();
    if (flyout) closeFlyout();
    if (isDesktop()) {
      var rail = qs("#sidebar");
      if (rail) rail.classList.remove("open");
      var scrim = qs("#navScrim");
      if (scrim) scrim.classList.remove("open");
    }
  }

  /* ---------- organization menu ---------- */
  function planLabel(value) {
    var plan = String(value || "community");
    return plan.charAt(0).toUpperCase() + plan.slice(1);
  }

  function buildOrgPopover(anchor) {
    var state = adminState();
    var tenants = Array.isArray(state.tenants) ? state.tenants : [];
    if (!tenants.length) {
      safeToast("No organization context is available. Reload the page.", "error");
      return;
    }
    var current = state.activeTenant || {};
    var multiTenant = state.license?.multiTenant === true;
    var multi = multiTenant && tenants.length > 1;
    var hasHome = tenants.some(function (tenant) { return tenant.access === "home"; });
    var hasGranted = tenants.some(function (tenant) { return tenant.access === "granted"; });
    var permissions = Array.isArray(state.permissions) ? state.permissions : [];
    var canManageAccess = multiTenant && (Boolean(state.admin?.isSystemAdmin) || permissions.indexOf("*") >= 0 || permissions.indexOf("tenant.access.manage") >= 0);
    var panel = document.createElement("div");
    panel.className = "org-popover";
    panel.setAttribute("role", "dialog");
    panel.setAttribute("aria-label", "Switch organization");
    panel.setAttribute("aria-modal", "false");
    panel.innerHTML = '<div class="org-popover-head"><span>' + t("Organizations") + '</span><span class="org-popover-count">' + tenants.length + '</span></div>' +
      '<div class="org-list" role="listbox" aria-label="' + t("Organizations") + '">' +
      tenants.map(function (tenant) {
        var isCurrent = tenant.id === current.id;
        var granted = tenant.access === "granted";
        return '<button class="org-option' + (isCurrent ? " is-current" : "") + '" type="button" role="option" aria-selected="' + isCurrent + '" data-org-id="' + escapeHtml(tenant.id) + '">' +
          '<span class="org-option-mark">' + orgInitial(tenant.name) + '</span>' +
          '<span class="org-option-copy"><b><span class="org-option-name">' + escapeHtml(tenant.name) + '</span>' + (granted ? '<span class="org-option-access">' + t("Granted") + '</span>' : '') + '</b><small>' + escapeHtml(planLabel(tenant.plan)) + ' · ' + escapeHtml(tenant.region || tenant.slug || "") + '</small></span>' +
          (isCurrent ? '<span class="org-option-check"><svg class="icon-sm" aria-hidden="true"><use href="#i-check"></use></svg></span>' : '') +
          '</button>';
      }).join("") +
      '</div><div class="org-popover-foot"><svg class="icon-sm" aria-hidden="true"><use href="#i-info"></use></svg><span>' +
      (!multiTenant ? t("Community Edition is single-tenant. Upgrade to Business or Enterprise Edition to manage multiple organizations.") : multi ? t("Switching updates the active organization and is recorded in the audit log.") : (!hasHome && hasGranted ? t("You have been granted administration access to this organization. An owner can revoke it from Roles & access.") : t("You can administer the organization your account belongs to. An organization owner can grant access to another organization from Roles & access."))) +
      '</span>' + (canManageAccess ? '<button class="org-popover-manage" type="button" data-org-manage-access>' + t("Manage access") + '</button>' : '') + '</div>';
    document.body.appendChild(panel);
    orgPopover = panel;
    var rect = anchor.getBoundingClientRect();
    var width = panel.offsetWidth;
    var height = panel.offsetHeight;
    var fromRail = Boolean(anchor.closest(".rail"));
    var rtl = document.documentElement.dir === "rtl";
    var left;
    if (fromRail) {
      var railRect = anchor.closest(".rail")?.getBoundingClientRect() || rect;
      left = rtl ? railRect.left - width - 8 : railRect.right + 8;
    } else left = rtl ? rect.right - width : rect.left;
    left = Math.max(8, Math.min(left, window.innerWidth - width - 8));
    var top = fromRail ? rect.top - 4 : rect.bottom + 6;
    top = Math.max(8, Math.min(top, window.innerHeight - height - 8));
    panel.style.left = left + "px";
    panel.style.top = top + "px";
    anchor.setAttribute("aria-expanded", "true");
    qsa("[data-org-id]", panel).forEach(function (option) {
      option.addEventListener("click", function () {
        var id = option.dataset.orgId;
        closeOrgPopover();
        if (id === current.id) return;
        if (typeof window.switchTenant === "function") window.switchTenant(id);
      });
    });
    panel.querySelector("[data-org-manage-access]")?.addEventListener("click", function () {
      closeOrgPopover();
      window.location.hash = "#/roles";
    });
    var first = panel.querySelector(".org-option");
    if (first && document.documentElement.dataset.keyboard === "1") first.focus();
  }

  function openOrgPopover(anchor) {
    if (orgPopover) {
      closeOrgPopover();
      return;
    }
    closeFlyout();
    buildOrgPopover(anchor);
  }

  function closeOrgPopover() {
    if (!orgPopover) return;
    orgPopover.remove();
    orgPopover = null;
    qsa("#tenantPicker, #topOrgSwitch").forEach(function (button) { button.setAttribute("aria-expanded", "false"); });
  }

  function escapeHtml(value) {
    return String(value == null ? "" : value).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  }

  /* ---------- chrome sync ---------- */
  function syncShell() {
    var state = adminState();
    var tenant = state.activeTenant;
    if (!tenant) return;
    var badge = qs("#planBadge");
    if (badge) {
      badge.textContent = t(editionName());
      badge.classList.toggle("is-community", planName() === "community" || planName() === "oss");
      badge.title = window.A8M_I18N?.t("Current license edition") || "Current license edition";
    }
    var env = qs("#envTag");
    if (env) env.textContent = String(state.server?.env || "Production");
    var region = qs("#sysRegion");
    if (region) region.textContent = tenant.region || "Region unavailable";
    var users = qs("#sysUsers");
    if (users) {
      var active = Number(state.stats?.users?.active);
      users.innerHTML = Number.isFinite(active) && state.stats?.users?.active != null
        ? escapeHtml(active.toLocaleString()) + ' <span>active users</span>'
        : "Directory sync current";
    }
    var audit = qs("#sysAudit");
    if (audit) {
      var latest = state.stats?.recentAudit?.[0];
      audit.innerHTML = latest
        ? '<span>Last audit</span> ' + escapeHtml(rel(latest.createdAt))
        : '<span>No admin activity yet</span>';
    }
    var avatar = qs("#tenantAvatar");
    if (avatar) avatar.textContent = orgInitial(tenant.name);
    var loginOrg = qs("#loginOrgName");
    if (loginOrg && tenant.name) loginOrg.textContent = tenant.name;
    var topOrg = qs("#topOrgSwitch");
    if (topOrg) topOrg.title = tenant.name;
    refreshPins();
  }

  /* ---------- mobile drawer ---------- */
  function openScrim() {
    var scrim = qs("#navScrim");
    if (scrim) scrim.classList.add("open");
  }
  function closeDrawer() {
    var rail = qs("#sidebar");
    if (rail) rail.classList.remove("open");
    var scrim = qs("#navScrim");
    if (scrim) scrim.classList.remove("open");
  }

  /* ---------- events ---------- */
  function bind() {
    var collapse = qs("#navCollapse");
    if (collapse && collapse.dataset.portalBound !== "1") {
      collapse.dataset.portalBound = "1";
      collapse.addEventListener("click", toggleRail);
    }

    qsa("#tenantPicker, #topOrgSwitch").forEach(function (button) {
      if (button.dataset.portalBound === "1") return;
      button.dataset.portalBound = "1";
      button.addEventListener("click", function (event) {
        event.preventDefault();
        openOrgPopover(button);
      });
    });

    var menu = qs("#menuButton");
    if (menu && menu.dataset.portalScrim !== "1") {
      menu.dataset.portalScrim = "1";
      menu.addEventListener("click", function () { setTimeout(openScrim, 0); });
    }
    var close = qs("#sidebarClose");
    if (close && close.dataset.portalScrim !== "1") {
      close.dataset.portalScrim = "1";
      close.addEventListener("click", closeDrawer);
    }
    var scrim = qs("#navScrim");
    if (scrim && scrim.dataset.portalBound !== "1") {
      scrim.dataset.portalBound = "1";
      scrim.addEventListener("click", closeDrawer);
    }
    var mobileSearch = qs("#mobileSearch");
    if (mobileSearch && mobileSearch.dataset.portalBound !== "1") {
      mobileSearch.dataset.portalBound = "1";
      mobileSearch.addEventListener("click", function () { if (typeof window.openCommandPalette === "function") window.openCommandPalette(); });
    }
    var status = qs("#sysStatusButton");
    if (status && status.dataset.portalBound !== "1") {
      status.dataset.portalBound = "1";
      status.addEventListener("click", function () { safeToast("System status is reported by the admin service health endpoint.", "success"); });
    }

    document.addEventListener("click", function (event) {
      var pin = event.target.closest && event.target.closest("[data-nav-pin]");
      if (pin) {
        event.preventDefault();
        event.stopPropagation();
        togglePin(pin.dataset.navPin);
        return;
      }
      if (flyout && !flyout.contains(event.target) && !event.target.closest(".nav-group-btn")) closeFlyout();
      if (orgPopover && !orgPopover.contains(event.target) && !event.target.closest("#tenantPicker, #topOrgSwitch")) closeOrgPopover();
    });
    document.addEventListener("keydown", function (event) {
      if (event.key !== "Enter" && event.key !== " ") return;
      var pin = event.target.closest && event.target.closest("[data-nav-pin]");
      if (!pin) return;
      event.preventDefault();
      event.stopPropagation();
      togglePin(pin.dataset.navPin);
    }, true);
    document.addEventListener("keydown", function (event) {
      if (event.key === "Escape") {
        if (flyout) {
          var groupId = flyout.dataset.group;
          closeFlyout();
          qs('.nav-group-btn[data-nav-group="' + groupId + '"]')?.focus();
        }
        closeOrgPopover();
        closeDrawer();
      }
    }, true);
    document.addEventListener("keydown", function () { document.documentElement.dataset.keyboard = "1"; }, { once: true });
    window.addEventListener("scroll", function () { closeFlyout(); closeOrgPopover(); }, true);
    window.addEventListener("resize", function () {
      closeFlyout();
      closeOrgPopover();
      if (isDesktop()) closeDrawer();
      applyCollapsed();
      syncNav();
    });
    window.addEventListener("hashchange", function () { setTimeout(syncNav, 0); });
  }

  /* ---------- boot ---------- */
  function boot() {
    buildGroups();
    applyCollapsed();
    bind();
    syncNav();
    syncShell();
    var observer = new MutationObserver(function (records) {
      var relevant = records.some(function (record) {
        if (record.type === "childList") {
          return record.target.id === "adminApp" || record.target.id === "viewRoot" || record.target.closest?.("#tenantNameMini, #adminName");
        }
        if (record.type !== "attributes") return false;
        var node = record.target;
        return node.id === "adminApp" || node.id === "tenantNameMini" || node.id === "adminName" ||
          Boolean(node.closest && node.closest("#nav, .topbar"));
      });
      if (relevant) {
        syncNav();
        syncShell();
      }
    });
    observer.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["class", "hidden"] });
    var nameObserver = new MutationObserver(function () { syncShell(); });
    ["#tenantNameMini", "#adminName"].forEach(function (selector) {
      var node = qs(selector);
      if (node) nameObserver.observe(node, { childList: true, characterData: true, subtree: true });
    });
    // The first bootstrap resolves after i18n; re-read chrome when it does.
    setTimeout(() => { syncShell(); decoratePage(); }, 400);
    setTimeout(() => { syncShell(); decoratePage(); }, 1200);
  }

  window.A8M_PORTAL = {
    toggleRail: toggleRail,
    openOrg: function () { var anchor = qs("#tenantPicker"); if (anchor) openOrgPopover(anchor); },
    closeOrg: closeOrgPopover,
    syncNav: syncNav,
    syncShell: syncShell
  };

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", boot, { once: true });
  else boot();
})();
