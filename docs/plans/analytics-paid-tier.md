# Alt8Mail Lens — Paid Analytics Tier

**Status:** Approved. Phases 0–5 are implemented: event foundation, five Lens surfaces, paid gating with sub-keys, signed evidence packs, benchmark suppression, scheduled digests, CSV/JSON export and scoped API keys. Phase 5.1 (Parquet and destination warehouse sync) remains deferred per §9 until a design partner validates the schema.

**Verification (2026-12-02):** `go build`, `go vet`, the full Go test suite, the disposable-Postgres Lens integration suite and the enterprise module build pass. The only failing Go tests are the three pre-existing Windows symlink-privilege tests in `internal/officeagent`. Playwright checks pass at 1440 px and 390 px, light/dark, German and Arabic RTL, with zero horizontal overflow; community, licensed-without-key, unseated and per-sub-key lock states render the structured teaser. Lens phrases are translated in all 33 console catalogs and the console phrase gate is clean.

**Deployment (2026-12-03):** Enterprise `3.13.2` deployed to staging `172.17.10.71` at `/opt/a8m/releases/3.13.2-enterprise-20261203`; migrations `0128` and `0129` applied to `a8m`; all five services report `3.13.2` and are active. The installed license is valid for 250 seats and carries all 41 catalog keys. Backfill completed with 14,713 events. The signed bundle `ca1772788c08a17ca9334f71c468d70a26b574655463a0913ad2d3d2a2771679` is published to the live licensing portal, which now reports `3.13.2` and the 41-key catalog on `https://licensing.a8m.altgence.net`.
**Date:** 2026-12-02
**Scope:** Replace the static Usage analytics page shown in `Screenshot 2026-12-02 182615.png` with a cross-cutting paid analytics product for security, deliverability, cost, compliance and reporting.
**File name:** `docs/plans/analytics-paid-tier.md` (requested). Product name recommendation below.

**Name recommendation:** do not ship “Analytic Insight”. “Analytic” is an adjective and the singular reads like a label from an internal tool. Recommended product name: **Alt8Mail Lens**. It describes the actual promise — zoom into one event, then pull back to a cross-domain story — and it does not collide with an existing product area. Alternatives, in order: **Alt8Mail Signal** (action-oriented, slightly crowded), **Alt8Mail Brief** (executive reports, narrower), **Alt8Mail Compass** (cost/capacity only, too narrow). Navigation label: **Analytics** with the product name “Alt8Mail Lens” in the page header and license/upgrade copy.

---

## 1. Goal

Give each buyer one place to turn Alt8Mail’s existing mail, security, admin, AI, add-on, storage, auth and host events into a decision and a drill-through action, while keeping the Community Edition useful as a bounded 30-day teaser and making the full 13-month, correlated, benchmarked and signed product a licensed capability.

---

## 2. Product framing

### 2.1 The four buyers

| Buyer | Decision they cannot make today | Lens surface that answers it | Proof they need |
|---|---|---|---|
| **CFO** | “Are we paying for the right edition and the right number of seats, and will storage/AI cost exceed the plan before renewal?” | Cost & capacity: cost per mailbox, cost per domain/org unit, storage forecast, AI spend by feature, budget burn/forecast, quota-near users | A forecast with an error band, a source line for every number, and a 13-month trend. |
| **CISO** | “Are we detecting and containing threats faster than last month, and did the latest admin or configuration change make us less safe?” | Security: funnel, threat ratio, time-to-detect, time-to-contain, sender trust drift, top targeted, DLP efficacy, admin anomaly, blocklist trend, SIEM/webhook health | A funnel that reconciles to raw events, p50/p95 times, and a change-correlation story with confidence labels. |
| **IT ops** | “Which queue, domain, auth record, worker, add-on or outbound cap is degrading service, and what change preceded it?” | Deliverability & health: scorecard, queue depth/age, auth health, blocklist hits, sync/worker saturation, resource headroom, add-on health, outbound cap hits, change correlation | A red/yellow/green status that drills into the exact message trace, queue, job or endpoint. |
| **Legal / compliance** | “Can we prove retention, hold, eDiscovery and offboarding were applied, and can we hand an auditor a signed evidence pack?” | Compliance: retention coverage, legal-hold coverage, eDiscovery throughput, offboarding completeness, admin change log, signed evidence pack | A coverage percentage with exclusions, a hash/signature, and a downloadable pack with a manifest. |

### 2.2 Free vs paid capability matrix

The Community Edition must show the problem, not the answer. It uses the tenant’s own last 30 days and a single selected domain; it does not include cross-domain correlation, benchmarks, long history, exports or signed packs.

| Capability | Community teaser | Business/Enterprise Lens |
|---|---|---|
| Time window | 30 days, fixed | 24h / 7d / 30d / 90d / 13 months, custom |
| Scope | One selected domain, own tenant | Tenant, all domains, org unit, mailbox, sender domain, queue, endpoint |
| KPI strip | 8 headline tiles, no trend | 8–14 KPIs with sparkline, target and variance |
| Security funnel | First stage + blurred rest | Full 7-stage funnel with conversion and p50/p95 |
| Threat anomalies | One locked example | Ranked anomalies with severity and drill-through |
| Deliverability | Domain scorecard preview | Full scorecard, queue age, auth health, cap hits |
| Change correlation | Locked | ±60 min join with confidence labels |
| Cost & capacity | Storage used and AI spend only | Cost per mailbox/domain/OU, forecasts, quota-near users |
| Compliance | Coverage summary only | Coverage with exclusions, evidence-pack generation |
| Benchmarks | Locked | k-anonymised cohort percentile, opt-in |
| Reports | Locked | Scheduled signed digests (PDF/CSV/JSON) |
| Export | Locked | CSV, async JSON bundle, warehouse sync |
| API | None | Scoped read API with audit and rate limits |
| Retention | 7 days raw, 30 days rollups | 90 days raw, 13 months hourly/daily rollups |

### 2.3 Packaging and price anchors

These are packaging decisions, not implementation details. The exact list price is a §9 decision.

| Package | Buyer | Anchor | Included |
|---|---|---|---|
| **Security Analytics** | CISO | +18–25% of the Business seat price, or roughly $1.50–$2.50 per mailbox/month | Security funnel, anomalies, sender intelligence, DLP efficacy, SIEM health, 13-month security rollups |
| **Cost & Capacity** | CFO | +$0.75–$1.50 per mailbox/month | Cost allocation, storage forecast, AI spend/saved-time estimate, budget burn, quota-near users |
| **Compliance Evidence** | Legal/compliance | $3–$5 per mailbox/month, or a per-audit-cycle evidence-pack fee | Retention/hold coverage, eDiscovery throughput, offboarding completeness, signed packs, change log |
| **Lens Enterprise uplift** | All four | 20–30% uplift over Business for the complete suite | All slices, benchmarks, forecast-accuracy reporting, warehouse/API, executive role views, 13-month retention |
| **Community** | — | Free | 30-day single-domain teaser, 8 KPIs, one funnel stage, upgrade path |

Packaging rule: the product must be sellable as one complete tier and as the three vertical packs. Do not gate individual metrics inside a pack; gate whole slices and retention/export capabilities.

### 2.4 What the screenshot tells us

The current page is a static inventory: eight counters, one outbound chart, no time window, no comparison, no source line, no drill-through and no relationship between mail, security, cost and compliance. It answers “how many?” and stops. Lens must answer “why, compared with what, what changed, and what do I do next?”

The current data is also mostly current-state (`users`, `files`, `tasks`, `calendar_events`, `mail_messages`) rather than event history. That is why Phase 0 is an event/rollup foundation, not a UI rewrite.

---

## 3. Data foundation

### 3.1 Existing sources to reuse

No new collectors are allowed unless a source does not exist. The following already emit or persist the raw material:

| Existing source | Path / table | What it gives Lens | Gap to close |
|---|---|---|---|
| Postfix/Dovecot mail log ingestion | `internal/control/logs.go`, `control.mail_events` | queue id, sender/recipient, domain, direction, status, delay, size, auth results, rule ids, trace id, tenant id | Normalise to `mail.*`; do not reparse mail.log in a second collector. |
| Outbound ledger | `public.outbound_events` | per-user send counts and from address | Add message/domain/feature attributes where the send path already has them. |
| Admin audit | `public.admin_audit_log` via `recordAdminAudit` | actor, action, target, IP, UA, metadata, tenant | Emit as `admin.*`; add `correlation_id` to metadata for control changes. |
| User audit | `public.audit_log` via `audit` | user actions, DLP blocks, mailbox actions | Emit as `admin.user_action` or `mail.user_action`. |
| Security reports | `public.security_reports`, `security_reports.go` | report reason, sender, domain, URL hosts, review status | Emit create/review events; preserve report id. |
| Blocklist | `public.security_block_events`, `internal/control/policy.go` | blocked sender and recipient domain | Emit add/remove events with scope and reviewer. |
| AI usage | `public.ai_usage_events`, `internal/httpapi/ai_usage.go` | tenant, user, provider, model, feature, tokens, latency, status | Emit `ai.request`; add cost micros and saved-time coefficient version. |
| AI governance | enterprise `tenant_ai_governance_events` | allowed/blocked, policy reason, prompt version | Emit `ai.blocked`/`ai.governance` events without prompt content. |
| Add-ons | `public.addon_events`, add-on request handlers | addon id, event type, status, error, latency | Emit `addon.*`; no payload fields outside the allowlist. |
| Storage / quota | `public.mailboxes`, `users.used_bytes`, storage policy tables, Control storage samples | used/quota, disk headroom, alerts | Emit gauge samples hourly; do not scan every mailbox on each page load. |
| Auth | session/login handlers, `sessions`, `admin_sessions`, `security_reports` | success/failure, MFA, SSO, revocation | Emit `auth.*` with hashed subject, no password fields. |
| SIEM / webhooks | `public.tenant_siem_deliveries`, `public.webhook_deliveries` | status, attempts, last error, delivery lag | Emit `ops.delivery` events and summarise into S10/O7. |
| System Control | `internal/control` deploy/update/cert/service/backup paths, `control.*` tables | deploy, cert reload, restart, config change, backup/restore | Generate and propagate `correlation_id`; emit `host.*`. |
| Reports | `public.mail_report_runs`, `mail_report_schedules` | report type, run status, recipients | Emit `report.*` for scheduled digests and evidence packs. |

### 3.2 Canonical `analytics_events` schema

One append-only event table. Monthly range partitions. The primary key includes the partition key because PostgreSQL requires it on a partitioned table.

```sql
CREATE TABLE public.analytics_events (
  occurred_at       timestamptz      NOT NULL,
  id                bigint           GENERATED ALWAYS AS IDENTITY,
  tenant_id         uuid             NULL,
  event_class       text             NOT NULL,
  event_type        text             NOT NULL,
  source_system     text             NOT NULL,
  source_id         text             NULL,
  correlation_id    uuid             NULL,
  correlation_source text            NULL,
  severity          text             NOT NULL,
  outcome           text             NOT NULL,
  actor_kind        text             NOT NULL,
  actor_id          text             NULL,
  actor_email_hash  text             NULL,
  subject_kind      text             NULL,
  subject_id        text             NULL,
  domain            citext           NULL,
  mailbox           citext           NULL,
  message_id        text             NULL,
  queue_id          text             NULL,
  ip                inet             NULL,
  user_agent        text             NULL,
  feature_key       text             NULL,
  plan_key          text             NULL,
  unit              text             NULL,
  value_num         double precision NULL,
  value_int         bigint           NULL,
  cost_micros       bigint           NULL,
  duration_ms       integer          NULL,
  bytes             bigint           NULL,
  sample_rate       numeric(5,4)     NOT NULL DEFAULT 1.0000,
  attributes        jsonb            NOT NULL DEFAULT '{}'::jsonb,
  schema_version    smallint         NOT NULL DEFAULT 1,
  ingested_at       timestamptz      NOT NULL DEFAULT now(),
  PRIMARY KEY (occurred_at, id)
) PARTITION BY RANGE (occurred_at);
```

Constraints and indexes:

```sql
ALTER TABLE public.analytics_events
  ADD CONSTRAINT analytics_events_class_check CHECK (event_class IN (
    'mail','security','admin','ai','addon','storage','auth','host','ops','report'
  )),
  ADD CONSTRAINT analytics_events_severity_check CHECK (severity IN (
    'info','low','medium','high','critical'
  )),
  ADD CONSTRAINT analytics_events_outcome_check CHECK (outcome IN (
    'success','failure','blocked','deferred','unknown'
  )),
  ADD CONSTRAINT analytics_events_actor_check CHECK (actor_kind IN (
    'user','admin','system','service','external'
  )),
  ADD CONSTRAINT analytics_events_tenant_check CHECK (
    tenant_id IS NOT NULL OR event_class IN ('host','storage')
  ),
  ADD CONSTRAINT analytics_events_sample_rate_check CHECK (
    sample_rate > 0 AND sample_rate <= 1
  ),
  ADD CONSTRAINT analytics_events_value_check CHECK (
    NOT (value_num IS NOT NULL AND value_int IS NOT NULL)
  );

CREATE INDEX analytics_events_tenant_time_idx
  ON public.analytics_events (tenant_id, occurred_at DESC);
CREATE INDEX analytics_events_class_type_time_idx
  ON public.analytics_events (event_class, event_type, occurred_at DESC);
CREATE INDEX analytics_events_correlation_idx
  ON public.analytics_events (correlation_id, occurred_at DESC)
  WHERE correlation_id IS NOT NULL;
CREATE INDEX analytics_events_domain_time_idx
  ON public.analytics_events (tenant_id, domain, occurred_at DESC);
```

Partition contract:

- Partition name `analytics_events_pYYYYMM`; monthly range `[month_start, next_month_start)`.
- Create next month’s partition at least 7 days before month end; a default partition exists only as a safety net.
- Retention detaches partitions, then exports/drops them after the paid/community window.
- No `UPDATE` and no `DELETE` for the application role. A trigger raises `analytics_events is append-only`; only the retention maintenance role may bypass it for detach/drop.
- Insert only from approved emitters. `a8m_app` gets `INSERT, SELECT`; no `UPDATE`/`DELETE`. The retention worker uses a separate role and cannot read payloads it does not need.
- Raw attributes are allowlisted per event type. Message bodies, subjects, prompt text, attachment contents, secrets and full recipient lists are forbidden in `attributes`.

### 3.3 Event taxonomy

`rollup_class` tells the rollup worker how to aggregate: `counter` (sum counts), `latency` (count/sum/min/max), `bytes` (sum), `cost` (sum micros), `gauge` (last/summary), `status` (counts by outcome).

| event_class | event_type | source_system | Required attributes | Severity default | rollup_class |
|---|---|---|---|---|---|
| mail | `mail.accepted` | postfix | `queueId`, `direction`, `recipientDomain` | info | counter |
| mail | `mail.delivered` | postfix/dovecot | `queueId`, `direction`, `recipientDomain`, `delayMs` | info | counter + latency |
| mail | `mail.deferred` | postfix | `queueId`, `direction`, `recipientDomain`, `delayMs` | low | counter + latency |
| mail | `mail.bounced` | postfix | `queueId`, `direction`, `recipientDomain`, `bounceType` | medium | counter |
| mail | `mail.rejected` | postfix/milter | `queueId`, `direction`, `ruleId`, `reasonCode` | medium | counter |
| mail | `mail.blocked` | flowd/milter | `ruleId`, `senderDomain`, `reasonCode` | high | counter |
| mail | `mail.dlp_blocked` | httpapi/dlp | `ruleId`, `classification`, `feature` | high | counter |
| mail | `mail.recalled` | httpapi | `messageId`, `scope` | info | counter |
| security | `security.report.created` | httpapi | `reportId`, `reason`, `senderDomain`, `messageId` | medium | counter |
| security | `security.report.reviewed` | control/httpapi | `reportId`, `decision`, `reviewerRole` | medium | counter |
| security | `security.block.added` | control | `scope`, `senderDomain`, `reportId` | high | counter |
| security | `security.block.removed` | control | `scope`, `senderDomain` | medium | counter |
| security | `security.auth_failure` | postfix/rspamd | `mechanism`, `direction`, `domain` | low | counter |
| security | `security.dlp.hit` | httpapi | `ruleId`, `classification`, `action` | medium | counter |
| admin | `admin.login` | httpapi/control | `result`, `mfa`, `method` | info | status |
| admin | `admin.action` | httpapi/control | `action`, `targetKind`, `permission` | info | counter |
| admin | `admin.role_changed` | httpapi | `targetUserId`, `role`, `added` | high | counter |
| admin | `admin.tenant_switch` | httpapi | `fromTenantHash`, `toTenantHash` | info | counter |
| admin | `admin.export` | httpapi | `exportType`, `rowCount` | medium | counter |
| ai | `ai.request` | httpapi/enterprise | `provider`, `model`, `feature`, `inputTokens`, `outputTokens` | info | counter + cost + latency |
| ai | `ai.error` | httpapi/enterprise | `provider`, `model`, `feature`, `errorClass` | medium | counter |
| ai | `ai.blocked` | enterprise governance | `feature`, `policy`, `reasonCode` | high | counter |
| ai | `ai.budget_threshold` | enterprise | `threshold`, `budgetMonth`, `feature` | high | counter |
| addon | `addon.event` | addon framework | `addonId`, `eventType` | info | counter |
| addon | `addon.failed` | addon framework | `addonId`, `errorClass`, `retryable` | medium | counter |
| addon | `addon.token_refresh` | addon framework | `addonId`, `result` | medium | status |
| storage | `storage.sample` | control/httpapi | `volume`, `usedBytes`, `quotaBytes`, `headroomBytes` | info | gauge |
| storage | `storage.quota_warning` | httpapi | `mailbox`, `usedBytes`, `quotaBytes`, `threshold` | medium | counter |
| storage | `storage.move` | control | `operationId`, `fromVolume`, `toVolume`, `result` | medium | counter + bytes |
| auth | `auth.login` | httpapi | `method`, `result`, `mfa` | info | status |
| auth | `auth.mfa` | httpapi | `method`, `result` | info | status |
| auth | `auth.session_revoked` | httpapi | `reason`, `sessionKind` | medium | counter |
| auth | `auth.sso` | enterprise | `protocol`, `result`, `idp` | info | status |
| host | `host.deploy` | control | `version`, `channel`, `result`, `correlationId` | high | status |
| host | `host.cert_reload` | control | `host`, `result`, `correlationId` | medium | status |
| host | `host.service_restart` | control | `service`, `result`, `correlationId` | medium | status |
| host | `host.config_change` | control | `area`, `result`, `correlationId` | high | counter |
| host | `host.health` | control | `check`, `result`, `latencyMs` | info | status |
| host | `host.backup` | control | `backupId`, `kind`, `result`, `bytes` | info | status + bytes |
| host | `host.restore` | control | `restoreId`, `scope`, `result` | high | status |
| ops | `ops.siem_delivery` | Control/SIEM worker | `source`, `status` | info | status |
| ops | `ops.webhook_delivery` | webhook worker | `status` | info | status |
| ops | `ops.worker` | worker health sampler | `worker`, `status` | info | status |
| report | `report.delivered` | scheduler | `scheduleId`, `format`, `recipientCount`, `signed` | info | counter |
| report | `report.failed` | scheduler | `scheduleId`, `errorClass` | high | counter |

Taxonomy rules:

- `source_id` is the idempotency key from the source (`reportId`, `queueId`, `id`, `eventId`). Duplicate `(source_system, source_id, event_type)` within 24 hours is a no-op.
- No event type may contain free text in `attributes` unless it is on a documented allowlist.
- `severity` describes the event, not the customer’s policy. Policy decisions use `outcome`.
- `event_class` and `event_type` are code, not translated UI strings. Translation happens at the view layer.

### 3.4 `correlation_id` contract

**Definition:** a UUIDv7 generated once when a control-plane change starts. It identifies the change operation, not a user session and not a request.

**Populated by:**

| Operation | Generator | Propagates to |
|---|---|---|
| Deploy/update/rollback | updater in System Control | deploy event, service restarts, cert reloads, config writes, post-deploy health events |
| Certificate issuance/reload | Control cert manager | `host.cert_reload`, affected web/mail service restarts |
| Service restart | Control service manager | `host.service_restart`, health checks |
| Config change | Control settings handlers | `admin.action`, `host.config_change`, related audit rows |
| Backup/restore | Control backup/restore jobs | `host.backup`, `host.restore`, restore audit |
| Tenant policy change | admin `recordAdminAudit` | `admin.action`, dependent mail/security events within 60 minutes |
| Add-on install/config change | add-on framework | `addon.event`, `host.config_change` |

**Rules:**

1. `correlation_id` is mandatory for every `host.*` event and every admin action that changes configuration. It is optional for organic user mail/auth events.
2. The same id is reused across retries of the same operation; a new operation gets a new id.
3. `correlation_source` is one of `deploy`, `cert`, `service`, `config`, `backup`, `restore`, `tenant_policy`, `addon`.
4. The operator audit metadata must include `correlationId`. If it does not, the Control operation is considered incomplete for Lens correlation and emits a `analytics.correlation_missing` ops warning.
5. The correlation viewer returns at most 500 events. It orders exact-id matches first, then temporal matches.

**±60 minute join rule:**

- Exact match: `analytics_events.correlation_id = change.correlation_id`.
- Temporal match: `occurred_at BETWEEN change.occurred_at - 60m AND change.occurred_at + 60m`, plus at least one shared dimension (`tenant_id`, `domain`, `mailbox`, `queue_id`, `service`, `volume`, `endpoint`, `model`).
- Temporal matches are labelled `confidence: "temporal"` in the API and UI. Never call them causal.
- A change story shows the timeline, the affected dimensions, the metric delta before/after, and the exact event source. If no dimension matches, show “No correlated signal” rather than a false story.
- The 60-minute window is fixed in v1. A later version can make it configurable per event class.

### 3.5 Rollups, `dim_hash`, retention and benchmarks

Hourly and daily rollups keep the pages under the latency budget. They are derived, disposable and rebuildable from raw events inside the raw-retention window. They are not the source of truth.

```sql
CREATE TABLE public.analytics_hourly (
  bucket_start    timestamptz      NOT NULL,
  tenant_id       uuid             NOT NULL,
  event_class     text             NOT NULL,
  event_type      text             NOT NULL,
  metric_key      text             NOT NULL,
  dim_hash        bytea            NOT NULL,
  dims            jsonb            NOT NULL,
  actor_hash      text             NULL,
  count           bigint           NOT NULL DEFAULT 0,
  error_count     bigint           NOT NULL DEFAULT 0,
  blocked_count   bigint           NOT NULL DEFAULT 0,
  value_sum       double precision NOT NULL DEFAULT 0,
  value_min       double precision NULL,
  value_max       double precision NULL,
  value_sq_sum    double precision NOT NULL DEFAULT 0,
  bytes_sum       bigint           NOT NULL DEFAULT 0,
  cost_micros_sum bigint           NOT NULL DEFAULT 0,
  sample_count    bigint           NOT NULL DEFAULT 0,
  first_at        timestamptz      NOT NULL,
  last_at         timestamptz      NOT NULL,
  PRIMARY KEY (tenant_id, bucket_start, event_class, event_type, metric_key, dim_hash)
) PARTITION BY RANGE (bucket_start);

CREATE TABLE public.analytics_daily (
  bucket_start    date             NOT NULL,
  tenant_id       uuid             NOT NULL,
  event_class     text             NOT NULL,
  event_type      text             NOT NULL,
  metric_key      text             NOT NULL,
  dim_hash        bytea            NOT NULL,
  dims            jsonb            NOT NULL,
  actor_hash      text             NULL,
  count           bigint           NOT NULL DEFAULT 0,
  error_count     bigint           NOT NULL DEFAULT 0,
  blocked_count   bigint           NOT NULL DEFAULT 0,
  value_sum       double precision NOT NULL DEFAULT 0,
  value_min       double precision NULL,
  value_max       double precision NULL,
  value_sq_sum    double precision NOT NULL DEFAULT 0,
  bytes_sum       bigint           NOT NULL DEFAULT 0,
  cost_micros_sum bigint           NOT NULL DEFAULT 0,
  sample_count    bigint           NOT NULL DEFAULT 0,
  first_at        timestamptz      NOT NULL,
  last_at         timestamptz      NOT NULL,
  PRIMARY KEY (tenant_id, bucket_start, event_class, event_type, metric_key, dim_hash)
) PARTITION BY RANGE (bucket_start);
```

`dim_hash` design:

- Canonical JSON: keys sorted; strings trimmed; domains and emails lowercased; emails replaced by `sha256(lower(email) + ANALYTICS_PEPPER)`; nulls omitted.
- Hash: `sha256(canonical_json)` stored as `bytea` (32 bytes). The tenant id is **not** part of the hash because every rollup row already carries `tenant_id`.
- `dims` stores the reversible low-cardinality dimensions used by the UI: `domain`, `mailbox_hash`, `org_unit_id`, `feature_key`, `model`, `provider`, `queue`, `endpoint`, `actor_hash`, `region`, `severity`, `outcome`. Do not store raw email addresses.
- `actor_hash` is separately indexed so “top users” can be computed without exposing addresses; the UI resolves a display name from the current directory under `users.read` permission and shows “Former user” if the row is gone.
- A dimension with more than 10,000 distinct values per tenant/day must be bucketed into `other` or omitted; never allow unbounded cardinality in `dims`.

Retention policy:

| Data | Community | Business/Enterprise Lens |
|---|---|---|
| `analytics_events` raw | 7 days | 90 days hot |
| `analytics_hourly` | 30 days | 13 months |
| `analytics_daily` | 30 days | 13 months |
| Evidence packs | none | 7 years in object storage, checksum + signature |
| Scheduled report artifacts | none | 13 months |
| Benchmarks | none | aggregate only, k-anonymised |

Retention worker: hourly partition maintenance; raw detach at the window; daily/hourly rollups detach monthly. Deleting a tenant removes its rollups at the next partition cycle; raw events use tenant cascade where the table permits it, otherwise a tenant-scoped delete is performed by the retention role.

K-anonymity ≥ 20 for cross-tenant benchmarks:

- A benchmark cell is published only when `COUNT(DISTINCT tenant_id) >= 20` in that cohort, window and metric.
- The tenant’s own row is excluded from its peer percentile calculation.
- Counts are rounded to the nearest 5; percentages to the nearest whole number; no min/max, no raw distributions, no tenant names/ids/domains.
- Cohorts are defined by edition tier, seat band and region, with at least 20 tenants in each cell. If a cell is too small, return `suppressed: true` and the reason `cohort_too_small`.
- Benchmarks are opt-in per tenant (§9). A tenant can revoke opt-in; historical aggregates remain only as already-published anonymous data.

### 3.6 Emission plan

All emissions use one Go helper `analytics.Emit(ctx, event)` with a 200 ms context and best-effort semantics. In mail and auth paths, failure must never block delivery, sign-in or a policy decision; the helper logs and increments `analytics.emit_failed_total`.

| Existing path | Event(s) | Where to emit | Transaction / idempotency |
|---|---|---|---|
| `internal/control/logs.go` → `control.mail_events` INSERT | `mail.accepted`, `mail.delivered`, `mail.deferred`, `mail.bounced`, `mail.rejected` | Same function after the existing insert; map status/direction | Use `source_id = control.mail_events.id`; same DB transaction when possible. |
| `internal/control/delivery.go` aggregation | `mail.delivery_summary` | Existing delivery query result | Daily rollup only; no extra collector. |
| `internal/flowd/milter.go` rule/DLP decisions | `mail.blocked`, `mail.dlp_blocked`, `mail.policy_blocked` | After the decision is written/returned | Use `source_id = queueId + ruleId`; idempotent 24h. |
| Rspamd hook / flowd integration | `security.auth_failure`, `security.rspamd_action`, `mail.blocked` | After the Rspamd verdict or mapped action is returned to the milter flow | Use `source_id = queueId + action`; no raw message content; record only verdict, score band and rule id. |
| `internal/httpapi/security_reports.go` | `security.report.created` | After `security_reports` commit | `source_id = persistedID`. |
| Control security review handler | `security.report.reviewed` | After review update | `source_id = reportId + reviewedAt`. |
| `internal/control/policy.go` block insert/remove | `security.block.added/removed` | Same transaction as `security_block_events` | `source_id = sender + scope + action`. |
| `internal/httpapi/admin_server.go recordAdminAudit` | `admin.login`, `admin.action`, `admin.role_changed`, `admin.tenant_switch`, `admin.export` | Central helper after audit insert | Use audit id; attach `correlation_id` from request metadata. |
| `internal/httpapi/server.go audit` | `admin.user_action`, `mail.user_action` | After `insertAudit` | Use audit id. |
| `internal/httpapi/ai_usage.go` / AI proxy | `ai.request`, `ai.error` | After token/cost accounting | `source_id = ai_usage_events.id`. |
| Enterprise `ai_governance.go recordEvent` | `ai.blocked`, `ai.budget_threshold` | Same function | `source_id = event id`; never include prompt/response text. |
| Add-on event handler | `addon.event`, `addon.failed`, `addon.token_refresh` | After `addon_events` insert/update | Use addon event id. |
| Storage/quota paths (`admin_storage.go`, send quota checks) | `storage.sample`, `storage.quota_warning`, `storage.move` | Existing hourly samples and threshold checks | Gauges are sampled once per hour; not per request. |
| Auth login/MFA/SSO handlers | `auth.login`, `auth.mfa`, `auth.session_revoked`, `auth.sso` | After session/challenge result | Never include password, token or challenge values. |
| Control deploy/update/cert/service/config | `host.deploy`, `host.cert_reload`, `host.service_restart`, `host.config_change` | In the operation functions, with `correlation_id` | One event per stage plus one result event. |
| Control backup/restore | `host.backup`, `host.restore` | Backup/restore job state changes | Use backup/restore id. |
| SIEM/webhook delivery workers | `ops.siem_delivery`, `ops.webhook_delivery` | After delivery attempt | Aggregate counts; do not duplicate full payloads. |
| Report scheduler | `report.delivered`, `report.failed` | After delivery | Use schedule id + run id. |

Emission rules:

- No new log scraper or sidecar. If a source is not reachable from an existing flow, add the smallest hook in that flow.
- Raw event payloads are built from typed structs, not ad-hoc maps, so lint can prove required attributes exist.
- Event writes are bounded: batch inserts per 250 events or 1 second, whichever comes first, for chatty mail paths. Control/host events are single writes.
- Backfill: derive the last 30 days from existing `control.mail_events`, `admin_audit_log`, `security_reports`, `ai_usage_events`, `addon_events` and `tenant_siem_deliveries` once. Backfill is idempotent by source id and is disabled after the first successful run.

---

## 4. Metrics spec

Notation: `window` values are `24h`, `7d`, `30d`, `90d`, `13m`, `custom`. `dimensions` are the supported `group_by` values. Every metric has a `source_tooltip` in the UI listing the exact event types and window.

### 4.1 Security slice S1–S10

| ID | Metric | Definition / formula | Source events | Unit | Windows | Dimensions | Drill-through |
|---|---|---|---|---|---|---|---|
| S1 | Security funnel | `delivered → user_reported → confirmed → blocked → contained` staged counts and conversion rates; `rateFromPrevious = stage_n / stage_(n-1)`, `rateFromStart = stage_n / stage_1` | `mail.accepted`/`mail.delivered`; `security.report.created`; `security.report.reviewed`; `security.block.added` | count, ratio | 24h, 7d, 30d, 90d | domain, org_unit | Open filtered report list → message → trace. |
| S2 | Threat ratio | `confirmed_reports / inbound_delivered * 10,000` per 10k inbound messages; show numerator and denominator | `security.report.reviewed` where decision=confirmed; `mail.delivered` direction=inbound | ratio per 10k | 7d, 30d, 90d | domain, sender_domain | Open sender list filtered to confirmed. |
| S3 | Time-to-detect | p50/p95 of `security.report.created.occurred_at - matching mail.delivered.occurred_at` for the same `message_id`; missing message id excluded and counted | `security.report.created`, `mail.delivered` | minutes | 7d, 30d, 90d | reason, domain | Open report detail with message timeline. |
| S4 | Time-to-contain | p50/p95 of `security.block.added.occurred_at - security.report.created.occurred_at` for the same `report_id`; only reports that led to a block | `security.report.created`, `security.block.added` | minutes | 7d, 30d, 90d | scope, reviewer role | Open block/report timeline. |
| S5 | Sender trust drift | Week-over-week change in `(failed_auth + reported + blocked) / delivered` per sender domain; score 0–100, higher is worse; show delta not only current | `mail.delivered`, `mail.rejected`, `security.report.created`, `security.block.added`, auth results | score, delta | 7d vs prior 7d; 30d vs prior 30d | sender_domain | Open sender drill: volume, reports, blocks, auth failures. |
| S6 | Top targeted | Top 10 recipient mailboxes/domains by confirmed reports or blocked messages per 1,000 delivered | `security.report.reviewed`, `mail.blocked`, `mail.delivered` | count, ratio | 24h, 7d, 30d | mailbox, domain | Open mailbox threat timeline; message list. |
| S7 | DLP efficacy | `(blocked + quarantined + confirmed) / all_dlp_hits`; show false-positive rate separately if review feedback exists | `mail.dlp_blocked`, `security.dlp.hit`, `dlp_false_positives` | ratio | 7d, 30d, 90d | rule_id, classification, feature | Open DLP rule settings; review queue. |
| S8 | Admin anomaly | Robust z-score of admin action rate and privilege-change count against the prior 28-day same-hour baseline; alert if `|z| >= 3` and at least 5 events | `admin.action`, `admin.login`, `admin.role_changed`, `admin.tenant_switch` | score, count | 24h, 7d | actor_hash, action | Open audit rows; user profile. |
| S9 | Blocklist trend | Active block count at window end; adds/removes in window; block hits per 1,000 inbound | `security.block.added/removed`, `mail.blocked` | count, ratio | 7d, 30d, 90d | scope, sender_domain | Open blocklist entry and related messages. |
| S10 | Webhook/SIEM health | delivery success rate = delivered / (delivered+failed); p95 lag = delivery time - event time; pending backlog | `ops.siem_delivery`, `ops.webhook_delivery`, `tenant_siem_deliveries` | ratio, minutes, count | 24h, 7d, 30d | endpoint, source | Open delivery log; retry action. |

### 4.2 Ops slice O1–O9

| ID | Metric | Definition / formula | Source events | Unit | Windows | Dimensions | Drill-through |
|---|---|---|---|---|---|---|---|
| O1 | Deliverability scorecard | Delivered / accepted; deferred / accepted; bounced / accepted; rejected / accepted; each as a rate with numerator and denominator | `mail.accepted`, `mail.delivered`, `mail.deferred`, `mail.bounced`, `mail.rejected` | ratio | 24h, 7d, 30d | domain, direction, remote_domain | Open trace filtered to status/domain. |
| O2 | Queue depth and age | current queue count; p50/p95 age of deferred messages; oldest queue age | `mail.deferred` + `queue_id` first/last events; Control queue snapshot | count, minutes | 5m, 1h, 24h | queue, domain | Open trace queue view. |
| O3 | Auth record health | SPF/DKIM/DMARC pass rate on inbound; verified-record coverage for hosted domains; expired/failed checks | `mail.delivered` with `authResults`, domain verification checks | ratio | 7d, 30d, 90d | domain, mechanism | Open domain DNS/health page. |
| O4 | Blocklist hits | inbound/outbound messages rejected/blocked by a blocklist rule per 1,000 accepted | `mail.blocked`, `mail.rejected`, `security.block.added` | count, ratio | 24h, 7d, 30d | list, reason, direction | Open trace; blocklist rule. |
| O5 | Sync lag / worker saturation | p95 lag between source event and processed marker; worker busy fraction = active workers / configured workers; queue age | migration events, AI worker events, add-on worker events, Control worker samples | seconds, ratio | 15m, 1h, 24h | worker, job_type | Open job list; worker detail. |
| O6 | Resource headroom | min(disk free, memory available, CPU idle) across hosts/volumes; flag <20% headroom | `storage.sample`, `host.health` | ratio, bytes | 1h, 24h, 7d | host, volume | Open storage/control capacity page. |
| O7 | Add-on health | successful events / all events; token refresh success; p95 processing latency | `addon.event`, `addon.failed`, `addon.token_refresh` | ratio, ms | 24h, 7d, 30d | addon_id, event_type | Open add-on detail; retry failed event. |
| O8 | Outbound cap hits | cap-hit count per 1,000 outbound attempts; top capped senders | `mail.rejected` with reason `outbound_cap`, `admin.user_action` cap changes | count, ratio | 24h, 7d, 30d | domain, mailbox | Open user/domain send limits. |
| O9 | Change correlation | number of metric deltas or alerts within ±60 min of a `correlation_id`; score = affected metrics × severity weight; exact vs temporal | `host.*`, `admin.action`, all metric rollups | count, score | 7d, 30d | service, operator, correlation_source | Open change story drawer. |

### 4.3 Cost slice C1–C8

| ID | Metric | Definition / formula | Source events | Unit | Windows | Dimensions | Drill-through |
|---|---|---|---|---|---|---|---|
| C1 | Cost per mailbox | `(infrastructure allocation + AI spend + add-on spend) / active mailboxes`; allocation source is documented and visible | billing/usage cost imports, `ai.request.cost`, add-on usage, active user count | USD/mailbox | month, 13m | tenant, domain | Open cost breakdown; user quota. |
| C2 | Cost per domain / org unit | allocated total cost divided by domain or org-unit mailbox count; include allocation method | same as C1, directory grouping | USD | month, 13m | domain, org_unit | Open domain/OU cost table. |
| C3 | Storage forecast | 30/90-day projection using linear trend on 90-day storage samples; show confidence interval and last sample time | `storage.sample`, mailbox usage | bytes | 30d, 90d, 13m | domain, org_unit | Open users above forecast threshold. |
| C4 | Utilization | used / quota; p50/p95 per domain; count of mailboxes above 80/90/100% | `storage.sample`, `users.quota_bytes` | ratio | 24h, 30d | domain, org_unit | Open filtered user list. |
| C5 | AI spend by feature | sum `cost_micros` by feature/model/provider; show tokens and requests alongside USD | `ai.request` | USD | day, month, 13m | feature, model, provider | Open AI governance cost tab. |
| C6 | AI saved-time estimate | `requests × per-feature coefficient` converted to hours; **explicitly labelled estimate**; coefficient version stored | `ai.request`, coefficient table version | hours, USD-equivalent | month, 13m | feature | Open methodology drawer; no payroll data. |
| C7 | Budget burn / forecast | spend / budget; projected month-end = spend to date / elapsed fraction; alert if >80/100% | `ai.request`, budget settings | ratio, USD | month | feature, budget | Open budget settings; AI usage. |
| C8 | Quota-near users | count and percentage of users at >80%, >90%, >100% quota | `storage.sample`, `storage.quota_warning` | count, ratio | 24h, 7d | domain, org_unit | Open user list sorted by quota. |

### 4.4 Compliance slice L1–L6

| ID | Metric | Definition / formula | Source events | Unit | Windows | Dimensions | Drill-through |
|---|---|---|---|---|---|---|---|
| L1 | Retention coverage | domains/mailboxes with an explicit retention policy and a successful last run / eligible domains/mailboxes; show exclusions | policy settings, retention job runs | ratio | 30d, 90d | domain, policy | Open policy editor; run history. |
| L2 | Legal-hold coverage | messages under an active hold / messages eligible by hold scope; held users/mailboxes; failed hold applications | `mail_legal_holds`, `file_legal_holds`, hold job events | ratio, count | daily, 30d | matter, user, domain | Open hold detail; message list. |
| L3 | eDiscovery throughput | completed matters/jobs per day; p95 export duration; failed/retry counts | `discovery_exports`, `audit_exports`, eDiscovery job events | count, minutes | 30d, 90d | matter, custodian | Open eDiscovery job; download. |
| L4 | Offboarding completeness | offboarded users with transfer + hold decision + auto-reply/session revocation / all offboarded users; list missing checks | `user_offboarding_jobs`, `admin.action`, `auth.session_revoked` | ratio | 30d, 90d | manager, org_unit | Open offboarding job. |
| L5 | Admin change log | count of admin changes; percentage with actor, IP, before/after and signature/checksum coverage | `admin.action`, `admin.audit`, `audit_log` | count, ratio | 30d, 13m | action, actor | Open audit rows; export. |
| L6 | Signed evidence pack | number generated, last generated at, signature verified yes/no, size, recipients | `report.delivered`, evidence-pack job events | count, timestamp | on demand, 13m | pack_type, signer_key | Download pack; verification instructions. |

### 4.5 Premium moat P1–P5

| ID | Metric | Definition / formula | Source events | Unit | Windows | Dimensions | Drill-through |
|---|---|---|---|---|---|---|---|
| P1 | Cohort benchmark | tenant percentile vs k-anonymised cohort for a metric; suppress when cohort tenants <20; show cohort definition | `analytics_daily`, edition/seat/region cohort | percentile, ratio | month | metric, peer_cohort, region | Open methodology; no tenant identities. |
| P2 | Forecast accuracy | MAPE or absolute percentage error of prior 30/90-day forecasts vs actuals; show sample count and horizon | forecast snapshots, actual rollups | percent | 90d, 13m | metric, horizon | Open forecast history; methodology. |
| P3 | Scheduled signed digests | count delivered/failed, p95 delivery lag, signature verification result | `report.delivered`, `report.failed` | count, ratio | 30d, 13m | schedule, recipient_domain | Open schedule; download last digest. |
| P4 | Warehouse export | rows/bytes exported, last sync, failure count, destination type (CSV/Parquet/warehouse) | `analytics.export`, warehouse sync job events | count, bytes | daily, 30d | destination, dataset | Open export job; retry. |
| P5 | Audited API access | API calls by key/endpoint, error rate, p95 latency; plan-limit hits | `analytics.api_call`, `analytics.export`, `plan.limit_hit` | count, ratio | 24h, 30d | api_key, endpoint | Open API key; usage log. |

Source-tooltip rule: every KPI, chart, table cell and benchmark must expose a `source_tooltip` with `event_types`, `window`, `filters`, `rollup_table`, `sample_count`, and `generated_at`. A number without a source tooltip is a defect, not a polish item.

---

## 5. API contracts

### 5.1 Shared types (TypeScript notation; no `any`)

```ts
type PlanTier = "community" | "business" | "enterprise";

type TimeWindow =
  | { kind: "relative"; value: "24h" | "7d" | "30d" | "90d" | "13m" }
  | { kind: "custom"; from: string; to: string }; // RFC3339, max 13 months

type Dimension =
  | "domain"
  | "mailbox"
  | "org_unit"
  | "sender_domain"
  | "feature"
  | "model"
  | "provider"
  | "queue"
  | "endpoint"
  | "actor"
  | "region";

type GroupBy = Dimension[]; // max 2, server rejects duplicates/unknown values

type MetricUnit = "count" | "ratio" | "usd" | "bytes" | "ms" | "minutes" | "score" | "hours";

type MetricPoint = {
  metricId: string;
  name: string;
  at: string;                 // RFC3339 bucket start
  value: number;
  unit: MetricUnit;
  sampleCount: number;
  estimated?: boolean;        // AI saved-time and forecast points
  dimensions: Partial<Record<Dimension, string>>;
  sourceTooltip: SourceTooltip;
};

type SourceTooltip = {
  eventTypes: string[];
  rollupTable: "analytics_hourly" | "analytics_daily" | "analytics_events";
  window: TimeWindow;
  filters: Record<string, string>;
  sampleCount: number;
  generatedAt: string;
};

type FunnelStage = {
  id: string;
  label: string;
  count: number;
  rateFromPrevious: number | null; // 0..1
  rateFromStart: number | null;    // 0..1
  drill: DrillRef;
};

type Alert = {
  id: string;
  severity: "info" | "low" | "medium" | "high" | "critical";
  title: string;
  summary: string;
  at: string;
  metricId: string;
  status: "open" | "acknowledged" | "resolved";
  drill: DrillRef;
};

type DrillRef = {
  kind: "trace" | "message_list" | "audit" | "user" | "domain" | "rule" | "hold" | "export" | "report";
  label: string;
  params: Record<string, string>;
};

type TeaserResponse = {
  plan: "community";
  feature: "analytics";
  reason: "plan_required" | "over_limit" | "window_locked";
  preview: {
    window: TimeWindow;
    kpis: MetricPoint[];
    funnel?: FunnelStage[];
    domain: string | null;
  };
  locks: Array<"trends" | "security" | "deliverability" | "cost" | "compliance" | "benchmarks" | "export" | "reports">;
  upgradeUrl: string;
  sample: true;
};

type AnalyticsMeta = {
  generatedAt: string;
  window: TimeWindow;
  plan: PlanTier;
  cache: "hit" | "miss";
  latencyMs: number;
  suppressed?: boolean;
  suppressionReason?: "cohort_too_small" | "insufficient_data" | "plan_required";
};

type AnalyticsEnvelope<T> = {
  data: T;
  meta: AnalyticsMeta;
};

type AnalyticsError = {
  error: {
    code:
      | "ANALYTICS_PLAN_REQUIRED"
      | "ANALYTICS_WINDOW_NOT_ALLOWED"
      | "ANALYTICS_EXPORT_TOO_LARGE"
      | "ANALYTICS_INSUFFICIENT_DATA"
      | "ANALYTICS_RATE_LIMITED"
      | "ANALYTICS_NOT_FOUND"
      | "ANALYTICS_INTERNAL";
    message: string;
    details?: { teaser?: TeaserResponse; retryAfterSeconds?: number };
  };
};
```

### 5.2 Endpoint contracts

Every endpoint is under the admin host's `/admin/api` base. The paths in the tables below are written as `/admin/analytics/...` as requested; on the wire they are `/admin/api/analytics/...` (for example `https://admin.example.com/admin/api/analytics/security/funnel`). The webmail host has no analytics API. All endpoints require an authenticated admin session and are RBAC-checked before the plan check. Plan checks run after RBAC so a user without permission sees `403 FORBIDDEN`, not a teaser. p95 is measured server-side on cache-warm rollups; a cold backfill query must never be on the request path.

| Method | Path | Purpose | Query / body | RBAC | Plan check | Audit / metering | p95 budget |
|---|---|---|---|---|---|---|---|
| GET | `/admin/analytics/security/funnel` | S1–S4 | `window`, `group_by`, `domain`, `reason` | `analytics.read` + `security.read` | `analytics` feature; community teaser | `analytics.api_call` | 250 ms |
| GET | `/admin/analytics/security/anomalies` | S8, S3/S4 outliers | `window`, `group_by`, `severity` | `analytics.read` + `audit.read` | `analytics` feature | `analytics.api_call` | 250 ms |
| GET | `/admin/analytics/security/senders` | S2, S5, S6, S9 | `window`, `group_by`, `direction`, `limit`, `cursor` | `analytics.read` + `security.read` | `analytics` feature | `analytics.api_call` | 300 ms |
| GET | `/admin/analytics/deliverability` | O1–O4, O8 | `window`, `group_by`, `domain`, `direction` | `analytics.read` + `mailflow.read` | `analytics` feature | `analytics.api_call` | 300 ms |
| GET | `/admin/analytics/health` | O5–O7, S10 | `window`, `group_by`, `service` | `analytics.read` + `tenant.read` | `analytics` feature | `analytics.api_call` | 300 ms |
| GET | `/admin/analytics/changes` | O9 | `window`, `correlation_source`, `service`, `limit` | `analytics.read` + `audit.read` | `analytics` feature | `analytics.api_call` | 300 ms |
| GET | `/admin/analytics/cost` | C1–C8 | `window`, `group_by`, `feature`, `domain` | `analytics.read` + `tenant.read` | `analytics` + `analytics_compliance` for legal cost detail; community teaser | `analytics.api_call` | 300 ms |
| GET | `/admin/analytics/compliance/coverage` | L1–L5 | `window`, `group_by`, `matter` | `analytics.read` + `legal.read` | `analytics` + `analytics_compliance`; community teaser | `analytics.api_call` | 300 ms |
| POST | `/admin/analytics/compliance/evidence-pack` | L6 | body: `packType`, `window`, `matter`, `format` | `analytics.export` + `legal.manage` | `analytics` + `analytics_compliance` | `analytics.export` | 202 accepted; job p95 2 s |
| GET | `/admin/analytics/reports` | P3 schedules/status | `window`, `status`, `limit`, `cursor` | `analytics.read` + `reports.read` | `analytics` + `analytics_warehouse` for scheduled delivery | `analytics.api_call` | 300 ms |
| POST | `/admin/analytics/reports` | create/update schedule | body: `name`, `cron`, `recipients`, `format`, `sections`, `signed` | `analytics.manage` + `reports.manage` | `analytics` + `analytics_warehouse` | `analytics.export` | 300 ms |
| POST | `/admin/analytics/export` | CSV/JSON/Parquet export | body: `dataset`, `window`, `filters`, `format`, `async` | `analytics.export` | `analytics` + `analytics_warehouse` | `analytics.export` | 300 ms enqueue; job p95 30 s |
| GET | `/admin/analytics/benchmarks` | P1 | `window`, `metric`, `peer_cohort`, `region` | `analytics.read` | `analytics` + `analytics_benchmarks` | `analytics.api_call` | 300 ms |
| GET | `/admin/analytics/forecasts` | P2/C3/C7 | `metric`, `horizon`, `group_by` | `analytics.read` | `analytics`; paid only | `analytics.api_call` | 300 ms |

Typed response shapes:

```ts
type SecurityFunnelResponse = {
  window: TimeWindow;
  stages: FunnelStage[];
  threatRatio: MetricPoint[];
  timeToDetect: MetricPoint[];
  timeToContain: MetricPoint[];
  sourceTooltip: SourceTooltip;
};

type SecurityAnomaliesResponse = {
  alerts: Alert[];
  actionRateSeries: MetricPoint[];
  privilegeChanges: MetricPoint[];
  sourceTooltip: SourceTooltip;
};

type SenderRow = {
  senderDomain: string;
  delivered: number;
  confirmedReports: number;
  blocks: number;
  reportRatePer10k: number;
  trustScore: number;
  trustDelta: number;
  drill: DrillRef;
};

type SenderResponse = {
  window: TimeWindow;
  rows: SenderRow[];
  nextCursor: string | null;
  sourceTooltip: SourceTooltip;
};

type DeliverabilityResponse = {
  window: TimeWindow;
  scorecard: MetricPoint[];
  queue: { depth: number; p50AgeMinutes: number; p95AgeMinutes: number; oldestAgeMinutes: number; byQueue: MetricPoint[] };
  authHealth: MetricPoint[];
  blocklistHits: MetricPoint[];
  outboundCaps: MetricPoint[];
  sourceTooltip: SourceTooltip;
};

type HealthResponse = {
  window: TimeWindow;
  workers: MetricPoint[];
  resources: MetricPoint[];
  addons: MetricPoint[];
  deliveryHealth: MetricPoint[];
  sourceTooltip: SourceTooltip;
};

type ChangeStory = {
  correlationId: string;
  source: "deploy" | "cert" | "service" | "config" | "backup" | "restore" | "tenant_policy" | "addon";
  occurredAt: string;
  title: string;
  operator: string;
  confidence: "exact" | "temporal";
  affectedMetrics: MetricPoint[];
  events: Array<{ at: string; eventType: string; severity: string; drill: DrillRef }>;
};

type ChangesResponse = { window: TimeWindow; stories: ChangeStory[]; nextCursor: string | null };

type CostResponse = {
  window: TimeWindow;
  perMailbox: MetricPoint[];
  perDomain: MetricPoint[];
  storageForecast: MetricPoint[];
  utilization: MetricPoint[];
  aiSpend: MetricPoint[];
  aiSavedTime: MetricPoint[];
  budgetBurn: MetricPoint[];
  quotaNearUsers: MetricPoint[];
  sourceTooltip: SourceTooltip;
};

type ComplianceCoverageResponse = {
  window: TimeWindow;
  retention: MetricPoint[];
  legalHold: MetricPoint[];
  ediscovery: MetricPoint[];
  offboarding: MetricPoint[];
  adminChangeLog: MetricPoint[];
  excluded: Array<{ reason: string; count: number; drill: DrillRef }>;
  sourceTooltip: SourceTooltip;
};

type EvidencePackResponse =
  | { status: "queued"; jobId: string; estimatedReadyAt: string }
  | { status: "ready"; jobId: string; downloadUrl: string; sha256: string; signatureKeyId: string }
  | { status: "failed"; jobId: string; reason: string };

type ReportSchedule = {
  id: string;
  name: string;
  cron: string;
  recipients: string[];
  format: "pdf" | "csv" | "json";
  sections: Array<"security" | "deliverability" | "cost" | "compliance">;
  signed: boolean;
  lastRunAt: string | null;
  lastStatus: "ok" | "failed" | "running" | null;
  nextRunAt: string;
};

type ReportsResponse = { schedules: ReportSchedule[]; nextCursor: string | null };

type ExportJob = {
  id: string;
  dataset: string;
  format: "csv" | "json" | "parquet";
  status: "queued" | "running" | "ready" | "failed" | "expired";
  rows: number | null;
  bytes: number | null;
  sha256: string | null;
  downloadUrl: string | null;
  createdAt: string;
  expiresAt: string;
};

type BenchmarkResponse = {
  window: TimeWindow;
  metric: string;
  percentile: number | null;
  cohort: { edition: PlanTier; seatBand: string; region: string; tenants: number };
  suppressed: boolean;
  suppressionReason: "cohort_too_small" | "opt_in_required" | null;
};

type ForecastPoint = {
  metric: string;
  horizonDays: 30 | 90;
  projectedValue: number;
  lowerBound: number;
  upperBound: number;
  method: "linear" | "seasonal" | "budget_pace";
  sampleCount: number;
  estimated: true;
};
```

Error behavior:

- Community read request: `403` with `ANALYTICS_PLAN_REQUIRED` and `details.teaser`. The UI must still render the page chrome, KPI strip and one funnel stage from the teaser; never a stack trace or a broken chart.
- Window outside plan: `403 ANALYTICS_WINDOW_NOT_ALLOWED` with `details.teaser.locks = ["trends"]`.
- Export too large: `413 ANALYTICS_EXPORT_TOO_LARGE` with max rows/bytes and the async alternative.
- Insufficient data: `200` with `suppressed: true` and `suppressionReason: "insufficient_data"`; not a 500.
- Rate limit: `429 ANALYTICS_RATE_LIMITED` with `Retry-After`; do not leak other tenants’ usage.
- Every paid call writes `analytics.api_call` asynchronously; every export writes `analytics.export`; every plan block writes `plan.limit_hit`. These are metering events, not user-facing audit noise. The admin audit log receives a separate `analytics.export` row only when an export is created or downloaded.
- `ETag` on rollup responses; `Cache-Control: private, max-age=60`; export and evidence pack endpoints are `no-store`.

---

## 6. UI/UX spec (design lens)

### 6.1 Information architecture

```
Analytics (Alt8Mail Lens)
  Security
    Funnel & containment
    Anomalies
    Senders & blocklist
  Deliverability
    Scorecard
    Queue & auth health
  Cost & capacity
  Compliance
    Coverage
    Evidence packs
  Reports
    Scheduled digests
    Exports & warehouse
    Benchmarks
```

The page is one rail destination inside the existing admin shell, not a new top-level app. The left nav uses the existing grouped rail. On narrow screens the rail collapses to the existing drawer; the Lens section becomes a horizontal scrollable tab strip only at ≤560 px.

Top chrome, in order:

`ADMINISTRATION / [organization] › Analytics › Security` · `PRODUCTION` · `Enterprise Edition` badge · search · language · theme · account. The page-level toolbar holds the time window, group-by, domain filter, `Export`, and `Refresh`. No “Review guardrails”-style dead button.

Status line under the chrome: `Mail flow normal · 4 active users · us-east-1 · Last audit 19 minutes ago`, reused from the current shell.

### 6.2 Page anatomy

Every Lens view uses the same anatomy:

1. **Page head** — eyebrow (`Security analytics`), title (`Security funnel & containment`), subtitle, toolbar. The subtitle names the question the page answers.
2. **Status line** — one sentence of health, with a status dot and a link to the relevant source.
3. **KPI strip** — 4–6 `stat-card` items. Each has label, value, unit, delta vs previous window, source tooltip icon, and a drill link. No KPI is a dead end.
4. **Two-column `cols`** — `cols-7/5` or `cols-8/4`. Left is the primary visual (funnel, scorecard, time series); right is ranked alerts, top senders, or change stories. At ≤1100 px both stack.
5. **Drill-through drawer** — opens from a funnel segment, table row, chart point, alert, or KPI. Never navigate away from the current filters.
6. **Footer** — `Generated at`, `Window`, `Source: analytics_daily`, `Refresh`, and a link to the methodology page.

Reuse existing tokens/components: `card`, `card-pad`, `card-head`, `stat-grid`, `stat-card`, `entity-grid`, `table`, `table-wrap`, `badge`, `detail-list`, `empty`, `modal/drawer`, `toast`, `skeleton`, `select`, `input`, `btn`. New classes are namespaced `.lens-*`; no new card system.

### 6.3 Security view

**Purpose:** answer “Are we detecting and containing threats faster, who is targeting us, and where is the next control gap?”

**Flow:** choose window (default 7d) → see funnel and threat ratio → click a funnel stage → read stage-specific drawer → open reports or message trace → optionally tune a rule or block a sender.

**Layout:** KPI strip (`Threat ratio`, `Median time-to-detect`, `p95 time-to-contain`, `Confirmed reports`, `Blocked senders`); left funnel card with 7 stages; right “Needs attention” alert list; below, top targeted table and DLP efficacy card.

**States:**
- Empty: no security events. “No security events in this window. Run a reported-message test or open deliverability.” Primary action: `Open deliverability`.
- Loading: skeleton funnel + 5 skeleton KPI cards; no layout shift.
- Error: inline error panel with `Retry`, current window preserved.
- No-data: events exist but no reports; show funnel first stage and a callout “No user reports yet — this is not proof of safety.” Drills to awareness settings.
- Over-budget: banner “This window is above the query budget; showing cached 30-day rollups” with `Narrow window`.
- Plan-locked: teaser with first funnel stage visible and the remaining stages blurred; branded overlay.

### 6.4 Deliverability view

**Purpose:** answer “What is failing, where is it queued, and did a change make it worse?”

**Flow:** scorecard → select a domain → queue/auth panels → drill to trace → open change story.

**Layout:** KPI strip (`Delivered`, `Deferred`, `Bounced`, `Rejected`, `Queue p95 age`); left scorecard by domain; right queue and auth health; below change stories filtered to mail domains.

**States:** same six states. Empty state suggests sending a test message; no-data state separates “no traffic” from “traffic but no delivery events” with a source link. Plan-locked hides per-domain breakdown after the first row.

### 6.5 Cost & capacity view

**Purpose:** answer “What does a mailbox cost, what will storage/AI cost next, and who is near quota?”

**Flow:** choose month/13m → compare cost per mailbox and storage forecast → drill to domain/OU/user → open quota or AI settings.

**Layout:** KPI strip (`Cost / mailbox`, `Storage forecast 90d`, `AI spend`, `Budget burn`, `Users >90% quota`); left cost trend + allocation table; right forecast and budget alerts; quota-near users table.

**States:** no billing allocation configured → empty state with “Configure allocation”; forecast with insufficient history → show `Insufficient history` and the first valid sample count; over-budget → amber banner; plan-locked → storage/AI tiles visible, cost allocation and forecasts locked.

### 6.6 Compliance view

**Purpose:** answer “Can we prove controls were applied, and can we hand over evidence?”

**Flow:** coverage summary → excluded items → open hold/policy/job → generate evidence pack → download signed pack.

**Layout:** KPI strip (`Retention coverage`, `Hold coverage`, `eDiscovery completed`, `Offboarding complete`, `Admin changes`); left coverage table with exclusions; right evidence requirements and last signed pack; bottom admin change log preview.

**States:** no legal matters → empty state; partial coverage → amber with explicit excluded count and reason; evidence pack generation → progress drawer with job id; failure → retry; plan-locked → coverage summary only, pack CTA locked.

### 6.7 Reports view

**Purpose:** deliver scheduled executive and auditor digests without asking an operator to build a query.

**Flow:** select a template → recipients → cadence → sections → sign → test send → enable.

**Layout:** schedule list with status, last run, next run, signature badge; right editor; below delivery log.

**States:** no schedules → template gallery; delivery failure → red row + retry; signed check failure → red with key id; plan-locked → template cards blurred, one example visible.

**Per-view state matrix (all views must implement all six):**

| View | Empty | Loading | Error | No-data | Over-budget | Plan-locked |
|---|---|---|---|---|---|---|
| Security | No security events; action to deliverability | Funnel + KPI skeletons | Inline retry, filters preserved | Funnel stage 1 only + “not proof of safety” callout | Cached window banner + narrow action | Stage 1 + blurred stages/overlay |
| Deliverability | No traffic; test message action | Scorecard skeletons | Inline retry | “Traffic exists, delivery events missing” + source link | Cached window banner | One domain row + locked breakdown |
| Cost | No allocation configured; configure action | KPI + trend skeletons | Inline retry | “Insufficient history” with sample count | Budget banner + forecast pause | Storage/AI visible; allocation/forecast locked |
| Compliance | No matters/policies; setup action | Coverage skeletons | Inline retry | No eligible data with reason | N/A (job-based) | Coverage summary only; pack CTA locked |
| Reports | No schedules; template gallery | Schedule skeletons | Inline retry | No deliveries in window | N/A | One example card + blurred template list |

**Responsive behavior (all views):**

- **1100 px:** right column drops below the primary card; KPI strip remains 3 across; toolbar wraps once.
- **1000 px:** navigation collapses to the existing rail drawer; KPI strip becomes 2 across; tables use the existing horizontal `table-scroll` and pin the first column.
- **860 px:** page head stacks toolbar under the title; two-column `cols` become one; drawer becomes a full-height right sheet with a 48 px header.
- **560 px:** KPI strip is a horizontal scroll with snap points, not a 1-column stack; funnel becomes a vertical stepper; drawer becomes a full-screen dialog; export moves into an overflow menu.
- No page-level horizontal scroll at 390 px; only designated table/funnel scroll regions may scroll horizontally.

### 6.8 Drill-through drawer contract

The drawer is the only way Lens turns a number into work. It must always include:

| Part | Contract |
|---|---|
| **Kicker** | Metric id and name, e.g. `S4 · Time to contain` |
| **Title** | Human sentence, e.g. “Report reviewed 18m after arrival; blocked 42m later” |
| **KV detail** | 3–8 rows: window, value, numerator/denominator, change, sample count, confidence, source event count |
| **Source line** | Exact source: `Event: security.report.reviewed · Rollup: analytics_hourly · Table: analytics_events` |
| **Timeline** | Ordered events with time, event type, severity, and a `View event` link where allowed |
| **Actions** | Contextual, permission-gated: `Open message list`, `Open trace`, `Tune rule`, `Block sender`, `Set quota`, `Review hold`, `Download evidence pack`, `Create report` |
| **Footer** | `Copy link` (state-preserving URL), `Close`, and `View methodology` |

Rules: every action must be real; no disabled “coming soon” buttons. If a user lacks permission, hide the action and show a one-line reason. The drawer is a dialog with focus trap, `Escape` to close, and focus returns to the triggering row/segment. Opening a drawer must not clear filters or refetch unrelated slices.

### 6.9 Community teaser component

- Component: `.lens-teaser` wraps the real widget; `peek` is the tenant’s own 30-day, single-domain data, visually blurred with `filter: blur(3px)` and `pointer-events: none`.
- `lock-overlay` is a centered card with a lock icon, one sentence (“Security correlation across domains and 13 months of history is part of Alt8Mail Lens.”), the three most valuable locks, and `Upgrade to Lens` + `Compare editions`.
- The teaser appears only when the license service says `analytics` is absent. It never appears for Business/Enterprise with the key.
- Teaser data must come from the same API `details.teaser`, not hard-coded demo numbers, so the customer sees their own problem.
- No full-page takeover, no modal on first visit, no blocking of the rest of the admin console. The community page remains useful.

### 6.10 Accessibility (WCAG 2.2 AA)

- Funnel stages are `<button>` elements inside an ordered list; `ArrowLeft/Right` moves focus, `Home/End` jumps, `aria-current="stage"` on the focused stage, `aria-label` includes count and conversion.
- Table rows that drill are keyboard-focusable (`tabindex="0"`), respond to `Enter`/`Space`, and expose `aria-haspopup="dialog"`.
- Focus-visible ring uses the existing `--focus` token at ≥2 px; never remove outlines.
- Drawer: `role="dialog"`, `aria-modal="true"`, labelled by title, focus trap, `Escape`, focus returned to trigger.
- Toasts are `role="status"` / `aria-live="polite"`; errors `role="alert"`.
- Color is never the only carrier: severity has icon + label; funnel stages have count + label; charts have legends and a table-view toggle.
- Charts include a “View as table” action and an `aria-description` naming the time window and source.
- Minimum target size 24×24 px (WCAG 2.2), 44×44 for primary buttons.
- Test with keyboard-only, 200% zoom, reduced motion, high contrast/forced colors, and screen reader landmarks.

### 6.11 Performance budget

- LCP < 2.5 s on a warm admin session, INP < 200 ms, CLS < 0.1 at 1440 px and 390 px.
- First contentful paint uses cached rollups; no raw `analytics_events` scan on page load.
- Every read endpoint p95 < 300 ms with 13-month hourly/daily rollups and tenant/time indexes; cold backfill is a background job.
- Charts render ≤ 400 points; aggregate beyond that. Tables page 50 rows and virtualize beyond 200.
- Export and evidence packs are asynchronous; the page never blocks > 2 s.
- Cache: `ETag`, `private, max-age=60`; invalidate on window/filter change or explicit refresh.

---

## 7. Packaging & enforcement

### 7.1 Feature keys and plan matrix

Existing key: `analytics` (already in the catalog). Implemented sub-keys for the moat, so a customer can hold Enterprise without the compliance pack or warehouse. A license that carries only `analytics` receives the core Security, Deliverability and Cost tabs; compliance, benchmarks and warehouse surfaces return a structured `feature_required` teaser until their key is present:

| Key | Capability | Community | Business | Enterprise |
|---|---|---|---|---|
| `analytics` | Security, deliverability, cost core, 13-month rollups, drill-through | teaser only | yes | yes |
| `analytics_compliance` | Compliance coverage + signed evidence packs | no | optional | yes |
| `analytics_benchmarks` | k-anonymised cohort benchmarks | no | optional | yes |
| `analytics_warehouse` | scheduled signed digests, warehouse/API export | no | optional | yes |

If the owner does not want four keys, collapse into one `analytics` key and treat compliance/warehouse as edition packaging. The plan defaults to the four-key split because it matches the “unique feature key” principle already established.

### 7.2 Exact plan-check integration points

1. **Go analytics handlers** — `requireAnalytics(feature)` middleware after `adminRequirePermission`; checks `host.Entitled("analytics")` (or sub-key) and writes the structured teaser on failure. One wrapper, no per-handler duplication.
2. **Export endpoints** — `POST /admin/analytics/export` checks `analytics_warehouse` before enqueue; direct CSV download checks `analytics` and `analytics_warehouse`.
3. **Evidence-pack generation** — `POST /compliance/evidence-pack` checks `analytics_compliance` before creating the job; signing worker rechecks at execution in case the license changed.
4. **Scheduled-report delivery** — scheduler worker checks `analytics_warehouse` before each run; a lapsed license marks the schedule `paused_plan` and sends one notice, not a loop.
5. **Warehouse sync** — sync worker checks `analytics_warehouse` at start and every batch; stops cleanly on revocation.
6. **API keys** — scoped keys include `analytics.read`, `analytics.export`; the key creation UI checks the feature at issue time and every call rechecks the license.
7. **UI** — route guard checks `state.license.features` plus seat status; direct hash links render the teaser, not a broken page. No client-side entitlement is trusted by the server.

### 7.3 Behavior when over plan / not entitled

- Read endpoint: `403 ANALYTICS_PLAN_REQUIRED` with `details.teaser`; the UI renders the teaser overlay and keeps the page chrome.
- Window/retention over plan: `403 ANALYTICS_WINDOW_NOT_ALLOWED` with `teaser.locks`; the time-window control disables unsupported choices with a lock.
- Export over plan or over quota: `403` / `413` with a human sentence and an upgrade or async alternative.
- Scheduler/worker: pause, mark `paused_plan`, emit `plan.limit_hit`, and keep data intact for reactivation.
- Never return `500` for an entitlement reason; never show a raw JSON blob or a blank chart.
- Log `plan.limit_hit` with `tenant_id`, `feature`, `endpoint`, `plan`, `window`, `requested_limit`, `occurred_at`. This is upsell analytics and must not include report content.

### 7.4 Billing and usage events

| Event | When | Payload fields | Destination |
|---|---|---|---|
| `analytics.api_call` | every successful paid read | tenant, plan, endpoint, window, rows, latency_ms | usage meter, internal billing rollup |
| `analytics.export` | export enqueue + completion | tenant, dataset, format, rows, bytes, duration, status | usage meter, `analytics_events` |
| `report.delivered` | scheduled digest sent | schedule id, format, recipients, bytes, signed, status | usage meter, audit |
| `plan.limit_hit` | every blocked call | tenant, feature, endpoint, reason | upsell analytics, not customer audit |
| `analytics.evidence_pack` | pack generated | pack type, bytes, signature key, matter | audit + compliance usage |

Metering is append-only and idempotent by `(tenant, event_type, source_id)`. The billing rollup runs hourly; it never queries raw events per request.

---

## 8. Build order (value per engineering dollar)

### Phase 0 — Event and rollup foundation

**Implementation status:** built in `backend/internal/analytics`, migration `0128_analytics_foundation`, with emission wired into the existing admin audit, user audit, AI usage, add-on, mail, storage and Control audit paths. The internal health endpoint is `GET /admin/api/analytics/_health` and is system-admin only.

**Value:** every later slice becomes cheap; the current page gets real history.
**Deliverables:**
- `analytics_events` migration, monthly partitions, append-only trigger, grants.
- `analytics_hourly`/`analytics_daily` migrations, `dim_hash` canonicaliser, rollup worker, retention worker.
- Typed Go `analytics.Emit` helper and event structs.
- Emit `mail.*`, `admin.*`, `auth.*`, `host.*` first; add `security.*`, `ai.*`, `addon.*`, `storage.*`.
- One-time 30-day backfill from existing tables.
- Internal `/admin/analytics/_health` (not customer-facing) showing event lag, rollup lag, dropped events.
- No customer-facing Lens UI except a “Data foundation” status callout hidden behind a dev flag.
**Dependencies:** migrations 0127+; Control deploy path access; no new collector.
**Exit criteria:** 7 consecutive days of event/rollup reconciliation within 1%; no mail/auth latency regression >2 ms p95; append-only test passes; partition maintenance dry run passes; backfill idempotence test passes.
**Community tease:** none yet; the existing Usage analytics page remains until Phase 1.

### Phase 1 — Security funnel and anomalies

**Implementation status:** built in `backend/internal/httpapi/admin_analytics_lens.go` and `admin/lens.js` with `0129_analytics_lens`; security funnel, KPIs, anomalies, sender intelligence, structured teaser and drill-through drawer are live.

**Value:** the strongest paid story and the clearest CISO decision.
**Deliverables:** S1–S10 metrics, security endpoints, Security view, funnel/drawer, anomalies, teaser component v1.
**Dependencies:** Phase 0; security report/blocklist emitters; RBAC `analytics.read`.
**Exit criteria:** funnel reconciles to raw events at three sample windows; p95 API <300 ms; every funnel stage drills; plan-locked test returns teaser; a11y keyboard test passes; mobile 390 px passes.
**Community tease:** first funnel stage + 5 KPIs, remaining stages blurred, upgrade CTA.

### Phase 2 — Deliverability and change correlation

**Implementation status:** built; `/analytics/deliverability`, `/analytics/health` and `/analytics/changes` return scorecard, queue, auth, SIEM, change stories and duration metrics. Control already propagates `correlation_id`; the Lens drawer labels correlation confidence.

**Value:** turns daily ops pain into a root-cause view and makes the ±60 min correlation real.
**Deliverables:** O1–O9, deliverability/health/changes endpoints, change-story drawer, correlation id propagation in Control.
**Dependencies:** Phase 0 `host.*` events; cert/deploy/restart/config hooks; mail events.
**Exit criteria:** a test deploy produces one correlation story with exact id; temporal join labeled; queue p95 matches Control trace; API p95 <300 ms; no false causal copy in UI.
**Community tease:** scorecard for one domain, queue/auth locked, change correlation locked.

### Phase 3 — Cost and capacity

**Implementation status:** built in `admin_analytics_cost.go`; C1–C8, storage forecast, AI spend/saved-time estimates, budget burn and quota-near users are returned with source tooltips and estimated flags.

**Value:** CFO renewal and capacity decisions; links storage/AI spend to the edition.
**Deliverables:** C1–C8, cost/forecast endpoints, Cost view, quota drill, methodology drawer, labeled AI saved-time estimate.
**Dependencies:** billing/allocation source (decision §9), AI cost data, storage samples.
**Exit criteria:** every number has a source tooltip; forecast error backtest is reported; quota-near list matches user counts; no raw mailbox scan on page load; plan-locked test.
**Community tease:** storage used + AI spend visible, allocation/forecast locked.

### Phase 4 — Compliance evidence packs

**Implementation status:** built in `admin_analytics_compliance.go`; L1–L5 coverage/exclusions, Ed25519 signing with a sealed private key, SHA-256 manifest, download headers and public-key listing are implemented and signature-verified in tests.

**Value:** legal/compliance buyer, high willingness to pay, defensible audit artifact.
**Deliverables:** L1–L6, compliance endpoint, coverage/exclusions, evidence-pack job, signing, download/verification page, retention.
**Dependencies:** Phase 0 audit events; legal hold/eDiscovery/offboarding sources; signing key decision §9.
**Exit criteria:** pack manifest lists every source/query/window/hash; signature verifies with published key; pack generation is idempotent; coverage excludes are explainable; RBAC/legal tests pass.
**Community tease:** coverage summary only; pack CTA locked.

### Phase 5 — Benchmarks, forecasts, scheduled digests, warehouse, API

**Implementation status:** built in `admin_analytics_reports.go`, `admin_analytics_reports_worker.go` and `analytics_api.go`; opt-in k-anonymised benchmarks suppress below 20 tenants, forecasts persist snapshots and report MAPE, the worker signs and persists digests and pauses on a lapsed warehouse key, CSV/JSON exports are stored with SHA-256, and scoped Bearer keys serve `/api/analytics/v1/summary`. `analytics.api_call`, `analytics.export`, `analytics.evidence_pack` and `plan.limit_hit` are metered. Parquet and destination warehouse sync remain Phase 5.1 per §9.

**Value:** the moat and the enterprise uplift; expands the buyer from one admin to the executive team and auditors.
**Deliverables:** P1–P5, benchmark suppression tests, forecast accuracy tracking, report scheduler/signing, CSV/JSON/Parquet export, warehouse sync, scoped API keys.
**Dependencies:** 13 months of paid rollups; k-anonymity cohort of ≥20 tenants; signing key ownership; billing meters.
**Exit criteria:** k-anonymity test proves suppression below 20 tenants; forecast accuracy report exists; signed digest verifies; export idempotent and resumable; API rate/plan tests pass; no tenant identifiers in benchmark payloads.
**Community tease:** blurred benchmark card and one example digest; no export/API.

**Sequencing rule:** do not start Phase 1 UI before Phase 0 reconciliation is green. Do not start Phase 5 until at least 20 paid tenants have opted into benchmarks; otherwise ship the UI with a “cohort forming” empty state.

**Rough effort (relative, not a commitment):** Phase 0 **L**, Phase 1 **L**, Phase 2 **M**, Phase 3 **M**, Phase 4 **M**, Phase 5 **L**. The highest value per engineering dollar is Phase 0 → Phase 1 → Phase 2; cost and compliance can be sold before Phase 5.

---

## 9. Risks and open questions

| # | Decision | Risk if wrong | Recommendation | Blocking? |
|---|---|---|---|---|
| 1 | Raw/rollup retention cost at scale | 13-month hourly rollups can grow faster than mail volume; partition maintenance becomes an incident | Raw 90d paid, hourly/daily 13m; compress/detach monthly; measure bytes/tenant/month in Phase 0 and re-decide after 30 days | **Yes** before Phase 0 schema freeze |
| 2 | k-anonymity enforcement | Benchmark can leak a small tenant or expose a competitor | `COUNT(DISTINCT tenant_id) >= 20` per cell; opt-in; round counts; suppress below threshold | **Yes** before Phase 5 |
| 3 | Mandatory correlation sources | Weak correlation produces false stories and erodes trust | Mandatory: deploy, cert reload, service restart, config change. Optional: backup, add-on install, tenant policy. Enforce `correlation_id` on mandatory `host.*` events | Yes before Phase 2 |
| 4 | Evidence-pack signing key ownership | Legal artifact cannot be verified independently; key custody is unclear | Platform signing key with published `kid` and offline verification tool; customer KMS as later option. Owner must choose custody | **Yes** before Phase 4 |
| 5 | Warehouse export format first | Parquet-first delays value; CSV-first may not satisfy BI teams | CSV + JSON async export first; Parquet in Phase 5.1; warehouse sync after the first paid design partner validates schema | Yes before Phase 5 |
| 6 | Benchmarks opt-in per tenant or per region | Regional-only opt-in may be unrepresentative; per-tenant opt-in may never reach 20 | Per-tenant opt-in, region + seat-band cohort. Default off. Publish only aggregate percentiles | No, if the UI can show “cohort forming” |
| 7 | PII policy for raw events | Actor emails, IPs and sender addresses in analytics can become a privacy incident | Raw actor email stays in the source table; `analytics_events` stores `actor_email_hash`; IP only for security events; no message content; legal review before Phase 0 freeze | **Yes** before Phase 0 |
| 8 | Community teaser data policy | Free page could leak enough paid intelligence to reduce upgrade intent | Own tenant, own 30 days, single domain, 5 KPIs, one funnel stage; no cross-domain, no benchmarks, no export | No, recommend as written |
| 9 | Price anchors | Packaging can anchor too low or too high before value proof | Start with the §2.3 ranges for design-partner conversations; do not publish final prices until Phase 2 pilot | No, but needed before sales |
| 10 | Product name | “Analytic Insight” is awkward; late rename is expensive | Ship **Alt8Mail Lens**; keep `analytics` as the internal feature key | No, recommend now |

Additional risks:

- **Event volume:** mail events can be 10–50× admin events. The batched emitter and partition budget must be tested at 10× staging volume before Phase 1.
- **Reconciliation drift:** every view must show `sample_count` and a source tooltip; a number that cannot be reconciled is removed, not hidden.
- **RBAC leakage:** cost and compliance views must be separately permissioned; `analytics.read` alone must not expose legal matters or billing allocation.
- **Cardinality explosion:** unknown dimensions go to `other`; the rollup worker rejects >10,000 distinct dim hashes per tenant/day.
- **Clock skew:** all correlation windows use server UTC and a documented ±60m; never trust client timestamps.
- **License revocation mid-job:** workers recheck entitlement and stop cleanly; scheduled reports pause, exports expire, no partial signed pack is delivered.
- **Backfill load:** run backfill in 1-hour chunks with a progress table; pause on DB latency >50 ms p95.

---

## 10. Definition of Done checklist

### Engineering
- [ ] `analytics_events`, `analytics_hourly`, `analytics_daily` migrations are typed, partitioned, indexed and tested for append-only behavior.
- [ ] Event taxonomy is implemented as typed Go structs with required-attribute validation; no ad-hoc maps.
- [ ] Every existing emitter in §3.6 is wired and idempotent; no new collector unless documented.
- [ ] `correlation_id` is generated/propagated by all mandatory Control changes and surfaced in the change story.
- [ ] Rollup and retention workers are tested for late events, duplicates, tenant deletion and partition boundaries.
- [ ] k-anonymity ≥20 suppression is tested with 19 and 20 tenants; no tenant identifiers in benchmark responses.
- [ ] Every endpoint has plan/RBAC tests for community, Business, Enterprise-without-pack, and Enterprise-with-pack.
- [ ] No duplicated metric formulas or SQL: one typed query layer serves views, exports, digests and evidence packs.
- [ ] p95 latency budgets are measured under seeded 13-month rollups; no raw scan on page load.
- [ ] Export, evidence-pack and report jobs are idempotent, resumable and expire safely.
- [ ] `go test`, `go vet`, frontend syntax/unit tests and migration tests pass; no new lint warnings.

### Design and UX
- [ ] All five views follow the §6 anatomy and reuse the existing design system tokens/components.
- [ ] Every view implements empty, loading, error, no-data, over-budget and plan-locked states.
- [ ] Responsive behavior verified at 1100, 1000, 860 and 560 px; no horizontal page scroll at 390 px.
- [ ] The drill-through drawer contract is complete for every chart, table row, KPI and alert.
- [ ] Every chart has a table view; every number has a source tooltip; every alert has an action.
- [ ] The community teaser uses the tenant’s own data and is gated by the license service.
- [ ] Dark, light, German and RTL layouts pass; all new strings are translated.

### Accessibility
- [ ] Keyboard-only pass on funnel segments, tables, drawers, time window and export.
- [ ] `aria-current`, dialog focus trap, Escape, focus return, live-region toasts verified.
- [ ] Contrast, 200% zoom, reduced motion and forced-colors checks pass.
- [ ] Screen reader names the chart window, source and drill action.

### Product and operations
- [ ] `docs/plans/analytics-paid-tier.md` is updated to match what shipped; no stale phase claims.
- [ ] Free-tier teaser is live and never shows a broken page.
- [ ] `plan.limit_hit`, `analytics.api_call`, `analytics.export` and `report.delivered` are metered and tested.
- [ ] Evidence pack verification instructions and public key id are documented.
- [ ] Staging has a reissued license with the analytics keys and a seeded 13-month dataset for all four buyer views.
- [ ] No raw message bodies, prompts, secrets or full recipient lists appear in analytics payloads.
- [ ] Release notes, license catalog and packaging copy are updated.

---

**Approval gates:** this plan is docs-only. No schema, emitter, endpoint, UI or license change starts until the owner approves the plan and answers the blocking decisions in §9, especially retention, PII policy, correlation sources, signing key custody and export format.
