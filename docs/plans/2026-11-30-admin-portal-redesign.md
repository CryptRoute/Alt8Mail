# Admin Portal Redesign — Review, Plan and Concept

Date: 2026-11-30
Scope: the customer-facing **Admin Portal** under `admin/`: tenant administrators managing their own users, domains, mail policy and telemetry.
Out of scope: the separate system **Control Plane** used for direct infrastructure/system maintenance. This redesign must not absorb, rename or regress that surface.
Status: review + plan + standalone concept prototype. No production admin code changed. The overhaul awaits explicit go-ahead.

Evidence reviewed:
- `admin/index.html`, `admin/admin.css`, `admin/admin.js` and the view modules (`users-page.js`, `resources-views.js`, `trace-views.js`, `reports-views.js`, `rules-views.js`, `connectors-views.js`, `migration-views.js`, `import-views.js`)
- `docs/ADMIN.md`, `docs/ACCESSIBILITY.md`, `PROJECT_STATE.md`, `RELEASE_NOTES.md`
- `docs/plans/2026-11-29-enterprise-admin-expansion-plan.md`
- `artifacts/brand-admin-login.png`, `artifacts/admin-license-gate-new.png`, `artifacts/admin-team-inbox-gate-new.png`
- Renderers: `renderOverview` (`admin.js:529`), Users, Domains, Policies, Audit, Settings.

## 1. Current-state review

### What works and must survive
- Permission-aware navigation and route guards; tenant isolation; delegated roles.
- Safety rules: last-owner protection, self-demotion guards, reason-bearing confirmations, audit trails.
- License/entitlement model, enterprise capability discovery and system-vs-tenant separation.
- Tables, policy forms, import/migration flows, command search, dark mode, i18n/RTL and the a11y gates.
- The Alt8Mail brand mark and the product's operational seriousness.

### What reads as generic
1. **Marketing login** instead of an identity checkpoint: gradient/glow hero, glass proof cards, "Run your organization with confidence."
2. **KPI-card overview**: greeting, four stat cards, a progress ring and quick-action tiles. It is not a dashboard an admin can shape, and it does not prioritise work.
3. **Template visual language**: Inter, bright blue, 14px cards, soft shadows, gradients and glows; it could be any SaaS admin.
4. **Module-shaped navigation**: 30+ links across Workspace/Governance/Enterprise/System; no pinning, collapse or nav search. Gated links collapse into bare group labels.
5. **Users are a dead end.** The user list/drawer shows identity and a few actions, but not the settings, inbound/outbound telemetry, message logs, sign-in history or admin audit needed to support a real mailbox.
6. **Modals are disposable.** Short tasks block the page; there is no minimize/restore, no draft survival and no explanation of what the action is for.
7. **Enterprise is a junk drawer.** Analytics, SSO, CRM, workspace features, MCP, backup and identity sit in one "Enterprise" group instead of beside their functional peers; plan entitlement is not visible in the menu.
8. **Type and page grammar drift.** 9.5px badges next to 28px headings; dashboards, tables, forms and gates all use different frames.
9. **One-size-fits-all overview.** Pro, Business and Enterprise admins get the same page even though they need different first views.

### Design direction — the Admin Portal

The Admin Portal is a **tenant operations workspace**, not a marketing dashboard and not the system Control Plane. It should feel like a calm system of record: ruled, dense, legible, operator-first, with plan context always available.

Principles:
1. **Customer admin first.** Every screen answers a tenant-admin job: who has access, what mail is doing, what policy applies, what changed.
2. **The grid is the interface.** Flat ruled surfaces, 1px rules, square data regions, no decorative gradients/glows.
3. **One signal accent.** Brand blue owns action, selection and focus; status colours always pair with text or a mark.
4. **Dashboard by intent.** Three strong presets — Essentials (Pro), Mail operations (Business), Security & compliance (Enterprise) — plus a widget builder and a saved default.
5. **A user record, not a drawer.** Identity, settings, telemetry, mail logs, sign-ins and audit in one deep view.
6. **Modals are workbenches.** Draggable, responsive, minimizable, draft-persistent; brief in-context help; no lost work.
7. **Dense but legible.** 13px body, 12.5px table data, 10.5–11px functional labels; no 9.5px badges.
8. **Entitlements are visible.** Enterprise items stay in their proper task group with a lock for Community tenants; paid plans do not see the lock.
9. **Context stays present.** Organization, plan, environment, region, mail health and last audit remain in the shell.

### Information architecture (customer Admin Portal)

- **Home:** Dashboard.
- **Directory & Identity:** Users, Groups, Team Inboxes, Org Units, Resources, Identity & SSO 🔒, Provisioning 🔒.
- **Mail Management:** Domains, Message Trace, Quarantine, Connectors 🔒, Transport Rules.
- **Governance:** Audit Log, Policies, Roles & Access (RBAC), Compliance 🔒.
- **Migration:** Migration Batches, Endpoints 🔒.
- **Reports:** Mail reports, Analytics 🔒, Migration reports 🔒.
- **Integrations:** Integrations, CRM Sync 🔒, Backup & Restore 🔒.
- **Workspace:** AI Assistant, Storage, MCP Governance 🔒, Add-ons.
- **Settings** at the rail foot.

The former **Enterprise** group is dissolved. Every enterprise item moves next to its functional peers and carries a lock for Community tenants. System-only surfaces (Organizations, Support operations, infrastructure maintenance) stay in the separate Control Plane and are not part of this IA.

The rail starts collapsed and remembers the administrator's expanded/collapsed choice. Collapsed mode is a group-level rail: one larger, centered icon per group with the group name beneath it, not one icon per leaf. Clicking a group opens a floating menu of that group's items; moving the pointer away closes it. The active group stays highlighted and the active leaf is marked inside the menu.

### Dashboards

Three preset types share one widget system:
1. **Pro · Essentials** — mailbox health, setup checklist, storage/plan usage, recent sign-ins, top mailboxes, recent activity. Optimised for a small team getting to a healthy baseline.
2. **Business · Mail operations** — signal strip, open work, mail-flow chart, quarantine/domain health, recent activity, policy coverage. Optimised for a daily operator.
3. **Enterprise · Security & compliance** — security posture, risk queue, MFA coverage, sign-in volume, audit trail, retention/compliance. Optimised for IT/security governance.

An admin can:
- switch among the three presets;
- open **Customize**, choose widgets, order them and save a **My dashboard**;
- set that view as what they see first;
- see entitlement locks on enterprise widgets for Community, with the same lock language as the nav.

The prototype stores the selected preset, widget order and plan preview in `localStorage`. Production should persist this per admin/tenant through the API.

### User record

Clicking a user opens a full record page, not a drawer:
- identity, status, role, MFA, org unit, manager;
- mini dashboard: inbound/outbound mail volume, delivery rate, storage/quota, recent sign-ins;
- mailbox and access settings: quota, forwarding, auto-reply, aliases, groups, session controls;
- mail activity and message log with direction/status;
- sign-in history and admin audit;
- guarded account actions.

### Modals

The add-user flow is the reference modal:
- draggable by its header, clamped to the viewport; responsive full-height sheet on small screens;
- minimizable to a persistent dock so the admin can keep working;
- autosaved draft in `localStorage`, restored on refresh, including open/minimized state;
- short purpose tip and field-level hints, not paragraphs;
- inline discard confirmation instead of losing work;
- progress/completeness indicator and a clear primary action.

Production note: a real draft must live server-side or in a versioned admin draft store; `localStorage` here is only the demonstration of the interaction contract.

### Page grammar
- **Dashboard:** preset switcher → widgets in a 12-column rule grid → customize.
- **List:** page head + purpose tip → saved-view tabs → toolbar → ruled table → bulk bar → pagination.
- **Detail:** breadcrumb → identity head → mini dashboard → tabs → settings/logs; no dead-end drawer.
- **Settings:** section navigation → form sections → sticky save bar with unsaved state.
- **Empty / locked / error:** same frame, explicit reason, plan/entitlement key, owner and next action.
- **Login:** compact SSO-first enterprise sign-in with organization context.

### Visual system
- Cool graphite rail `#0a151f`; ground `#eef1f4`; white data surfaces; ink `#101820`; rule `#d7dee6`; accent `#1f5eff`; status good/warn/danger.
- Public Sans for UI (13px body, 12.5px tables, 10.5–11px labels); Spline Sans Mono for IDs, timestamps, counts and domains.
- Square tables/panels, 2px controls, 1px rules; soft elevation only on overlays and the working modal.
- One stroke icon family; labelled icon-only controls; `prefers-reduced-motion` honoured.

### Relationship to the 2026-11-29 expansion plan
`docs/plans/2026-11-29-enterprise-admin-expansion-plan.md` remains the feature program (Groups, Resources, Trace, Rules, Connectors, Reports, Migration 2.0). This redesign:
- keeps its feature scope and shared component goals (wizard, data table, detail sheet, filter bar, CSV import, schedule picker);
- supersedes its "use the existing visual language" constraint;
- dissolves its "Enterprise" group per the owner's 2026-11-30 direction: enterprise items move to functional groups with plan locks;
- preserves its Mail flow, Reports and Migration capabilities; Mail flow becomes **Mail Management** with Domains added, the old Workspace group is split into **Directory & Identity** and **Workspace**, and the old Enterprise integration items become an **Integrations** group;
- excludes system Control Plane pages from the customer IA.
No competing feature IA is introduced.

## 2. Phased plan (after go-ahead)

**Phase 0 — Foundation and shell**
- Tokens, type/spacing/status layer, page frame, shared table/toolbar/badge/button/input/drawer/modal primitives.
- Customer-admin navigation regroup; icon-only collapse; plan context and lock language; page purpose tips.
- Login visual direction, but no auth behaviour change.
- Acceptance: all existing routes load; permissions unchanged; 360px no overflow; dark/RTL; screenshots of expanded/collapsed shell.

**Phase 1 — Dashboards + users**
- Three dashboard presets and widget builder; saved default (API-backed in production).
- Users list; add-user draggable/minimizable modal with server-backed draft in production.
- Full user record with mini dashboard, settings, mail activity, sign-ins and admin audit.
- Acceptance: all presets switch; customize add/remove/order persists; modal drag/minimize/refresh recovers; user record reads live API/RBAC/telemetry; a11y gate.

**Phase 2 — Mail, domains, governance**
- Domains register/detail and DNS checks; Policies; Message trace and mail-flow surfaces; Reports; remaining grouped pages.
- Enterprise items locked by entitlement, not by hiding groups.
- Acceptance: page grammar consistency; no duplicated one-off styles; gates/empty states; full route smoke test.

**Phase 3 — Login, polish and release**
- Login/2FA/SSO states; empty/loading/error; mobile; dark; i18n/RTL; visual regression; performance; DESIGN.md.
- Acceptance: a11y/keyboard suites; 360px/RTL; Playwright visual checks; release notes; no regressions.

### Constraints
- Existing vanilla HTML/CSS/JS; no framework rewrite; do not fork the API/backend.
- Keep Control Plane surfaces untouched; do not merge them into this IA.
- Build the expansion plan's shared components on the new system.
- One phase per task per `CLAUDE.md`; commit and stop at each approved phase.

### Risks
- Dashboard customization needs a real per-admin/tenant API and migration; localStorage is demo only.
- Add-user draft recovery needs server-side draft ownership and conflict handling.
- Plan entitlement rules must be confirmed before lock placement is real.
- User telemetry needs tenant-scoped data contracts; do not expose cross-tenant mail or PII.
- 20k+ lines of existing page JS; migrate incrementally and preserve RBAC/audit.

## 3. Concept prototype

Location: `prototype/admin-portal/`
- Three interactive dashboards with a customize drawer, widget selection/order and a saved default.
- Rich user record with mini dashboard, settings, activity, security and audit.
- Draggable, minimizable add-user modal with autosaved draft, refresh recovery, mobile sheet and inline discard confirmation.
- Raised group rail with labelled collapsed icons and click-open flyouts; pulsing organization switcher with selectable organizations; plan preview; enterprise lock treatment; page purpose tips.
- Login concept.
- Synthetic data only; no API, no production actions.

If approved, say **Go ahead** for Phase 0 only.
