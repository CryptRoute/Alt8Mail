# Enterprise Extraction Inventory

Date: 2026-11-17
Source: `docs/plans/2026-11-17-enterprise-licensing-architecture.md`
Build plan: `docs/plans/2026-11-17-enterprise-licensing-build-plan.md`

This inventory tracks the paid feature catalog against the private enterprise
module. The extension host, community stub, worker/UI/seat-policy hooks, CI
guard, signed enterprise release and isolated signer are done, and every paid
implementation in the catalog now lives in the private module.

## Already private

| Feature key | Module | Notes |
|---|---|---|
| `security_awareness` | `alt8mail-enterprise/phishing.go` | Campaigns, targets, public landing pages, admin routes. |
| `audit_export` | `alt8mail-enterprise/siem.go`, `audit_export.go` | SIEM webhook worker and signed audit bundles. |
| `ediscovery` | `alt8mail-enterprise/legal.go`, `legal_export.go` | Legal holds, discovery, review queues and production exports. |
| `mail_followups` | `alt8mail-enterprise/followups.go` | Follow-up routes, views, reminder worker and bootstrap panel. |
| `recipient_scheduling` | `alt8mail-enterprise/send_time.go` | Recipient-time suggestions and the tenant/user time hooks. |
| `file_governance` | `alt8mail-enterprise/file_governance.go` | File holds, retention, watermarks, share approvals and text index/search. |
| `campaign_tracking` | `alt8mail-enterprise/campaign_tracking.go` | Open pixels, click redirects, campaign report and outbound HTML hook. |
| `crm_sync` | `alt8mail-enterprise/crm.go` | HubSpot, Salesforce, Zoho and Pipedrive adapters and admin routes. |
| `mail_merge` | `alt8mail-enterprise/mail_merge.go` | Merge drafts, CSV recipients, queueing, suppressions and unsubscribe. |
| `booking_pages` | `alt8mail-enterprise/booking.go` | Public booking pages, slots, confirmations and cancellation. |
| `team_templates` | `alt8mail-enterprise/team_templates.go` | Team template CRUD, rendering and version snapshots. |
| `template_gallery` | `alt8mail-enterprise/gallery.go` | Curated gallery install and payment-link policy checks. |
| `shared_drafts` | `alt8mail-enterprise/shared_drafts.go` | Team draft leases, versions, comments and payload validation. |
| `deliverability` | `alt8mail-enterprise/deliverability.go` | DMARC ingestion, summary and mailbox poller. |
| `analytics` | `alt8mail-enterprise/analytics.go` | Tenant usage, storage and send analytics. |
| `support_ops` | `alt8mail-enterprise/support_ops.go` | Support bundle and optional telemetry. |
| `automation` | `alt8mail-enterprise/automation.go` | Rule builder, Sieve compilation, worker and auto-reply. |
| `shared_inbox` | `alt8mail-enterprise/team_inboxes.go`, `admin_team_inboxes.go` | Team queues, assignment, SLA, presence, watchers and admin management. |
| `ai_budget` | `alt8mail-enterprise/ai_budget.go` | Monthly AI budget hooks and usage endpoint. |
| `ai_triage` | `alt8mail-enterprise/ai_triage.go` | Message classification and feedback. |
| `ai_obligations` | `alt8mail-enterprise/ai_obligations.go` | Obligation extraction and task creation. |
| `ai_search` | `alt8mail-enterprise/ai_search.go` | Natural-language mailbox and file search. |
| `ai_meeting_prep` | `alt8mail-enterprise/ai_insights.go` | Sender profiles and meeting briefs. |
| `office_ai` | `alt8mail-enterprise/office_ai.go` | Document summaries, rewrites and questions. |
| `ai_policy_assist` | `alt8mail-enterprise/ai_policy_assist.go` | DLP classification suggestions and overrides. |
| `mcp_governance` | `alt8mail-enterprise/mcp.go`, `mcp_actions.go` | OAuth, scopes, rate limits and write approvals. |
| `sso` | `alt8mail-enterprise/sso.go` | OIDC authorization-code flow and session bridge. |
| `saml` | `alt8mail-enterprise/saml.go`, `saml_flow.go` | SAML SP metadata, start and ACS bridge. |
| `white_label` | `alt8mail-enterprise/branding.go` | Logo, legal/support URLs, attribution hiding and webmail hostname ownership. |
| `byok` | `alt8mail-enterprise/byok.go` | Customer key ceremony, secret/blob seal-open hooks and admin routes. |
| `dlp_advanced` | `alt8mail-enterprise/dlp.go`, `dlp_detectors.go`, `dlp_simulation.go` | Outbound DLP engine, detectors, redaction, simulation and false-positive review. |
| `backup_restore` | `alt8mail-enterprise/control_restore.go`, `control_restore_api.go` | Control-plane archive restore, mailbox restore jobs and restore status. |
| `migration` | `alt8mail-enterprise/mail_import*.go` | Import jobs, credential sealing, destination account creation, IMAP/POP3/Gmail/Graph fetchers, cursor persistence, recovery worker and fidelity reports. |
| `scim` | `alt8mail-enterprise/scim.go`, `scim_users.go`, `scim_groups.go` | Provisioning tokens, SCIM discovery/user/group lifecycle behind the `SCIMAccess` bridge; core keeps the group store and shared role recomputation. |

## Still public

All paid feature keys in the catalog are now implemented in the private
enterprise module. Core keeps only the extension host, entitlement gates,
community defaults and the group/role store that the admin console uses.

## Migration order

1. Keep every removed route behind its existing entitlement gate in the
   enterprise build and keep a community `404` or `FEATURE_REQUIRED` behavior.

## Non-negotiable checks per extraction

- `go build ./...`, `go vet ./...`, full `go test ./...` in the public core.
- `build-enterprise.sh` with `-tags enterprise` and the private tests.
- `scripts/check-community-imports.sh` still passes.
- Signed enterprise tarball and checksum/signature verification still pass.
- No core mail, login, backup/export or data access may depend on a paid
  module; core hooks must default to the community behavior.
