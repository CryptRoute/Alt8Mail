# Alt8Mail Enterprise Admin Expansion Plan

**Status:** Proposal for review. No implementation starts until approved.
**Date:** 2026-11-29
**Scope:** Groups, Resources, Message trace, Transport rules, Connectors, Mail reports, and Migration 2.0.
**Reference material:** 34 Exchange admin center screenshots in `C:\Users\Uyiosa\Pictures\Screenshots\plans`, plus the Zoho and Microsoft 365 admin patterns requested by the owner.
**Product direction:** Build every capability in the community tree first. Decide later which capabilities become paid; do not add license gates during this program.

## 1. Goal

Make the Alt8Mail admin console feel like a mature enterprise mail administration product rather than a collection of screens. The administrator should be able to answer, from one console:

- Who exists, what groups and resources exist, and who owns them?
- What mail is flowing, where it came from, where it went, and why it failed?
- What rules and connectors affect that flow, in what order, and what changed?
- What reports prove the organization is healthy and compliant?
- How do we move a batch of mailboxes safely, on a schedule, with a resumable audit trail?

The target is not "copy Exchange". The target is Exchange's **information architecture, safety, and operational depth**, with Alt8Mail's cleaner visual language and simpler mental model.

## 2. What the references teach

### 2.1 Exchange admin patterns to adopt

| Pattern | Exchange behavior | Alt8Mail decision |
|---|---|---|
| Step-rail wizards | Group, rule, connector and migration creation use a left step rail, one decision per screen, sticky Back/Next/Cancel, and a review step with Edit links. | Build one reusable wizard shell and use it for groups, resources, rules, connectors and migration. |
| List/detail split | Tables show a concise operational state; selecting a row opens a side panel or detail page without losing filters. | Use tables with a persistent toolbar and a right-side detail sheet for trace, rules, connectors, resources and migration batches. |
| Explicit status vocabulary | Enabled/Disabled, Pending, Warning, Failed, Quarantined, Completed. | One status-badge system shared across admin features; never use color alone. |
| Contextual help | Small info icons and "Learn more" links explain consequences without long paragraphs. | Put help behind `?` popovers and short inline descriptions; keep destructive consequences visible, not hidden. |
| Review before write | Every wizard ends with a review of every field and an Edit action per section. | Mandatory review step for groups, resources, connectors, rules and migration. |
| Safe defaults | Privacy default, external senders off, moderation off, stop-processing off. | Same defaults; destructive or broad-reach actions require confirmation. |
| Empty states that teach | "No resources available to show", "Add your first group member" with the next action. | Every list has a specific empty state with a primary action and one sentence of guidance. |
| Bulk operations | Select rows, then act; actions disabled until selection. | Add selection, bulk enable/disable/archive/export where the operation is safe. |
| Saved queries | Message trace separates Default, Custom, Autosaved and Downloadable queries. | Same four tabs, tenant-scoped and permission-aware. |
| Compatibility honesty | Rules show "Configuration support" and "Unsupported reason". | Never silently drop a rule; show supported/unsupported state and the reason. |

### 2.2 Zoho patterns to blend in

- Cleaner, quieter tables and side panels rather than dense Exchange chrome.
- Fewer dead-end pages: every empty state offers the action that fills it.
- Strong use of inline editing for low-risk fields, with full wizards only for creation or risky changes.
- Organization-level summaries first, then drill-down, rather than exposing raw infrastructure controls immediately.

### 2.3 What not to copy

- Exchange-specific concepts that Alt8Mail cannot honestly implement in this phase: Exchange hybrid remote move, cross-tenant move, Exchange transport rule "rights protection/OME", and on-premises Exchange connector reports.
- Do not add every Exchange navigation item as a dead page. Add the real capability or do not add the nav item.

## 3. Current-state audit

| Area | What exists today | Gap |
|---|---|---|
| Groups | `groups`, `group_members`, `groups.settings`; distribution/security/shared types; card grid and drawer; add/remove members by exact email; SCIM role mapping; Postfix alias view expands active groups. | No creation wizard, no owners step, no privacy/external-sender/send-copies/moderation settings, no aliases, no nested groups, no dynamic groups, no bulk actions, no group reports, no delivery-policy tests. UI is card-only and has no table/search/filter. |
| Resources | `calendar_resources` (room/equipment/other) with location, capacity, approval, approver; user-scoped list in the webmail calendar. | No tenant-wide Resources admin page, no add room/equipment wizard, no booking policy editor, no utilization reporting, no delegate management, no admin audit for resource lifecycle. |
| Message trace | `control.mail_events` with Postfix mail.log/journald ingestion, sender/recipient/domain/direction/status/size/delay/raw; Control log API and UI. | No tenant-scoped admin trace page, no default/custom/autosaved/downloadable queries, no admin detail sheet, no export, no saved filters, no message-id/client-IP/connector/rule fields, `control.mail_events` has no `tenant_id`. |
| Rules | Enterprise `automation_rules` with Sieve compilation for user/team mailbox automation. | No transport rules, no tenant-wide rule list, no condition/action/exception builder, no priority/stop-processing, no rule execution telemetry, no compatibility state, no dry-run. |
| Connectors | No tenant connector model. Postfix is configured statically by the deploy templates. | No inbound/outbound connector wizard, no smart-host routing, no partner IP/domain allowlist, no TLS/auth policy, no connector test/validation, no audit. |
| Reports | Control dashboard, DMARC ingestion (`dmarc_reports`, `dmarc_records`), enterprise analytics; no report catalog. | No mail reports list, no report runner, no CSV download, no scheduled delivery, no per-report permissions, no retention policy for generated reports. |
| Migration | Enterprise `mail_import*.go`: jobs, sealed credentials, IMAP/POP3/Gmail/Graph, mapping, progress, events, fidelity; admin import view. | Enterprise-only; no endpoint library, no batch object, no batch types, no prerequisites step, no schedule (manual/auto/time), no end condition, no folder/date filters, no report recipients, no batch dashboard, no extraction to community. |
| Admin platform | Vanilla JS SPA, card/drawer/modal, permission catalog, audit log, tenant switch, dark/light theme, i18n. | No reusable wizard/filter/table framework, no generic saved-view model, no bulk action framework, no mail-flow permission group. |

## 4. Target information architecture

Add a **Mail flow** section and a **Reports** section to the existing admin navigation. Do not remove existing pages.

```
Workspace
  Overview
  Users
  Groups
  Team inboxes
  Org units
  Domains

Mail flow
  Message trace
  Rules
  Connectors

Reports
  Mail reports
  Migration reports

Governance
  Roles & access
  Policies
  Audit log
  ...

Enterprise
  ...existing enterprise pages...

Migration
  Migration batches
  Endpoints
```

Notes:

- "Resources" belongs under **Workspace** next to Groups, matching Exchange's Recipients grouping and Alt8Mail's calendar model.
- "Accepted domains" remains the existing Domains page.
- "Remote domains", "High volume email", "Alerts" and "Alert policies" are visible in the reference but are **not in this program**. Do not add placeholder nav items until they have real behavior.
- The old import-mailboxes route remains as a redirect into Migration batches; the old job API remains for backward compatibility during the transition.

## 5. Shared UX contract

### 5.1 Wizard shell

One component used by every create flow:

- Left step rail with completed/current/error states and clickable completed steps.
- Main panel max-width 760–860px, one decision group per step.
- Sticky footer: `Back`, `Next`/`Create`, `Cancel`.
- Per-step validation; `Next` disabled only for missing required input; server validation errors appear inline and focus the first invalid field.
- Review step lists every section with an `Edit` link that jumps to the owning step.
- Closing a dirty wizard asks "Discard changes?".
- Escape closes; focus trap; `aria-current="step"`; keyboard-only completion is tested.
- URL state uses a route such as `#/groups/new?step=owners`, so refresh/back works.

### 5.2 List pages

Every list page has the same anatomy:

- Header: title, one-sentence purpose, primary action, secondary actions (Refresh, Export, Filter).
- Tabs when the domain needs them (Message trace, Migration).
- Toolbar: search, filter chips, item count, density/sort, column visibility where useful.
- Table: checkbox column, primary identity cell, status badge, key operational columns, row overflow menu.
- Bulk bar appears only with selection; destructive bulk actions require typed confirmation when broad.
- Empty state: icon, specific headline, one sentence, primary action.
- Loading skeleton, inline error panel with retry, and a "No results match these filters" state distinct from "nothing exists".
- Pagination with server-side total; preserve filters in the URL.

### 5.3 Detail sheet

- Right-side sheet, 420–520px, sticky header with identity and status, scrollable body, sticky footer actions.
- Used for message trace details, group details, rule details, connector details, batch details and report run details.
- Deep-linkable (`#/mail-flow/trace/{id}`) so operators can share a link.
- Escape/close returns to the exact filtered list.

### 5.4 Forms and controls

- Use the existing admin design tokens, type scale and spacing; no new visual language.
- Info popovers for concepts; short helper text always visible for irreversible settings.
- Switch controls only for immediate, reversible toggles; use explicit Save for multi-field panels.
- Condition/action builders use a row model: field select, operator select, value control, add/remove row, drag handle for priority.
- CSV upload uses one drop zone, downloadable template, header validation, unknown-column toggle, preview table and row-level errors.
- Dates/times use a single timezone picker with an explicit label; never infer silently.

### 5.5 Accessibility and i18n

- WCAG 2.1 AA: labels, focus order, focus trap, escape, contrast, status not by color alone.
- All new strings go through the existing admin i18n mechanism; RTL audit required.
- Tables have captions/aria labels; bulk selection announces count.
- Wizard step changes announce the new step name.
- No hover-only actions; row menus keyboard reachable.

## 6. Shared backend foundations

### 6.1 New permissions

Add to `adminPermissionCatalog` and tenant admin keys:

| Key | Label | Risk | Used by |
|---|---|---|---|
| `mailflow.read` | View mail flow | low | Message trace list/detail, rules/connector read |
| `mailflow.trace` | Run message traces and exports | medium | Trace queries, CSV/JSON downloads |
| `mailflow.manage` | Manage rules and connectors | critical | Rule/connector create, update, enable, delete, test |
| `resources.read` | View resources | low | Resources page |
| `resources.manage` | Manage resources | medium | Room/equipment lifecycle, booking policy |
| `reports.read` | View mail reports | low | Report catalog and run history |
| `reports.run` | Run and download reports | medium | Generate/download report artifacts |
| `migration.read` | View migration batches | low | Batch/endpoint read |
| `migration.manage` | Manage migrations | critical | Create/start/cancel batches, credentials, endpoints |

Existing `groups.read`, `groups.manage` remain. Group role-mapping changes continue to require `roles.manage` in addition.

### 6.2 Shared data rules

- Every new table has `tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE`.
- Every query includes `tenant_id` in the predicate, not only in the handler.
- Every mutation writes `recordAdminAudit` with actor, target, before/after summary, tenant and request IP.
- Credentials and connector secrets use the existing tenant secret sealing (`sealTenantSecret`) and are never returned.
- All list APIs are cursor- or page-based with server-side limits; no unbounded exports.
- Migrations 0110+ each ship a rollback file and an upgrade test. No exceptions.

### 6.3 Shared components

- `admin/components/wizard.js` — step state, validation, review, dirty guard.
- `admin/components/data-table.js` — selection, sort, pagination, empty/error states.
- `admin/components/filter-bar.js` — chips, saved views, URL sync.
- `admin/components/condition-builder.js` — rules and dynamic groups.
- `admin/components/schedule-picker.js` — manual/now/later, timezone, start/end.
- `admin/components/csv-import.js` — template, preview, validation, unknown columns.
- `admin/components/detail-sheet.js` — deep-linkable side panel.
- Backend helpers: `adminListQuery` (allowlisted filters), `adminAuditChange`, `tenantScope`.

Build these before feature pages; do not fork them per feature.

## 7. Groups 2.0

### 7.1 Product model

Keep the existing group identity and Postfix expansion, and add the settings an enterprise administrator expects.

**Group types in this program**

| Type | Purpose | Delivery behavior |
|---|---|---|
| Distribution | Simple email list. | Expands to members; optional external senders. |
| Mail-enabled security | Email list plus role mapping/access. | Expands; may map to an admin role. |
| Dynamic distribution | Membership computed from user attributes. | Resolved at send time and cached. |
| Shared mailbox (legacy) | Existing Alt8Mail shared group. | Preserve current behavior; migrate UI only. |

**Explicitly deferred:** the Exchange "Microsoft 365 group" workspace group (shared mailbox + calendar + SharePoint-style files). Alt8Mail already has team inboxes, shared calendars and Cabinet files as separate primitives. A real workspace group needs a permission model across all three; treat it as a later program after team inboxes/files permissions are unified. Do not ship a type that only changes a label.

### 7.2 Data model

Migration `0110_groups_v2.sql`:

- Alter `groups`:
  - expand `group_type` check to `distribution`, `security`, `dynamic`, `shared` (keep `shared` for compatibility);
  - add `privacy text NOT NULL DEFAULT 'private' CHECK (privacy IN ('public','private'))`;
  - add `allow_external_senders boolean NOT NULL DEFAULT false`;
  - add `send_copies_to_members boolean NOT NULL DEFAULT false`;
  - add `moderated boolean NOT NULL DEFAULT false`;
  - add `moderator_user_id uuid REFERENCES users(id) ON DELETE SET NULL`;
  - add `hidden_from_gal boolean NOT NULL DEFAULT false`;
  - add `dynamic_filter jsonb NOT NULL DEFAULT '{}'::jsonb`;
  - add `join_leave_policy text NOT NULL DEFAULT 'closed' CHECK (join_leave_policy IN ('closed','open','approval'))`;
  - add `last_expanded_at timestamptz`.
- New `group_email_aliases`:
  - `id`, `tenant_id`, `group_id`, `address citext`, `created_by`, `created_at`;
  - unique `(tenant_id, address)`, index `(group_id)`.
- New `group_memberships` v2 (replaces the user-only relationship without breaking old code):
  - `id`, `tenant_id`, `group_id`, `member_type` (`user`,`group`,`contact`), `user_id`, `member_group_id`, `contact_id`, `member_role` (`owner`,`member`), `added_by`, `added_at`;
  - partial unique indexes per member kind; check exactly one member reference;
  - backfill from `group_members`; keep `group_members` in place until all readers move.
- New `group_moderation_queue`:
  - `id`, `tenant_id`, `group_id`, `message_id`, `sender`, `subject`, `raw_message_path`, `status` (`pending`,`approved`,`rejected`,`expired`), `moderator_user_id`, `created_at`, `decided_at`.
- New `group_dynamic_runs` for expansion telemetry:
  - `id`, `tenant_id`, `group_id`, `matched_count`, `duration_ms`, `error`, `created_at`.

Do not put dynamic filters or moderation state in the untyped `settings` JSON. Use typed columns; keep `settings` for future non-operational metadata only.

### 7.3 Delivery semantics

Update `postfix_alias_targets` / `postfix_alias_lookup` behavior:

- Expand nested groups recursively with cycle detection and a depth cap (for example 10). Never loop.
- Deduplicate final recipients case-insensitively.
- Exclude inactive/deleted users and archived groups.
- If `allow_external_senders=false`, reject or drop external senders at the policy layer with a clear SMTP response.
- `send_copies_to_members=true`: send one copy to each member's inbox in addition to the group address; preserve `To:`/`Cc:` semantics and avoid duplicate delivery.
- Moderation: hold the message for the moderator, then release with original envelope; store the raw message outside PostgreSQL and expire unreleased items.
- Dynamic groups: resolve from an allowlisted filter AST (department, title, org unit, domain, role, status, created date). Do not store user SQL. Evaluate at send time, cache for 24 hours, and expose last expansion count/error.
- Shared/security groups keep their current role-mapping behavior.

### 7.4 UI

**Groups list**

- Replace the card-only grid with a table: name + primary address, type, privacy, owner count, member count, status, last changed.
- Toolbar: search, type filter, status filter, Export CSV, `Create group`.
- Row click opens the group detail sheet; checkbox enables Archive, Export, Change type (permission-gated).
- Empty state: "No groups yet" + `Create group`.

**Create/Edit group wizard**

1. **Group type** — cards/radio list with plain-language descriptions. Distribution, Mail-enabled security, Dynamic distribution; Shared mailbox only for migration of existing data.
2. **Basics** — name, description, primary email local part + domain picker, aliases (add rows).
3. **Owners** — at least one owner; recommended two; search users; owner gets group-management rights.
4. **Members** — add users, nested groups, contacts; bulk paste emails; CSV optional; role column.
5. **Settings** — privacy, external senders, send copies, moderation + moderator, join/leave policy, hidden from GAL.
6. **Dynamic membership** (only for dynamic) — condition builder with preview count and sample members.
7. **Review** — every section with Edit; create.

**Group detail sheet**

- Identity, type/privacy/status, primary address and aliases.
- Tabs or sections: Members, Owners, Delivery settings, Moderation queue, Activity.
- Add member/owner, remove, change role; nested group expansion preview.
- "Send test message" with delivery trace link.
- Archive/Delete with typed confirmation; show role-mapping lock warnings.

### 7.5 API

```
GET    /api/admin/groups?q=&type=&status=&page=&limit=
POST   /api/admin/groups
GET    /api/admin/groups/{id}
PATCH  /api/admin/groups/{id}
DELETE /api/admin/groups/{id}
POST   /api/admin/groups/{id}/members
DELETE /api/admin/groups/{id}/members/{memberId}
PATCH  /api/admin/groups/{id}/members/{memberId}
POST   /api/admin/groups/{id}/owners
DELETE /api/admin/groups/{id}/owners/{userId}
POST   /api/admin/groups/{id}/aliases
DELETE /api/admin/groups/{id}/aliases/{aliasId}
POST   /api/admin/groups/{id}/dynamic-preview
GET    /api/admin/groups/{id}/moderation
POST   /api/admin/groups/{id}/moderation/{messageId}/approve
POST   /api/admin/groups/{id}/moderation/{messageId}/reject
GET    /api/admin/groups/export.csv
```

All mutations accept a `version` or `updatedAt` precondition for optimistic concurrency. Create/update responses return the full detail object.

### 7.6 Acceptance tests

- Distribution to users, aliases and nested groups delivers exactly once per final recipient.
- Nested cycle does not recurse; test A→B→A and A→A.
- External sender denied when configured; allowed when enabled.
- Moderation holds, approves and rejects with audit and no duplicate delivery.
- Dynamic group preview and send-time expansion agree; cache invalidates on user attribute change.
- Owner can manage members; non-owner with `groups.read` cannot.
- Role-mapped group still requires `roles.manage`; member role changes recompute roles exactly once.
- Delete/archive removes the address from Postfix lookup and preserves audit.

## 8. Resources

### 8.1 Product model

Admin-managed **room** and **equipment** resources for calendar booking, matching Exchange's Resources page but using Alt8Mail's calendar identity model.

- Resource has an email-like calendar identity, but is **not** an IMAP mailbox and does not receive SMTP mail in this phase.
- Booking is through calendar events; `calendar_event_resources` already models pending/accepted/declined.
- Admin can set approval, approver, delegates, capacity, location and booking policy.

### 8.2 Data model

Migration `0111_resources_admin.sql`:

- Alter `calendar_resources`:
  - `managed_by_tenant boolean NOT NULL DEFAULT false`;
  - `description text NOT NULL DEFAULT ''`;
  - `booking_policy jsonb NOT NULL DEFAULT '{}'::jsonb` (allow recurring, max duration, booking window days, buffer minutes, auto-accept, conflict behavior);
  - `delegates_user_ids uuid[] NOT NULL DEFAULT '{}'`;
  - `last_booked_at timestamptz`.
- New `resource_booking_events` for utilization/audit:
  - `id`, `tenant_id`, `resource_id`, `event_id`, `status`, `actor_user_id`, `created_at`.
- Admin-created resources set `managed_by_tenant=true`; existing user-created resources remain visible to their owner and to admins.

### 8.3 UI

- Resources list: display name, email, type, location, capacity, approval, status, utilization (30 days).
- Toolbar: `Add a room resource`, `Add an equipment resource`, Refresh, Export, Filter, Search.
- Empty state exactly announces both primary actions.
- Add wizard:
  1. Type — room or equipment.
  2. Basics — name, email local part/domain, description, location, capacity (rooms only).
  3. Booking policy — auto-accept vs approval, approver, delegates, booking window, max duration, recurring allowed, buffer.
  4. Review.
- Detail sheet: upcoming bookings, utilization, policy, delegates, edit/archive.
- Bulk archive/export.

### 8.4 API

```
GET    /api/admin/resources?q=&type=&status=&page=&limit=
POST   /api/admin/resources
GET    /api/admin/resources/{id}
PATCH  /api/admin/resources/{id}
DELETE /api/admin/resources/{id}
POST   /api/admin/resources/{id}/delegates
DELETE /api/admin/resources/{id}/delegates/{userId}
GET    /api/admin/resources/export.csv
```

### 8.5 Acceptance tests

- Admin-created room appears in webmail calendar resource picker for all users.
- Approval-required booking creates `pending` status and notifies approver/delegates.
- Auto-accept resource accepts a non-conflicting booking and declines conflicts.
- Capacity/booking-window/max-duration rules reject invalid bookings with a clear message.
- User-created resource ownership is not exposed to another ordinary user.
- Archive removes the resource from the picker but preserves historical event references.

## 9. Message trace

### 9.1 Data model

Migration `0112_mail_trace.sql`:

- Alter `control.mail_events`:
  - `tenant_id uuid REFERENCES tenants(id) ON DELETE SET NULL`;
  - `message_id text NOT NULL DEFAULT ''` (already planned in parser; make queryable);
  - `client_ip inet`;
  - `connector_id text NOT NULL DEFAULT ''`;
  - `rule_ids text[] NOT NULL DEFAULT '{}'`;
  - `trace_id text NOT NULL DEFAULT ''`;
  - `recipient_count integer NOT NULL DEFAULT 1`;
  - `auth_results jsonb NOT NULL DEFAULT '{}'::jsonb`.
- Indexes: `(tenant_id, event_at DESC)`, `(tenant_id, sender, event_at DESC)`, `(tenant_id, recipient, event_at DESC)`, `(tenant_id, message_id)`, `(tenant_id, queue_id)`, `(tenant_id, trace_id)`.
- Backfill `tenant_id` by joining the sender/recipient domain to `mail_domains`; leave unmatched host events with NULL and exclude them from tenant APIs.
- New `mail_trace_queries`:
  - `id`, `tenant_id`, `owner_user_id`, `name`, `visibility` (`private`/`shared`), `query jsonb`, `created_at`, `last_run_at`.
- New `mail_report_runs` and `mail_report_schedules` for section 11; trace uses the same artifact store.

### 9.2 Ingestion

Extend the existing `logIngestor` rather than creating a second mail log reader:

- Parse `message-id`, client IP, queue ID, relay, DSN status, connector name, rule IDs and auth results.
- Resolve `tenant_id` from the sender and recipient domains; if both resolve to different tenants, use the recipient tenant for inbound and sender tenant for outbound, and store both in metadata.
- Enrich the raw message only under the existing privacy rules; never expose another tenant's raw message.
- Retention: tenant setting default 10 days for summary; 90 days only after an explicit retention license/decision. Trace UI must show the effective retention.

### 9.3 UI

**Message trace page**

- Tabs: Default queries, Custom queries, Autosaved queries, Downloadable reports.
- Default queries seeded per tenant:
  - Messages sent from my primary domain in the last day.
  - Messages received by my primary domain in the last day.
  - Messages pending delivery to users in my organization.
  - All quarantined messages for the last 7 days.
  - All failed messages for the last 7 days.
- `Start a trace` opens the right-side New message trace panel:
  - Senders (all or chips), Recipients (all or chips).
  - Time range: slider presets + timezone + start/end.
  - Detailed options: subject condition, delivery status, message ID, message trace ID, direction, client IP.
  - Report type: Summary (instant), Enhanced summary (download only), Extended (download only) — mark Enhanced/Extended as "not available in this release" with reason until implemented.
  - Search, Save query, reset.
- Results table: time, sender, recipient, subject, direction, status, size, queue/trace ID.
- Detail sheet: timeline (received → rules → queued → delivered/deferred/bounced), headers, auth results, connector, matched rules, raw event lines, download message trace.
- Export CSV/JSON; never export another tenant's rows.
- Save query dialog with private/shared visibility; shared queries require `mailflow.manage`.

### 9.4 API

```
GET  /api/admin/mail-flow/trace?preset=&sender=&recipient=&subject=&status=&direction=&messageId=&traceId=&from=&to=&page=&limit=
GET  /api/admin/mail-flow/trace/{id}
GET  /api/admin/mail-flow/trace/export.csv?...
POST /api/admin/mail-flow/queries
GET  /api/admin/mail-flow/queries?scope=default|custom|autosaved|downloadable
PATCH /api/admin/mail-flow/queries/{id}
DELETE /api/admin/mail-flow/queries/{id}
POST /api/admin/mail-flow/queries/{id}/run
```

### 9.5 Acceptance tests

- Tenant A cannot see tenant B events, even when addresses overlap in a shared domain.
- Default queries return the documented status/direction/time windows.
- All filters compose correctly; SQL injection is impossible through allowlisted filters.
- Message detail timeline is ordered and matches the queue ID.
- Export respects filters and permissions; large exports stream and are audit-logged.
- Retention setting removes expired events and the UI shows the effective date.

## 10. Transport rules

### 10.1 Product model

Tenant-wide mail flow rules with conditions, exceptions, actions and priority, evaluated in order.

Start with a **rule engine decision gate**:

| Option | Strength | Weakness | Recommendation |
|---|---|---|---|
| Postfix `header_checks`/`body_checks`/`access` | Native, no new daemon | No Boolean multi-condition rules, weak redirect/modify semantics | Only for simple generated rules; not the primary engine |
| Rspamd Lua/rules | Already content-aware, good for reject/header/score | Redirect/add-recipient/disclaimer semantics are awkward | Use for content conditions where appropriate |
| Postfix milter in Go (`a8m-flowd`) | Full message context, ordered rules, add recipients, modify headers/body, reject/hold | New daemon and milter protocol complexity | Recommended for full Exchange-like rule fidelity |

**Plan:** build an ADR in Phase 6. If the milter is approved, implement `a8m-flowd` in the community tree, registered in Postfix `smtpd_milters` before Rspamd; rule evaluation is shared with the Control policy daemon for envelope-only rules. Until then, support envelope and simple header/body rules through the policy daemon + Rspamd, and mark unsupported combinations explicitly.

### 10.2 Data model

Migration `0113_mail_flow_rules.sql`:

- `mail_flow_rules`:
  - `id text PK`, `tenant_id`, `name`, `rule_type` (`transport`), `enabled`, `priority int`, `stop_processing bool`;
  - `conditions jsonb`, `exceptions jsonb`, `actions jsonb`;
  - `validation_state` (`valid`,`warning`,`unsupported`), `unsupported_reason`;
  - `size_bytes`, `last_executed_at`, `last_execution_status`, `created_by`, `updated_by`, timestamps;
  - unique `(tenant_id, name)`, index `(tenant_id, priority)`.
- `mail_flow_rule_runs`:
  - `id`, `tenant_id`, `rule_id`, `message_id`, `queue_id`, `action`, `result`, `duration_ms`, `created_at`; partitioned/pruned by retention.
- `mail_flow_rule_dry_runs` for dry-run previews.

Rule JSON uses a strict allowlisted schema:

- Conditions: sender, recipient, subject/body, attachment, any recipient, message, sender/recipient pair, message properties, message headers, apply to all.
- Exceptions: same set, including "except when sender is a member of group".
- Actions: forward for approval, redirect, block, add recipients, disclaimer, modify properties, modify security, prepend subject, incident report, notify recipient.
- Unsupported actions (rights protection/OME) return a validation error with a reason; never silently ignore.

### 10.3 UI

- Rules list table: status, name, priority, stop processing, size, last execution, configuration support, unsupported reason.
- Toolbar: Add a rule, Edit, Duplicate, Refresh, Move up, Move down, search, filter.
- Add menu with rule templates (disclaimer, filter by size, modify messages, restrict sender/recipient, moderator, save copy).
- Wizard:
  1. Set rule conditions — name, Apply this rule if, Do the following, Except if; one row per condition with `+` to add, `x` to remove.
  2. Set rule settings — enable, priority, stop processing, audit/severity, activate date range.
  3. Review and finish — every section with Edit, validation warnings.
- Detail sheet: summary, conditions/actions, execution stats, recent matches, audit history, enable/disable, duplicate.
- Rule conflicts: surface order and stop-processing clearly.

### 10.4 API

```
GET    /api/admin/mail-flow/rules?q=&status=&page=&limit=
POST   /api/admin/mail-flow/rules
GET    /api/admin/mail-flow/rules/{id}
PATCH  /api/admin/mail-flow/rules/{id}
DELETE /api/admin/mail-flow/rules/{id}
POST   /api/admin/mail-flow/rules/{id}/duplicate
POST   /api/admin/mail-flow/rules/{id}/move
POST   /api/admin/mail-flow/rules/{id}/dry-run
POST   /api/admin/mail-flow/rules/validate
GET    /api/admin/mail-flow/rules/{id}/runs
```

### 10.5 Acceptance tests

- Rule priority and stop-processing are deterministic across multiple rules.
- Each condition/action/exception round-trips and produces the expected Postfix/milter output.
- Unsupported rule combination is rejected with `unsupported_reason`, not deployed.
- Dry-run shows matching messages without modifying mail.
- Rule changes are audited and take effect within one reload cycle.
- Redirect/forward cannot create mail loops; loop detection is tested.
- Disabling a rule removes it from the active engine immediately.

## 11. Connectors

### 11.1 Product model

- **Outbound connector:** route mail for selected recipient domains through a smart host, with optional SMTP AUTH, TLS policy, certificate validation and source IP/domain restrictions.
- **Inbound connector:** allow a partner organization's IPs/domains to relay to internal recipients, with TLS and domain validation.

Out of scope for this program: Exchange hybrid, cross-tenant mail flow, and arbitrary third-party connector types. State that in the UI.

### 11.2 Data model

Migration `0114_mail_connectors.sql`:

- `mail_connectors`:
  - `id`, `tenant_id`, `direction` (`inbound`,`outbound`), `name`, `use_case`, `enabled`, `priority`;
  - `source_type`/`target_type` (`office365`,`partner`,`on_prem`,`alt8mail`,`smart_host`);
  - `domains text[]`, `allowed_ips inet[]`;
  - `smart_host`, `port`, `tls_mode` (`opportunistic`,`required`,`required_with_cert`), `auth_type` (`none`,`basic`), `username`, `secret_sealed`, `certificate_pem`;
  - `validation_state`, `last_tested_at`, `last_error`, `created_by`, timestamps;
  - unique `(tenant_id, name)`.
- Generated Postfix state is derived, never hand-edited. Store the rendered maps in `control` and reload only on validated changes.

### 11.3 UI

- Connectors list: name, direction, use case, domains, TLS, status, last validated.
- Add connector wizard:
  1. New connector — connection from/to matrix.
  2. Name — unique name.
  3. Use of connector — route to partner/on-prem/smart host.
  4. Routing — domains, smart host, port, priority.
  5. Security restrictions — TLS, certificate, auth, IP allowlist.
  6. Validation email — send test to an address; show validation result.
  7. Review connector.
- Detail sheet: direction diagram, domains, security, test button, recent deliveries, audit.
- Enable/disable is immediate; deleting a connector requires confirmation and shows affected domains.

### 11.4 API

```
GET    /api/admin/mail-flow/connectors
POST   /api/admin/mail-flow/connectors
GET    /api/admin/mail-flow/connectors/{id}
PATCH  /api/admin/mail-flow/connectors/{id}
DELETE /api/admin/mail-flow/connectors/{id}
POST   /api/admin/mail-flow/connectors/{id}/test
POST   /api/admin/mail-flow/connectors/{id}/validate
```

### 11.5 Acceptance tests

- Outbound connector routes only the configured recipient domains; all other mail follows the default route.
- SMTP AUTH secret is sealed and never returned.
- TLS `required` fails closed; `opportunistic` logs a warning.
- Inbound connector permits only allowlisted IPs/domains and rejects spoofed `MAIL FROM` outside the partner domains.
- Validation email reports success/failure with the actual SMTP response.
- Disabling a connector restores default routing without losing mail.

## 12. Mail reports

### 12.1 Product model

A report catalog with clear descriptions, filters, run history and downloads. Reports are read-only and tenant-scoped.

Initial Alt8Mail catalog (adapt Exchange's list, omit unsupported Exchange-only reports):

| Report | Data source | Phase |
|---|---|---|
| Auto-forwarded messages | `mail_events` + forwarding config | 1 |
| Inbound messages | `mail_events` | 1 |
| Outbound messages | `mail_events` | 1 |
| Non-delivery / NDR details | `mail_events` status/detail | 1 |
| Queued and deferred messages | `mail_events` + Postfix queue snapshot | 1 |
| SMTP AUTH clients | `outbound_attempts` | 1 |
| Domain authentication summary | `dmarc_reports`, `dmarc_records`, domain checks | 1 |
| Top senders and recipients | `mail_events` | 1 |
| Mailbox receiving limits | mailboxes + `mail_events` | 2 |
| Transport rule matches | `mail_flow_rule_runs` | 2 |
| Connector/TLS delivery | `mail_events` + connector | 2 |
| Migration summary | migration batches/items | 2 |
| Dynamic group membership | dynamic group runs | 2 |
| High-volume senders | `mail_events` | 2 |
| External recipient limits | `outbound_attempts` | 2 |
| Admin change audit | `audit_log` | 2 |
| Reply-all storm protection | `mail_events` recipient counts | 2 |

Report UI: list with name and description, search/filter by category, run side panel with filters, run history, download CSV/JSON, optional schedule (later phase).

### 12.2 Data model

Migration `0115_mail_reports.sql`:

- `mail_report_runs`: id, tenant_id, report_key, filters jsonb, format, status (`queued`,`running`,`completed`,`failed`,`expired`), row_count, artifact_path, artifact_bytes, requested_by, created_at, completed_at, expires_at, error.
- `mail_report_schedules`: id, tenant_id, report_key, filters jsonb, cadence, recipients text[], enabled, next_run_at, last_run_at, created_by.
- Artifacts live under `/var/lib/a8m/reports/<tenant>/<run-id>.csv` with 0700/0600 permissions; retention default 30 days; cleanup worker.

### 12.3 API

```
GET  /api/admin/reports
POST /api/admin/reports/{key}/run
GET  /api/admin/reports/runs?report=&status=&page=&limit=
GET  /api/admin/reports/runs/{id}
GET  /api/admin/reports/runs/{id}/download
POST /api/admin/reports/schedules
GET  /api/admin/reports/schedules
PATCH /api/admin/reports/schedules/{id}
DELETE /api/admin/reports/schedules/{id}
```

### 12.4 Acceptance tests

- Every report runs with empty data and returns a valid header-only CSV.
- Filters are applied and reported in the artifact metadata.
- Tenant isolation holds for reports built from `control.mail_events`.
- Large reports stream to disk and do not load all rows into memory.
- Artifact download is permission-checked and audit-logged.
- Expired artifacts are removed by the cleanup worker.

## 13. Migration 2.0

### 13.1 Architectural decision

The migration engine currently lives in the private enterprise module (`mail_import*.go`, ~2,700 LOC). To build it as a community capability:

1. Extract the reusable engine into the public tree: `backend/internal/migration` (fetchers, credential handling, job worker, fidelity reports).
2. Move the HTTP handlers into `backend/internal/httpapi/admin_migration.go` and register them from the core admin server.
3. Remove the `FeatureMigration` gate from the core routes for this program; reserve the feature key and UI descriptor for a later edition decision.
4. Keep the enterprise module free of migration registration; the enterprise build simply uses the same core implementation.
5. Preserve compatibility with existing `mail_import_jobs/items/events` rows and the old `/admin/api/mail-import/*` endpoints during the transition.

This is a prerequisite; do not build a second migration engine in the admin console.

### 13.2 Data model

Migration `0116_migration_batches.sql`:

- New `migration_endpoints`:
  - id, tenant_id, name, type (`imap`,`pop3`,`gmail`,`graph`,`alt8mail`), host, port, security, auth_type, username, secret_sealed, max_concurrent, max_incremental, settings jsonb, validation_state, last_tested_at, last_error, created_by, timestamps.
- Extend `mail_import_jobs` into a batch:
  - `batch_name`, `endpoint_id`, `migration_path` (`to_alt8mail`,`from_alt8mail`), `migration_type`, `configuration jsonb`, `schedule_mode` (`manual`,`auto`,`after_time`), `scheduled_start_at`, `scheduled_end_at`, `timezone`, `report_recipients text[]`, `end_mode` (`manual`,`auto`,`after_time`), `started_by`, `completed_by`.
  - Keep existing `host/port/security/protocol` for legacy jobs; new batches derive them from the endpoint.
- Extend `mail_import_items` with `folder_filter jsonb`, `date_from`, `date_to`, `incremental_state jsonb` (or keep in `cursor`).
- New `migration_batch_events` can reuse `mail_import_events`; add `batch_id` alias or keep `job_id` and treat jobs as batches.
- New `migration_endpoint_tests` for validation history.

### 13.3 Product model

Supported paths/types in this program:

| Path/type | Support |
|---|---|
| Migration to Alt8Mail | IMAP, POP3, Gmail API, Microsoft 365 Graph |
| Migration from Alt8Mail | IMAP export/import to another IMAP target (later) |
| Alt8Mail-to-Alt8Mail | Same implementation as IMAP; add endpoint preset |
| Exchange remote move / cutover / cross-tenant | Deferred; requires Exchange hybrid/EWS and cross-tenant APIs. Show as unavailable with an explanation. |

Batch wizard:

1. **Migration path** — name + path (to Alt8Mail; from Alt8Mail later).
2. **Migration type** — IMAP, POP3, Gmail, Microsoft 365, Alt8Mail. Show prerequisites and capability comparison.
3. **Prerequisite** — checklist with links: create users, accepted domain, server name, migration CSV. Readiness is checked, not just displayed.
4. **Migration endpoint** — select existing endpoint or create new; endpoint account settings (max concurrent migrations, max concurrent incremental syncs); connection settings (server, auth, encryption, port, accept untrusted certs, skip verification only with warning).
5. **Add users** — manual rows and/or CSV upload with headers `email,password,notify_email` (OAuth token accepted for Gmail/Graph); template download; unknown-columns toggle; preview with row errors; mapping to existing/new users; quota and role.
6. **Configuration** — include/exclude folders, date range, message size cap, incremental sync, conflict policy, notification recipients.
7. **Schedule** — start: manually later / automatically / after date-time; end: manually / automatically / after date-time; timezone; report recipients.
8. **Review and create** — batch summary, estimated mailboxes, warnings, create.

Batch dashboard:

- Tabs: Active, Scheduled, Completed, Failed, All.
- Columns: name, type, endpoint, status, progress, mailboxes, messages, started, scheduled, duration.
- Row detail sheet: per-mailbox table, progress, errors, activity log, report, start/pause/cancel, retry failed.
- Endpoint library page: list, create/edit/test, concurrency, last validation, dependent batches warning before delete.

### 13.4 Engine behavior

- Endpoint-level concurrency caps; batch-level fairness; no one batch starves others.
- Manual start later; automatic start at creation; start after a timestamp.
- End modes as above; manual completion allowed only after all active items reach terminal state.
- Incremental sync with cursor persistence; idempotent message insertion; duplicate detection by Message-ID + folder.
- Folder include/exclude and date filters; skip oversized messages with an event.
- Credential validation before any batch starts; auth failures are item-level and do not fail the batch.
- Cancellation stops after current item; no data loss; resume uses cursors.
- Fidelity report per item and batch: messages copied, skipped, failed, flags, attachments, calendar/contact counts where supported.
- Every state transition writes an event and an audit row.

### 13.5 API

```
GET    /api/admin/migration/endpoints
POST   /api/admin/migration/endpoints
GET    /api/admin/migration/endpoints/{id}
PATCH  /api/admin/migration/endpoints/{id}
DELETE /api/admin/migration/endpoints/{id}
POST   /api/admin/migration/endpoints/{id}/test

GET    /api/admin/migration/batches
POST   /api/admin/migration/batches
GET    /api/admin/migration/batches/{id}
PATCH  /api/admin/migration/batches/{id}
POST   /api/admin/migration/batches/{id}/start
POST   /api/admin/migration/batches/{id}/cancel
POST   /api/admin/migration/batches/{id}/retry-failed
GET    /api/admin/migration/batches/{id}/report
POST   /api/admin/migration/batches/validate-csv
GET    /api/admin/migration/batches/export.csv
```

Keep the legacy endpoints as aliases until the old UI is removed.

### 13.6 Acceptance tests

- Manual and CSV inputs produce the same normalized items; duplicate source emails are rejected with row-level errors.
- CSV unknown columns are rejected unless the toggle is enabled; template round-trips.
- Endpoint concurrency is enforced under parallel batches.
- Scheduled start/end fire in the selected timezone; DST boundaries are tested.
- Cancel/resume preserves cursors and does not duplicate messages.
- Auth failure on one mailbox does not fail the batch.
- Credentials are sealed, never in logs or API responses.
- Fidelity report counts match destination mailbox state.
- Legacy `mail-import` jobs remain readable and resumable.

## 14. Security, privacy and audit

- Tenant isolation is tested at the SQL layer for every new table; no cross-tenant queries.
- Message trace raw content is redacted and access-limited; raw messages are never exposed to a tenant that did not own the envelope.
- Connector and migration secrets use the existing sealed-secret path; key rotation uses the existing tenant key lifecycle.
- Rule actions that can redirect, block or add recipients are `mailflow.manage` (critical). Show a warning before enabling.
- CSV uploads are treated as untrusted; enforce size, row count, encoding and formula-injection escaping on export.
- Export/download endpoints use short-lived, permission-checked artifacts; never public URLs.
- Audit events: `admin.group_*`, `admin.resource_*`, `admin.mailflow_rule_*`, `admin.connector_*`, `admin.trace_export`, `admin.report_run`, `admin.migration_*`.
- Rate limits: trace queries, exports, rule dry-runs and migration endpoints.
- Retention: trace 10/90 days, report artifacts 30 days, rule runs 30 days, migration events 90 days; all tenant-configurable within host limits.

## 15. Edition strategy: community first, decide later

No new feature gates during this program. All new tables, APIs and admin UI ship in the community tree. Reserve feature keys and UI descriptors so a later decision does not require a schema rewrite:

| Capability | Recommended later split | Rationale |
|---|---|---|
| Groups: distribution/security/shared | Community | Directory basics; already core. |
| Groups: dynamic, moderation, nested groups, aliases | Community basic; Enterprise advanced | Keep basic collaboration free; advanced governance can be paid. |
| Resources: rooms/equipment | Community | Calendar value; no mail infrastructure cost. |
| Resources: utilization/scheduled reports | Enterprise convenience | Reporting depth. |
| Message trace: 7/10-day summary | Community | Operational necessity. |
| Message trace: 90-day, enhanced/export, saved shared queries | Enterprise | Storage and compliance value. |
| Rules: 5–10 simple rules | Community | Basic mail flow control. |
| Rules: unlimited, content/moderation/approval | Enterprise | Advanced operations. |
| Connectors | Enterprise | Infrastructure routing and support burden. |
| Mail reports: core 8 | Community | Operational visibility. |
| Mail reports: full catalog, schedules, 90-day | Enterprise | Reporting and retention. |
| Migration: IMAP/POP/manual+CSV | Community | Onboarding necessity. |
| Migration: scheduled batches, endpoints, Google/Graph, cross-tenant | Enterprise | Scale and support. |

These are recommendations for the later decision, **not gates to implement now**. Add feature keys to the licensing catalog only after the product decision, and enforce server-side then.

## 16. Delivery plan

### Phase 0 — Foundations (S/M)

- Migrations 0110–0116 skeletons, rollback files, tenant indexes.
- New permission keys and role UI wiring.
- Shared wizard, data table, filter bar, detail sheet, CSV import, schedule picker.
- Trace tenant scoping/backfill; audit helper; report artifact storage.
- Feature-flag constants (disabled gates only; no behavior change).
- Test harness for admin e2e, Postgres integration and a11y.

**Exit:** components available, migrations pass upgrade/rollback, no user-visible feature changes.

### Phase 1 — Groups 2.0 (L)

- Schema, API, wizard, table, detail sheet, aliases, owners, nested groups, settings.
- Dynamic group preview/evaluation (basic attributes).
- Moderation queue (if the delivery engine is ready).
- Postfix view and policy updates; delivery tests.
- Export, bulk archive, audit.

**Exit:** all group creation/editing uses the wizard; existing groups work; delivery matrix green.

### Phase 2 — Migration 2.0 (XL)

- Extract engine to public tree; preserve legacy endpoints.
- Endpoints, batch model, CSV/manual input, configuration, schedule.
- Batch dashboard, detail, reports, cancel/retry.
- Concurrency and recovery tests.

**Exit:** a user can migrate IMAP/POP manually or by CSV, immediately or scheduled, with a resumable report.

### Phase 3 — Resources (M)

- Tenant-managed room/equipment resources, wizard, booking policy, delegates, utilization.
- Calendar picker integration and approval tests.

**Exit:** admin can create both resource types and users can book them.

### Phase 4 — Message trace (M/L)

- Trace schema/ingestion enrichment; default/custom/autosaved queries; detail timeline; export.
- Tenant isolation, retention, performance tests.

**Exit:** operators can answer "what happened to this message?" in under a minute.

### Phase 5 — Mail reports (M)

- Report catalog + runner + artifacts + run history; first 8 reports.
- Add migration, rules, connector reports as those land.

**Exit:** all first-wave reports run with filters and download.

### Phase 6 — Transport rules (L/XL)

- Engine ADR and decision.
- Rule schema/API/wizard/list/detail, validation, dry-run, execution telemetry.
- Postfix/milter/Rspamd integration; priority/stop-processing tests.

**Exit:** rules are ordered, validated, audited and observable.

### Phase 7 — Connectors (L)

- Connector schema/API/wizard/validation.
- Outbound smart-host routing and inbound IP/domain controls.
- Test/validation mail, failure handling, certificate policy.

**Exit:** a partner or smart host can be configured and tested without editing Postfix.

### Phase 8 — Hardening and split decision (M)

- Accessibility, RTL, i18n, performance, audit completeness.
- Cross-feature e2e; docs and operator runbooks.
- Product decision on community vs enterprise; add gates only now if approved.

**Exit:** release candidate with all features community-enabled; licensing decision documented separately.

## 17. Testing and review focus

| Layer | Required tests |
|---|---|
| Go unit | validators, condition/action schemas, schedule calculation, CSV normalization, permission checks |
| PostgreSQL integration | migrations up/down, tenant isolation, group expansion, trace filters, report queries |
| Mail integration | Postfix policy/milter decisions, group delivery, moderation, connector routing, bounce/queue status |
| Admin e2e | every wizard path, review/Edit, dirty guard, bulk actions, empty/error states, keyboard-only |
| Migration | manual/CSV parity, concurrency, cancel/resume, auth failure isolation, fidelity |
| Accessibility | axe audit, keyboard traversal, focus trap, screen-reader labels, contrast in both themes |
| i18n/RTL | new strings, plural/long labels, RTL layout, date/time formats |
| Performance | 10k groups, 100k trace events, 500-mailbox batch, 1M report rows streaming |

**Release-blocking scenarios**

1. A tenant administrator can see another tenant's trace event or migration batch.
2. A nested group loop delivers duplicate mail or hangs Postfix.
3. A rule with an unsupported action is deployed and silently ignored.
4. A connector with TLS required falls back to plaintext.
5. A scheduled migration starts in the wrong timezone or duplicates messages after resume.
6. A report/export exposes another tenant's rows or a sealed credential.
7. A group role mapping grants an unintended admin role.

## 18. Open decisions for the owner

1. **Rules engine:** approve a new Go milter (`a8m-flowd`) for full rule fidelity, or constrain v1 to Postfix/Rspamd-compatible rules. Recommendation: milter.
2. **Workspace groups:** defer Exchange "Microsoft 365 group" parity until team inbox, shared calendar and file permissions share one model. Recommendation: defer, ship distribution/security/dynamic first.
3. **Migration extraction:** approve moving the enterprise migration engine into the community tree. Recommendation: yes; it is required by "community first".
4. **Resources:** keep them as calendar identities (no SMTP mailbox) or add mailbox semantics. Recommendation: calendar identities first.
5. **Message trace retention:** 10-day community default vs 90-day. Recommendation: 10 days now, 90 with a later enterprise decision.
6. **Connector scope:** partner/smart-host only; no Exchange hybrid/cross-tenant. Recommendation: confirm.

## 19. Recommended first implementation slice

Start with **Phase 0 + Phase 1 (Groups 2.0)**, because Groups is the most visible daily admin surface, existing data is small, and it exercises the shared wizard/table/detail components that every later feature needs. Then extract migration as Phase 2, since it is already implemented but locked in the private module and is the largest onboarding blocker.

Do not start Rules or Connectors until the engine ADR (Phase 6) is approved; do not start Message Trace until the `control.mail_events` tenant backfill is designed and tested.
