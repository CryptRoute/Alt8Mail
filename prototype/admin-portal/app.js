/* Alt8Mail Admin Portal — concept prototype logic.
   Synthetic data; no API calls; no production actions. */

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));
const ic = (name, cls = "icon") =>
  `<svg class="${cls}" aria-hidden="true" focusable="false"><use href="#i-${name}"></use></svg>`;
const esc = (value = "") =>
  String(value).replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));
const fmt = new Intl.NumberFormat("en-US");

function readStore(key, fallback = null) {
  try {
    return localStorage.getItem(key) ?? fallback;
  } catch {
    return fallback;
  }
}

function writeStore(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {}
}

function readJson(key, fallback = null) {
  try {
    const raw = localStorage.getItem(key);
    return raw ? JSON.parse(raw) : fallback;
  } catch {
    return fallback;
  }
}

function writeJson(key, value) {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {}
}

const state = {
  route: "dashboard",
  navRoute: "dashboard",
  navCollapsed: readStore("a8m-admin-nav-collapsed", "true") !== "false",
  navOpen: {
    home: true,
    directory: true,
    mail: true,
    governance: true,
    migration: false,
    reports: false,
    integrations: false,
    workspace: false,
  },
  orgId: readStore("a8m-admin-org", "northstar"),
  plan: readStore("a8m-admin-plan", "business"),
  dashboardPreset: readStore("a8m-admin-dashboard", "operations"),
  customWidgets: readJson("a8m-admin-widgets", null),
  builderWidgets: [],
  usersQuery: "",
  userTab: "all",
  userRole: "all",
  userOrg: "all",
  selected: new Set(),
  userDetailId: null,
  userDetailTab: "overview",
  domainId: "northstar-mail.com",
  policy: "security",
  policyDirty: false,
  policyValues: {},
  addUser: null,
};

/* ---------- theme ---------- */

function readTheme() {
  try {
    return localStorage.getItem("a8m-concept-theme") === "dark" ? "dark" : "light";
  } catch {
    return "light";
  }
}

function applyTheme(theme) {
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem("a8m-concept-theme", theme);
  } catch {}
  const button = $("#themeToggle");
  if (button) {
    const dark = theme === "dark";
    button.innerHTML = ic(dark ? "sun" : "moon");
    button.setAttribute("aria-label", dark ? "Switch to light theme" : "Switch to dark theme");
    button.title = dark ? "Switch to light theme" : "Switch to dark theme";
  }
}

document.documentElement.dataset.theme = readTheme();

function toggleTheme() {
  applyTheme(document.documentElement.dataset.theme === "dark" ? "light" : "dark");
}

/* ---------- toast / overlays ---------- */

let toastTimer;
function toast(message) {
  const root = $("#toastRoot");
  if (!root) return;
  const item = document.createElement("div");
  item.className = "toast";
  item.setAttribute("role", "status");
  item.innerHTML = `${ic("check", "icon-sm")}<span>${esc(message)}</span>`;
  root.appendChild(item);
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    item.style.opacity = "0";
    item.style.transform = "translateY(3px)";
    setTimeout(() => item.remove(), 180);
  }, 3000);
}

function closeRail() {
  const rail = $("#rail");
  const scrim = $("#navScrim");
  const menu = $("#menuBtn");
  if (!rail) return;
  rail.classList.remove("is-open");
  scrim?.classList.remove("is-open");
  menu?.setAttribute("aria-expanded", "false");
}

function openRail() {
  const rail = $("#rail");
  const scrim = $("#navScrim");
  const menu = $("#menuBtn");
  rail?.classList.add("is-open");
  scrim?.classList.add("is-open");
  menu?.setAttribute("aria-expanded", "true");
}

/* ---------- command palette ---------- */

const COMMANDS = [
  { label: "Dashboard", meta: "Page", icon: "grid", href: "#/dashboard" },
  { label: "Users", meta: "Page", icon: "users", href: "#/users" },
  { label: "Domains", meta: "Page", icon: "globe", href: "#/domains" },
  { label: "Policies", meta: "Page", icon: "lock", href: "#/policies" },
  { label: "Audit log", meta: "Concept", icon: "list" },
  { label: "Roles & access", meta: "Concept", icon: "key" },
  { label: "Identity & SSO", meta: "Enterprise", icon: "id" },
  { label: "Quarantine", meta: "Concept", icon: "shield" },
  { label: "Message trace", meta: "Concept", icon: "list" },
  { label: "MCP governance", meta: "Enterprise", icon: "plug" },
  { label: "Settings", meta: "Concept", icon: "sliders" },
];

let commandState = { active: 0, filtered: COMMANDS.slice() };

function closeCommand() {
  const wrap = $(".command-wrap");
  if (!wrap) return;
  wrap.remove();
  document.removeEventListener("keydown", commandKeydown);
}

function chooseCommand(index) {
  const item = commandState.filtered[index];
  if (!item) return;
  closeCommand();
  if (item.href) {
    location.hash = item.href;
  } else {
    toast(`${item.label} is present in the full console — not wired in this concept.`);
  }
}

function renderCommandList() {
  const list = $("#commandList");
  if (!list) return;
  if (!commandState.filtered.length) {
    list.innerHTML = `<li class="command-empty">No matching destination.</li>`;
    return;
  }
  list.innerHTML = commandState.filtered
    .map(
      (item, index) => `
      <li>
        <button class="command-item${index === commandState.active ? " is-active" : ""}" type="button" data-command-index="${index}">
          ${ic(item.icon)}<span>${esc(item.label)}</span><span class="command-meta">${esc(item.meta)}</span>
        </button>
      </li>`
    )
    .join("");
  list.querySelector("[data-command-index]")?.scrollIntoView({ block: "nearest" });
}

function commandKeydown(event) {
  if (event.key === "Escape") {
    closeCommand();
    return;
  }
  if (!commandState.filtered.length) return;
  if (event.key === "ArrowDown") {
    event.preventDefault();
    commandState.active = (commandState.active + 1) % commandState.filtered.length;
    renderCommandList();
  }
  if (event.key === "ArrowUp") {
    event.preventDefault();
    commandState.active =
      (commandState.active - 1 + commandState.filtered.length) % commandState.filtered.length;
    renderCommandList();
  }
  if (event.key === "Enter") {
    event.preventDefault();
    chooseCommand(commandState.active);
  }
}

function openCommand(initial = "") {
  if ($(".command-wrap")) return;
  const previous = document.activeElement;
  const wrap = document.createElement("div");
  wrap.className = "command-wrap";
  wrap.innerHTML = `
    <div class="command" role="dialog" aria-modal="true" aria-label="Search administration">
      <div class="command-input">
        ${ic("search")}
        <input id="commandInput" type="search" autocomplete="off" spellcheck="false" placeholder="Search pages and actions…" aria-label="Search pages and actions">
        <kbd>Esc</kbd>
      </div>
      <ul class="command-list" id="commandList"></ul>
    </div>`;
  document.body.appendChild(wrap);
  const input = $("#commandInput", wrap);
  input.value = initial;
  commandState = {
    active: 0,
    filtered: COMMANDS.filter((item) =>
      `${item.label} ${item.meta}`.toLowerCase().includes(initial.toLowerCase())
    ),
  };
  renderCommandList();
  input.focus();
  input.addEventListener("input", () => {
    commandState.filtered = COMMANDS.filter((item) =>
      `${item.label} ${item.meta}`.toLowerCase().includes(input.value.toLowerCase())
    );
    commandState.active = 0;
    renderCommandList();
  });
  wrap.addEventListener("click", (event) => {
    if (event.target === wrap) closeCommand();
    const button = event.target.closest("[data-command-index]");
    if (button) chooseCommand(Number(button.dataset.commandIndex));
  });
  document.addEventListener("keydown", commandKeydown);
  wrap.addEventListener("keydown", (event) => {
    if (event.key === "Escape") closeCommand();
  });
  // Restore focus when the overlay closes.
  const observer = new MutationObserver(() => {
    if (!document.body.contains(wrap)) {
      observer.disconnect();
      if (previous && document.contains(previous)) previous.focus();
    }
  });
  observer.observe(document.body, { childList: true });
}

/* ---------- navigation data ---------- */

const NAV_GROUPS = [
  {
    id: "home",
    label: "Home",
    icon: "grid",
    items: [
      { id: "dashboard", label: "Dashboard", icon: "grid", href: "#/dashboard" },
    ],
  },
  {
    id: "directory",
    label: "Directory & Identity",
    icon: "users",
    items: [
      { id: "users", label: "Users", icon: "users", href: "#/users", count: "2,480" },
      { label: "Groups", icon: "group" },
      { label: "Team Inboxes", icon: "inbox" },
      { label: "Org Units", icon: "tree" },
      { label: "Resources", icon: "calendar" },
      { label: "Identity & SSO", icon: "id", ent: true },
      { label: "Provisioning", icon: "users", ent: true },
    ],
  },
  {
    id: "mail",
    label: "Mail Management",
    icon: "mail",
    items: [
      { id: "domains", label: "Domains", icon: "globe", href: "#/domains", count: "6" },
      { label: "Message Trace", icon: "list" },
      { label: "Quarantine", icon: "shield", count: "38", warn: true },
      { label: "Connectors", icon: "plug", ent: true },
      { label: "Transport Rules", icon: "sliders" },
    ],
  },
  {
    id: "governance",
    label: "Governance",
    icon: "shield",
    items: [
      { label: "Audit Log", icon: "list" },
      { id: "policies", label: "Policies", icon: "lock", href: "#/policies" },
      { label: "Roles & Access (RBAC)", icon: "key" },
      { label: "Compliance", icon: "shield", ent: true },
    ],
  },
  {
    id: "migration",
    label: "Migration",
    icon: "refresh",
    items: [
      { label: "Migration Batches", icon: "refresh" },
      { label: "Endpoints", icon: "plug", ent: true },
    ],
  },
  {
    id: "reports",
    label: "Reports",
    icon: "chart",
    items: [
      { label: "Mail reports", icon: "chart" },
      { label: "Analytics", icon: "chart", ent: true },
      { label: "Migration reports", icon: "chart", ent: true },
    ],
  },
  {
    id: "integrations",
    label: "Integrations",
    icon: "plug",
    items: [
      { label: "Integrations", icon: "plug" },
      { label: "CRM Sync", icon: "users", ent: true },
      { label: "Backup & Restore", icon: "refresh", ent: true },
    ],
  },
  {
    id: "workspace",
    label: "Workspace",
    icon: "layers",
    items: [
      { label: "AI Assistant", icon: "sparkles" },
      { label: "Storage", icon: "drive" },
      { label: "MCP Governance", icon: "plug", ent: true },
      { label: "Add-ons", icon: "grid" },
    ],
  },
];
function planIsCommunity() {
  return state.plan === "community";
}

function navItemMarkup(item) {
  const active = item.id && item.id === state.navRoute;
  const locked = planIsCommunity() && item.ent;
  const attrs = locked
    ? `href="#" data-locked="${esc(item.label)}"`
    : item.href
      ? `href="${item.href}"`
      : `href="#" data-unbuilt="${esc(item.label)}"`;
  const title = `${item.label}${locked ? " — Enterprise feature" : ""}`;
  const aria = `${item.label}${item.count ? `, ${item.count}` : ""}${locked ? ", Enterprise feature" : ""}`;
  const lock = locked
    ? `<span class="nav-lock" aria-hidden="true" title="Enterprise feature">${ic("lock", "icon-sm")}</span>`
    : item.count
      ? `<em class="${item.warn ? "warn" : ""}">${item.count}</em>`
      : "";
  return `<a class="nav-item" ${attrs}${active ? ' aria-current="page"' : ""} title="${esc(title)}" aria-label="${esc(aria)}">
    ${ic(item.icon)}<span>${esc(item.label)}</span>${lock}
  </a>`;
}

function railIsCollapsed() {
  return state.navCollapsed && window.matchMedia("(min-width: 981px)").matches;
}

function renderNav() {
  const nav = $("#nav");
  if (!nav) return;
  const collapsed = railIsCollapsed();
  nav.innerHTML =
    NAV_GROUPS.map((group) => {
      const open = state.navOpen[group.id] !== false;
      const current = group.items.some((item) => item.id === state.navRoute);
      return `<section class="nav-group${current ? " is-current-group" : ""}" data-open="${open}">
        <button class="nav-group-btn${current ? " is-current-group" : ""}" type="button" data-nav-group="${group.id}" aria-expanded="${collapsed ? "false" : String(open)}" aria-haspopup="${collapsed ? "menu" : "false"}" aria-label="${esc(group.label)}" title="${esc(group.label)}">
          ${ic(group.icon, "icon-sm nav-group-icon")}
          <span class="nav-group-label">${group.label}</span>
          ${ic("chevron-down", "icon-sm nav-group-chevron")}
        </button>
        <div class="nav-items">${group.items.map(navItemMarkup).join("")}</div>
      </section>`;
    }).join("");
  $$("[data-nav-group]", nav).forEach((button) => {
    button.addEventListener("click", (event) => {
      event.stopPropagation();
      const id = button.dataset.navGroup;
      if (railIsCollapsed()) {
        openGroupFlyout(id, button);
        return;
      }
      state.navOpen[id] = !state.navOpen[id];
      renderNav();
    });
  });
  if (!collapsed) {
    const active = nav.querySelector('[aria-current="page"]');
    if (active) requestAnimationFrame(() => active.scrollIntoView({ block: "nearest" }));
  }
}

/* Group flyouts for the icon-only rail. */
let navFlyoutState = null;

function closeGroupFlyout() {
  if (!navFlyoutState) return;
  const { root, flyout, anchor, onDocClick, onKey, onScroll, cancelClose, closeTimer } = navFlyoutState;
  clearTimeout(closeTimer);
  if (flyout) flyout.remove();
  if (anchor) anchor.setAttribute("aria-expanded", "false");
  document.removeEventListener("click", onDocClick, true);
  document.removeEventListener("keydown", onKey, true);
  window.removeEventListener("scroll", onScroll, true);
  window.removeEventListener("resize", onScroll, true);
  if (root) root.innerHTML = "";
  navFlyoutState = null;
}

function openGroupFlyout(groupId, anchor) {
  if (!railIsCollapsed()) return;
  if (navFlyoutState?.groupId === groupId) {
    closeGroupFlyout();
    return;
  }
  closeGroupFlyout();
  const group = NAV_GROUPS.find((item) => item.id === groupId);
  const root = $("#navFlyoutRoot");
  if (!group || !root) return;
  const flyout = document.createElement("div");
  flyout.className = "nav-flyout";
  flyout.setAttribute("role", "dialog");
  flyout.setAttribute("aria-label", `${group.label} menu`);
  flyout.innerHTML = `<div class="nav-flyout-head">${ic(group.icon, "icon")}<b>${esc(group.label)}</b><span class="nav-flyout-count">${group.items.length}</span></div><div class="nav-flyout-items">${group.items.map(navItemMarkup).join("")}</div>`;
  root.appendChild(flyout);
  const rect = anchor.getBoundingClientRect();
  const height = flyout.offsetHeight;
  const top = Math.min(Math.max(8, rect.top - 2), Math.max(8, window.innerHeight - height - 8));
  const left = Math.min(rect.right + 6, window.innerWidth - flyout.offsetWidth - 8);
  flyout.style.top = `${top}px`;
  flyout.style.left = `${left}px`;
  anchor.setAttribute("aria-expanded", "true");
  const scheduleClose = () => {
    if (!navFlyoutState) return;
    clearTimeout(navFlyoutState.closeTimer);
    navFlyoutState.closeTimer = setTimeout(closeGroupFlyout, 220);
  };
  const cancelClose = () => {
    if (navFlyoutState) clearTimeout(navFlyoutState.closeTimer);
  };
  const onDocClick = (event) => {
    if (!flyout.contains(event.target) && !anchor.contains(event.target)) closeGroupFlyout();
  };
  const onKey = (event) => {
    if (event.key === "Escape") {
      event.stopPropagation();
      closeGroupFlyout();
      anchor.focus();
    }
  };
  const onScroll = () => closeGroupFlyout();
  navFlyoutState = { groupId, root, flyout, anchor, onDocClick, onKey, onScroll, cancelClose, closeTimer: null };
  flyout.addEventListener("mouseenter", cancelClose);
  flyout.addEventListener("mouseleave", scheduleClose);
  anchor.addEventListener("mouseenter", cancelClose);
  anchor.addEventListener("mouseleave", scheduleClose);
  flyout.addEventListener("click", (event) => {
    if (event.target.closest("a, button")) setTimeout(closeGroupFlyout, 0);
  });
  document.addEventListener("click", onDocClick, true);
  document.addEventListener("keydown", onKey, true);
  window.addEventListener("scroll", onScroll, true);
  window.addEventListener("resize", onScroll, true);
}

/* Organization switcher popover. */
let orgPopoverState = null;

function closeOrgPopover() {
  if (!orgPopoverState) return;
  const { root, popover, anchor, onDocClick, onKey, onScroll } = orgPopoverState;
  if (popover) popover.remove();
  if (anchor) anchor.setAttribute("aria-expanded", "false");
  document.removeEventListener("click", onDocClick, true);
  document.removeEventListener("keydown", onKey, true);
  window.removeEventListener("scroll", onScroll, true);
  window.removeEventListener("resize", onScroll, true);
  if (root) root.innerHTML = "";
  orgPopoverState = null;
}

function openOrgPopover(anchor) {
  if (orgPopoverState?.anchor === anchor) {
    closeOrgPopover();
    return;
  }
  closeOrgPopover();
  closeGroupFlyout();
  const root = $("#orgPopoverRoot");
  if (!root) return;
  const current = activeOrg();
  const popover = document.createElement("div");
  popover.className = "org-popover";
  popover.setAttribute("role", "dialog");
  popover.setAttribute("aria-label", "Switch organization");
  popover.innerHTML = `<div class="org-popover-head"><span>Organizations</span><span class="org-popover-count">${ORGANIZATIONS.length}</span></div>
    <div class="org-list">${ORGANIZATIONS.map((org) => `<button class="org-option${org.id === current.id ? " is-current" : ""}" type="button" data-org-option="${org.id}" aria-current="${org.id === current.id ? "true" : "false"}"><span class="org-option-mark">${org.initial}</span><span class="org-option-copy"><b>${esc(org.name)}</b><small>${PLAN_LABELS[org.plan]} plan · ${org.accounts} accounts</small></span>${org.id === current.id ? `<span class="org-option-check">${ic("check", "icon-sm")}</span>` : ""}</button>`).join("")}</div>
    <div class="org-popover-foot">${ic("info", "icon-sm")}<span>Prototype: the same synthetic workspace is reused across organizations.</span></div>`;
  root.appendChild(popover);
  const rect = anchor.getBoundingClientRect();
  const inRail = Boolean(anchor.closest(".rail"));
  const width = popover.offsetWidth;
  const height = popover.offsetHeight;
  const left = Math.min(Math.max(8, inRail ? rect.right + 8 : rect.left), window.innerWidth - width - 8);
  const top = Math.min(Math.max(8, inRail ? rect.top - 4 : rect.bottom + 6), window.innerHeight - height - 8);
  popover.style.left = `${left}px`;
  popover.style.top = `${top}px`;
  anchor.setAttribute("aria-expanded", "true");
  const onDocClick = (event) => {
    if (!popover.contains(event.target) && !anchor.contains(event.target)) closeOrgPopover();
  };
  const onKey = (event) => {
    if (event.key === "Escape") {
      event.stopPropagation();
      closeOrgPopover();
      anchor.focus();
    }
  };
  const onScroll = () => closeOrgPopover();
  orgPopoverState = { root, popover, anchor, onDocClick, onKey, onScroll };
  $$("[data-org-option]", popover).forEach((button) => {
    button.addEventListener("click", () => selectOrganization(button.dataset.orgOption));
  });
  document.addEventListener("click", onDocClick, true);
  document.addEventListener("keydown", onKey, true);
  window.addEventListener("scroll", onScroll, true);
  window.addEventListener("resize", onScroll, true);
  popover.querySelector("[data-org-option]")?.focus();
}

function selectOrganization(id) {
  const org = ORGANIZATIONS.find((item) => item.id === id);
  if (!org) return;
  closeOrgPopover();
  if (org.id === state.orgId) return;
  state.orgId = org.id;
  writeStore("a8m-admin-org", org.id);
  updateOrgChrome();
  if (state.plan !== org.plan) {
    applyPlan(org.plan);
  } else {
    renderRouter();
  }
  toast(`Organization switched to ${org.name}.`);
}

/* ---------- overview data ---------- */

const WORK = [
  { severity: "high", title: "DMARC record missing", scope: "northstar-mail.com · DNS", owner: "Security", age: "18m", action: "Review DNS", href: "#/domains" },
  { severity: "high", title: "Quarantine spike", scope: "38 messages held · last 12m", owner: "Security", age: "12m", action: "Open quarantine", unbuilt: "Quarantine" },
  { severity: "medium", title: "MFA coverage below policy", scope: "412 users · Identity", owner: "Identity", age: "2h", action: "View users", href: "#/users" },
  { severity: "medium", title: "Mailbox migration stalled", scope: "Sales team · 18% copied", owner: "IT operations", age: "4h", action: "Open migration", unbuilt: "Migration" },
  { severity: "low", title: "License at 95%", scope: "2,480 of 2,600 seats", owner: "Finance", age: "1d", action: "Manage plan", unbuilt: "Plan & features" },
  { severity: "low", title: "Administrator role granted", scope: "Avery Chen · Governance", owner: "Governance", age: "3d", action: "View audit", unbuilt: "Audit log" },
];

const ACTIVITY = [
  { time: "11:42", actor: "Avery Chen", action: "suspended a user", target: "jonas.bell@northstar.com" },
  { time: "11:16", actor: "Policy engine", action: "sent MFA reminders to", target: "412 users" },
  { time: "10:58", actor: "Priya Raman", action: "added a domain", target: "northstar-mail.com" },
  { time: "10:31", actor: "System", action: "paused migration for", target: "Sales team · 18%" },
];

const MAIL_FLOW = [
  [3120, 3, 0], [2840, 2, 0], [2610, 1, 0], [2380, 2, 0], [2210, 3, 0],
  [2490, 2, 0], [3180, 3, 0], [4260, 4, 1], [5320, 5, 0], [6040, 6, 1],
  [6480, 7, 0], [6720, 6, 0], [6980, 5, 0], [7100, 8, 1], [4380, 21, 2],
  [6420, 9, 1], [7040, 7, 0], [6820, 6, 0], [6480, 5, 0], [5980, 4, 0],
  [5520, 4, 1], [4980, 3, 0], [4380, 3, 0], [3720, 2, 0],
];

const mailStats = (() => {
  const delivered = MAIL_FLOW.reduce((sum, row) => sum + row[0], 0);
  const deferred = MAIL_FLOW.reduce((sum, row) => sum + row[1], 0);
  const bounced = MAIL_FLOW.reduce((sum, row) => sum + row[2], 0);
  const total = delivered + deferred + bounced;
  return {
    delivered,
    deferred,
    bounced,
    deliveredRate: (delivered / total) * 100,
    deferredRate: (deferred / total) * 100,
    bouncedRate: (bounced / total) * 100,
  };
})();

function signalCell({ label, value, unit, detail, stateName, progress, href, unbuilt }) {
  const attrs = href ? `href="${href}"` : `href="#" data-unbuilt="${esc(unbuilt)}"`;
  return `<a class="signal-cell" data-state="${stateName}" ${attrs} aria-label="${esc(label)}: ${esc(detail)}">
    <span class="signal-top"><span class="dot ${stateName}"></span><span class="signal-label">${esc(label)}</span></span>
    ${ic("chevron-right", "icon-sm signal-arrow")}
    <span class="signal-value">${value}${unit ? `<span class="unit">${unit}</span>` : ""}</span>
    <span class="signal-detail">${esc(detail)}</span>
    <span class="signal-track" aria-hidden="true"><span class="signal-fill" style="width:${progress}%"></span></span>
  </a>`;
}

function workTableMarkup() {
  return `<table class="work-table" aria-label="Open work">
    <thead><tr><th scope="col">Open work</th><th scope="col">Owner</th><th scope="col">Age</th><th scope="col" style="text-align:right">Action</th></tr></thead>
    <tbody>${WORK.map((item) => {
      const action = item.href
        ? `<a class="link-action" href="${item.href}">${esc(item.action)} ${ic("chevron-right", "icon-sm")}</a>`
        : `<button class="link-action" type="button" data-unbuilt="${esc(item.unbuilt)}">${esc(item.action)} ${ic("chevron-right", "icon-sm")}</button>`;
      return `<tr>
        <td class="work-main">
          <div class="work-line"><span class="severity ${item.severity}"><span class="dot ${item.severity === "high" ? "danger" : item.severity === "medium" ? "warn" : ""}"></span>${item.severity}</span><span class="work-title">${esc(item.title)}</span></div>
          <div class="work-scope">${esc(item.scope)}</div>
        </td>
        <td class="work-owner">${esc(item.owner)}</td>
        <td class="work-age">${esc(item.age)}</td>
        <td class="work-action">${action}</td>
      </tr>`;
    }).join("")}</tbody>
  </table>`;
}

function chartMarkup() {
  const max = 8000;
  const bars = MAIL_FLOW.map(([delivered, deferred, bounced], hour) => {
    const dp = (delivered / max) * 100;
    const fp = Math.max((deferred / max) * 100, deferred ? 0.5 : 0);
    const bp = Math.max((bounced / max) * 100, bounced ? 0.35 : 0);
    const label = `${String(hour).padStart(2, "0")}:00 — ${fmt.format(delivered)} delivered, ${deferred} deferred, ${bounced} bounced`;
    return `<div class="bar" title="${label}">
      <div class="bar-bounced" style="height:${bp}%"></div>
      <div class="bar-deferred" style="height:${fp}%"></div>
      <div class="bar-delivered" style="height:${dp}%"></div>
    </div>`;
  }).join("");
  const dataRows = MAIL_FLOW.map(([delivered, deferred, bounced], hour) => `<tr><td>${String(hour).padStart(2, "0")}:00</td><td>${fmt.format(delivered)}</td><td>${deferred}</td><td>${bounced}</td></tr>`).join("");
  return `<div class="chart-summary">
      <div class="chart-metric"><span class="chart-metric-label">Delivered</span><span class="chart-metric-value">${fmt.format(mailStats.delivered)}</span></div>
      <div class="chart-metric"><span class="chart-metric-label">Deferred</span><span class="chart-metric-value small">${mailStats.deferredRate.toFixed(2)}%</span></div>
      <div class="chart-metric"><span class="chart-metric-label">Bounced</span><span class="chart-metric-value small">${mailStats.bouncedRate.toFixed(2)}%</span></div>
      <div class="chart-legend" aria-label="Chart legend">
        <span class="legend-item"><span class="legend-swatch"></span>Delivered</span>
        <span class="legend-item"><span class="legend-swatch deferred"></span>Deferred</span>
        <span class="legend-item"><span class="legend-swatch bounced"></span>Bounced</span>
      </div>
    </div>
    <div class="chart-frame">
      <div class="chart-y" aria-hidden="true"><span>8k</span><span>6k</span><span>4k</span><span>2k</span><span>0</span></div>
      <div class="chart-plot" role="img" aria-label="Outbound mail volume over the last 24 hours. Delivered volume is near the top of a fixed 0 to 8,000 per hour scale; deferred and bounced volumes are minimal, with a small deferred spike at 14:00.">
        <div class="chart-bars" aria-hidden="true">${bars}</div>
        <span class="chart-incident" aria-hidden="true"><span>14:00</span></span>
      </div>
    </div>
    <div class="chart-frame"><span></span><div class="chart-x"><span>00</span><span>04</span><span>08</span><span>12</span><span>16</span><span>20</span><span>23</span></div></div>
    <details class="chart-data"><summary>View hourly data</summary><table><thead><tr><th>Hour</th><th>Delivered</th><th>Deferred</th><th>Bounced</th></tr></thead><tbody>${dataRows}</tbody></table></details>`;
}

function overviewMarkup() {
  const mailRate = mailStats.deliveredRate.toFixed(2);
  return `<div class="page">
    ${pageHead({
      title: "Overview",
      sub: `Northstar Group <span class="sep">·</span> Production <span class="sep">·</span> 30 November 2026`,
      actions: `<button class="btn ghost" type="button" data-unbuilt="Audit log">${ic("list")} Open audit log</button><button class="btn primary" type="button" data-toast="User creation is not wired in this prototype.">${ic("plus")} Add user</button>`,
    })}
    <div class="signal" aria-label="Tenant signal summary">
      ${signalCell({ label: "Mail flow", value: mailRate, unit: "%", detail: `0 blocked queues · ${mailStats.deferredRate.toFixed(2)}% deferred`, stateName: "good", progress: 100, unbuilt: "Message trace" })}
      ${signalCell({ label: "Identity", value: "83", unit: "%", detail: "412 users below MFA policy", stateName: "warn", progress: 83, href: "#/users" })}
      ${signalCell({ label: "Domains", value: "4 / 6", detail: "2 domains need attention", stateName: "warn", progress: 67, href: "#/domains" })}
      ${signalCell({ label: "License", value: "95", unit: "%", detail: "2,480 of 2,600 seats", stateName: "warn", progress: 95, unbuilt: "Plan & features" })}
    </div>
    <div class="overview-grid">
      <div class="overview-main">
        <section class="section" aria-labelledby="open-work-title">
          <div class="section-head">
            <h2 id="open-work-title">Open work</h2><span class="section-count">6</span>
            <div class="section-actions"><button class="link-action" type="button" data-unbuilt="Open work">View all ${ic("chevron-right", "icon-sm")}</button></div>
          </div>
          ${workTableMarkup()}
        </section>
        <section class="section" aria-labelledby="mail-flow-title">
          <div class="section-head">
            <h2 id="mail-flow-title">Mail flow</h2><span class="section-note">Last 24h · fixed 0–8k/hour</span>
            <div class="section-actions"><button class="link-action" type="button" data-unbuilt="Message trace">Open trace ${ic("chevron-right", "icon-sm")}</button></div>
          </div>
          ${chartMarkup()}
        </section>
      </div>
      <div class="overview-side">
        <section class="section" aria-labelledby="activity-title">
          <div class="section-head"><h2 id="activity-title">Recent activity</h2><div class="section-actions"><button class="link-action" type="button" data-unbuilt="Audit log">Audit log ${ic("chevron-right", "icon-sm")}</button></div></div>
          <ol class="activity-list">${ACTIVITY.map((item) => `<li class="activity-item"><span class="activity-time">${item.time}</span><span class="activity-text"><b>${esc(item.actor)}</b> ${esc(item.action)}<span class="activity-target">${esc(item.target)}</span></span></li>`).join("")}</ol>
        </section>
        <section class="section" aria-labelledby="directory-title">
          <div class="section-head"><h2 id="directory-title">Directory</h2><div class="section-actions"><a class="link-action" href="#/users">Users ${ic("chevron-right", "icon-sm")}</a></div></div>
          <div class="snapshot">
            <div class="snapshot-item"><div class="snapshot-label">Accounts</div><div class="snapshot-value">2,480</div><a class="snapshot-link" href="#/users">View</a></div>
            <div class="snapshot-item"><div class="snapshot-label">Groups</div><div class="snapshot-value">42</div><button class="snapshot-link link-quiet" type="button" data-unbuilt="Groups">View</button></div>
            <div class="snapshot-item"><div class="snapshot-label">Org units</div><div class="snapshot-value">12</div><button class="snapshot-link link-quiet" type="button" data-unbuilt="Org units">View</button></div>
          </div>
        </section>
        <section class="section" aria-labelledby="coverage-title">
          <div class="section-head"><h2 id="coverage-title">Policy coverage</h2><div class="section-actions"><a class="link-action" href="#/policies">Manage ${ic("chevron-right", "icon-sm")}</a></div></div>
          <ul class="coverage-list">
            <li class="coverage-item warn"><span class="dot warn"></span><span>MFA enrollment</span><span class="coverage-state">83%</span></li>
            <li class="coverage-item warn"><span class="dot warn"></span><span>DMARC enforcement</span><span class="coverage-state">4 of 6</span></li>
            <li class="coverage-item good"><span class="dot good"></span><span>Audit retention</span><span class="coverage-state">365 days</span></li>
            <li class="coverage-item good"><span class="dot good"></span><span>Identity provider</span><span class="coverage-state">Entra ID</span></li>
          </ul>
        </section>
      </div>
    </div>
    ${pageFoot()}
  </div>`;
}

/* ---------- dashboards ---------- */

const PLAN_LABELS = {
  community: "Community",
  pro: "Pro",
  business: "Business",
  enterprise: "Enterprise",
};

const ORGANIZATIONS = [
  { id: "northstar", name: "Northstar Group", initial: "N", plan: "business", role: "Organization administrator", accounts: "2,480", region: "Region EU-West" },
  { id: "meridian", name: "Meridian Health", initial: "M", plan: "enterprise", role: "Compliance administrator", accounts: "8,120", region: "Region EU-West" },
  { id: "harbor", name: "Harbor Logistics", initial: "H", plan: "pro", role: "Organization administrator", accounts: "640", region: "Region EU-Central" },
  { id: "arclight", name: "Arclight Studio", initial: "A", plan: "community", role: "Organization owner", accounts: "24", region: "Region US-East" },
];

function activeOrg() {
  return ORGANIZATIONS.find((org) => org.id === state.orgId) || ORGANIZATIONS[0];
}

function orgName() {
  return activeOrg().name;
}

function updateOrgChrome() {
  const org = activeOrg();
  const setText = (id, value) => {
    const el = document.getElementById(id);
    if (el) el.textContent = value;
  };
  setText("orgMarkRail", org.initial);
  setText("orgNameRail", org.name);
  setText("orgNameTop", org.name);
  setText("railUserRole", org.role);
  setText("accountRole", org.role);
  setText("systemRegion", org.region);
  const railOrg = document.getElementById("railOrgSwitch");
  const topOrg = document.getElementById("topOrgSwitch");
  [railOrg, topOrg].forEach((button) => {
    if (!button) return;
    button.setAttribute("aria-label", `Switch organization: ${org.name}`);
  });
  const account = document.getElementById("accountBtn");
  if (account) account.setAttribute("aria-label", `Account: Avery Chen, ${org.role.toLowerCase()}`);
}

const DASH_PRESETS = [
  {
    id: "essentials",
    tier: "Pro",
    title: "Essentials",
    description: "Mailbox health, setup and the numbers a small team checks first.",
    widgets: ["essentials-health", "setup", "usage", "signins", "top-mailboxes", "activity"],
  },
  {
    id: "operations",
    tier: "Business",
    title: "Mail operations",
    description: "The daily operating view: work, flow, domains and quarantine.",
    widgets: ["signal", "open-work", "activity", "mail-flow", "coverage", "domain-health", "quarantine"],
  },
  {
    id: "security",
    tier: "Enterprise",
    title: "Security & compliance",
    description: "Identity risk, MFA coverage, sign-ins, audit and retention.",
    widgets: ["security-signal", "risk-queue", "mfa-coverage", "activity", "auth-volume", "audit-trail", "retention"],
  },
];

const DASHBOARD_SIGNINS = [
  { time: "11:38", user: "Amara Okafor", device: "Chrome · macOS", place: "Austin, US", state: "Allowed" },
  { time: "11:21", user: "Priya Raman", device: "Edge · Windows", place: "Austin, US", state: "Allowed" },
  { time: "10:54", user: "Jonas Bell", device: "Unknown · Linux", place: "Lagos, NG", state: "Blocked" },
  { time: "10:32", user: "Mei Lin", device: "Outlook · Windows", place: "Singapore, SG", state: "Allowed" },
  { time: "09:58", user: "Daniel Osei", device: "iOS Mail · iPhone", place: "London, UK", state: "Challenged" },
];

const DASHBOARD_MAILBOXES = [
  { name: "Amara Okafor", org: "Corporate", sent: "4,280", storage: "8.4 GB" },
  { name: "Priya Raman", org: "IT", sent: "3,910", storage: "6.1 GB" },
  { name: "Mei Lin", org: "Finance", sent: "2,760", storage: "5.8 GB" },
  { name: "Daniel Osei", org: "IT", sent: "2,140", storage: "3.2 GB" },
  { name: "Hana Suzuki", org: "Legal", sent: "1,890", storage: "4.8 GB" },
];

const DASHBOARD_RISKS = [
  { severity: "high", title: "3 risky sign-ins", detail: "Identity · last 24h", owner: "Security", age: "12m", action: "Review" },
  { severity: "high", title: "MFA coverage below policy", detail: "412 users · Identity", owner: "Identity", age: "2h", action: "View users" },
  { severity: "medium", title: "7 policy exceptions", detail: "Mail · external forwarding", owner: "Governance", age: "5h", action: "Open policy" },
  { severity: "medium", title: "2 dormant administrators", detail: "No sign-in for 45+ days", owner: "Governance", age: "1d", action: "Review roles" },
  { severity: "low", title: "1 external sharing rule", detail: "Calendar · guest access", owner: "Compliance", age: "3d", action: "Review" },
];

const DASHBOARD_AUDIT = [
  { time: "11:42", actor: "Avery Chen", action: "suspended a user", target: "jonas.bell@northstar.com" },
  { time: "11:16", actor: "Policy engine", action: "sent MFA reminders to", target: "412 users" },
  { time: "10:58", actor: "Priya Raman", action: "enabled DMARC enforcement for", target: "northstar.co" },
  { time: "10:31", actor: "System", action: "revoked a session for", target: "Daniel Osei" },
  { time: "09:48", actor: "Hana Suzuki", action: "exported the admin audit log", target: "Last 30 days" },
];

const AUTH_FLOW = [112, 94, 78, 65, 58, 72, 110, 148, 176, 164, 152, 134];

function planLabel() {
  return PLAN_LABELS[state.plan] || "Business";
}

function dashWidget(id) {
  return DASH_WIDGETS.find((widget) => widget.id === id);
}

function currentWidgetIds() {
  const preset = DASH_PRESETS.find((item) => item.id === state.dashboardPreset);
  let ids = state.dashboardPreset === "custom" && state.customWidgets
    ? state.customWidgets
    : preset?.widgets || DASH_PRESETS[1].widgets;
  if (planIsCommunity()) {
    ids = ids.filter((id) => !dashWidget(id)?.ent);
  }
  if (!ids.length) ids = DASH_PRESETS[0].widgets;
  return ids;
}

function dashboardSignal() {
  const mailRate = mailStats.deliveredRate.toFixed(2);
  return `<div class="signal" aria-label="Tenant signal summary">
    ${signalCell({ label: "Mail flow", value: mailRate, unit: "%", detail: `0 blocked queues · ${mailStats.deferredRate.toFixed(2)}% deferred`, stateName: "good", progress: 100, unbuilt: "Message trace" })}
    ${signalCell({ label: "Identity", value: "83", unit: "%", detail: "412 users below MFA policy", stateName: "warn", progress: 83, href: "#/users" })}
    ${signalCell({ label: "Domains", value: "4 / 6", detail: "2 domains need attention", stateName: "warn", progress: 67, href: "#/domains" })}
    ${signalCell({ label: "License", value: "95", unit: "%", detail: "2,480 of 2,600 seats", stateName: "warn", progress: 95, unbuilt: "Plan & features" })}
  </div>`;
}

function dashboardEssentialsHealth() {
  return `<div class="health-band">
    <div class="health-lead">
      <span class="eyebrow">Mailbox health</span>
      <h2>2,480 mailboxes, 96% healthy</h2>
      <p>412 accounts still need an MFA factor. Two domains need DNS attention.</p>
      <button class="link-action" type="button" data-unbuilt="Mailbox health">View health ${ic("chevron-right", "icon-sm")}</button>
    </div>
    <div class="health-metrics">
      <div class="health-metric"><span class="metric-kicker">Active</span><strong>2,391</strong><span class="metric-foot">of 2,480</span></div>
      <div class="health-metric"><span class="metric-kicker">Storage</span><strong>1.4 TB</strong><span class="metric-foot">of 2 TB</span></div>
      <div class="health-metric"><span class="metric-kicker">Domains</span><strong>4 / 6</strong><span class="metric-foot">healthy</span></div>
      <div class="health-metric"><span class="metric-kicker">MFA</span><strong>83%</strong><span class="metric-foot">enrolled</span></div>
    </div>
  </div>`;
}

function dashboardSetupBody() {
  const steps = [
    { label: "Add your first domain", meta: "northstar.com · verified", done: true },
    { label: "Verify DNS and DMARC", meta: "2 domains need records", done: false },
    { label: "Invite your team", meta: "42 groups · 2,480 accounts", done: true },
    { label: "Enforce MFA", meta: "412 users below policy", done: false },
    { label: "Connect your identity provider", meta: "Entra ID · connected", done: true },
  ];
  const complete = steps.filter((step) => step.done).length;
  return `<div class="setup-progress"><div class="setup-progress-label"><b>${complete} of ${steps.length} complete</b><span>${Math.round((complete / steps.length) * 100)}%</span></div><div class="setup-track"><span style="width:${(complete / steps.length) * 100}%"></span></div></div>
    <ul class="checklist">${steps.map((step) => `<li class="check-item ${step.done ? "is-done" : ""}"><span class="check-mark">${step.done ? ic("check", "icon-sm") : ""}</span><span class="check-copy"><b>${step.label}</b><small>${step.meta}</small></span>${step.done ? "" : `<button class="link-action" type="button" data-unbuilt="${esc(step.label)}">Fix</button>`}</li>`).join("")}</ul>`;
}

function dashboardUsageBody() {
  return `<div class="usage-list">
    <div class="usage-row"><div class="usage-copy"><span>Seats</span><b>2,480 / 2,600</b></div><div class="usage-track"><span style="width:95%"></span></div><small>95% of plan</small></div>
    <div class="usage-row"><div class="usage-copy"><span>Storage</span><b>1.4 TB / 2 TB</b></div><div class="usage-track"><span style="width:70%"></span></div><small>70% of plan</small></div>
    <div class="usage-row"><div class="usage-copy"><span>Outbound · 30d</span><b>117,450</b></div><div class="usage-track"><span style="width:54%"></span></div><small>54% of allowance</small></div>
    <div class="usage-row"><div class="usage-copy"><span>Add-ons</span><b>3 active</b></div><div class="usage-track"><span style="width:30%"></span></div><small>1 available</small></div>
  </div>`;
}

function dashboardSigninsBody() {
  return `<div class="mini-table-wrap"><table class="mini-table" aria-label="Recent sign-ins"><thead><tr><th>Time</th><th>User</th><th>Device</th><th>Location</th><th>Result</th></tr></thead><tbody>${DASHBOARD_SIGNINS.map((row) => `<tr><td class="mono">${row.time}</td><td>${esc(row.user)}</td><td>${esc(row.device)}</td><td>${esc(row.place)}</td><td><span class="status ${row.state === "Allowed" ? "good" : row.state === "Blocked" ? "danger" : "warn"}"><span class="dot ${row.state === "Allowed" ? "good" : row.state === "Blocked" ? "danger" : "warn"}"></span>${row.state}</span></td></tr>`).join("")}</tbody></table></div>`;
}

function dashboardMailboxesBody() {
  return `<div class="mini-table-wrap"><table class="mini-table" aria-label="Top mailboxes"><thead><tr><th>Mailbox</th><th>Org unit</th><th class="num">Sent · 30d</th><th class="num">Storage</th></tr></thead><tbody>${DASHBOARD_MAILBOXES.map((row) => `<tr><td><div class="mini-identity"><span class="avatar">${initials(row.name)}</span><span>${esc(row.name)}</span></div></td><td class="muted">${esc(row.org)}</td><td class="num">${row.sent}</td><td class="num">${row.storage}</td></tr>`).join("")}</tbody></table></div>`;
}

function dashboardDomainHealthBody() {
  return `<div class="mini-table-wrap"><table class="mini-table" aria-label="Domain health"><thead><tr><th>Domain</th><th>Status</th><th>DNS</th><th>DMARC</th><th class="num">Mailboxes</th></tr></thead><tbody>${DOMAINS.slice(0, 5).map((domain) => `<tr><td class="mono">${domain.id}</td><td><span class="status ${domain.state === "Verified" ? "good" : domain.state === "Attention" ? "danger" : "warn"}"><span class="dot ${domain.state === "Verified" ? "good" : domain.state === "Attention" ? "danger" : "warn"}"></span>${domain.state}</span></td><td class="mono">${domain.dns}</td><td class="mono">${domain.dmarc}</td><td class="num">${fmt.format(domain.mailboxes)}</td></tr>`).join("")}</tbody></table></div>`;
}

function dashboardQuarantineBody() {
  return `<div class="quarantine-band"><div><span class="metric-kicker">Held</span><strong>38</strong></div><div><span class="metric-kicker">High risk</span><strong class="danger-text">4</strong></div><div><span class="metric-kicker">Released · 24h</span><strong>12</strong></div></div>
    <ul class="plain-list"><li><span class="dot danger"></span><span><b>Invoice_2026_exe.zip</b><small>Blocked · 11:36 · sender unknown</small></span><button class="link-action" type="button" data-unbuilt="Quarantine">Review</button></li><li><span class="dot warn"></span><span><b>Re: wire instructions</b><small>Held · 10:22 · display-name spoof</small></span><button class="link-action" type="button" data-unbuilt="Quarantine">Review</button></li></ul>`;
}

function dashboardSecuritySignal() {
  return `<div class="signal" aria-label="Security posture">
    ${signalCell({ label: "MFA coverage", value: "83", unit: "%", detail: "412 users below policy", stateName: "warn", progress: 83, href: "#/users" })}
    ${signalCell({ label: "Risky sign-ins", value: "3", detail: "Last 24 hours · 2 blocked", stateName: "danger", progress: 18, unbuilt: "Identity & SSO" })}
    ${signalCell({ label: "Policy exceptions", value: "7", detail: "External forwarding · 5 users", stateName: "warn", progress: 22, href: "#/policies" })}
    ${signalCell({ label: "Admin sessions", value: "2", detail: "Avery Chen · Priya Raman", stateName: "good", progress: 100, unbuilt: "Audit log" })}
  </div>`;
}

function dashboardRiskQueueBody() {
  return `<div class="mini-table-wrap"><table class="mini-table risk-table" aria-label="Security risk queue"><thead><tr><th>Risk</th><th>Owner</th><th>Age</th><th></th></tr></thead><tbody>${DASHBOARD_RISKS.map((risk) => `<tr><td><div class="risk-line"><span class="severity ${risk.severity}"><span class="dot ${risk.severity === "high" ? "danger" : risk.severity === "medium" ? "warn" : ""}"></span>${risk.severity}</span><span><b>${esc(risk.title)}</b><small>${esc(risk.detail)}</small></span></div></td><td class="muted">${esc(risk.owner)}</td><td class="mono muted">${esc(risk.age)}</td><td class="row-action"><button class="link-action" type="button" data-unbuilt="${esc(risk.action)}">${esc(risk.action)}</button></td></tr>`).join("")}</tbody></table></div>`;
}

function dashboardMfaBody() {
  const groups = [["IT", 100], ["Corporate", 92], ["Finance", 88], ["Sales", 71], ["Support", 64]];
  return `<div class="bar-list">${groups.map(([label, value]) => `<div class="bar-row"><span class="bar-label">${label}</span><div class="bar-track"><span class="bar-fill ${value >= 90 ? "good" : value >= 75 ? "warn" : "danger"}" style="width:${value}%"></span></div><span class="bar-value">${value}%</span></div>`).join("")}</div><p class="widget-note">Organization coverage: 83% · target 95%</p>`;
}

function dashboardAuthBody() {
  const max = 200;
  const bars = AUTH_FLOW.map((value, index) => `<span class="bar" title="${String(index).padStart(2, "0")}:00 · ${value} sign-ins"><span class="bar-delivered" style="height:${(value / max) * 100}%"></span></span>`).join("");
  return `<div class="chart-summary"><div class="chart-metric"><span class="chart-metric-label">Allowed</span><span class="chart-metric-value">1,842</span></div><div class="chart-metric"><span class="chart-metric-label">Challenged</span><span class="chart-metric-value small">64</span></div><div class="chart-metric"><span class="chart-metric-label">Blocked</span><span class="chart-metric-value small danger-text">9</span></div><div class="chart-legend"><span class="legend-item"><span class="legend-swatch"></span>Allowed</span></div></div><div class="chart-frame"><div class="chart-y" aria-hidden="true"><span>200</span><span>100</span><span>0</span></div><div class="chart-plot"><div class="chart-bars">${bars}</div></div></div><div class="chart-frame"><span></span><div class="chart-x"><span>00</span><span>06</span><span>12</span><span>18</span><span>23</span></div></div>`;
}

function dashboardAuditBody() {
  return `<ol class="activity-list">${DASHBOARD_AUDIT.map((item) => `<li class="activity-item"><span class="activity-time">${item.time}</span><span class="activity-text"><b>${esc(item.actor)}</b> ${esc(item.action)}<span class="activity-target">${esc(item.target)}</span></span></li>`).join("")}</ol>`;
}

function dashboardRetentionBody() {
  const rows = [
    ["Mail retention", "365 days", "good"],
    ["Admin audit retention", "12 months", "good"],
    ["Legal hold", "2 matters", "warn"],
    ["DLP rules", "8 active", "good"],
    ["eDiscovery export", "Last run 2d ago", "warn"],
  ];
  return `<ul class="coverage-list">${rows.map(([label, value, state]) => `<li class="coverage-item ${state}"><span class="dot ${state}"></span><span>${label}</span><span class="coverage-state">${value}</span></li>`).join("")}</ul><p class="widget-note">Enterprise retention controls are governed by tenant policy.</p>`;
}

const DASH_WIDGETS = [
  { id: "essentials-health", title: "Mailbox health", category: "Mailbox", span: 12, bare: true, description: "Health summary for mailboxes, storage, domains and MFA.", render: dashboardEssentialsHealth },
  { id: "setup", title: "Setup checklist", category: "Mailbox", span: 7, description: "The next steps to a healthy tenant.", note: "3 of 5 complete", render: dashboardSetupBody, action: `<button class="link-action" type="button" data-unbuilt="Setup checklist">Continue ${ic("chevron-right", "icon-sm")}</button>` },
  { id: "usage", title: "Plan usage", category: "Plan", span: 5, description: "Seats, storage and send allowance against the current plan.", note: "Current plan", render: dashboardUsageBody },
  { id: "signins", title: "Recent sign-ins", category: "Identity", span: 5, description: "Successful and blocked sign-ins across the tenant.", note: "Last 2 hours", render: dashboardSigninsBody },
  { id: "top-mailboxes", title: "Top mailboxes", category: "Mailbox", span: 7, description: "The busiest mailboxes by sent volume.", note: "Last 30 days", render: dashboardMailboxesBody },
  { id: "activity", title: "Recent activity", category: "Audit", span: 4, description: "The latest admin and policy events.", note: "Live", render: dashboardAuditBody, action: `<button class="link-action" type="button" data-unbuilt="Audit log">Audit log ${ic("chevron-right", "icon-sm")}</button>` },
  { id: "signal", title: "Tenant signals", category: "Mail", span: 12, bare: true, description: "Mail flow, identity, domain and plan health in one strip.", render: dashboardSignal },
  { id: "open-work", title: "Open work", category: "Operations", span: 8, description: "Prioritised operator work across mail, identity and plan.", note: "6 open", render: workTableMarkup, action: `<button class="link-action" type="button" data-unbuilt="Open work">View all ${ic("chevron-right", "icon-sm")}</button>` },
  { id: "mail-flow", title: "Mail flow", category: "Mail", span: 8, description: "Delivered, deferred and bounced mail over the last 24 hours.", note: "Last 24h · fixed 0–8k/hour", render: chartMarkup, action: `<button class="link-action" type="button" data-unbuilt="Message trace">Open trace ${ic("chevron-right", "icon-sm")}</button>` },
  { id: "coverage", title: "Policy coverage", category: "Governance", span: 4, description: "MFA, DMARC, retention and identity coverage.", render: () => `<ul class="coverage-list"><li class="coverage-item warn"><span class="dot warn"></span><span>MFA enrollment</span><span class="coverage-state">83%</span></li><li class="coverage-item warn"><span class="dot warn"></span><span>DMARC enforcement</span><span class="coverage-state">4 of 6</span></li><li class="coverage-item good"><span class="dot good"></span><span>Audit retention</span><span class="coverage-state">365 days</span></li><li class="coverage-item good"><span class="dot good"></span><span>Identity provider</span><span class="coverage-state">Entra ID</span></li></ul>`, action: `<a class="link-action" href="#/policies">Manage ${ic("chevron-right", "icon-sm")}</a>` },
  { id: "domain-health", title: "Domain health", category: "Domains", span: 7, description: "Verification, DNS and enforcement state for each domain.", note: "4 of 6 verified", render: dashboardDomainHealthBody, action: `<a class="link-action" href="#/domains">Open domains ${ic("chevron-right", "icon-sm")}</a>` },
  { id: "quarantine", title: "Quarantine", category: "Security", span: 5, description: "Held messages that need a decision.", note: "38 held", render: dashboardQuarantineBody, action: `<button class="link-action" type="button" data-unbuilt="Quarantine">Review ${ic("chevron-right", "icon-sm")}</button>` },
  { id: "security-signal", title: "Security posture", category: "Security", span: 12, bare: true, ent: true, description: "MFA, risky sign-ins, policy exceptions and admin sessions.", render: dashboardSecuritySignal },
  { id: "risk-queue", title: "Risk queue", category: "Security", span: 8, ent: true, description: "The security work that needs an owner.", note: "5 open", render: dashboardRiskQueueBody, action: `<button class="link-action" type="button" data-unbuilt="Risk queue">View all ${ic("chevron-right", "icon-sm")}</button>` },
  { id: "mfa-coverage", title: "MFA coverage", category: "Identity", span: 4, ent: true, description: "MFA enrollment by org unit.", note: "Target 95%", render: dashboardMfaBody },
  { id: "auth-volume", title: "Sign-in volume", category: "Identity", span: 8, ent: true, description: "Allowed, challenged and blocked sign-ins.", note: "Last 24h", render: dashboardAuthBody, action: `<button class="link-action" type="button" data-unbuilt="Identity & SSO">Open sign-ins ${ic("chevron-right", "icon-sm")}</button>` },
  { id: "audit-trail", title: "Audit trail", category: "Audit", span: 4, ent: true, description: "Recent identity, policy and admin changes.", note: "Live", render: dashboardAuditBody, action: `<button class="link-action" type="button" data-unbuilt="Audit log">Open audit ${ic("chevron-right", "icon-sm")}</button>` },
  { id: "retention", title: "Retention & compliance", category: "Compliance", span: 8, ent: true, description: "Retention, legal hold, DLP and export state.", note: "Tenant policy", render: dashboardRetentionBody, action: `<button class="link-action" type="button" data-unbuilt="Compliance">Manage ${ic("chevron-right", "icon-sm")}</button>` },
];

function dashboardTabMarkup(preset) {
  const active = state.dashboardPreset === preset.id;
  const locked = preset.id === "security" && planIsCommunity();
  return `<button class="dash-tab" type="button" role="tab" aria-selected="${active}" data-dash-preset="${preset.id}"${locked ? ` data-locked="${esc(preset.title)} dashboard"` : ""}>
    <span class="dash-tier">${preset.tier}</span>
    <span class="dash-name">${preset.title}</span>
    ${locked ? ic("lock", "icon-sm") : ""}
  </button>`;
}

function dashboardWidgetMarkup(widget) {
  if (!widget) return "";
  if (widget.bare) {
    return `<section class="dash-widget is-bare" style="grid-column:span ${widget.span}" aria-label="${esc(widget.title)}">${widget.render()}</section>`;
  }
  return `<section class="dash-widget" style="grid-column:span ${widget.span}" aria-labelledby="widget-${widget.id}">
    <header class="widget-head"><div class="widget-title"><h2 id="widget-${widget.id}">${esc(widget.title)}</h2>${widget.note ? `<span class="widget-note">${esc(widget.note)}</span>` : ""}</div>${widget.action ? `<div class="section-actions">${widget.action}</div>` : ""}</header>
    <div class="widget-body">${widget.render()}</div>
  </section>`;
}

function dashboardMarkup() {
  if (state.dashboardPreset === "security" && planIsCommunity()) {
    state.dashboardPreset = "operations";
    writeStore("a8m-admin-dashboard", state.dashboardPreset);
  }
  const preset = DASH_PRESETS.find((item) => item.id === state.dashboardPreset);
  const ids = currentWidgetIds();
  const custom = Array.isArray(state.customWidgets) && state.customWidgets.length > 0;
  return `<div class="page">
    ${pageHead({
      title: "Dashboard",
      sub: `${esc(orgName())} <span class="sep">·</span> ${planLabel()} plan <span class="sep">·</span> 30 November 2026`,
      purpose: "Choose the view that matches your day, then shape the widgets and save it as your default.",
      actions: `<button class="btn ghost" type="button" data-customize-dashboard title="Choose widgets, order them and save your default view.">${ic("sliders")} Customize</button><button class="btn primary" type="button" data-add-user title="Create a mailbox; the draft can be minimized and restored.">${ic("plus")} Add user</button>`,
    })}
    <div class="dash-switcher">
      <div class="dash-tabs" role="tablist" aria-label="Dashboard presets">${DASH_PRESETS.map(dashboardTabMarkup).join("")}${custom ? `<button class="dash-tab" type="button" role="tab" aria-selected="${state.dashboardPreset === "custom"}" data-dash-preset="custom"><span class="dash-tier">Saved</span><span class="dash-name">My dashboard</span></button>` : ""}</div>
      <span class="dash-switcher-note">${preset ? `Preset · ${preset.description}` : "Your saved widget layout."}</span>
    </div>
    <div class="dashboard-grid">${ids.map((id) => dashboardWidgetMarkup(dashWidget(id))).join("")}</div>
    ${pageFoot()}
  </div>`;
}

function renderDashboardView() {
  const view = $("#view");
  if (!view) return;
  view.innerHTML = dashboardMarkup();
  bindDashboard();
}

function bindDashboard() {
  $$("[data-dash-preset]").forEach((button) => {
    button.addEventListener("click", () => {
      if (button.hasAttribute("data-locked")) return;
      state.dashboardPreset = button.dataset.dashPreset;
      writeStore("a8m-admin-dashboard", state.dashboardPreset);
      renderDashboardView();
    });
  });
  $("[data-customize-dashboard]")?.addEventListener("click", openDashboardBuilder);
}

function openDashboardBuilder() {
  const basePreset = DASH_PRESETS.find((item) => item.id === state.dashboardPreset);
  state.builderWidgets = state.dashboardPreset === "custom" && state.customWidgets
    ? state.customWidgets.slice()
    : (basePreset?.widgets || DASH_PRESETS[1].widgets).slice();
  const root = $("#overlayRoot");
  if (!root) return;
  root.innerHTML = `<div class="scrim" data-close-builder></div>
    <aside class="builder-drawer" role="dialog" aria-modal="true" aria-labelledby="builderTitle">
      <header class="builder-head"><div><h2 id="builderTitle">Customize dashboard</h2><p>Pick what you see first. The order here is the order on the page.</p></div><button class="icon-btn" type="button" aria-label="Close dashboard customizer" data-close-builder>${ic("x")}</button></header>
      <div class="builder-body" id="builderBody">${builderBodyMarkup()}</div>
      <footer class="builder-foot"><span class="builder-tip">${ic("info", "icon-sm")} Saved as your default in this prototype browser.</span><div><button class="btn sm" type="button" data-builder-reset>Reset</button><button class="btn sm primary" type="button" data-builder-save>Save dashboard</button></div></footer>
    </aside>`;
  const close = () => {
    root.innerHTML = "";
    document.removeEventListener("keydown", onKey);
  };
  const onKey = (event) => {
    if (event.key === "Escape") close();
  };
  document.addEventListener("keydown", onKey);
  const resetBuilder = () => {
    const preset = DASH_PRESETS.find((item) => item.id === (state.dashboardPreset === "custom" ? "operations" : state.dashboardPreset));
    state.builderWidgets = (preset?.widgets || DASH_PRESETS[1].widgets).slice();
    const body = $("#builderBody");
    if (body) { body.innerHTML = builderBodyMarkup(); bindBuilder(close); }
  };
  const saveBuilder = () => {
    if (!state.builderWidgets.length) return;
    state.customWidgets = state.builderWidgets.slice();
    state.dashboardPreset = "custom";
    writeJson("a8m-admin-widgets", state.customWidgets);
    writeStore("a8m-admin-dashboard", "custom");
    close();
    renderDashboardView();
    toast("Dashboard saved as your default.");
  };
  $$("[data-close-builder]", root).forEach((button) => button.addEventListener("click", close));
  root.querySelector("[data-builder-reset]")?.addEventListener("click", resetBuilder);
  root.querySelector("[data-builder-save]")?.addEventListener("click", saveBuilder);
  bindBuilder(close);
}

function builderBodyMarkup() {
  const selected = state.builderWidgets.map((id) => dashWidget(id)).filter(Boolean);
  const available = DASH_WIDGETS.filter((widget) => !state.builderWidgets.includes(widget.id));
  return `<div class="builder-tip">${ic("info", "icon-sm")}<span>Widgets are scoped to your tenant and permissions. Enterprise widgets stay locked on Community.</span></div>
    <section class="builder-section"><h3>Start from a preset</h3><div class="builder-presets">${DASH_PRESETS.map((preset) => {
      const locked = preset.id === "security" && planIsCommunity();
      return `<button class="builder-preset" type="button" data-builder-preset="${preset.id}"${locked ? " disabled" : ""}><span class="dash-tier">${preset.tier}</span><b>${preset.title}</b><small>${preset.description}</small>${locked ? `<span class="lock-note">${ic("lock", "icon-sm")} Enterprise</span>` : ""}</button>`;
    }).join("")}</div></section>
    <section class="builder-section"><h3>Your widgets <span class="section-count">${selected.length}</span></h3>${selected.length ? `<ol class="builder-selected">${selected.map((widget, index) => `<li><span class="builder-index">${String(index + 1).padStart(2, "0")}</span><span class="builder-widget-copy"><b>${esc(widget.title)}</b><small>${esc(widget.category)}</small></span><span class="builder-order"><button class="icon-btn" type="button" aria-label="Move ${esc(widget.title)} up" data-move-widget="${widget.id}" data-direction="-1"${index === 0 ? " disabled" : ""}>${ic("arrow-up", "icon-sm")}</button><button class="icon-btn" type="button" aria-label="Move ${esc(widget.title)} down" data-move-widget="${widget.id}" data-direction="1"${index === selected.length - 1 ? " disabled" : ""}>${ic("arrow-down", "icon-sm")}</button></span><button class="icon-btn" type="button" aria-label="Remove ${esc(widget.title)}" data-remove-widget="${widget.id}">${ic("x", "icon-sm")}</button></li>`).join("")}</ol>` : `<p class="builder-empty">Add at least one widget to save a dashboard.</p>`}</section>
    <section class="builder-section"><h3>Add widgets</h3><div class="builder-library">${available.length ? available.map((widget) => {
      const locked = widget.ent && planIsCommunity();
      return `<div class="builder-library-row"><span class="builder-widget-copy"><b>${esc(widget.title)}</b><small>${esc(widget.description)}</small></span><button class="btn sm" type="button" data-add-widget="${widget.id}"${locked ? " disabled" : ""}>${locked ? `${ic("lock", "icon-sm")} Enterprise` : `${ic("plus", "icon-sm")} Add`}</button></div>`;
    }).join("") : `<p class="builder-empty">Every available widget is already on your dashboard.</p>`}</div></section>`;
}

function bindBuilder(close) {
  const body = $("#builderBody");
  if (!body) return;
  $$("[data-builder-preset]", body).forEach((button) => {
    button.addEventListener("click", () => {
      const preset = DASH_PRESETS.find((item) => item.id === button.dataset.builderPreset);
      if (!preset) return;
      state.builderWidgets = preset.widgets.slice();
      body.innerHTML = builderBodyMarkup();
      bindBuilder(close);
    });
  });
  $$("[data-add-widget]", body).forEach((button) => {
    button.addEventListener("click", () => {
      if (!state.builderWidgets.includes(button.dataset.addWidget)) state.builderWidgets.push(button.dataset.addWidget);
      body.innerHTML = builderBodyMarkup();
      bindBuilder(close);
    });
  });
  $$("[data-remove-widget]", body).forEach((button) => {
    button.addEventListener("click", () => {
      state.builderWidgets = state.builderWidgets.filter((id) => id !== button.dataset.removeWidget);
      body.innerHTML = builderBodyMarkup();
      bindBuilder(close);
    });
  });
  $$("[data-move-widget]", body).forEach((button) => {
    button.addEventListener("click", () => {
      const index = state.builderWidgets.indexOf(button.dataset.moveWidget);
      const next = index + Number(button.dataset.direction);
      if (index < 0 || next < 0 || next >= state.builderWidgets.length) return;
      [state.builderWidgets[index], state.builderWidgets[next]] = [state.builderWidgets[next], state.builderWidgets[index]];
      body.innerHTML = builderBodyMarkup();
      bindBuilder(close);
    });
  });
}

/* ---------- users data ---------- */

const USERS = [
  { id: "u1", name: "Amara Okafor", email: "amara.okafor@northstar.com", status: "Active", role: "User administrator", mfa: "On", org: "Corporate", signin: "2 min ago", aliases: 2, manager: "Priya Raman", created: "12 Mar 2024", lastIp: "10.24.8.14" },
  { id: "u2", name: "Priya Raman", email: "priya.raman@northstar.com", status: "Active", role: "Global administrator", mfa: "On", org: "IT", signin: "18 min ago", aliases: 0, manager: "Amara Okafor", created: "04 Jan 2023", lastIp: "10.24.2.9" },
  { id: "u3", name: "Jonas Bell", email: "jonas.bell@northstar.com", status: "Suspended", role: "Member", mfa: "Off", org: "Sales", signin: "3 days ago", aliases: 1, manager: "Mei Lin", created: "08 Sep 2024", lastIp: "10.24.9.41" },
  { id: "u4", name: "Mei Lin", email: "mei.lin@northstar.com", status: "Active", role: "Member", mfa: "On", org: "Finance", signin: "41 min ago", aliases: 0, manager: "Hana Suzuki", created: "15 Nov 2023", lastIp: "10.24.5.7" },
  { id: "u5", name: "Daniel Osei", email: "daniel.osei@northstar.eu", status: "Active", role: "Helpdesk administrator", mfa: "On", org: "IT", signin: "1 hr ago", aliases: 1, manager: "Priya Raman", created: "21 Feb 2024", lastIp: "10.24.2.18" },
  { id: "u6", name: "Sofia Marchetti", email: "sofia.marchetti@northstar.eu", status: "Active", role: "Member", mfa: "On", org: "Design", signin: "2 hrs ago", aliases: 0, manager: "Amara Okafor", created: "02 Jul 2024", lastIp: "10.24.7.33" },
  { id: "u7", name: "Ethan Brooks", email: "ethan.brooks@northstar-mail.com", status: "Invited", role: "Member", mfa: "Pending", org: "Operations", signin: "never", aliases: 0, manager: "Daniel Osei", created: "28 Nov 2026", lastIp: "—" },
  { id: "u8", name: "Hana Suzuki", email: "hana.suzuki@northstar.com", status: "Active", role: "Compliance administrator", mfa: "On", org: "Legal", signin: "5 hrs ago", aliases: 0, manager: "Priya Raman", created: "19 Apr 2023", lastIp: "10.24.6.22" },
  { id: "u9", name: "Lucas Ferreira", email: "lucas.ferreira@northstar.com", status: "Active", role: "Member", mfa: "Off", org: "Sales", signin: "1 day ago", aliases: 3, manager: "Jonas Bell", created: "13 Jun 2025", lastIp: "10.24.9.17" },
  { id: "u10", name: "Nadia Haddad", email: "nadia.haddad@northstar.eu", status: "Active", role: "Member", mfa: "On", org: "Support", signin: "6 hrs ago", aliases: 1, manager: "Sofia Marchetti", created: "30 Aug 2024", lastIp: "10.24.4.12" },
];

const USER_TABS = [
  { id: "all", label: "All users", total: "2,480", test: () => true },
  { id: "active", label: "Active", total: "2,391", test: (u) => u.status === "Active" },
  { id: "suspended", label: "Suspended", total: "42", test: (u) => u.status === "Suspended" },
  { id: "mfa", label: "MFA missing", total: "412", test: (u) => u.mfa !== "On" },
  { id: "admins", label: "Administrators", total: "18", test: (u) => u.role.includes("administrator") },
];

const ORG_UNITS = ["Corporate", "IT", "Sales", "Finance", "Design", "Operations", "Legal", "Support"];
const ROLES = ["Global administrator", "User administrator", "Helpdesk administrator", "Compliance administrator", "Member"];

function initials(name) {
  return name.split(/\s+/).slice(0, 2).map((part) => part[0]).join("").toUpperCase();
}

function avatarFor(user) {
  return `<span class="avatar" aria-hidden="true">${initials(user.name)}</span>`;
}

function statusMarkup(user) {
  const cls = user.status === "Active" ? "good" : user.status === "Suspended" ? "danger" : "warn";
  return `<span class="status ${cls}"><span class="dot ${cls}"></span>${user.status}</span>`;
}

function mfaMarkup(user) {
  const cls = user.mfa === "On" ? "mfa-on" : user.mfa === "Off" ? "mfa-off" : "mfa-pending";
  return `<span class="${cls}">${user.mfa}</span>`;
}

function userRowMarkup(user) {
  const selected = state.selected.has(user.id);
  const admin = user.role !== "Member";
  return `<tr class="is-clickable${selected ? " is-selected" : ""}" data-user-row="${user.id}" aria-label="${esc(user.name)}, ${esc(user.role)}">
    <td class="check-cell"><input type="checkbox" data-user-select="${user.id}" aria-label="Select ${esc(user.name)}"${selected ? " checked" : ""}></td>
    <td><div class="user-cell">${avatarFor(user)}<span class="user-copy"><span class="user-name">${esc(user.name)}</span><span class="user-email">${esc(user.email)}</span></span></div></td>
    <td>${statusMarkup(user)}</td>
    <td><span class="role-text${admin ? " role-admin" : ""}">${admin ? ic("shield", "icon-sm") : ""}${esc(user.role)}</span></td>
    <td>${mfaMarkup(user)}</td>
    <td class="small">${esc(user.org)}</td>
    <td><span class="signin">${esc(user.signin)}</span></td>
    <td class="num">${user.aliases || "—"}</td>
    <td class="row-action"><button class="icon-btn" type="button" aria-label="Open ${esc(user.name)}" data-open-user="${user.id}">${ic("chevron-right", "icon-sm")}</button></td>
  </tr>`;
}

function filteredUsers() {
  const tab = USER_TABS.find((item) => item.id === state.userTab) || USER_TABS[0];
  const query = state.usersQuery.trim().toLowerCase();
  return USERS.filter((user) => {
    if (!tab.test(user)) return false;
    if (query && !`${user.name} ${user.email}`.toLowerCase().includes(query)) return false;
    if (state.userRole !== "all" && user.role !== state.userRole) return false;
    if (state.userOrg !== "all" && user.org !== state.userOrg) return false;
    return true;
  });
}

function usersMarkup() {
  const tab = USER_TABS.find((item) => item.id === state.userTab) || USER_TABS[0];
  return `<div class="page">
    ${pageHead({
      title: "Users",
      sub: `2,480 accounts <span class="sep">·</span> 2,391 active <span class="sep">·</span> 18 administrators`,
      purpose: "Accounts, roles and mailbox access for your organization. Open a user for settings, mail telemetry and audit.",
      actions: `<button class="btn ghost" type="button" data-toast="Export is not wired in this prototype.">${ic("download")} Export</button><button class="btn primary" type="button" data-add-user title="Create a mailbox; the draft can be minimized and restored.">${ic("plus")} Add user</button>`,
    })}
    <div class="view-tabs" role="tablist" aria-label="User views">
      ${USER_TABS.map((item) => `<button class="tab" role="tab" type="button" aria-selected="${item.id === state.userTab}" data-user-tab="${item.id}">${item.label}<span class="tab-count">${item.total}</span></button>`).join("")}
    </div>
    <div class="toolbar">
      <div class="toolbar-search">${ic("search")}<input class="input" id="userSearch" type="search" placeholder="Search name or email…" aria-label="Search users" value="${esc(state.usersQuery)}"></div>
      <select class="select" id="userRole" aria-label="Filter by role">
        <option value="all"${state.userRole === "all" ? " selected" : ""}>All roles</option>
        ${ROLES.map((role) => `<option value="${esc(role)}"${state.userRole === role ? " selected" : ""}>${esc(role)}</option>`).join("")}
      </select>
      <select class="select" id="userOrg" aria-label="Filter by org unit">
        <option value="all"${state.userOrg === "all" ? " selected" : ""}>All org units</option>
        ${ORG_UNITS.map((org) => `<option value="${esc(org)}"${state.userOrg === org ? " selected" : ""}>${esc(org)}</option>`).join("")}
      </select>
      <span class="toolbar-spacer"></span>
      <button class="btn sm" type="button" data-unbuilt="Saved views">${ic("list")} Saved views</button>
      <button class="btn sm" type="button" data-unbuilt="Columns">${ic("columns")} Columns</button>
    </div>
    <div class="bulkbar" id="userBulkbar" hidden>
      <strong id="userBulkCount">0 selected</strong>
      <span class="bulk-actions">
        <button type="button" data-toast="Bulk suspend is not wired in this prototype.">Suspend</button>
        <button type="button" data-toast="Password reset is not wired in this prototype.">Reset password</button>
        <button type="button" data-toast="Export is not wired in this prototype.">Export</button>
      </span>
      <button class="bulk-clear" type="button" id="clearUserSelection">Clear</button>
    </div>
    <div class="table-wrap">
      <table class="table" id="usersTable" aria-label="Users">
        <thead><tr>
          <th class="check-cell"><input type="checkbox" id="selectAllUsers" aria-label="Select all visible users"></th>
          <th scope="col">User</th><th scope="col">Status</th><th scope="col">Role</th><th scope="col">MFA</th><th scope="col">Org unit</th><th scope="col">Last sign-in</th><th scope="col" class="num">Aliases</th><th class="row-action"><span class="visually-hidden">Open</span></th>
        </tr></thead>
        <tbody id="userRows">${filteredUsers().map(userRowMarkup).join("")}</tbody>
      </table>
    </div>
    <div class="table-foot"><span id="userFooterCount"></span><span class="pagination"><button class="pager-btn" type="button" aria-label="Previous page" disabled>‹</button><button class="pager-btn" type="button" aria-current="page">1</button><button class="pager-btn" type="button" data-toast="Pagination is not wired in this prototype.">2</button><button class="pager-btn" type="button" data-toast="Pagination is not wired in this prototype.">3</button><span class="mono muted">…</span><button class="pager-btn" type="button" data-toast="Pagination is not wired in this prototype.">100</button><button class="pager-btn" type="button" aria-label="Next page" data-toast="Pagination is not wired in this prototype.">›</button></span></div>
    ${pageFoot()}
  </div>`;
}

function updateUserTable() {
  const rows = filteredUsers();
  const tbody = $("#userRows");
  if (!tbody) return;
  tbody.innerHTML = rows.length
    ? rows.map(userRowMarkup).join("")
    : `<tr><td colspan="9" class="table-empty">No users match this view.</td></tr>`;
  const footer = $("#userFooterCount");
  if (footer) {
    const tab = USER_TABS.find((item) => item.id === state.userTab) || USER_TABS[0];
    footer.textContent = `${rows.length} sample row${rows.length === 1 ? "" : "s"} · ${tab.total} total`;
  }
  updateBulkbar(rows);
}

function updateBulkbar(visibleRows = filteredUsers()) {
  const bar = $("#userBulkbar");
  const count = $("#userBulkCount");
  if (!bar || !count) return;
  bar.hidden = state.selected.size === 0;
  count.textContent = `${state.selected.size} selected`;
  const all = $("#selectAllUsers");
  if (all) {
    const visibleIds = visibleRows.map((user) => user.id);
    const selectedVisible = visibleIds.filter((id) => state.selected.has(id));
    all.checked = visibleIds.length > 0 && selectedVisible.length === visibleIds.length;
    all.indeterminate = selectedVisible.length > 0 && selectedVisible.length < visibleIds.length;
  }
}

function clearUserSelection() {
  state.selected.clear();
  $$("[data-user-select]").forEach((input) => (input.checked = false));
  $$("[data-user-row]").forEach((row) => row.classList.remove("is-selected"));
  updateBulkbar();
}

function bindUsers() {
  const search = $("#userSearch");
  search?.addEventListener("input", () => {
    state.usersQuery = search.value;
    state.selected.clear();
    updateUserTable();
  });

  $("#userRole")?.addEventListener("change", (event) => {
    state.userRole = event.target.value;
    state.selected.clear();
    updateUserTable();
  });
  $("#userOrg")?.addEventListener("change", (event) => {
    state.userOrg = event.target.value;
    state.selected.clear();
    updateUserTable();
  });

  $$("[data-user-tab]").forEach((button) => {
    button.addEventListener("click", () => {
      state.userTab = button.dataset.userTab;
      state.selected.clear();
      $$("[data-user-tab]").forEach((tab) => tab.setAttribute("aria-selected", String(tab === button)));
      updateUserTable();
    });
  });

  $("#selectAllUsers")?.addEventListener("change", (event) => {
    const visible = filteredUsers();
    if (event.target.checked) {
      visible.forEach((user) => state.selected.add(user.id));
    } else {
      visible.forEach((user) => state.selected.delete(user.id));
    }
    updateUserTable();
  });

  $("#clearUserSelection")?.addEventListener("click", clearUserSelection);

  const table = $("#usersTable");
  table?.addEventListener("change", (event) => {
    const checkbox = event.target.closest("[data-user-select]");
    if (!checkbox) return;
    const id = checkbox.dataset.userSelect;
    if (checkbox.checked) state.selected.add(id);
    else state.selected.delete(id);
    checkbox.closest("tr")?.classList.toggle("is-selected", checkbox.checked);
    updateBulkbar();
  });

  table?.addEventListener("click", (event) => {
    const opener = event.target.closest("[data-open-user]");
    if (opener) {
      event.preventDefault();
      openUserDetail(opener.dataset.openUser);
      return;
    }
    if (event.target.closest("input, button, a")) return;
    const row = event.target.closest("[data-user-row]");
    if (row) openUserDetail(row.dataset.userRow);
  });

  table?.addEventListener("keydown", (event) => {
    if (event.key !== "Enter" && event.key !== " ") return;
    const row = event.target.closest("[data-user-row]");
    if (row && event.target === row) {
      event.preventDefault();
      openUserDetail(row.dataset.userRow);
    }
  });

  updateUserTable();
}

function openUserDrawer(userId) {
  const user = USERS.find((item) => item.id === userId);
  if (!user) return;
  const root = $("#overlayRoot");
  if (!root) return;
  const previous = document.activeElement;
  const groups = [user.role === "Member" ? "All staff" : "Administrators", `${user.org} team`];
  root.innerHTML = `<div class="scrim" data-close-drawer></div>
    <aside class="drawer" role="dialog" aria-modal="true" aria-labelledby="drawerTitle">
      <header class="drawer-head">
        ${avatarFor(user)}
        <div class="drawer-head-copy"><h2 id="drawerTitle">${esc(user.name)}</h2><p>${esc(user.email)}</p></div>
        <button class="icon-btn drawer-close" type="button" aria-label="Close user details" data-close-drawer>${ic("x")}</button>
      </header>
      <div class="drawer-body">
        <section class="drawer-section"><h3>Account</h3>${statusMarkup(user)}<div class="badge accent" style="margin-left:6px">${esc(user.role)}</div></section>
        <section class="drawer-section"><h3>Access</h3><dl class="drawer-meta">
          <div><dt>MFA</dt><dd>${mfaMarkup(user)}</dd></div>
          <div><dt>Last sign-in</dt><dd>${esc(user.signin)}</dd></div>
          <div><dt>Last IP</dt><dd class="mono">${esc(user.lastIp)}</dd></div>
          <div><dt>Created</dt><dd class="mono">${esc(user.created)}</dd></div>
        </dl></section>
        <section class="drawer-section"><h3>Organization</h3><dl class="drawer-meta">
          <div><dt>Org unit</dt><dd>${esc(user.org)}</dd></div>
          <div><dt>Manager</dt><dd>${esc(user.manager)}</dd></div>
        </dl><ul class="drawer-list">${groups.map((group) => `<li><span class="dot accent"></span>${esc(group)}</li>`).join("")}</ul></section>
        <section class="drawer-section"><h3>Recent admin activity</h3><ul class="drawer-list">
          <li><span class="dot good"></span>Signed in<span class="drawer-list-meta">${esc(user.signin)}</span></li>
          <li><span class="dot"></span>MFA status checked<span class="drawer-list-meta">2 days ago</span></li>
          <li><span class="dot"></span>Role reviewed<span class="drawer-list-meta">14 Nov</span></li>
        </ul></section>
      </div>
      <footer class="drawer-foot">
        <button class="btn sm" type="button" data-toast="Password reset is not wired in this prototype.">Reset password</button>
        <button class="btn sm danger" type="button" data-toast="Suspend is guarded and not wired in this prototype.">Suspend</button>
        <button class="link-action drawer-foot-link" type="button" data-toast="The full user record is not wired in this prototype.">Open full record ${ic("chevron-right", "icon-sm")}</button>
      </footer>
    </aside>`;
  const close = () => {
    root.innerHTML = "";
    document.removeEventListener("keydown", onKey);
    if (previous && document.contains(previous)) previous.focus();
  };
  const onKey = (event) => {
    if (event.key === "Escape") close();
  };
  document.addEventListener("keydown", onKey);
  $$("[data-close-drawer]", root).forEach((button) => button.addEventListener("click", close));
  $(".drawer-close", root)?.focus();
}

/* ---------- user detail ---------- */

const USER_TELEMETRY = {
  u1: { inbound: 1284, outbound: 342, delivered: "99.6%", bounced: 4, storage: "8.4 GB", quota: "25 GB", used: 34, sessions: 3 },
  u2: { inbound: 2140, outbound: 586, delivered: "99.8%", bounced: 2, storage: "6.1 GB", quota: "25 GB", used: 24, sessions: 2 },
  u3: { inbound: 64, outbound: 12, delivered: "86.1%", bounced: 9, storage: "2.8 GB", quota: "25 GB", used: 11, sessions: 0 },
  u4: { inbound: 982, outbound: 208, delivered: "99.9%", bounced: 1, storage: "5.8 GB", quota: "25 GB", used: 23, sessions: 1 },
  u5: { inbound: 846, outbound: 194, delivered: "99.7%", bounced: 2, storage: "3.2 GB", quota: "25 GB", used: 13, sessions: 2 },
  u6: { inbound: 744, outbound: 161, delivered: "99.9%", bounced: 0, storage: "4.1 GB", quota: "25 GB", used: 16, sessions: 1 },
  u7: { inbound: 0, outbound: 0, delivered: "—", bounced: 0, storage: "0 GB", quota: "25 GB", used: 0, sessions: 0 },
  u8: { inbound: 1102, outbound: 276, delivered: "99.8%", bounced: 1, storage: "4.8 GB", quota: "25 GB", used: 19, sessions: 2 },
  u9: { inbound: 620, outbound: 118, delivered: "98.4%", bounced: 6, storage: "3.9 GB", quota: "25 GB", used: 16, sessions: 1 },
  u10: { inbound: 890, outbound: 205, delivered: "99.5%", bounced: 3, storage: "3.6 GB", quota: "25 GB", used: 14, sessions: 1 },
};

const USER_MESSAGES = [
  { direction: "Inbound", subject: "Q4 budget review", counterparty: "Mei Lin", status: "Delivered", time: "11:34" },
  { direction: "Outbound", subject: "Re: Q4 budget review", counterparty: "Mei Lin", status: "Delivered", time: "11:31" },
  { direction: "Inbound", subject: "Domain renewal notice", counterparty: "registrar@northstar.example", status: "Delivered", time: "10:48" },
  { direction: "Outbound", subject: "Weekly operations report", counterparty: "operations@northstar.com", status: "Delivered", time: "10:12" },
  { direction: "Inbound", subject: "Calendar: design review", counterparty: "Sofia Marchetti", status: "Delivered", time: "09:54" },
  { direction: "Outbound", subject: "Contract redlines", counterparty: "legal@northstar.example", status: "Deferred", time: "09:20" },
];

const USER_SIGNINS = [
  { time: "11:38", device: "Chrome · macOS", place: "Austin, US", ip: "10.24.8.14", state: "Allowed" },
  { time: "09:12", device: "Outlook · Windows", place: "Austin, US", ip: "10.24.8.14", state: "Allowed" },
  { time: "Yesterday", device: "iOS Mail · iPhone", place: "Austin, US", ip: "10.24.8.14", state: "Allowed" },
  { time: "2 days ago", device: "Chrome · macOS", place: "Austin, US", ip: "10.24.8.14", state: "Allowed" },
];

const USER_ADMIN_LOG = [
  { time: "11:42", actor: "Avery Chen", action: "suspended a user", target: "jonas.bell@northstar.com" },
  { time: "Yesterday", actor: "Priya Raman", action: "updated mailbox quota for", target: "amara.okafor@northstar.com" },
  { time: "2 days ago", actor: "Avery Chen", action: "reset MFA for", target: "amara.okafor@northstar.com" },
  { time: "5 days ago", actor: "Policy engine", action: "enforced MFA policy for", target: "412 users" },
];

function userById(id) {
  return USERS.find((user) => user.id === id);
}

function userTelemetry(user) {
  return USER_TELEMETRY[user.id] || {
    inbound: 500 + (user.name.length * 31),
    outbound: 120 + (user.name.length * 11),
    delivered: "99.6%",
    bounced: 2,
    storage: "3.4 GB",
    quota: "25 GB",
    used: 14,
    sessions: 1,
  };
}

function userFlow(user) {
  const telemetry = userTelemetry(user);
  const base = Math.max(8, Math.round(telemetry.inbound / 28));
  return Array.from({ length: 14 }, (_, index) => {
    const inbound = Math.max(0, Math.round(base * (0.7 + ((index * 7 + 3) % 9) / 12)));
    const outbound = Math.max(0, Math.round((telemetry.outbound / 60) * (0.5 + ((index * 5 + 2) % 7) / 9)));
    return { inbound, outbound };
  });
}

function openUserDetail(id) {
  const user = userById(id);
  if (!user) return;
  state.userDetailId = id;
  state.userDetailTab = "overview";
  location.hash = `#/users/${id}`;
}

function userActivityChart(user) {
  const flow = userFlow(user);
  const max = Math.max(...flow.map((day) => Math.max(day.inbound, day.outbound)), 20);
  const bars = flow.map((day, index) => `<div class="user-bar-group" title="Day ${index + 1}: ${day.inbound} inbound, ${day.outbound} outbound"><span class="user-bar in" style="height:${(day.inbound / max) * 100}%"></span><span class="user-bar out" style="height:${(day.outbound / max) * 100}%"></span></div>`).join("");
  return `<div class="widget-body"><div class="chart-summary"><div class="chart-metric"><span class="chart-metric-label">Inbound</span><span class="chart-metric-value">${fmt.format(userTelemetry(user).inbound)}</span></div><div class="chart-metric"><span class="chart-metric-label">Outbound</span><span class="chart-metric-value">${fmt.format(userTelemetry(user).outbound)}</span></div><div class="chart-legend"><span class="legend-item"><span class="legend-swatch"></span>Inbound</span><span class="legend-item"><span class="legend-swatch outbound"></span>Outbound</span></div></div><div class="user-chart" role="img" aria-label="Inbound and outbound mail volume for the last 14 days">${bars}</div><div class="user-chart-axis"><span>14 days ago</span><span>Today</span></div></div>`;
}

function userTabMarkup(user) {
  if (state.userDetailTab === "mail") {
    return `<div class="section"><div class="section-head"><h2>Message log</h2><span class="section-note">Inbound and outbound · sample rows</span><div class="section-actions"><button class="link-action" type="button" data-unbuilt="Message trace">Open trace ${ic("chevron-right", "icon-sm")}</button></div></div>
      <div class="table-wrap"><table class="table mini-table" aria-label="User message log"><thead><tr><th>Direction</th><th>Subject</th><th>Correspondent</th><th>Status</th><th>Time</th></tr></thead><tbody>${USER_MESSAGES.map((message) => `<tr><td><span class="badge">${message.direction}</span></td><td>${esc(message.subject)}</td><td class="mono">${esc(message.counterparty)}</td><td><span class="status ${message.status === "Delivered" ? "good" : "warn"}"><span class="dot ${message.status === "Delivered" ? "good" : "warn"}"></span>${message.status}</span></td><td class="mono">${message.time}</td></tr>`).join("")}</tbody></table></div>
      </div><div class="section"><div class="section-head"><h2>Top correspondents</h2><span class="section-note">Sent and received · last 30 days</span></div><div class="mini-table-wrap"><table class="mini-table" aria-label="Top correspondents"><thead><tr><th>Person</th><th>Direction</th><th class="num">Messages</th></tr></thead><tbody><tr><td>Mei Lin</td><td>Both</td><td class="num">94</td></tr><tr><td>Sofia Marchetti</td><td>Both</td><td class="num">71</td></tr><tr><td>operations@northstar.com</td><td>Outbound</td><td class="num">58</td></tr><tr><td>registrar@northstar.example</td><td>Inbound</td><td class="num">22</td></tr></tbody></table></div></div>`;
  }
  if (state.userDetailTab === "settings") {
    return `<div class="tip-line">${ic("info", "icon-sm")}<span>These settings apply to this mailbox only. Tenant policy can override them.</span></div>
      <section class="form-section"><div class="form-section-head"><h2>Identity</h2><p>The name and address people see in the directory.</p></div><div class="form-grid"><label class="field"><span>Display name</span><input class="input" value="${esc(user.name)}"></label><label class="field"><span>Primary email</span><input class="input mono" value="${esc(user.email)}"></label><label class="field"><span>Manager</span><input class="input" value="${esc(user.manager)}"></label><label class="field"><span>Org unit</span><input class="input" value="${esc(user.org)}"></label></div></section>
      <section class="form-section"><div class="form-section-head"><h2>Mailbox</h2><p>Quota, forwarding and automatic replies for this account.</p></div>
        <div class="setting"><div class="setting-copy"><b>Mailbox quota</b><small>Current usage ${userTelemetry(user).storage} of ${userTelemetry(user).quota}.</small></div><div class="setting-control"><select class="select" aria-label="Mailbox quota"><option>25 GB</option><option>50 GB</option><option>100 GB</option></select></div></div>
        <div class="setting"><div class="setting-copy"><b>Forwarding</b><small>Send a copy of incoming mail to another address.</small></div><div class="setting-control"><button class="switch" type="button" role="switch" aria-checked="false" aria-label="Forwarding"></button></div></div>
        <div class="setting"><div class="setting-copy"><b>Automatic reply</b><small>Reply once to each sender while enabled.</small></div><div class="setting-control"><button class="switch" type="button" role="switch" aria-checked="false" aria-label="Automatic reply"></button></div></div>
        <div class="setting"><div class="setting-copy"><b>Aliases</b><small>${user.aliases} alias${user.aliases === 1 ? "" : "es"} on this mailbox.</small></div><div class="setting-control"><button class="btn sm" type="button" data-toast="Alias editing is not wired in this prototype.">Manage</button></div></div>
      </section>
      <section class="form-section"><div class="form-section-head"><h2>Access</h2><p>Role, groups and session controls.</p></div>
        <div class="setting"><div class="setting-copy"><b>Admin role</b><small>${esc(user.role)}</small></div><div class="setting-control"><select class="select" aria-label="Admin role"><option>${esc(user.role)}</option><option>Member</option></select></div></div>
        <div class="setting"><div class="setting-copy"><b>Groups</b><small>${esc(user.org)} team · All staff${user.role !== "Member" ? " · Administrators" : ""}</small></div><div class="setting-control"><button class="btn sm" type="button" data-toast="Group membership editing is not wired in this prototype.">Manage</button></div></div>
        <div class="setting"><div class="setting-copy"><b>Require MFA</b><small>${user.mfa === "On" ? "Enrolled and compliant." : "Not compliant with tenant policy."}</small></div><div class="setting-control"><button class="switch" type="button" role="switch" aria-checked="${user.mfa === "On"}" aria-label="Require MFA"></button></div></div>
      </section>
      <div class="savebar"><span class="save-state"><span class="dot"></span>All changes saved</span><div class="save-actions"><button class="btn sm" type="button" data-toast="Changes are not written in this prototype.">Reset</button><button class="btn sm primary" type="button" data-toast="Changes are not written in this prototype.">Save changes</button></div></div>`;
  }
  if (state.userDetailTab === "security") {
    return `<div class="user-security-grid"><section class="user-panel"><div class="widget-head"><div><h2>Sign-in history</h2><span class="widget-note">Last 7 days</span></div><button class="link-action" type="button" data-toast="Session revocation is not wired in this prototype.">Revoke all</button></div><div class="mini-table-wrap"><table class="mini-table"><thead><tr><th>Time</th><th>Device</th><th>Location</th><th>IP</th><th>Result</th></tr></thead><tbody>${USER_SIGNINS.map((item) => `<tr><td class="mono">${item.time}</td><td>${esc(item.device)}</td><td>${esc(item.place)}</td><td class="mono">${item.ip}</td><td><span class="status good"><span class="dot good"></span>${item.state}</span></td></tr>`).join("")}</tbody></table></div></section>
      <section class="user-panel"><div class="widget-head"><div><h2>Admin activity</h2><span class="widget-note">This user</span></div><button class="link-action" type="button" data-unbuilt="Audit log">Open audit</button></div><ol class="activity-list wide">${USER_ADMIN_LOG.map((item) => `<li class="activity-item"><span class="activity-time">${item.time}</span><span class="activity-text"><b>${esc(item.actor)}</b> ${esc(item.action)}<span class="activity-target">${esc(item.target)}</span></span></li>`).join("")}</ol></section></div>
      <div class="section"><div class="section-head"><h2>Active sessions</h2><span class="section-note">${userTelemetry(user).sessions} active</span></div><div class="mini-table-wrap"><table class="mini-table"><thead><tr><th>Device</th><th>Location</th><th>Last active</th><th></th></tr></thead><tbody><tr><td>Chrome · macOS</td><td>Austin, US</td><td class="mono">Now</td><td class="row-action"><button class="link-action" type="button" data-toast="Session revocation is not wired in this prototype.">Revoke</button></td></tr><tr><td>iOS Mail · iPhone</td><td>Austin, US</td><td class="mono">2h ago</td><td class="row-action"><button class="link-action" type="button" data-toast="Session revocation is not wired in this prototype.">Revoke</button></td></tr><tr><td>Outlook · Windows</td><td>Austin, US</td><td class="mono">1d ago</td><td class="row-action"><button class="link-action" type="button" data-toast="Session revocation is not wired in this prototype.">Revoke</button></td></tr></tbody></table></div></div>`;
  }
  return `<div class="user-columns">
    <section class="user-panel"><div class="widget-head"><div><h2>Mailbox settings</h2><span class="widget-note">Account-level</span></div><a class="link-action" href="#/policies">Tenant policy ${ic("chevron-right", "icon-sm")}</a></div><dl class="detail-list">
      <div><dt>Quota</dt><dd>${userTelemetry(user).storage} of ${userTelemetry(user).quota}</dd></div>
      <div><dt>Forwarding</dt><dd>Off</dd></div>
      <div><dt>Automatic reply</dt><dd>Off</dd></div>
      <div><dt>Aliases</dt><dd>${user.aliases || "None"}</dd></div>
      <div><dt>Mailbox type</dt><dd>User mailbox</dd></div>
    </dl></section>
    <section class="user-panel"><div class="widget-head"><div><h2>Access & security</h2><span class="widget-note">Identity</span></div><button class="link-action" type="button" data-toast="Security details are not wired in this prototype.">Manage</button></div><dl class="detail-list">
      <div><dt>Admin role</dt><dd>${esc(user.role)}</dd></div>
      <div><dt>MFA</dt><dd><span class="status ${user.mfa === "On" ? "good" : "warn"}"><span class="dot ${user.mfa === "On" ? "good" : "warn"}"></span>${user.mfa}</span></dd></div>
      <div><dt>Last sign-in</dt><dd>${esc(user.signin)}</dd></div>
      <div><dt>Active sessions</dt><dd>${userTelemetry(user).sessions}</dd></div>
      <div><dt>Groups</dt><dd>${esc(user.org)} team</dd></div>
    </dl></section>
  </div>
  <div class="section"><div class="section-head"><h2>Recent mail activity</h2><span class="section-note">Sample rows</span><div class="section-actions"><button class="link-action" type="button" data-unbuilt="Message trace">Open trace ${ic("chevron-right", "icon-sm")}</button></div></div><div class="table-wrap"><table class="table mini-table" aria-label="Recent mail activity"><thead><tr><th>Direction</th><th>Subject</th><th>Correspondent</th><th>Status</th><th>Time</th></tr></thead><tbody>${USER_MESSAGES.slice(0, 4).map((message) => `<tr><td><span class="badge">${message.direction}</span></td><td>${esc(message.subject)}</td><td class="mono">${esc(message.counterparty)}</td><td><span class="status ${message.status === "Delivered" ? "good" : "warn"}"><span class="dot ${message.status === "Delivered" ? "good" : "warn"}"></span>${message.status}</span></td><td class="mono">${message.time}</td></tr>`).join("")}</tbody></table></div></div>
  <div class="section"><div class="section-head"><h2>Recent sign-ins</h2><span class="section-note">Last 7 days</span><div class="section-actions"><button class="link-action" type="button" data-user-tab="security">Security ${ic("chevron-right", "icon-sm")}</button></div></div><div class="mini-table-wrap"><table class="mini-table" aria-label="Recent sign-ins"><thead><tr><th>Time</th><th>Device</th><th>Location</th><th>Result</th></tr></thead><tbody>${USER_SIGNINS.slice(0, 3).map((item) => `<tr><td class="mono">${item.time}</td><td>${esc(item.device)}</td><td>${esc(item.place)}</td><td><span class="status good"><span class="dot good"></span>${item.state}</span></td></tr>`).join("")}</tbody></table></div></div>`;
}

function userDetailMarkup(id) {
  const user = userById(id);
  if (!user) {
    return `<div class="page">${pageHead({ title: "User not found", sub: "The requested account is not in this tenant.", actions: `<a class="btn" href="#/users">Back to users</a>` })}${pageFoot()}</div>`;
  }
  const telemetry = userTelemetry(user);
  return `<div class="page">
    <nav class="crumbs" aria-label="Breadcrumb"><a href="#/users">Users</a>${ic("chevron-right", "icon-sm")}<span>${esc(user.name)}</span></nav>
    <header class="user-head">
      <div class="user-head-identity">
        ${avatarFor(user).replace('class="avatar"', 'class="avatar lg"')}
        <div><h1 class="page-title">${esc(user.name)}</h1><p class="page-sub">${esc(user.email)} <span class="sep">·</span> ${esc(user.org)} <span class="sep">·</span> ${esc(user.role)}</p><div class="user-status-line">${statusMarkup(user)}<span class="badge">${user.mfa === "On" ? "MFA on" : "MFA missing"}</span></div></div>
      </div>
      <div class="head-actions"><button class="btn ghost" type="button" data-toast="Password reset is not wired in this prototype." title="Sends a one-time password reset. The action is audited.">${ic("key")} Reset password</button><button class="btn danger" type="button" data-toast="Account actions are guarded and not wired in this prototype." title="Blocks sign-in and mail delivery. The action is guarded and audited.">${user.status === "Suspended" ? "Restore account" : "Suspend account"}</button></div>
    </header>
    <p class="page-purpose">${ic("info", "icon-sm")}<span>Account settings, mailbox activity, sign-ins and audit for this user.</span></p>
    <div class="user-kpis">
      <div class="user-kpi"><span class="metric-kicker">Inbound · 30d</span><strong>${fmt.format(telemetry.inbound)}</strong><span class="metric-foot">Messages received</span></div>
      <div class="user-kpi"><span class="metric-kicker">Outbound · 30d</span><strong>${fmt.format(telemetry.outbound)}</strong><span class="metric-foot">Messages sent</span></div>
      <div class="user-kpi"><span class="metric-kicker">Delivered</span><strong>${telemetry.delivered}</strong><span class="metric-foot">${telemetry.bounced} bounced</span></div>
      <div class="user-kpi"><span class="metric-kicker">Storage</span><strong>${telemetry.used}%</strong><span class="metric-foot">${telemetry.storage} of ${telemetry.quota}</span></div>
    </div>
    <div class="user-dash-grid">
      <section class="user-panel user-panel-chart"><div class="widget-head"><div><h2>Mail activity</h2><span class="widget-note">Last 14 days</span></div><button class="link-action" type="button" data-user-tab="mail">View log ${ic("chevron-right", "icon-sm")}</button></div>${userActivityChart(user)}</section>
      <aside class="user-panel user-panel-side"><div class="widget-head"><div><h2>Mailbox</h2><span class="widget-note">${telemetry.storage} used</span></div><button class="link-action" type="button" data-user-tab="settings">Settings ${ic("chevron-right", "icon-sm")}</button></div><div class="usage-row"><div class="usage-copy"><span>Quota</span><b>${telemetry.used}%</b></div><div class="usage-track"><span style="width:${telemetry.used}%"></span></div><small>${telemetry.storage} of ${telemetry.quota}</small></div><div class="micro-list"><div><span class="dot good"></span>Aliases: ${user.aliases || "none"}</div><div><span class="dot good"></span>Forwarding: off</div><div><span class="dot good"></span>Auto-reply: off</div><div><span class="dot ${user.mfa === "On" ? "good" : "warn"}"></span>MFA: ${user.mfa}</div></div></aside>
    </div>
    <div class="view-tabs user-tabs" role="tablist" aria-label="User record sections">
      <button class="tab" role="tab" type="button" aria-selected="${state.userDetailTab === "overview"}" data-user-tab="overview">Overview</button>
      <button class="tab" role="tab" type="button" aria-selected="${state.userDetailTab === "mail"}" data-user-tab="mail">Mail activity</button>
      <button class="tab" role="tab" type="button" aria-selected="${state.userDetailTab === "settings"}" data-user-tab="settings">Settings</button>
      <button class="tab" role="tab" type="button" aria-selected="${state.userDetailTab === "security"}" data-user-tab="security">Security & audit</button>
    </div>
    <div id="userTabContent">${userTabMarkup(user)}</div>
    ${pageFoot()}
  </div>`;
}

function bindUserDetail() {
  // Tab and in-record actions are delegated from #view in init().
}


/* ---------- domains data ---------- */

const DOMAINS = [
  { id: "northstar.com", kind: "Primary", state: "Verified", dns: "5/5", dmarc: "reject", mailboxes: 1240, checked: "8 min ago", region: "eu-west-1", owner: "Priya Raman", created: "12 Jan 2023", notice: "" },
  { id: "northstar.eu", kind: "Alias", state: "Verified", dns: "5/5", dmarc: "quarantine", mailboxes: 420, checked: "8 min ago", region: "eu-west-1", owner: "Priya Raman", created: "04 Apr 2024", notice: "" },
  { id: "northstar-mail.com", kind: "Sending", state: "Pending DNS", dns: "3/5", dmarc: "none", mailboxes: 0, checked: "18 min ago", region: "eu-west-1", owner: "Avery Chen", created: "28 Nov 2026", notice: "DMARC and MTA-STS records are missing. Mail from this domain is not protected and cannot be fully verified." },
  { id: "northstar.co", kind: "Alias", state: "Verified", dns: "5/5", dmarc: "reject", mailboxes: 308, checked: "11 min ago", region: "eu-west-1", owner: "Priya Raman", created: "19 Aug 2024", notice: "" },
  { id: "northstarclinic.com", kind: "Alias", state: "Verified", dns: "5/5", dmarc: "quarantine", mailboxes: 196, checked: "12 min ago", region: "eu-west-1", owner: "Hana Suzuki", created: "02 Feb 2025", notice: "" },
  { id: "northstar-labs.com", kind: "Sending", state: "Attention", dns: "3/5", dmarc: "none", mailboxes: 316, checked: "26 min ago", region: "eu-west-1", owner: "Avery Chen", created: "17 Jun 2025", notice: "MTA-STS is in testing mode. Receiving servers may still deliver over an unencrypted connection." },
];

function recordsFor(domain) {
  const missingDmarc = domain.dmarc === "none";
  const missingSts = domain.id === "northstar-mail.com";
  const testingSts = domain.id === "northstar-labs.com";
  return [
    { type: "MX", value: "mx1.alt8mail.com · priority 10", state: "good", label: "Verified" },
    { type: "SPF", value: "v=spf1 include:_spf.alt8mail.com -all", state: "good", label: "Verified" },
    { type: "DKIM", value: "a8m-2026._domainkey · 2048-bit", state: "good", label: "Verified" },
    { type: "DMARC", value: missingDmarc ? "No record found" : `v=DMARC1; p=${domain.dmarc}; rua=mailto:dmarc@northstar.com`, state: missingDmarc ? "missing" : "good", label: missingDmarc ? "Missing" : "Verified" },
    { type: "MTA-STS", value: missingSts ? "No policy found" : testingSts ? "mode: testing · max_age=86400" : "mode: enforce · max_age=604800", state: missingSts ? "missing" : testingSts ? "warn" : "good", label: missingSts ? "Missing" : testingSts ? "Testing" : "Verified" },
  ];
}

function domainStateMarkup(domain) {
  const cls = domain.state === "Verified" ? "good" : domain.state === "Attention" ? "danger" : "warn";
  return `<span class="status ${cls}"><span class="dot ${cls}"></span>${domain.state}</span>`;
}

function domainTableMarkup() {
  return `<table class="table domain-table" aria-label="Domains">
    <thead><tr><th scope="col">Domain</th><th scope="col">Status</th><th scope="col">DNS</th><th scope="col">DMARC</th><th scope="col" class="num">Mailboxes</th><th scope="col">Checked</th></tr></thead>
    <tbody>${DOMAINS.map((domain) => `<tr class="domain-row${domain.id === state.domainId ? " is-selected" : ""}" data-domain="${domain.id}">
      <td><button class="domain-name" type="button" data-domain-select="${domain.id}" aria-current="${domain.id === state.domainId}">${domain.id}</button><div class="domain-meta">${domain.kind} domain</div></td>
      <td>${domainStateMarkup(domain)}</td>
      <td><span class="dns-score ${domain.dns === "5/5" ? "good" : "warn"}"><span class="dot ${domain.dns === "5/5" ? "good" : "warn"}"></span>${domain.dns}</span></td>
      <td><span class="mono muted">${domain.dmarc}</span></td>
      <td class="num">${fmt.format(domain.mailboxes)}</td>
      <td><span class="signin">${domain.checked}</span></td>
    </tr>`).join("")}</tbody>
  </table>`;
}

function domainDetailMarkup() {
  const domain = DOMAINS.find((item) => item.id === state.domainId) || DOMAINS[0];
  const records = recordsFor(domain);
  const good = records.filter((record) => record.state === "good").length;
  return `<aside class="domain-detail" aria-label="Domain detail: ${domain.id}">
    <div class="detail-head">
      <div class="detail-head-top">
        <div><h2>${domain.id}</h2>${domainStateMarkup(domain)}</div>
        <div class="detail-head-actions"><button class="icon-btn" type="button" aria-label="More domain actions" data-toast="Domain actions are not wired in this prototype.">${ic("more")}</button></div>
      </div>
    </div>
    ${domain.notice ? `<div class="detail-section"><div class="notice warn"><span class="dot warn"></span><span>${esc(domain.notice)}</span></div></div>` : ""}
    <section class="detail-section"><h3>DNS records · ${good}/${records.length} verified</h3>
      <ul class="records">${records.map((record) => `<li class="record">
        <span class="record-type">${record.type}</span>
        <span class="record-value${record.state === "missing" ? " missing" : ""}">${esc(record.value)}</span>
        <span class="record-state ${record.state}">${record.label}</span>
        <button class="icon-btn record-copy" type="button" aria-label="Copy ${record.type} record" data-toast="Record copy is not wired in this prototype.">${ic("copy", "icon-sm")}</button>
      </li>`).join("")}</ul>
    </section>
    <section class="detail-section"><h3>Domain posture</h3><div class="meta-grid">
      <div><div class="meta-label">DMARC policy</div><div class="meta-value mono">${domain.dmarc}</div></div>
      <div><div class="meta-label">Transport</div><div class="meta-value mono">TLS enforced</div></div>
      <div><div class="meta-label">Mailboxes</div><div class="meta-value mono">${fmt.format(domain.mailboxes)}</div></div>
      <div><div class="meta-label">Region</div><div class="meta-value mono">${domain.region}</div></div>
      <div><div class="meta-label">Owner</div><div class="meta-value">${domain.owner}</div></div>
      <div><div class="meta-label">Added</div><div class="meta-value mono">${domain.created}</div></div>
    </div></section>
    <div class="detail-foot">
      <button class="btn sm primary" type="button" data-toast="DNS check is not wired in this prototype.">${ic("refresh")} Check DNS</button>
      <button class="btn sm" type="button" data-toast="Domain management is not wired in this prototype.">Manage</button>
      <span class="detail-foot-note">Checked ${domain.checked}</span>
    </div>
  </aside>`;
}

function domainsMarkup() {
  return `<div class="page">
    ${pageHead({
      title: "Domains",
      sub: `6 domains <span class="sep">·</span> 4 verified <span class="sep">·</span> 2 need attention`,
      purpose: "Domains you send and receive mail for, with DNS, DMARC and verification state.",
      actions: `<button class="btn ghost" type="button" data-toast="Domain checks are not wired in this prototype.">${ic("refresh")} Check all</button><button class="btn primary" type="button" data-toast="Domain creation is not wired in this prototype.">${ic("plus")} Add domain</button>`,
    })}
    <div class="domains-layout">
      <div class="domain-register"><div class="table-wrap">${domainTableMarkup()}</div>
        <div class="table-foot"><span>6 domains · 2,480 mailboxes</span><span class="pagination"><button class="pager-btn" type="button" aria-current="page">1</button></span></div>
      </div>
      ${domainDetailMarkup()}
    </div>
    ${pageFoot()}
  </div>`;
}

function bindDomains() {
  $$("[data-domain-select]").forEach((button) => {
    button.addEventListener("click", (event) => {
      event.stopPropagation();
      state.domainId = button.dataset.domainSelect;
      renderDomainsView();
    });
  });
  $$("[data-domain]").forEach((row) => {
    row.addEventListener("click", (event) => {
      if (event.target.closest("button")) return;
      state.domainId = row.dataset.domain;
      renderDomainsView();
    });
  });
}

function renderDomainsView() {
  const view = $("#view");
  if (!view) return;
  view.innerHTML = domainsMarkup();
  bindDomains();
}

/* ---------- policies data ---------- */

const POLICY = [
  {
    id: "security", label: "Security", icon: "lock",
    groups: [
      { title: "Authentication", desc: "How members and administrators prove identity.", settings: [
        { id: "mfa_members", type: "switch", label: "Require MFA for all members", help: "Members must enroll a second factor before accessing mail.", value: true },
        { id: "mfa_admins", type: "switch", label: "Require MFA for administrators", help: "Administrators cannot sign in without a second factor.", value: true, locked: true, badge: "Enforced" },
        { id: "legacy_auth", type: "switch", label: "Block legacy authentication", help: "Reject IMAP, POP and SMTP AUTH clients that cannot use modern authentication.", value: true },
        { id: "session_timeout", type: "select", label: "Session timeout", help: "Administrators are signed out after this period of inactivity.", value: "8 hours", options: ["1 hour", "4 hours", "8 hours", "24 hours"] },
      ]},
      { title: "Admin access", desc: "Additional controls for privileged accounts.", settings: [
        { id: "admin_ip", type: "switch", label: "Restrict admin access by IP allowlist", help: "Only approved network ranges can reach the administration console.", value: false },
        { id: "delegated_admin", type: "switch", label: "Allow delegated administration", help: "Custom roles can be assigned to tenant teams.", value: true },
        { id: "password_min", type: "number", label: "Minimum password length", help: "Applies when a member changes their password.", value: 12 },
      ]},
      { title: "Audit & retention", desc: "What the organization keeps and for how long.", settings: [
        { id: "audit_retention", type: "select", label: "Admin audit retention", help: "Searchable history for security and compliance reviews.", value: "12 months", options: ["90 days", "6 months", "12 months", "24 months"] },
      ]},
    ],
  },
  {
    id: "mail", label: "Mail flow", icon: "mail",
    groups: [
      { title: "Routing & forwarding", desc: "How mail leaves the organization.", settings: [
        { id: "external_forwarding", type: "switch", label: "Block automatic forwarding to external addresses", help: "Prevents rules from silently forwarding mail outside Northstar Group.", value: true },
        { id: "forward_copy", type: "switch", label: "Keep a copy of forwarded mail", help: "Retains the original message for audit and eDiscovery.", value: true },
        { id: "outbound_tls", type: "switch", label: "Require TLS for outbound mail", help: "Defer delivery when the recipient cannot negotiate TLS.", value: true },
        { id: "rate_limit", type: "number", label: "Outbound rate limit per mailbox", help: "Messages per hour before the queue defers delivery.", value: 500 },
      ]},
      { title: "Protection", desc: "Filtering and quarantine defaults.", settings: [
        { id: "dmarc_policy", type: "select", label: "DMARC enforcement", help: "Applied to domains with a verified DMARC record.", value: "Quarantine", options: ["Monitor", "Quarantine", "Reject"] },
        { id: "quarantine_retention", type: "select", label: "Quarantine retention", help: "How long held messages remain reviewable.", value: "30 days", options: ["7 days", "14 days", "30 days", "60 days"] },
        { id: "attachment_filter", type: "switch", label: "Scan attachments for malware", help: "Hold or reject messages with known malicious attachments.", value: true },
      ]},
    ],
  },
  {
    id: "encryption", label: "Encryption", icon: "key",
    groups: [
      { title: "Transport", desc: "Protection for mail in transit.", settings: [
        { id: "external_tls", type: "switch", label: "Require TLS for external recipients", help: "Reject delivery to servers that do not support TLS 1.2 or later.", value: true },
        { id: "untrusted_certs", type: "switch", label: "Reject untrusted certificates", help: "Do not fall back to opportunistic TLS when a certificate fails validation.", value: true },
      ]},
      { title: "Stored mail", desc: "Protection for mail at rest.", settings: [
        { id: "encrypt_at_rest", type: "switch", label: "Encrypt stored mail", help: "Encryption at rest is enforced by the platform.", value: true, locked: true, badge: "Enforced" },
        { id: "key_rotation", type: "select", label: "Key rotation", help: "How often tenant encryption keys are rotated.", value: "90 days", options: ["30 days", "90 days", "180 days", "365 days"] },
      ]},
    ],
  },
  {
    id: "sharing", label: "Sharing", icon: "users",
    groups: [
      { title: "External sharing", desc: "What can leave the organization.", settings: [
        { id: "calendar_sharing", type: "switch", label: "Allow external calendar sharing", help: "Members can share calendars with people outside the organization.", value: true },
        { id: "guest_access", type: "switch", label: "Allow guest accounts", help: "Invite external collaborators into shared workspaces.", value: false },
        { id: "link_expiry", type: "select", label: "Default sharing link expiry", help: "Applied to newly created links.", value: "30 days", options: ["7 days", "30 days", "90 days", "Never"] },
      ]},
      { title: "Directory visibility", desc: "What members can see about each other.", settings: [
        { id: "gal_visibility", type: "switch", label: "Show profiles in the global address list", help: "Include members in autocomplete and directory search.", value: true },
        { id: "profile_edits", type: "switch", label: "Allow self-service profile edits", help: "Members can change their own display name and photo.", value: false },
      ]},
    ],
  },
  {
    id: "directory", label: "Directory", icon: "tree",
    groups: [
      { title: "Synchronization", desc: "How identities enter the directory.", settings: [
        { id: "directory_sync", type: "switch", label: "Sync from Entra ID", help: "Provision users and groups from the connected identity provider.", value: true },
        { id: "sync_deletions", type: "switch", label: "Deactivate deleted directory users", help: "Suspended users retain mail but lose console access.", value: true },
      ]},
      { title: "Defaults", desc: "Default attributes for new accounts.", settings: [
        { id: "default_role", type: "select", label: "Default member role", help: "Assigned when a user is provisioned without a role.", value: "Member", options: ["Member", "User administrator", "Helpdesk administrator"] },
        { id: "default_org", type: "select", label: "Default org unit", help: "Used when the identity provider does not supply a department.", value: "Corporate", options: ORG_UNITS },
      ]},
    ],
  },
  {
    id: "ai", label: "AI & workspace", icon: "sparkles",
    groups: [
      { title: "AI assistant", desc: "How the assistant can use tenant data.", settings: [
        { id: "ai_enabled", type: "switch", label: "Enable AI assistant", help: "Members can use the assistant in mail and workspace apps.", value: true },
        { id: "ai_mail_content", type: "switch", label: "Allow the assistant to read mail content", help: "Required for summarisation and drafting. Disabled keeps prompts metadata-only.", value: false },
        { id: "ai_retention", type: "select", label: "Prompt retention", help: "How long assistant prompts and outputs are retained.", value: "30 days", options: ["7 days", "30 days", "90 days", "Do not retain"] },
      ]},
      { title: "Connected apps", desc: "Third-party and MCP integrations.", settings: [
        { id: "mcp_connectors", type: "switch", label: "Allow MCP connectors", help: "Members can connect approved external tools to workspace data.", value: false },
        { id: "app_approval", type: "switch", label: "Require admin approval for apps", help: "New OAuth grants need an administrator to approve them.", value: true },
      ]},
    ],
  },
  {
    id: "branding", label: "Branding", icon: "grid",
    groups: [
      { title: "Sign-in appearance", desc: "How the console appears to your members.", settings: [
        { id: "login_logo", type: "select", label: "Sign-in logo", help: "Shown above the sign-in form.", value: "Northstar Group", options: ["Northstar Group", "Alt8Mail default"] },
        { id: "support_url", type: "text", label: "Support URL", help: "Linked from the sign-in and account screens.", value: "https://help.northstar.com" },
        { id: "default_language", type: "select", label: "Default language", help: "Initial language for new sessions.", value: "English (US)", options: ["English (US)", "English (UK)", "Deutsch", "Français", "العربية"] },
      ]},
    ],
  },
];

function policyValue(setting) {
  return Object.prototype.hasOwnProperty.call(state.policyValues, setting.id)
    ? state.policyValues[setting.id]
    : setting.value;
}

function policySettingMarkup(setting) {
  const labelId = `policy-${setting.id}`;
  const value = policyValue(setting);
  let control = "";
  if (setting.type === "switch") {
    control = `<button class="switch" type="button" role="switch" aria-checked="${value}" aria-labelledby="${labelId}" data-policy-switch="${setting.id}"${setting.locked ? ' aria-disabled="true"' : ""}></button>${setting.locked ? `<span class="badge">${esc(setting.badge || "Enforced")}</span>` : ""}`;
  } else if (setting.type === "select") {
    control = `<select class="select" data-policy-setting="${setting.id}" aria-labelledby="${labelId}">${setting.options.map((option) => `<option${option === value ? " selected" : ""}>${esc(option)}</option>`).join("")}</select>`;
  } else if (setting.type === "number") {
    control = `<input class="input" type="number" min="1" value="${esc(value)}" data-policy-setting="${setting.id}" aria-labelledby="${labelId}">`;
  } else {
    control = `<input class="input" type="text" value="${esc(value)}" data-policy-setting="${setting.id}" aria-labelledby="${labelId}">`;
  }
  return `<div class="setting"><div class="setting-copy"><b id="${labelId}">${esc(setting.label)}</b><small>${esc(setting.help)}</small></div><div class="setting-control">${control}</div></div>`;
}

function policyContentMarkup() {
  const section = POLICY.find((item) => item.id === state.policy) || POLICY[0];
  return `<div class="policy-main">
    <div class="policy-scope"><span>Effective for <b>2,480 users</b> · tenant policy</span><span class="scope-right">Last changed 2 days ago <button class="link-action" type="button" data-unbuilt="Audit log">Audit log ${ic("chevron-right", "icon-sm")}</button></span></div>
    ${section.groups.map((group) => `<section class="form-section"><div class="form-section-head"><h2>${esc(group.title)}</h2><p>${esc(group.desc)}</p></div>${group.settings.map(policySettingMarkup).join("")}</section>`).join("")}
    <div class="savebar"><span class="save-state" id="saveState"><span class="dot"></span>All changes saved</span><div class="save-actions"><button class="btn sm" type="button" id="resetPolicy">Reset</button><button class="btn sm primary" type="button" id="savePolicy" disabled>Save changes</button></div></div>
  </div>`;
}

function policiesMarkup() {
  return `<div class="page">
    ${pageHead({
      title: "Policies",
      sub: `Tenant policy <span class="sep">·</span> ${esc(orgName())} <span class="sep">·</span> Tenant scope`,
      purpose: "Defaults that apply to everyone unless a group or role overrides them.",
      actions: `<button class="btn ghost" type="button" data-unbuilt="Effective policy">${ic("shield")} View effective policy</button>`,
    })}
    <div class="policies-layout">
      <aside class="policy-nav"><nav class="policy-nav-list" aria-label="Policy sections">${POLICY.map((section) => `<button class="policy-nav-btn" type="button" aria-current="${section.id === state.policy}" data-policy-nav="${section.id}">${ic(section.icon, "icon-sm")}${section.label}</button>`).join("")}</nav><p class="policy-nav-note">Policy changes require a reason and are written to the admin audit log in the full product.</p></aside>
      <div id="policyContent">${policyContentMarkup()}</div>
    </div>
    ${pageFoot()}
  </div>`;
}

function updateSaveState() {
  const saveState = $("#saveState");
  const saveButton = $("#savePolicy");
  if (!saveState || !saveButton) return;
  saveState.classList.toggle("is-dirty", state.policyDirty);
  saveState.innerHTML = `<span class="dot"></span>${state.policyDirty ? "Unsaved changes" : "All changes saved"}`;
  saveButton.disabled = !state.policyDirty;
}

function markPolicyDirty() {
  state.policyDirty = true;
  updateSaveState();
}

function bindPolicy() {
  $$("[data-policy-nav]").forEach((button) => {
    button.addEventListener("click", () => {
      state.policy = button.dataset.policyNav;
      $("#policyContent").innerHTML = policyContentMarkup();
      $$("[data-policy-nav]").forEach((nav) => nav.setAttribute("aria-current", String(nav === button)));
      bindPolicyContent();
      updateSaveState();
    });
  });
  bindPolicyContent();
}

function bindPolicyContent() {
  $$("[data-policy-switch]").forEach((button) => {
    button.addEventListener("click", () => {
      if (button.getAttribute("aria-disabled") === "true") return;
      const id = button.dataset.policySwitch;
      const next = button.getAttribute("aria-checked") !== "true";
      button.setAttribute("aria-checked", String(next));
      state.policyValues[id] = next;
      markPolicyDirty();
    });
  });
  $$("[data-policy-setting]").forEach((control) => {
    control.addEventListener("change", () => {
      state.policyValues[control.dataset.policySetting] = control.value;
      markPolicyDirty();
    });
  });
  $("#savePolicy")?.addEventListener("click", () => {
    state.policyDirty = false;
    updateSaveState();
    toast("Policy changes are not written in this concept prototype.");
  });
  $("#resetPolicy")?.addEventListener("click", () => {
    state.policyValues = {};
    state.policyDirty = false;
    $("#policyContent").innerHTML = policyContentMarkup();
    bindPolicyContent();
    updateSaveState();
    toast("Policy values reset to concept defaults.");
  });
}

/* ---------- entitlement gate ---------- */

function mcpMarkup() {
  return `<div class="page">
    ${pageHead({
      title: "MCP governance",
      sub: `Control external tools that connect to workspace data`,
      actions: `<button class="btn ghost" type="button" data-unbuilt="Plan & features">${ic("layers")} Plan & features</button>`,
    })}
    <div class="gate-band" role="status">
      <span class="gate-icon" aria-hidden="true">${ic("lock")}</span>
      <div class="gate-copy">
        <h2>Not enabled for Northstar Group <span class="badge warn">Enterprise</span></h2>
        <p>MCP governance lets administrators approve external tools, limit the data they can read, and audit every connection. It is not included in your current plan.</p>
      </div>
      <div class="gate-actions">
        <button class="btn primary" type="button" data-toast="Entitlement requests are not wired in this prototype.">Request enablement</button>
        <button class="btn" type="button" data-toast="Account team handoff is not wired in this prototype.">Contact account team</button>
      </div>
    </div>
    <div class="gate-grid">
      <div>
        <section class="section" aria-labelledby="mcp-controls-title">
          <div class="section-head"><h2 id="mcp-controls-title">What this controls</h2><span class="section-note">Enterprise capability</span></div>
          <ul class="gate-list">
            <li><span class="gate-list-icon" aria-hidden="true">${ic("plug", "icon-sm")}</span><span><b>Connector allowlist</b><small>Approve which MCP servers members can connect to workspace data.</small></span></li>
            <li><span class="gate-list-icon" aria-hidden="true">${ic("sliders", "icon-sm")}</span><span><b>Tool scopes</b><small>Limit read and write scopes by connector, team and role.</small></span></li>
            <li><span class="gate-list-icon" aria-hidden="true">${ic("list", "icon-sm")}</span><span><b>Activity and audit</b><small>Record every connector call with actor, tool and data scope.</small></span></li>
          </ul>
        </section>
        <section class="section" aria-labelledby="mcp-how-title">
          <div class="section-head"><h2 id="mcp-how-title">How it would work</h2></div>
          <ol class="gate-steps">
            <li><span class="step-num">01</span><span>Register a connector and choose its scopes.</span></li>
            <li><span class="step-num">02</span><span>Assign access to groups or org units.</span></li>
            <li><span class="step-num">03</span><span>Review calls and revoke access from the audit trail.</span></li>
          </ol>
        </section>
      </div>
      <aside class="gate-side" aria-label="Current plan">
        <div class="plan-box">
          <div class="plan-box-head"><h2>Current plan</h2><span class="badge">Business</span></div>
          <dl class="plan-list">
            <div class="plan-row"><dt>Seats</dt><dd>2,480 / 2,600</dd></div>
            <div class="plan-row"><dt>Renewal</dt><dd>1 Mar 2027</dd></div>
            <div class="plan-row"><dt>Billing owner</dt><dd>Avery Chen</dd></div>
            <div class="plan-row"><dt>MCP governance</dt><dd class="muted">Not included</dd></div>
          </dl>
          <div class="plan-next"><b>No connectors are active</b><p>Enablement is required before any external tool can be approved for this organization.</p></div>
        </div>
      </aside>
    </div>
    ${pageFoot()}
  </div>`;
}

/* ---------- add user workbench ---------- */

const ADD_USER_KEY = "a8m-add-user-draft";
const ADD_USER_DEFAULTS = {
  firstName: "",
  lastName: "",
  displayName: "",
  local: "",
  domain: "northstar.com",
  recovery: "",
  role: "Member",
  org: "Corporate",
  mailboxType: "User mailbox",
  quota: "25 GB",
  aliases: "",
};

const ADD_USER_GROUPS = ["All staff", "Administrators", "Sales", "Support"];

function addUserDraft() {
  return state.addUser || { fields: { ...ADD_USER_DEFAULTS }, groups: [], minimized: false };
}

function addUserHasContent() {
  const draft = addUserDraft();
  const fields = draft.fields;
  const textChanged = [fields.firstName, fields.lastName, fields.displayName, fields.local, fields.recovery, fields.aliases]
    .some((value) => String(value || "").trim());
  const choiceChanged = fields.role !== ADD_USER_DEFAULTS.role
    || fields.org !== ADD_USER_DEFAULTS.org
    || fields.mailboxType !== ADD_USER_DEFAULTS.mailboxType
    || fields.quota !== ADD_USER_DEFAULTS.quota
    || fields.domain !== ADD_USER_DEFAULTS.domain;
  return textChanged || choiceChanged || draft.groups.length > 0;
}

function addUserFilledCount() {
  const fields = addUserDraft().fields;
  return [fields.firstName, fields.lastName, fields.local].filter((value) => String(value || "").trim()).length;
}

function saveAddUser(minimized = false) {
  const draft = addUserDraft();
  state.addUser = { ...draft, minimized };
  writeJson(ADD_USER_KEY, { fields: draft.fields, groups: draft.groups, minimized });
  document.body.classList.toggle("has-dock", minimized);
}

function addUserEmail() {
  const fields = addUserDraft().fields;
  return `${fields.local || "new.user"}@${fields.domain || "northstar.com"}`;
}

function addUserDisplayName() {
  const fields = addUserDraft().fields;
  return fields.displayName.trim() || [fields.firstName, fields.lastName].filter(Boolean).join(" ") || "New user";
}

function addUserModalMarkup() {
  const draft = addUserDraft();
  const fields = draft.fields;
  const filled = addUserFilledCount();
  const complete = Boolean(fields.firstName.trim() && fields.lastName.trim() && fields.local.trim());
  return `<div class="modal-scrim" data-modal-backdrop></div>
    <section class="modal-window" id="addUserModal" role="dialog" aria-modal="true" aria-labelledby="addUserTitle">
      <header class="modal-head" data-drag-handle title="Drag to move">
        <span class="modal-head-icon" aria-hidden="true">${ic("users")}</span>
        <div class="modal-head-copy"><h2 id="addUserTitle">Add user</h2><p>Create a mailbox and assign access.</p></div>
        <div class="modal-head-actions">
          <button class="icon-btn" type="button" aria-label="Minimize add user" title="Minimize and keep working" data-minimize-user>${ic("minus")}</button>
          <button class="icon-btn" type="button" aria-label="Close add user" title="Close add user" data-close-user>${ic("x")}</button>
        </div>
      </header>
      <div class="modal-progress"><div class="modal-progress-copy"><span>${filled} of 3 required fields</span><span>Autosaved in this browser</span></div><div class="modal-progress-track"><span style="width:${(filled / 3) * 100}%"></span></div></div>
      <div class="modal-body" id="addUserBody">
        <div class="modal-tip">${ic("info", "icon-sm")}<span>This creates a user mailbox, applies the selected access, and sends an invitation. Minimize at any time; this draft survives a page refresh.</span></div>
        <div class="modal-error" id="addUserError" hidden></div>
        <div class="modal-section">
          <div class="modal-section-head"><h3>Identity</h3><span>Required</span></div>
          <div class="modal-grid">
            <label class="modal-field"><span>First name</span><input class="input" data-add-field="firstName" value="${esc(fields.firstName)}" placeholder="Avery" autocomplete="given-name"></label>
            <label class="modal-field"><span>Last name</span><input class="input" data-add-field="lastName" value="${esc(fields.lastName)}" placeholder="Chen" autocomplete="family-name"></label>
            <label class="modal-field modal-span-2"><span>Display name <em>optional</em></span><input class="input" data-add-field="displayName" value="${esc(fields.displayName)}" placeholder="${esc(addUserDisplayName() === "New user" ? "Defaults to first and last name" : addUserDisplayName())}"></label>
            <label class="modal-field modal-email-field"><span>Mailbox address</span><span class="email-combo"><input class="input" data-add-field="local" value="${esc(fields.local)}" placeholder="avery.chen" inputmode="email"><span class="email-at">@</span><select class="select" data-add-field="domain" aria-label="Mailbox domain"><option value="northstar.com"${fields.domain === "northstar.com" ? " selected" : ""}>northstar.com</option><option value="northstar.eu"${fields.domain === "northstar.eu" ? " selected" : ""}>northstar.eu</option><option value="northstar.co"${fields.domain === "northstar.co" ? " selected" : ""}>northstar.co</option></select></span></label>
            <label class="modal-field"><span>Recovery email <em>optional</em></span><input class="input" data-add-field="recovery" value="${esc(fields.recovery)}" type="email" placeholder="name@company.com"></label>
          </div>
        </div>
        <div class="modal-section">
          <div class="modal-section-head"><h3>Access</h3><span>Applies to this account</span></div>
          <div class="modal-grid">
            <label class="modal-field"><span>Role</span><select class="select" data-add-field="role">${ROLES.map((role) => `<option${fields.role === role ? " selected" : ""}>${esc(role)}</option>`).join("")}</select></label>
            <label class="modal-field"><span>Org unit</span><select class="select" data-add-field="org">${ORG_UNITS.map((org) => `<option${fields.org === org ? " selected" : ""}>${esc(org)}</option>`).join("")}</select></label>
          </div>
          <div class="modal-field"><span>Groups</span><div class="group-picker">${ADD_USER_GROUPS.map((group) => `<button class="group-chip" type="button" data-add-group="${group}" aria-pressed="${draft.groups.includes(group)}">${draft.groups.includes(group) ? ic("check", "icon-sm") : ""}${group}</button>`).join("")}</div></div>
        </div>
        <div class="modal-section">
          <div class="modal-section-head"><h3>Mailbox</h3><span>Can be changed later</span></div>
          <div class="modal-grid">
            <label class="modal-field"><span>Mailbox type</span><select class="select" data-add-field="mailboxType"><option${fields.mailboxType === "User mailbox" ? " selected" : ""}>User mailbox</option><option${fields.mailboxType === "Shared mailbox" ? " selected" : ""}>Shared mailbox</option></select></label>
            <label class="modal-field"><span>Quota</span><select class="select" data-add-field="quota">${["10 GB", "25 GB", "50 GB", "100 GB"].map((value) => `<option${fields.quota === value ? " selected" : ""}>${value}</option>`).join("")}</select></label>
            <label class="modal-field modal-span-2"><span>Aliases <em>optional</em></span><input class="input" data-add-field="aliases" value="${esc(fields.aliases)}" placeholder="sales@northstar.com, hello@northstar.com"></label>
          </div>
        </div>
        <div class="modal-next">${ic("info", "icon-sm")}<span><b>What happens next</b> The user receives an invitation. The mailbox is created after the account is activated; no password is shown here.</span></div>
      </div>
      <footer class="modal-foot"><span class="modal-foot-note">Draft autosaved</span><div class="modal-foot-actions"><button class="btn sm" type="button" data-save-draft>Save draft</button><button class="btn sm primary" type="button" id="createUserBtn" data-create-user${complete ? "" : " disabled"}>Create user</button></div></footer>
    </section>`;
}

function renderAddUserModal() {
  const root = $("#modalRoot");
  if (!root) return;
  root.innerHTML = addUserModalMarkup();
  const modal = $("#addUserModal");
  if (modal) {
    makeAddUserDraggable(modal);
    modal.addEventListener("keydown", (event) => {
      if (event.key !== "Tab") return;
      const focusable = Array.from(modal.querySelectorAll('button, input, select, textarea, [tabindex]:not([tabindex="-1"])')).filter((element) => !element.disabled && element.offsetParent !== null);
      if (!focusable.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    });
    modal.querySelector("[data-add-field]")?.focus();
  }
  const rootEl = $("#modalRoot");
  rootEl.querySelector("[data-minimize-user]")?.addEventListener("click", minimizeAddUser);
  rootEl.querySelector("[data-close-user]")?.addEventListener("click", requestCloseAddUser);
  rootEl.querySelector("[data-save-draft]")?.addEventListener("click", () => {
    saveAddUser(false);
    toast("Add-user draft saved.");
  });
  rootEl.querySelector("[data-create-user]")?.addEventListener("click", createAddUser);
  $$("[data-add-field]", rootEl).forEach((field) => {
    field.addEventListener("input", () => updateAddUserField(field));
    field.addEventListener("change", () => updateAddUserField(field));
  });
  $$("[data-add-group]", rootEl).forEach((button) => {
    button.addEventListener("click", () => toggleAddUserGroup(button.dataset.addGroup));
  });
}

function updateAddUserField(control) {
  const key = control.dataset.addField;
  const draft = addUserDraft();
  draft.fields[key] = control.value;
  state.addUser = draft;
  saveAddUser(false);
  updateAddUserProgress();
}

function toggleAddUserGroup(group) {
  const draft = addUserDraft();
  draft.groups = draft.groups.includes(group) ? draft.groups.filter((item) => item !== group) : [...draft.groups, group];
  state.addUser = draft;
  saveAddUser(false);
  const button = $(`[data-add-group="${group}"]`);
  if (button) {
    button.setAttribute("aria-pressed", String(draft.groups.includes(group)));
    button.innerHTML = `${draft.groups.includes(group) ? ic("check", "icon-sm") : ""}${group}`;
  }
}

function updateAddUserProgress() {
  const draft = addUserDraft();
  const filled = addUserFilledCount();
  const label = $(".modal-progress-copy span");
  const track = $(".modal-progress-track span");
  if (label) label.textContent = `${filled} of 3 required fields`;
  if (track) track.style.width = `${(filled / 3) * 100}%`;
  const button = $("#createUserBtn");
  if (button) button.disabled = !(draft.fields.firstName.trim() && draft.fields.lastName.trim() && draft.fields.local.trim());
}

function openAddUserModal() {
  const existing = readJson(ADD_USER_KEY, null);
  if (!state.addUser) {
    state.addUser = existing?.fields
      ? { fields: { ...ADD_USER_DEFAULTS, ...existing.fields }, groups: existing.groups || [], minimized: false }
      : { fields: { ...ADD_USER_DEFAULTS }, groups: [], minimized: false };
  }
  state.addUser.minimized = false;
  saveAddUser(false);
  renderAddUserModal();
  renderAddUserDock();
}

function minimizeAddUser() {
  if (!state.addUser) return;
  saveAddUser(true);
  const root = $("#modalRoot");
  if (root) root.innerHTML = "";
  renderAddUserDock();
}

function requestCloseAddUser() {
  if (!addUserHasContent()) {
    discardAddUser();
    return;
  }
  const body = $("#addUserBody");
  if (!body || body.querySelector(".modal-discard")) return;
  const notice = document.createElement("div");
  notice.className = "modal-discard";
  notice.innerHTML = `<span>${ic("alert", "icon-sm")} Discard this draft?</span><div><button class="btn sm" type="button" data-keep-user>Keep editing</button><button class="btn sm danger" type="button" data-discard-user>Discard draft</button></div>`;
  body.prepend(notice);
  notice.querySelector("[data-keep-user]")?.addEventListener("click", () => notice.remove());
  notice.querySelector("[data-discard-user]")?.addEventListener("click", discardAddUser);
  notice.querySelector("[data-keep-user]")?.focus();
}

function discardAddUser() {
  try {
    localStorage.removeItem(ADD_USER_KEY);
  } catch {}
  state.addUser = null;
  const modal = $("#modalRoot");
  if (modal) modal.innerHTML = "";
  renderAddUserDock();
  toast("Add-user draft discarded.");
}

function createAddUser() {
  const fields = addUserDraft().fields;
  const error = $("#addUserError");
  if (!fields.firstName.trim() || !fields.lastName.trim() || !fields.local.trim()) {
    if (error) {
      error.hidden = false;
      error.textContent = "Add a first name, last name and mailbox address before creating the user.";
    }
    $("#addUserError")?.focus();
    return;
  }
  if (!/^[a-z0-9._-]+$/i.test(fields.local.trim())) {
    if (error) {
      error.hidden = false;
      error.textContent = "Use only letters, numbers, dots, dashes or underscores in the mailbox address.";
    }
    return;
  }
  const email = addUserEmail();
  try {
    localStorage.removeItem(ADD_USER_KEY);
  } catch {}
  state.addUser = null;
  const root = $("#modalRoot");
  if (root) root.innerHTML = "";
  renderAddUserDock();
  toast(`User draft for ${email} is ready — creation is not wired in this prototype.`);
}

function renderAddUserDock() {
  const root = $("#dockRoot");
  if (!root) return;
  if ($("#addUserModal")) {
    root.innerHTML = "";
    document.body.classList.remove("has-dock");
    return;
  }
  if (!state.addUser) {
    root.innerHTML = "";
    document.body.classList.remove("has-dock");
    return;
  }
  document.body.classList.add("has-dock");
  root.innerHTML = `<div class="add-user-dock" role="status">
    <span class="dock-icon" aria-hidden="true">${ic("users")}</span>
    <div class="dock-copy"><b>Add user</b><small>${addUserFilledCount()} of 3 fields · draft saved</small></div>
    <button class="btn sm primary" type="button" data-resume-user>Resume</button>
    <button class="icon-btn" type="button" aria-label="Discard add-user draft" data-dock-discard>${ic("x", "icon-sm")}</button>
  </div>`;
  root.querySelector("[data-resume-user]")?.addEventListener("click", openAddUserModal);
  root.querySelector("[data-dock-discard]")?.addEventListener("click", discardAddUser);
}

function restoreAddUser() {
  const saved = readJson(ADD_USER_KEY, null);
  if (!saved?.fields) return;
  state.addUser = { fields: { ...ADD_USER_DEFAULTS, ...saved.fields }, groups: saved.groups || [], minimized: Boolean(saved.minimized) };
  if (saved.minimized) renderAddUserDock();
  else {
    renderAddUserModal();
    renderAddUserDock();
  }
}

function makeAddUserDraggable(modal) {
  const handle = modal.querySelector("[data-drag-handle]");
  if (!handle) return;
  let drag = null;
  const clamp = (value, min, max) => Math.min(Math.max(value, min), max);
  handle.addEventListener("pointerdown", (event) => {
    if (window.matchMedia("(max-width: 720px)").matches) return;
    if (event.target.closest("button, input, select, textarea, a")) return;
    const rect = modal.getBoundingClientRect();
    modal.style.transform = "none";
    modal.style.left = `${rect.left}px`;
    modal.style.top = `${rect.top}px`;
    drag = { x: event.clientX, y: event.clientY, left: rect.left, top: rect.top };
    modal.classList.add("is-dragging");
    handle.setPointerCapture?.(event.pointerId);
    event.preventDefault();
  });
  handle.addEventListener("pointermove", (event) => {
    if (!drag) return;
    const rect = modal.getBoundingClientRect();
    modal.style.left = `${clamp(drag.left + event.clientX - drag.x, 8, window.innerWidth - rect.width - 8)}px`;
    modal.style.top = `${clamp(drag.top + event.clientY - drag.y, 8, window.innerHeight - rect.height - 8)}px`;
  });
  const end = () => { drag = null; modal.classList.remove("is-dragging"); };
  handle.addEventListener("pointerup", end);
  handle.addEventListener("pointercancel", end);
}

/* ---------- shared page helpers ---------- */

function pageHead({ title, sub, purpose = "", actions = "", crumbs = "" }) {
  return `<header class="page-head"><div>${crumbs ? `<nav class="crumbs" aria-label="Breadcrumb">${crumbs}</nav>` : ""}<h1 class="page-title">${esc(title)}</h1><p class="page-sub">${sub}</p>${purpose ? `<p class="page-purpose">${ic("info", "icon-sm")}<span>${esc(purpose)}</span></p>` : ""}</div>${actions ? `<div class="head-actions">${actions}</div>` : ""}</header>`;
}

function pageFoot() {
  return `<p class="concept-foot">Synthetic data · Alt8Mail Admin Portal concept · no live actions</p>`;
}

/* ---------- routing / events ---------- */

const ROUTES = {
  dashboard: dashboardMarkup,
  users: usersMarkup,
  domains: domainsMarkup,
  policies: policiesMarkup,
};

function routeName() {
  const hash = location.hash.replace(/^#\/?/, "").split("?")[0];
  if (hash.startsWith("users/")) {
    const id = decodeURIComponent(hash.slice("users/".length));
    if (userById(id)) {
      if (state.userDetailId !== id) state.userDetailTab = "overview";
      state.userDetailId = id;
      return "user-detail";
    }
    return "users";
  }
  return Object.prototype.hasOwnProperty.call(ROUTES, hash) ? hash : "dashboard";
}

function applyPlan(plan) {
  state.plan = PLAN_LABELS[plan] ? plan : "business";
  writeStore("a8m-admin-plan", state.plan);
  document.body.dataset.plan = state.plan;
  const select = $("#planSelect");
  if (select) select.value = state.plan;
  if (state.dashboardPreset === "security" && planIsCommunity()) {
    state.dashboardPreset = "operations";
    writeStore("a8m-admin-dashboard", state.dashboardPreset);
  }
  renderRouter();
}

function applyNavCollapsed() {
  document.body.classList.toggle("nav-collapsed", state.navCollapsed);
  const button = $("#navCollapse");
  if (!button) return;
  button.setAttribute("aria-expanded", String(!state.navCollapsed));
  button.setAttribute("aria-label", state.navCollapsed ? "Expand navigation" : "Collapse navigation");
  button.title = state.navCollapsed ? "Expand navigation" : "Collapse navigation";
  button.innerHTML = ic(state.navCollapsed ? "chevron-right" : "chevron-left", "icon-sm");
}

function toggleNavCollapsed() {
  state.navCollapsed = !state.navCollapsed;
  writeStore("a8m-admin-nav-collapsed", String(state.navCollapsed));
  closeGroupFlyout();
  applyNavCollapsed();
  renderNav();
}

function renderRouter() {
  closeGroupFlyout();
  closeOrgPopover();
  state.route = routeName();
  state.navRoute = state.route === "user-detail" ? "users" : state.route;
  for (const group of NAV_GROUPS) {
    if (group.items.some((item) => item.id === state.navRoute)) state.navOpen[group.id] = true;
  }
  renderNav();
  const view = $("#view");
  if (!view) return;
  view.innerHTML = state.route === "user-detail" ? userDetailMarkup(state.userDetailId) : ROUTES[state.route]();
  view.scrollTop = 0;
  if (state.route === "dashboard") bindDashboard();
  if (state.route === "users") bindUsers();
  if (state.route === "domains") bindDomains();
  if (state.route === "policies") bindPolicy();
  if (state.route === "user-detail") bindUserDetail();
  closeRail();
}

function handleViewClick(event) {
  if (state.route !== "user-detail") return;
  const user = userById(state.userDetailId);
  if (!user) return;
  const tab = event.target.closest("[data-user-tab]");
  if (tab) {
    event.preventDefault();
    state.userDetailTab = tab.dataset.userTab;
    $$("#view [data-user-tab]").forEach((button) => {
      if (button.classList.contains("tab")) {
        button.setAttribute("aria-selected", String(button.dataset.userTab === state.userDetailTab));
      }
    });
    const content = $("#userTabContent");
    if (content) content.innerHTML = userTabMarkup(user);
    return;
  }
  const toggle = event.target.closest("#userTabContent .switch[role='switch']");
  if (toggle) {
    toggle.setAttribute("aria-checked", String(toggle.getAttribute("aria-checked") !== "true"));
  }
}

function init() {
  applyTheme(document.documentElement.dataset.theme);
  if (!ORGANIZATIONS.some((org) => org.id === state.orgId)) state.orgId = "northstar";
  applyNavCollapsed();
  updateOrgChrome();
  document.body.dataset.plan = state.plan;
  const planSelect = $("#planSelect");
  if (planSelect) planSelect.value = state.plan;
  renderRouter();
  restoreAddUser();

  window.addEventListener("hashchange", () => {
    if (location.hash.startsWith("#/")) renderRouter();
  });

  $("#menuBtn")?.addEventListener("click", openRail);
  $("#railClose")?.addEventListener("click", closeRail);
  $("#navScrim")?.addEventListener("click", closeRail);
  $("#navCollapse")?.addEventListener("click", toggleNavCollapsed);
  $("#themeToggle")?.addEventListener("click", toggleTheme);
  $("#searchTrigger")?.addEventListener("click", () => openCommand());
  $("#mobileSearch")?.addEventListener("click", () => openCommand());
  $("#planSelect")?.addEventListener("change", (event) => applyPlan(event.target.value));
  $("#view")?.addEventListener("click", handleViewClick);
  window.addEventListener("resize", () => {
    closeGroupFlyout();
    renderNav();
  });

  document.addEventListener("click", (event) => {
    const locked = event.target.closest("[data-locked]");
    if (locked) {
      event.preventDefault();
      toast(`${locked.dataset.locked} is available on Enterprise. Change the plan preview to Enterprise to unlock it.`);
      if (locked.closest(".rail")) closeRail();
      return;
    }
    const addUser = event.target.closest("[data-add-user]");
    if (addUser) {
      event.preventDefault();
      openAddUserModal();
      return;
    }
    const orgSwitch = event.target.closest("[data-org-switch]");
    if (orgSwitch) {
      event.preventDefault();
      openOrgPopover(orgSwitch);
      return;
    }
    const unbuilt = event.target.closest("[data-unbuilt]");
    if (unbuilt) {
      event.preventDefault();
      toast(`${unbuilt.dataset.unbuilt} is present in the full Admin Portal — not wired in this concept.`);
      if (unbuilt.closest(".rail")) closeRail();
      return;
    }
    const action = event.target.closest("[data-toast]");
    if (action) {
      toast(action.dataset.toast);
    }
    const builtNav = event.target.closest(".rail a[href^='#/']");
    if (builtNav) closeRail();
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      if ($("#addUserModal")) minimizeAddUser();
      closeOrgPopover();
      closeRail();
      closeCommand();
    }
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
      event.preventDefault();
      openCommand();
    }
  });
}

init();
