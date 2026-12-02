# Admin Portal Production Integration — Feasibility and Build Plan

Date: 2026-12-01
Scope: take the approved `prototype/admin-portal/` concept into the real customer Admin Portal under `admin/`, with real data, real actions, persisted preferences and full localization.
Out of scope: the system Control Plane and host-level operations. No production code has been changed by this assessment.

## Verdict

**Yes — end to end.** The real admin already contains most of the product surface the concept proposes; the new portal is an integration and extension, not a greenfield rebuild.

A literal 100% copy of the prototype's *sample fixtures* is neither possible nor desirable. The four example organizations, the customer-facing plan dropdown and the demo sign-in bypass are prototype scaffolding. They become real controls:

- the plan shown is the licensed plan, and locks come from real entitlements;
- the organization switcher lists organizations the signed-in admin can actually access;
- sign-in uses the real admin session, MFA and (where configured) the enterprise identity provider.

Everything the concept shows — the shell, three dashboards, widget builder, user records, add-user workbench, domains, policies, org context, locks, login surface and guidance — will be built for real.

## What the existing product already has

Evidence reviewed:

- `admin/index.html`, `admin/admin.css`, `admin/admin.js` (4,651 lines) and the view modules (`users-page.js`, `resources-views.js`, `trace-views.js`, `reports-views.js`, `rules-views.js`, `connectors-views.js`, `migration-views.js`, `import-views.js`).
- `backend/internal/httpapi/admin_*.go`, migrations `0004_customer_admin.sql` through `0123_mail_connectors.sql`.
- `admin/i18n.js`, `public/console-locales/*.json` (33 translated catalogs plus English), and the phrase build/check/translate tools in `tools/`.
- `docs/ADMIN.md`, `CLAUDE.md`.

Already real and reusable:

| Capability | Existing implementation |
| --- | --- |
| Admin session, CSRF, MFA, recovery codes | `admin_server.go`, `admin_sessions`, `admin_audit_log` |
| Tenant-scoped RBAC | permission catalog, `admin_roles`, delegated assignments, server-side route guards |
| Organizations | `tenants`, `/bootstrap.tenants`, `POST /context` (system admins today) |
| License and plan context | `/bootstrap.license` with `plan`, `features`, `missingFeatures`, seat state |
| Tenant statistics | `adminTenantStats`: users, MFA, domains, groups, storage, quarantine, imports, logins, audit |
| Mail event telemetry | `control.mail_events` with sender, recipient, direction, status, subject, delay, relay and time; indexed |
| Message trace / reports | `/mail-flow/trace`, report specs and filters by sender, recipient, direction, status and time |
| Users | full CRUD, roles, aliases, signatures, vacation, delegates, sessions, offboarding, import |
| User detail | `/users/{id}` plus aliases, admin roles, security state, sessions, signatures, vacation, delegates |
| Add user | `POST /users` with policy-aware validation and mailbox provisioning |
| Domains and policies | real DNS verification and sectioned tenant policy APIs |
| Enterprise surfaces | SSO/SCIM, shared inboxes, analytics, CRM, MCP, compliance, backup and more, entitlement-gated |
| Localization | rendered-English phrase catalogs, 33 locales, build/check/translate pipeline |

The current console has 35 routes. The concept's navigation items are therefore not empty placeholders in production; they are existing pages that must be regrouped and restyled. System-only pages (`tenants`, system admins, support operations) stay available to system administrators and are not removed by the customer IA.

## Mock-to-real mapping

| Concept | Production behavior |
| --- | --- |
| Grouped collapsible rail | New shell around existing routes; collapse state persisted; active group and leaf derived from the route; permissions still hide inaccessible items |
| Three dashboards + builder | Presets are dashboard intents, not fake plans. Widgets read `stats` and `mail_events`; layout and default view persist per admin through a new preference endpoint |
| `Plan` preview dropdown | Removed as a customer control. The shell shows the real license plan; locks come from `license.missingFeatures` |
| Organization switcher | Real `/bootstrap.tenants`; system admins can switch all, customer admins see organizations they are granted. No synthetic organizations |
| Users list | Existing users API and filters, restyled |
| User record mini dashboard | New aggregation endpoint over `control.mail_events` for inbound/outbound volume, 14-day series, delivery outcome and recent messages |
| User settings | Existing aliases, signatures, vacation, delegates, quota and security endpoints |
| User sign-in history | Existing sessions plus a new auth-event log for historical sign-ins, device, IP and result |
| User admin audit | Existing `admin_audit_log`, filtered by actor/target |
| Add-user workbench | Existing `POST /users`; draggable/minimizable window; server-persisted draft per admin and tenant; refresh recovery; inline discard |
| Domains / policies | Existing screens and APIs, restyled into the new grammar |
| Login | Real password + MFA flow in the new visual. SSO-first requires an admin SSO exchange, see dependency below |
| Page tips and lock language | Real copy, catalogued and translated; locks reflect license features |

## New backend work

These are additive; no existing API contract changes shape.

1. **Dashboard preferences** — `GET/PUT /me/dashboard` storing preset, widget order, hidden widgets and default view under the admin's `users.preferences` JSONB. Tenant-scoped and permission-checked.
2. **Per-user mail activity** — `GET /users/{id}/mail-activity?days=14` returning inbound/outbound totals, outcome counts, daily series and recent events from `control.mail_events`, scoped to the active tenant.
3. **Per-user audit** — `GET /users/{id}/audit` filtering `admin_audit_log` by target/actor and user metadata.
4. **Auth event history** — a migration adding a small auth-events table, written on webmail and admin sign-in success/failure, logout and session revocation. Exposed as `GET /users/{id}/sign-in-history`; no passwords or tokens recorded.
5. **Server-backed add-user draft** — `GET/PUT/DELETE /me/user-draft` stored under the admin's preferences, keyed by active tenant; validated on read and cleared on create/discard.
6. **Organization access** — either keep the existing model (customer admin sees their organization; system admin sees all) or add explicit multi-organization grants. See decision below.
7. **Admin SSO exchange** — only if the installed enterprise SSO module exposes the identity assertion. The core repos contains the SSO configuration and policy, but the OIDC/SAML callback implementation lives in the private enterprise extension. This is the one item that cannot be verified from this repository alone.

## Localization

The console translates rendered English by exact phrase using `public/console-locales/*.json`; the runtime also translates API text, placeholders, titles and aria-labels. The production build must therefore:

- introduce no new user-visible English string that is absent from `en.json`;
- add every new portal phrase to all enabled catalogs with placeholders preserved;
- run `tools/build-console-phrases.py`, `tools/check-console-phrases.mjs` and the existing translation filler as part of the phase gate;
- test `ar`/`he` RTL and a representative sample of long strings (de, fr, ja) at 390px and in tables.

The catalogs currently have gaps in several locales (roughly 1.3k–8k phrases each). New portal work will be born translated. Filling every pre-existing catalog gap is a separate bulk translation job that the existing tooling can run; it is not a reason to hardcode new text. Native-language review of machine-assisted translations remains a human QA step and cannot be certified by engineering.

## Integration shape

Keep the existing vanilla HTML/CSS/JS architecture and the existing Go admin server. Do not fork the API or introduce a framework.

1. Replace the admin shell (`admin/index.html`) and the shell/render layer of `admin.js` with the concept's rail, topbar and page frame.
2. Port the concept's tokens and component layer into `admin/admin.css`; map existing shared classes (cards, tables, badges, buttons, tabs, fields, modals) onto the new grammar so all 35 routes inherit the look.
3. Rewrite the concept-specified screens as real views: dashboard presets/builder, users list, user record, add user, domains, policies, login.
4. Add the new endpoints above and wire them through the existing `api()` helper and permission checks.
5. Preserve every existing route, permission, last-owner guard, audit write and enterprise gate; add regression tests before visual work.
6. Remove prototype-only controls (plan preview, synthetic organizations, demo sign-in shortcuts) and replace them with the real equivalents.

## Phases and acceptance

Each phase is planned separately, implemented, tested, screenshotted per `CLAUDE.md`.

**Phase 0 — Foundation and shell**
- New rail, topbar, page frame, responsive drawer, skip link, focus behavior.
- Exact grouped IA, permissions hiding, collapsed default, persisted state, group flyout and active group/leaf.
- All existing routes still render; no permission or API change.
- i18n plumbing for new shell strings.
- Acceptance: route smoke test, collapsed/expanded/flyout, 390px, dark, RTL, no console errors, visual capture set.

**Phase 1 — Dashboards**
- Three presets, shared widget definitions, custom builder, saved default.
- Real data from tenant stats, mail events, quarantine, MFA, domains and audit.
- Acceptance: preset switching, add/remove/order/save, reload persistence, entitlement locks, empty states, real API failures handled.

**Phase 2 — Users**
- Users list restyle; draggable/minimizable add-user workbench; server draft; refresh recovery; discard confirmation.
- User record with identity, mini mail dashboard, settings, aliases, activity, sign-ins, sessions and audit, using real endpoints.
- Acceptance: create user end-to-end, draft survives reload, permissions enforced, mail activity matches trace data, no cross-tenant leakage.

**Phase 3 — Organization and entitlement context**
- Real organization menu with accessible organizations and switching.
- Real plan badge and feature locks; no plan preview.
- Acceptance: switch organization updates tenant data, permissions, plan and locks; server rejects unauthorized context switches; audit entry written.

**Phase 4 — Remaining pages**
- Re-skin groups, resources, team inboxes, org units, migration, trace, reports, rules, connectors, roles, provisioning, policies, add-ons, storage, AI, quarantine, audit, compliance, integrations, analytics, CRM, workspace, MCP, identity, backup and settings to the new system.
- Preserve system-only pages for system administrators.
- Acceptance: every route passes the shell/table/form grammar review; no duplicated one-off styles; license gates unchanged; full route smoke test.

**Phase 5 — Login, SSO and release QA**
- Login concept with real password/MFA; SSO exchange where the enterprise module supports it.
- Full locale coverage for portal strings; accessibility, 360/390px, dark, RTL, keyboard, reduced motion; performance; release notes.
- Acceptance: auth tests, a11y checks, i18n gate, Playwright visual pass, no regressions in existing admin suites.

## Risks and dependencies

- **Admin SSO:** the core repository has SSO configuration/policy but not the OIDC/SAML callback implementation; that lives in the private enterprise extension. Wiring SSO-first admin sign-in depends on that module exposing the assertion flow. If it does not, the honest options are (a) add the exchange in core as its own security-reviewed phase, or (b) keep password/MFA as the primary login and show SSO only when configured.
- **Multi-organization access:** today only system administrators can switch tenants. Customer multi-organization switching needs an explicit grant model and per-tenant permission evaluation; it must not be faked with a client-side selector. If the product model is one organization per customer admin, the switcher shows the real accessible set (their organization) and stays compliant.
- **Sign-in history:** sessions are deleted on logout/revocation, so historical sign-ins need the new auth-event table. Location requires a GeoIP source not present today; otherwise show IP and device, not a fabricated city.
- **Translation quality:** coverage and placeholder correctness are enforceable; native fluency is a human review step.
- **Scale of the restyle:** 35 routes and ~11k lines of frontend JS. The shared component layer keeps this bounded, but it remains a multi-phase migration; each phase must not regress RBAC, audit or tenant isolation.
- **No framework rewrite:** the existing vanilla admin and Go API stay. The concept's SPA is a design reference, not a drop-in replacement.

## Decisions

Recommended defaults unless overridden:

1. **Organizations:** implement the switcher against real accessible organizations. System admins see all; customer admins see their organization. Add a grant model only if multi-organization customer access is a product requirement.
2. **Plan:** show the actual license plan; do not let customers change plans from the admin portal. Dashboard presets are intents, not plans.
3. **SSO:** build the real exchange if the enterprise SSO module supports it; otherwise ship password/MFA first and keep SSO hidden or explicitly “not configured”, never a fake button.
4. **Translations:** machine-assisted coverage through the existing pipeline, with native review tracked as a QA task.

If these defaults are accepted, the first implementation step is Phase 0. Say **Go ahead** for Phase 0 only.

## Build completion — 2026-12-01

All six phases are implemented in the working tree and validated with the browser harness, Go build/vet and helper tests. See `docs/ADMIN_PORTAL_PRODUCTION.md` for the work report.

Implementation notes / deviations:
- Sign-in history uses the existing durable `audit_log` (`auth.login` rows) instead of a new auth-event table. No migration was required.
- The collapsed rail is 96px rather than 88px so the full group names fit beneath the icons.
- Dashboard and add-user draft preferences are tenant-keyed JSONB paths on the administrator's `users.preferences`.
- Admin SSO remains an explicit dependency on the private enterprise module and is not presented as a working button.
- Customer multi-organization switching remains server-restricted to system administrators; no synthetic organizations or client-only switching were added.
- New portal phrases and count patterns are fully covered across the enabled locale catalogs; legacy catalog gaps and native translation review remain follow-ups.
- No commit was created. Review is pending.
