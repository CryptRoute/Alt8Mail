# Admin Portal Production Build — Work Report

Date: 2026-12-01
Scope: customer-facing Admin Portal under `admin/`, with the real Go admin API. The system Control Plane is untouched.

Status: all six build phases are implemented in the working tree. Nothing is committed; review is pending. The standalone concept remains at `prototype/admin-portal/` as the design reference.

## What was built

### Shell and navigation
- Replaced the old sidebar/topbar shell in `admin/index.html` with the approved raised rail, scope bar, system status bar and page frame.
- Exact grouped IA: Home; Directory & Identity; Mail Management; Governance; Migration; Reports; Integrations; Workspace; Settings at the rail foot. System-only Organizations stays visible only to system administrators.
- The rail defaults to a 96px collapsed state (the 88px prototype could not fit the full group names), with centered icons and names beneath. The expanded/collapsed choice persists.
- Group flyout opens on click, stays open while the pointer is inside, closes on leave, outside click, Escape, scroll or resize. Active group and active leaf are derived from the route.
- Added contextual page tips across the remaining routes, active-state ARIA, skip link, focus styling and mobile drawer/scrim behavior.
- The organization mark pulses; clicking it opens the real organization menu. Accessible organizations come from `/bootstrap.tenants`: the home organization plus explicit cross-organization grants (system administrators see all). Granted organizations are marked and the menu links to access management. The plan pill reads the actual license, not a preview control.
- Fixed assets: Public Sans and Spline Sans Mono are self-hosted under `admin/fonts/`.

### Dashboards
- Three presets: Essentials, Mail operations, Security & compliance, plus a saved custom layout.
- Widgets read real tenant statistics and `control.mail_events` through the new `/dashboard` endpoint: mail-flow series and delivery outcome, sign-in series and recent sign-ins, top mailboxes, held quarantine, domain DNS state, audit and license posture.
- No synthetic figures. Widgets with data that does not exist remain empty or explain the state.
- Builder: start from a preset, add/remove/reorder widgets, save as the default. Layout is stored server-side per administrator and tenant via `GET/PUT /me/dashboard`, so it survives reloads and browsers.
- Enterprise-only compliance capability is filtered/locked from the builder when the license does not include it.

### Users
- Users page restyled to the approved grammar, with saved views (All, Active, Suspended, MFA missing, Administrators), real counts, bulk actions and the existing RBAC/action handlers.
- `mfa=missing|enrolled` filter added to the users API so the MFA view is server-side.
- User record now includes the mini mail dashboard: inbound/outbound totals, delivery outcome, storage, 14-day inbound/outbound chart, message log, sign-in history, administrator activity and active sessions, alongside the existing profile, mailbox, delegate and security settings.
- New real endpoints: `GET /users/{id}/mail-activity`, `GET /users/{id}/audit`, `GET /users/{id}/sign-in-history`.

### Add-user workbench
- Replaced the disposable modal with a draggable workbench: header drag with viewport clamping, minimize to a dock, restore, inline discard confirmation, progress, focus trap and mobile full-height sheet.
- Draft fields autosave to `GET/PUT/DELETE /me/user-draft`, keyed by administrator and active tenant. Passwords and confirmation are never saved. Refresh restores the open or minimized state; a completed create clears the draft.
- Creation uses the existing `POST /users` contract and shows the one-time web/mailbox credentials.
- Verified end-to-end: fill, autosave, minimize, reload, restore, drag, create and credential display.

### Login
- Replaced the marketing hero with the approved administration sign-in surface. Password sign-in and TOTP/recovery flows use the existing admin session API.
- OIDC and SAML single sign-on are implemented in the core admin server with separate admin callback/ACS endpoints. The login surface shows the configured provider button(s) only when the deployment identity provider is enabled; there is no fake SSO button.
- Language selection is wired to the existing console locale catalogs.

## Backend changes

Files:
- `backend/internal/httpapi/admin_portal.go` — new handlers and helpers.
- `backend/internal/httpapi/admin_portal_test.go` — helper tests.
- `backend/internal/httpapi/admin_server.go` — route registration.
- `backend/internal/httpapi/admin_users.go` — MFA list filter.

New endpoints (all tenant-scoped and permission-checked):

| Method | Path | Permission |
| --- | --- | --- |
| GET | `/dashboard?days=14` | authenticated admin |
| GET/PUT | `/me/dashboard` | authenticated admin |
| GET/PUT/DELETE | `/me/user-draft` | `users.create` |
| GET | `/users/{id}/mail-activity?days=14` | `users.read` |
| GET | `/users/{id}/audit?limit=20` | `users.read` |
| GET | `/users/{id}/sign-in-history?limit=20` | `users.read` |

Sign-in history uses the durable `audit_log` rows already written by webmail sign-in (`auth.login`) rather than adding a second audit table. Dashboard and draft preferences are stored in the administrator's `users.preferences` JSONB under tenant-keyed paths with `jsonb_set`, avoiding clobbering language/theme preferences.

## Localization

- The console phrase source was rebuilt from the admin source: 10,364 phrases.
- 346 portal keys (new phrases, page tips, skip link, supplemental labels and count patterns) were translated into all 33 non-English console catalogs through the existing Bing fallback pipeline; the combined portal phrase gate is clean (no missing keys or placeholder drift).
- The supplemental set covers account/user/administrator counts, seat and storage phrases, the mailboxes/MFA headline, threat counts, “Business plan”, “Customize”, “Delivered”, “Review reports”, “Open migration” and similar.
- German terminology for core portal labels was corrected manually (Dashboard, Postfach, Speicher, Offene Aufgaben, Richtlinienabdeckung, etc.).
- New UI strings are all routed through the console catalog; no new hardcoded string is intentionally left outside it.
- Remaining limitation: the pre-existing catalogs still have legacy gaps in many locales (the global gate reports missing keys for old control-plane/webmail phrases outside this scope), and machine-assisted translations need native review. The new portal keys and patterns are fully covered.

## Validation performed

- `node --check` on every modified JavaScript file: clean.
- Browser harness against the real `admin/` files with a mocked API, Playwright + Chrome, plus an authenticated live-staging pass against the real APIs (Domains, Policies, AI assistant and Migration loaded with zero console/page errors):
  - desktop 1440 and mobile 390; light, dark and RTL layout;
  - collapsed default, expand/collapse persistence;
  - group flyout, active group and active leaf for Dashboard, Users, User detail and Domains;
  - dashboard preset switching, builder open/add/save, custom layout restored after reload;
  - users views, MFA filter, user detail KPIs and tabs;
  - add-user autosave, minimize/dock, refresh recovery, restore, drag, create and credentials;
  - organization menu and switching to a second tenant;
  - organization menu marks a granted organization and opens access management;
  - cross-organization grant form and revoke rows render on Roles & access;
  - login shows the configured SSO protocol button and allowed-domain note;
  - user sign-in history and audit rows render the resolved city/country;
  - locked navigation state when enterprise features are unavailable;
  - German locale pass; zero console or page errors in the final run;
  - migration wizard child endpoint modal stacking and parent selection, minimize dock and reload-safe draft restore.
- Backend: `go build ./...` clean (with a fresh module cache), `go vet ./internal/httpapi` clean, `go test ./...` passes except the pre-existing `internal/officeagent` symlink tests on Windows (the test process lacks symlink privilege; unrelated to this change). New SSO, grant-permission and GeoIP helper tests pass.
- Screenshots: `artifacts/admin-portal-prod/` (dashboard presets, builder, users, user record with sign-in location, add-user states, org menu with a granted organization, roles and cross-organization grants, domains, policies, audit, login with SSO, mobile, dark, RTL, German).

## Post-review additions (SSO, grants, GeoIP, full locale fill)

### Admin SSO
- Added core OIDC and SAML sign-in under `/session/sso/*`, reusing the deployment identity provider but with dedicated admin callback and ACS URLs. The webmail redirect is not accepted by the admin flow.
- OIDC: discovery, authorization-code flow, PKCE, nonce, issuer/audience/expiry verification, exact email binding, allowed-domain checks, `email_verified` handling and `amr`/`acr` MFA evidence.
- SAML: SP metadata endpoint, HTTP-Redirect AuthnRequest, signed response/assertion verification, audience/destination/expiry/`InResponseTo` checks, configurable email attribute and AuthnContext MFA classes.
- State is random, stored as a SHA-256 hash, single-use, ten-minute TTL, consumed atomically and bound to an HttpOnly browser cookie to prevent login CSRF. Rate limits and audit logging are shared with the existing SSO infrastructure.
- Sessions are issued through the same `createAdminSession` path as password/MFA, so tenant selection, IP policy and session TTL are identical. SSO never auto-provisions an account.

### Cross-organization administration
- Migration `0124_admin_sso_tenant_grants.sql` adds `admin_tenant_grants` and `admin_sso_requests`.
- New `tenant.access.manage` permission (owners/admins implicitly) and `GET/POST /tenant/grants`, `DELETE /tenant/grants/:userId`.
- `adminTenantsFor` lists explicit grants; `adminSwitchTenant` enforces the target tenant's IP and MFA policies and recomputes permissions with the home-tenant role scoped out. A grant can reference a custom role, direct tenant permissions or full tenant administration, and can expire. Admin sessions now record `mfa_verified`, set by password+TOTP or an IdP MFA assertion, so a switch into an MFA-required organization cannot use a weaker session.
- Roles & access now includes a Cross-organization access card with grant/revoke and expiry. The organization menu marks granted organizations and links to the card.

### Sign-in location
- In-process GeoIP using a bundled MaxMind GeoLite2 City database (`assets/geoip/GeoLite2-City.mmdb`, packaged into releases as `data/geoip/GeoLite2-City.mmdb`; attribution in `assets/geoip/NOTICE.md`). `ALT8MAIL_GEOIP_DB_PATH` overrides it. No external lookup; private addresses are skipped.
- `/users/:id/sign-in-history` and dashboard recent sign-ins return a location object when resolved. The UI shows city/region/country or **Unavailable**; no location is fabricated.
- The database opens lazily and reloads on file modification; operators can replace it without a restart.

### Full locale fill
- All 33 non-English console catalogs were filled from the 10,828-phrase English source using the machine-translation pipeline, with technical tokens kept in English and placeholders protected.
- Final `tools/check-console-phrases.mjs` result: `console phrase gate: clean` — missing 0 and placeholder drift 0 in every catalog.
- Machine-assisted translations still need native review; this is a quality caveat, not a missing-key gap.

## Visual consistency pass (2026-12-01)

- **Domains** was rewritten to the prototype's split register/detail layout instead of the old card grid. It uses the live domain API, real DNS records, verification state, mailbox counts (added to the API), a selected-row detail panel, copyable DNS values, Check all, Check DNS, Manage and Add domain. The broken DMARC summary/poller cards were removed; their routes did not exist in the admin API.
- **Policies** now uses the prototype's flat left-section navigation and form-section layout, with all existing security, mail, encryption, sharing, Office, files, directory, DLP, features/MCP and branding controls preserved. The save bar reports unsaved changes and the effective-policy view is a real read-back modal.
- **AI assistant** was rebuilt as a two-column provider/guardrail form with a capability and security rail, replacing the dense mixed card layout. All provider, budget, triage, obligation, BYOK and prompt controls and handlers remain.
- **Modal system** was replaced globally with the raised `.modal-window` design: bordered header with icon, drag support, close/minimize actions, body/footer hierarchy, focus handling and stackable layers. Existing modal call sites now inherit the new look without losing their handlers.
- **Migration wizard** is now a stacked modal workflow. Creating an endpoint opens a child modal over the still-present wizard; after save, the endpoint is selected in the parent. The wizard minimizes to a dock and saves a reload-safe draft (passwords excluded) with a Resume/Discard banner.
- Migration page chrome was aligned with the new page head, purpose line, tabs and compact filter.
- Added screenshots: `domains.png`, `policies.png`, `ai-assistant.png`, `migration.png`, `migration-endpoint-stack.png`, `migration-endpoint-added.png`, `migration-draft-banner.png`, `modal-generic.png`.

## Follow-up consistency pass: groups, resources and transport rules (2026-12-01)

- **Groups** now uses the same page head, type tabs, compact search/status toolbar, register table and table footer as Users and Domains. Type tabs carry live counts; search and status filter in place; the table is keyboard-activatable; the empty state is centered and offers Clear filters or Create group.
- **Resources** now uses the same page head, type tabs, compact toolbar (search, status, record count, Refresh, Export), register table and table footer. The duplicate "add room/add equipment" header actions were collapsed into one **Add resource** action; the wizard still lets the administrator choose room or equipment. Resource names, locations and owner names are marked `data-i18n-ignore` so data is never machine-translated; "IT" was previously being translated as a language code.
- **Transport rules** page chrome was aligned with the new register design: page head counts, compact search/status toolbar, uppercase table headers, row action icon buttons and a table footer. Row names are protected from translation.
- **Transport rule modal** is a compact three-step sheet: horizontal step rail with numbered/complete states, rule identity fields, compact condition/action/exception rows, evaluation and active-window sections, and a content-aware review. The old left-rail wizard and its large empty column are gone. Empty action rows are excluded from validation, review and save. The footer stays on one line with a step note; Cancel is wired to the modal stack. Add/remove rows, header conditions, action type changes, exceptions and review were exercised in the browser harness.
- **All modal wizards** (group, resource, connector, migration) inherit a compact horizontal step treatment and 2px control geometry inside the new modal shell, so the old left-rail wizard look no longer appears anywhere in a dialog.
- Added screenshots: `groups.png`, `groups-filtered.png`, `groups-empty.png`, `resources.png`, `resources-filtered.png`, `rules.png`, `rule-modal-step1.png`, `rule-modal-step2.png`, `rule-modal-step3.png`, `group-wizard.png`, `resource-wizard.png`, plus German `groups-de.png`, `resources-de.png`, `rules-de.png`, `rule-modal-de.png` and mobile `resources-mobile.png`, `rule-modal-mobile.png`.
- New locale coverage: lowercase count units (`groups`, `members`, `resource`, `resources`, `computed`), rule count patterns (`{count} condition(s)`, action(s), exception(s)), resource booking/seat patterns, `Step {step} of {steps} · {label}`, `{page} of {pages} groups shown`, the choose-an-action label and three page-purpose sentences that the phrase extractor previously skipped because of semicolons. `console phrase gate: clean`; `check-version` passes with asset query `v=3.12.3`.
- Browser verification: desktop 1440 px, mobile 390 px and German locale; zero page/console errors. The harness exercised tab filtering, group empty-state centering, resource add (one modal only), rule condition/header/action/exception editing, review filtering of the empty action row, and the rule footer Cancel. `rule-mobile overflow false`.
- Deployed the static files and all 34 locale catalogs to the live release on `172.17.10.71` (`3.12.3-phase8-ui-overhaul-20261201`) on 2026-12-01. Backup: `/opt/a8m/backups/20261201-ui-fix2`. Local and remote SHA-256 checksums match for `index.html`, `admin.js`, `portal.css`, `resources-views.js`, `rules-views.js`, `en.json` and `de.json`; HTTP checks return 200 with `Cache-Control: no-store`, and the staged login page loads the new `v=3.12.3` assets with only the expected unauthenticated 401 session probe. No backend restart was required.

## Domain management, remote domains and mail flow (2026-12-01)

- Added migration `0125_domain_remote_mailflow.sql`: domain routing fields with authoritative/no-subdomain/outbound-enabled backfill, `remote_domains` with a seeded immutable `*` policy, `tenant_mail_flow_settings`, reply-all-event/block storage, message recall audit storage, and a tenant trigger that seeds the default policy and settings for new organizations.
- Domains now have a dedicated `#/domains/{id}` management page with 30-day volume analytics, delivery rate, DMARC aggregate pass rate, top senders/recipients, routing settings (authoritative/internal relay, subdomain acceptance, outbound permission, relay connector, DKIM/DMARC/catch-all/MTA-STS) and DNS records with copy-type/copy-value controls. The Domains page Manage action navigates to the page.
- Internal relay uses Postfix relay-domain and recipient-aware transport maps. Known recipients deliver to LMTP; unknown recipients route through the selected connector's transport; a missing/invalid connector returns an explicit transport error. Existing virtual-domain and mailbox maps gain subdomain matching and exclude internal relay domains.
- Remote domains apply only to mail sent to external recipients. Rules control out-of-office replies, automatic forwarding, delivery/NDR/meeting-forward reporting, rich-text output and legacy charsets. Matching prefers exact domains over the longest wildcard, with `*` as the immutable default. The UI is under Mail Management and uses a five-step wizard.
- Enforcement: outbound MIME rich-text/charset, receipt header suppression, auto-reply/auto-forward/DSN/meeting-forward suppression in the flowd milter, Sieve `Auto-Submitted: auto-forwarded` marking, and `allow_outbound` checks in webmail and the SMTP policy daemon.
- Mail flow under Mail Management covers plus addressing, alias sending, SMTP AUTH, reply-all storm protection and cloud recall. Reply-all protection records unique high-recipient messages, blocks the sender domain for the configured duration and applies to webmail and authenticated SMTP. Recall is limited to same-tenant local mailboxes and honors read, alert-scope and maximum-age settings; Sent mail now exposes a Recall action.
- Verification: migration applied on staging; Go package tests pass for httpapi/control/flowd/remotedomain; `console phrase gate: clean`; browser harness covers domain detail, add-domain modal, remote list and full wizard save, mail flow, desktop/mobile and German with zero page/console errors. Screenshots: `domain-detail.png`, `domain-detail-mobile.png`, `add-domain-modal.png`, `remote-domains.png`, `remote-domains-mobile.png`, `remote-domain-wizard.png`, `remote-domain-wizard-review.png`, `mail-flow.png`, `mail-flow-mobile.png`, plus `domain-detail-de.png`, `remote-domains-de.png` and `mail-flow-de.png`.
- Deployed to `172.17.10.71` on 2026-12-01 after explicit approval. Migration `0125` is applied; `a8m-admin-server`, `a8m-server`, `a8m-flowd` and `alt8mail-control` were replaced and restarted; `admin/`, `public/app.js`, `public/locales` and `public/console-locales` were updated in the release and `/var/www/a8m`. Backup: `/opt/a8m/backups/20261201-domain-flow` (binaries, admin/public bundle, webmail app.js/locales) and `/opt/a8m/backups/20261201-postfix`.
- Activated `relay_domains = pgsql:/etc/postfix/pgsql-relay-domains.cf` and `transport_maps = pgsql:/etc/postfix/pgsql-internal-relay.cf`; rendered all maps with the `a8m_mail` database identity. `postfix check` passes and Postfix reloaded. Verification with temporary internal-relay test rows: relay-domain lookup returns the domain, virtual-domain lookup excludes it, subdomain lookup returns the parent, and the transport map returns the connector transport for unknown recipients. The temporary test rows were deleted immediately.
- API routes respond on staging (`/admin/api/domains/{id}`, `/admin/api/remote-domains`, `/admin/api/mail-flow/settings` return 401 unauthenticated rather than 404); the admin login page loads the new `v=3.12.3` asset set with only the expected session 401. Authenticated browser testing with the owner account is recorded below.

## Admin polish and Enterprise showcase (2026-12-01, later pass)

- **Mail flow** is a review page. Four read-only sections (General, Security,
  Reply-all storm protection, Message recall) show the current values; **Edit
  settings** opens a modal with the controls and Save. The phrase “Community
  mail-flow controls” was removed from the source. The review has card borders
  and a two-column desktop layout.
- **Cancel on every modal** was verified. Group and connector wizards were
  calling `closeModal` directly as the click listener, so the event object was
  treated as a modal id. Both now use `() => closeModal()`. Add-domain, mail-flow
  edit, connector, group, storage override and delete confirmations all close.
- **Organization settings** was rebuilt: organization hero with readiness meter,
  profile and branding cards, a live webmail sign-in preview, webmail links,
  language, at-a-glance, personal security and lifecycle. The brand color,
  product name, sign-in message and support email update the preview live. The
  form still uses the existing `PATCH /admin/api/settings` contract.
- **Storage policy → Domain overrides** now reads `mail_domains` for both the
  selector and the PUT validation. Remote domains live in `remote_domains` and
  are never offered; `*` no longer appears. Save and remove were exercised on
  staging (`testingit.com`, split mode, 5 GB Cabinet).
- **Relay connector Default**: the add-domain and domain-detail selectors offer
  **Default · Postfix delivers internally**. The API accepts an empty connector
  for internal relay, stores `NULL`, and returns the label
  “Default (Postfix internally)”. The `pgsql-internal-relay.cf` fallback is
  `smtp` instead of an error. Verified with a temporary verified relay domain:
  `postmap -q` returned `smtp`, `relay_domains` returned the domain, and
  `virtual_mailbox_domains` returned empty. The temporary row was deleted.
- **Domain delete**: the dedicated domain page shows **Delete domain** for
  non-primary domains. The confirm dialog can be cancelled, and the API still
  refuses to delete a primary domain or a domain with mailboxes.
- **Enterprise pages**: `admin/enterprise-showcase.js` supplies a showcase for
  every paid view and catalog feature. Each page has a dark hero with the
  capability promise, a framed sample of the admin screen, three reasons with
  icons, three adoption steps, an administrator field note and trial/compare
  actions (portal links when `license.portalUrl` is configured, otherwise a
  modal with the deployment ID). The community **Enterprise features** catalog
  now renders in place instead of a generic licence gate, with 34 cards, search
  and a built-in fallback catalog.
- **Staging verification** (owner account): settings saved; storage override
  saved and removed; mail-flow review/save and Cancel passed; group, connector,
  add-domain and mail-flow Cancel passed; a disabled connector was created and
  deleted; a user `Staging QA User` was created; a test internal-relay domain was
  created with Default and deleted. Desktop 1440, mobile 390 and dark mode had no
  horizontal overflow and no page/console errors.
- Static admin files and the rebuilt `a8m-admin-server` binary were deployed to
  release `3.12.3-phase8-ui-overhaul-20261201`. Backup:
  `/opt/a8m/backups/20261201-ui-settings-enterprise`.
- The regenerated console source added 483 phrases. All 33 runtime catalogs were
  filled with `tools/translate-console-bing.mjs --include-english` after the
  Google endpoint began returning captcha redirects; `console phrase gate:
  clean`. German UI was checked in the browser (settings, mail-flow review and
  Enterprise showcase) with zero page/console errors. `check-version` passes.

## Policy, audit and AI workspace (2026-12-02)

- Page purpose notes now render as a bordered, top-aligned info panel matching
  the wizard tip style, so the icon and first line stay aligned on Settings,
  Audit, user detail and the other shared views. Confirmed at 1440 px and 390 px.
- Rebuilt **Policies** as a white policy sheet beside the floating tab rail:
  each tab has a top scope strip, section headings, fine dividers and airy
  setting rows. Both current `.policy-section` markup and older enterprise
  `.form-section` markup are supported. The mobile tab strip scrolls
  horizontally without page overflow.
- Rebuilt **Audit log**:
  - server-side filters for free text, actor, action, IP, date range and timezone
    offset, plus action facets and `pages`;
  - Office activity uses the same filters and pagination;
  - exports inherit the active filters;
  - desktop/mobile UI with stat cards, collapsible advanced search, active filter
    chips, a paginated table, row detail modal and signed/CSV exports.
- Added migration `0126_ai_provider_insights`: provider label, expanded provider
  constraint and `ai_usage_events` (tenant, user, email, domain, provider/model,
  feature, estimated input/output tokens, latency, status, error, timestamp).
- AI provider support now covers OpenAI, Anthropic, Google Gemini, Azure OpenAI,
  DeepSeek, Mistral, Groq, Together AI, xAI, OpenRouter and Other. Gemini and
  Azure have native request/response handling; the rest use OpenAI-compatible
  protocol with provider defaults.
- Reworked the AI page:
  - onboarding hero with 10 provider marks, productivity benefits and setup CTA;
  - provider setup modal with provider/model pickers, automatic endpoints,
    dynamic API-key prefix labels, Other-provider manual fields, advanced model
    behaviour and a test-gated **Save & enable**;
  - enabled dashboard with request/token/user/latency/success metrics, requests
    and token charts, provider mix, top users, top domains and recent activity.
- Added `POST /admin/api/ai/test-connection`, `GET /admin/api/ai/insights` and
  `GET /api/ai/config`. AI calls now record per-request user/domain/provider
  analytics; the webmail watches `/api/ai/config` on focus and every minute and
  refreshes its state when the admin changes the assistant.
- Changed the encryption copy to “Keys are encrypted with AES-GCM and are never
  returned to the browser.”
- Verification: enterprise `-tags enterprise` build and package tests passed;
  a local mock provider verified test → save → enabled dashboard, real webmail
  translation recorded user/domain/token analytics, audit pagination/date/IP/
  actor filters passed, policy sheet and mobile AI/audit/policy rendered without
  overflow. Mock config, test usage events and mock server were removed.
- 156 new console phrases were translated into all 33 catalogs; full phrase and
  version gates pass. German AI and audit screens were checked in-browser.

## User activity, location and navigation pins (2026-12-02)

- Added **User activity** as a third Audit log source backed by `audit_log`
  (`GET /audit/users`, `GET /audit/users.csv`). It shares the free-text, actor,
  action, IP, date-range, timezone, facet, pagination and export behaviour of the
  administrator and Office sources. The actor filter also matches the joined
  user's email, and detail includes the user agent and resolved location.
- Audit IP capture now preserves an edge proxy's client address. nginx forwards
  `X-Forwarded-For`/`X-Real-IP` through `a8m_upstream_ip` and
  `a8m_forwarded_for` maps (`deploy/nginx/a8m-client-ip.conf`), and the Go
  `clientIP` helper prefers `CF-Connecting-IP`, `True-Client-IP`, the first
  `X-Forwarded-For` entry and finally `X-Real-IP` — only when the socket peer is
  a loopback/private proxy. A forwarded request with `203.0.113.10` was recorded
  verbatim in `admin_audit_log`; a public-domain request no longer falls back to
  `127.0.0.1` when the upstream supplies a client address. On staging the map
  trusts loopback and the `172.17.11.10` edge proxy; `/etc/nginx/nginx.conf` was
  backed up to `/root/nginx.conf.bak-20261202-ip` before the change, `nginx -t`
  passed and nginx was reloaded.
- Rebuilt the **Reset password** modal with the target user's identity, three
  credential/session facts, a one-time-display warning, a named
  **Generate new passwords** confirmation and a clear Cancel action.
- User detail header: the account eyebrow uses the accent text colour, the
  initials avatar is replaced by a neutral circular user icon, and the back
  control is a bordered **Back** button that remains legible in light and dark
  themes.
- Added pin/unpin controls to every navigation item outside the Home group.
  Pins persist per administrator and active organization in `localStorage`
  (`a8m_admin_nav_pins:<tenant>:<admin>`), render under **Quick Access** directly
  below Dashboard, survive reload and tenant changes, and also appear in the Home
  flyout when the rail is collapsed.
- Verification: enterprise build and `internal/httpapi` tests pass; browser tests
  covered the three audit sources and filtered export links, the reset modal,
  light/dark user header, pin persistence and unpin from the collapsed flyout;
  German runtime showed `Schnellzugriff`, `Benutzeraktivität` and translated pin
  titles. 18 new console phrases were translated into all 33 catalogs; full
  phrase gate is clean.
- AI provider setup: choosing **Custom model…** now keeps the select on that
  option and reveals a focused **Custom model ID** field beneath the endpoint.
  Choosing a listed model closes the field and restores the list value; saved
  custom model IDs reopen in custom mode; the **Other** provider keeps its
  free-text model field. The value is included in Test connection and Save.
- Legacy 12-column `dashboard-grid` cards (Integrations, Backup and MCP) now span
  six columns, or twelve below 1180 px, instead of collapsing to a single
  one-twelfth column. The custom-model hint added one new phrase, translated into
  all 33 catalogs.

## Enterprise AI governance (2026-12-02, 3.12.4)

- Added a private enterprise control plane for AI, gated by the existing
  `ai_budget` entitlement and implemented entirely in the enterprise module:
  - `tenant_ai_governance` (tenant-aware settings and sealed fallback key);
  - `tenant_ai_prompt_versions` (author, approval and immutable history);
  - `tenant_ai_governance_events` (sanitized allowed/blocked guardrail events);
  - `tenant_ai_budget_alerts` (one alert per threshold per month);
  - `tenant_siem_config.last_ai_event_id` plus an `ai` SIEM delivery source.
- Added `AIGovernanceHooks` to the public bridge. Community builds leave the
  hooks nil, keep their existing single-tenant AI behaviour and do not register
  any governance route. The private module installs `Prepare`, `FilterOutput`,
  `AllowFeature` and `ContentPolicy` on both the admin and webmail servers.
- Runtime enforcement:
  - primary → fallback route retry on timeout/network/non-2xx, with a separate
    provider, endpoint, model, timeout and sealed key;
  - per-feature model overrides (compose, summary, translation, reply);
  - PII redaction for SSNs, Luhn-valid payment cards and optional phone numbers;
  - blocked-term policy, prompt-injection hardening levels and deterministic
    unsafe-output filtering;
  - attachment enable/cap enforcement before files are read;
  - role matrix, per-feature flags, excluded users, groups and mailbox folders;
  - body/header/attachment/thread-history boundary enforcement before any
    provider call;
  - human confirmation before AI obligations create tasks or events.
- Admin surface at `#/ai-governance` appears only for an enterprise license that
  includes `ai_budget`. Tabs: Overview, Provider & routing, Guardrails, Privacy &
  boundary, Prompt governance, Cost analytics, Audit & observability, Access.
  It includes the sticky status bar, failover configuration, capability matrix,
  prompt templates/history/approval/canary, cost attribution by feature/model/
  user/group/org unit, forecast/ROI, budget alerts, sanitized AI activity and CSV
  export, retention, SIEM toggle, preview-as-user and DPA PDF download.
- Verified in the browser and against the staging APIs:
  - enabled governance, saved settings and prompt versions, approved a pending
    version, downloaded the DPA PDF and opened preview-as-user;
  - blocked a webmail compose request by term (`403 AI_POLICY`);
  - disabled compose for the tenant (`403`), excluded the owner account (`403`),
    and disabled mail-body access for summaries (`403`) — all enforced by the
    webmail server, then restored;
  - budget alert row emitted at the 50% threshold;
  - German runtime loads the governance tabs (`Überblick`,
    `Anbieter & Routing`, `Leitplanken`, …) after fixing a whitespace-driven
    translation observer loop; console phrase and version gates are clean;
  - a community build on port 18092 showed no governance nav, returned
    `Admin API route not found` for `/ai/governance`, and rendered the enterprise
    showcase for the direct hash.
- Version bumped to `3.12.4`. Enterprise package:
  `/tmp/ent-out15/alt8mail-enterprise-3.12.4-linux-amd64.tar.gz`, SHA-256
  `1fde8ba92d3df37f479e5c6ee8fa2f8ef149779d3380b3c4e2321ba287da7830`.
  Staging release `/opt/a8m/releases/3.12.4-enterprise-20261202` was current.
- Published the signed 3.12.4 bundle to the licensing portal (`licensing.a8m.altgence.net`); the release registry lists `3.12.4` for amd64 with the matching SHA-256 and signature. `/api/v1/enterprise/version` advertised 3.12.4.

## Editions, license seats and Community lockout (2026-12-02, 3.12.5)

- Added feature keys `transport_rules`, `connectors`, `remote_domains`,
  `mail_flow` and `ai_governance`. Transport rules, connectors, remote domains,
  mail-flow settings and AI governance are paid capabilities: community builds
  do not register their admin routes, and an enterprise/business license exposes
  a route only when its signed feature list contains the matching key.
- AI governance is now gated by `ai_governance`, independent of `ai_budget`.
  A customer can hold Enterprise Edition without the AI governance key; the
  admin navigation, direct route and AI page action all stay locked in that
  case. The legacy AI budget entitlement still gates `/api/ai/usage`.
- Backup & restore and Migration → Endpoints moved back to the Community
  surface. Their admin pages render in every edition; the paid `backup_restore`
  catalog entry was removed.
- Community Edition is single-tenant at the server boundary:
  `adminAuthenticate` forces the home tenant, bootstrap lists only that tenant,
  switching and tenant creation return `MULTI_TENANT_REQUIRED`, tenant lists are
  filtered, and cross-organization grants are refused. Business/Enterprise
  licenses keep the full multi-tenant console.
- Added migration `0127_license_seats` and `public.tenant_license_seats`.
  Seat assignment is explicit; `usedSeats` now counts assigned, non-deleted
  users. The server-side feature gate checks the license feature key **and** a
  seat assignment. Unseated users fall back to the Community feature set.
  Reserved `owner@`, `postmaster@`, `administrator@` and `admin@` mailboxes are
  exempt, always receive licensed benefits and cannot be assigned a seat.
- User Detail now has a **License seat** tab with seat state, edition, pool
  usage, assignment/revocation, capacity errors and reserved-mailbox copy.
  API: `GET|PUT|DELETE /admin/api/users/{id}/seat`.
- Admin navigation and direct paid routes lock for unseated administrators; the
  webmail returns `403 LICENSE_SEAT_REQUIRED` on paid routes and shows the
  license notice in AI settings. Verified end-to-end on staging: unseated
  webmail `/api/ai/usage` → `LICENSE_SEAT_REQUIRED`, assigned seat → `200`;
  unseated admin `/team-inboxes` → `LICENSE_SEAT_REQUIRED`, assigned → `200`.
- Fixed AI governance table text overlap by stacking the feature label and
  internal key (`Compose` / `compose`); measured 2 px separation in the browser.
  Removed the AI page **Review guardrails** action. AI governance button/nav
  appear only when the license contains `ai_governance`.
- Replaced license “Plan” copy with “Edition” across admin, dashboard, settings,
  System Control and the enterprise showcase (`Enterprise Edition`,
  `Business Edition`, `Community Edition`). Console phrase catalogs were
  extended and translated for the new strings.
- Version 3.12.5. Signed enterprise bundle SHA-256:
  `fe2e176e71e59a73bbaa78d9f824fb43488311d97d7bce665992f3b62654945b`.
  Staging release `/opt/a8m/releases/3.12.5-enterprise-20261202`; portal
  `/api/v1/enterprise/version` advertises 3.12.5 for amd64 with this SHA.

## Staging deployment (2026-12-01)

- Deployed updated local releases to `172.17.10.71`; `/opt/a8m/current` now
  points at `/opt/a8m/releases/3.12.5-enterprise-20261202` and `/var/www/a8m`
  points at that release's `public` directory. The 2026-12-02 passes are backed
  up under `/root/a8m-backup-20261202/` and
  `/root/a8m-backup-20261202-ai-gov/`. `a8m-admin` and `a8m-server` restarted and
  healthy on 8081/8080.
- Applied migrations `0124_admin_sso_tenant_grants` and `0127_license_seats` to the live `a8m` database.
  Verified `admin_tenant_grants`, `admin_sso_requests` and
  `admin_sessions.mfa_verified` exist. Pre-migration backup:
  `/tmp/a8m-pre-0124.dump` on staging.
- Installed the bundled GeoLite2 database at
  `/opt/a8m/geoip/GeoLite2-City.mmdb` and added
  `ALT8MAIL_GEOIP_DB_PATH` to `/etc/a8m/app.env`. Live resolver check:
  `8.8.8.8 -> United States (US)`, `41.203.64.1 -> Nigeria (NG)`.
  `/admin/api/bootstrap` reports `server.geoip.configured = true`.
- `/admin/api/session/sso` responds on staging but reports
  `{"configured":false,"enabled":false,"protocols":[]}`. The staging license
  edition is `oss` (no `sso`/`saml` entitlement) and
  `identity_provider_settings` is empty. Admin SSO requires a valid enterprise
  license token with `sso`/`saml` plus an identity-provider configuration and
  registration of the admin callback. This is a staging configuration gap, not
  a missing route or build issue.
- SAML metadata caching is implemented and unit-tested. A live SAML handshake
  still needs the same license/IdP configuration.

## Known limitations / follow-ups

1. **Admin SSO requires IdP registration** of the admin callback/ACS shown on the Identity & SSO page. SAML admin uses a separate SP entity (the admin metadata URL); its metadata must be trusted by the IdP. This is deployment configuration, not application logic.
2. **SAML IdP metadata is cached for 15 minutes**; a changed file modification time invalidates the cache immediately. A slow first fetch delays that request; later requests reuse the verified bytes.
3. **GeoIP uses bundled GeoLite2 data** under CC BY-SA 4.0; attribution and source are recorded in `assets/geoip/NOTICE.md` and shipped in the release next to the database. Replace/update the database as MaxMind releases change; `ALT8MAIL_GEOIP_DB_PATH` can point at a mounted copy.
4. **Database and live-IdP integration tests were not run** in this environment (no local PostgreSQL or identity provider). The new SQL paths and SSO flows are covered by helper/unit tests and browser mocks, but should be exercised against staging with a real OIDC/SAML provider before release.
5. **Native translation review** remains required for machine-assisted legacy strings.
6. Screenshots and the test harness are review artifacts; the harness lives in the session temp directory, not in the repository. The repo-level tests added are the Go helper tests.

## Files changed

- `admin/index.html`, `admin/admin.css` (unchanged base), `admin/portal.css`, `admin/portal-bridge.css`, `admin/portal-shell.js`, `admin/dashboard.js`, `admin/add-user.js`, `admin/admin.js`, `admin/users-page.js`, `admin/migration-views.js`, `admin/migration-wizard.js`, `admin/i18n.js`, `admin/preflight-theme.js`, `admin/preflight-nav.js`, `admin/fonts/`.
- `backend/internal/httpapi/admin_portal.go`, `admin_portal_test.go`, `admin_server.go`, `admin_users.go`, `admin_policies.go`, `admin_sso.go`, `admin_sso_test.go`, `admin_tenant_grants.go`, `admin_security.go`, `admin_dashboard.go`.
- `backend/internal/geoip/geoip.go`, `geoip_test.go`; `backend/internal/config/config.go`; `backend/internal/httpapi/server.go`; `assets/geoip/GeoLite2-City.mmdb` and `assets/geoip/NOTICE.md`.
- `backend/migrations/0124_admin_sso_tenant_grants.sql` and its rollback.
- `public/console-locales/*.json` and `en.json`.
- `tools/build-console-phrases.py`; `tools/translate-console-bing.mjs` (force-translate entries and strict mode for bulk runs); `scripts/build-release.sh` (packages the bundled GeoIP database).
- `docs/ADMIN.md`, `docs/SSO.md`, `docs/SAML.md`, `docs/OPERATIONS.md`, `backend/README.md`.

No commit was created; per `CLAUDE.md` the change awaits review.
