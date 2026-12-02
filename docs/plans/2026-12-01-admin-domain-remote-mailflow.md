# Admin domain management, remote domains and mail flow

Date: 2026-12-01

## Goal

Deliver a dedicated domain management page, remote-domain policy with a
non-editable `*` default, and organization mail-flow settings whose backend
logic is enforced in webmail, SMTP submission and delivery.

## Data contracts

- `mail_domains` gains `domain_type` (`authoritative|internal_relay`),
  `accept_subdomains`, `allow_outbound` and `relay_connector_id`.
- Existing domains are backfilled as authoritative, subdomain-off and
  outbound-enabled.
- `remote_domains` stores exact and wildcard policies with reply type, automatic
  replies, automatic forwarding, delivery/NDR/meeting-forward reports, rich-text
  mode, MIME and non-MIME charsets, priority and notes. Every tenant receives a
  non-editable `*` row. A trigger seeds the row and mail-flow settings for new
  tenants.
- `tenant_mail_flow_settings` stores plus addressing, alias sending, SMTP AUTH,
  reply-all protection thresholds, recall controls and recall age.
- `mail_flow_reply_all_events`, `mail_flow_blocks` and `message_recalls` hold the
  enforcement/audit state.

## API

- `GET /admin/api/domains/{id}` returns the domain, DNS records, routing
  settings and 30-day analytics.
- Domain create/update accepts the routing fields and validates that an internal
  relay domain has an enabled outbound connector.
- `GET|POST|PATCH|DELETE /admin/api/remote-domains` manages policies. The `*`
  row rejects update and delete.
- `GET|PUT /admin/api/mail-flow/settings` validates and audits the mail-flow
  controls.
- `POST /api/messages/{id}/recall` recalls a message for same-tenant internal
  mailboxes only, honoring read/alerts/age settings and returning per-recipient
  outcomes.

## Enforcement

- Authoritative domains reject unknown recipients; internal relay domains are
  accepted through Postfix relay maps and route known recipients to LMTP and
  unknown recipients through the selected connector transport.
- Subdomain acceptance is applied to Postfix domain/recipient lookups and user
  domain validation.
- Outbound sending and alias sending are checked in webmail and the SMTP policy
  daemon.
- Remote-domain policy controls MIME rich-text/charset output, receipt headers,
  auto-reply/auto-forward/DSN/meeting-forward suppression in the milter, and
  Sieve forwarding is marked with `Auto-Submitted: auto-forwarded`.
- Reply-all protection records high-recipient events, blocks the sender domain
  for the configured duration, and applies to webmail and authenticated SMTP.
- Recall only resolves local same-tenant mailboxes and updates recipient
  notifications.

## UI

- `#/domains/{id}` dedicated page: analytics metrics/chart, routing form, DNS
  records with copy-type/copy-value, default-domain marker and responsive
  stacking.
- **Remote domains** under Mail Management: default row, table and five-step
  wizard using the shared horizontal-step modal shell.
- **Mail flow** under Mail Management: compact settings sections and savebar.

## Verification

- Go build/tests: `internal/httpapi`, `internal/control`, `internal/flowd`,
  `internal/remotedomain`.
- Phrase gate and version gate.
- Playwright harness: domain detail, add-domain modal, remote table and complete
  five-step wizard save, mail-flow page, desktop/mobile/German, zero page or
  console errors.

## Staging

Migration `0125_domain_remote_mailflow` is applied. The feature binaries,
admin/webmail static bundles and locale catalogs are deployed to
`172.17.10.71`; the `relay_domains`/`transport_maps` Postfix maps are activated,
`postfix check` passes and the services were restarted. Backups are under
`/opt/a8m/backups/20261201-domain-flow` and
`/opt/a8m/backups/20261201-postfix`. Temporary internal-relay test rows used for
map verification were removed.

## Follow-up UI pass (2026-12-01)

- **Mail flow** is now a read-only review surface with four sections and an
  **Edit settings** modal. The old direct-edit page and the phrase “Community
  mail-flow controls” are gone. Saving the modal returns to the updated review.
- **Every modal Cancel** works. The group and connector wizards were binding the
  click event object as the modal id; both now call `closeModal()` explicitly.
  Other modal footers were audited and use the shared layer binding.
- **Organization settings** was rebuilt as a branded hero, profile-readiness
  meter, grouped cards, live webmail sign-in preview and an at-a-glance/security
  side rail. The save bar is static on mobile.
- **Storage policy → Domain overrides** now reads `mail_domains` instead of the
  legacy `domains` table, so the selector lists every local mail domain and
  excludes remote-domain policies. The PUT validator uses the same table.
- **Internal relay without a connector**: the relay selector gains a **Default**
  option (Postfix delivers internally). Empty connector is accepted by the API,
  stores `NULL`, and the Postfix transport map falls back to `smtp`. A temporary
  verified relay domain with no connector returned `smtp` from
  `postmap -q`, appeared in `relay_domains`, and was absent from
  `virtual_mailbox_domains`.
- **Domain deletion**: the dedicated domain page exposes **Delete domain** for
  non-primary domains, with a danger confirmation. The API rejects primary
  domains and domains that still contain mailboxes.
- **Enterprise features**: every gated view and catalog capability now renders a
  marketing-quality showcase with a dark hero, sample admin screen, three
  reasons, three adoption steps, a field note and trial/compare actions. The
  catalog itself is available in the community edition and falls back to a
  built-in list when the license snapshot has no feature metadata.
- **Verification on staging** with the owner account: settings rendered with no
  horizontal overflow and saved successfully; the storage selector listed
  `atlmail.dev.alt8.network` and `testingit.com` and excluded `*`; a domain
  override was saved and removed; mail-flow review and edit modal worked;
  group, connector, add-domain, mail-flow and confirmation Cancel all closed;
  a disabled connector was created and deleted; a user was created; a test
  internal-relay domain using Default was created, inspected and deleted.
  Mobile 390 px and dark mode had no overflow or console errors.
- Regenerated the console phrase catalog (483 new phrases), translated all 33
  runtime catalogs with the Bing fallback, and passed the full console phrase
  gate and version gate. German settings, mail-flow review and Enterprise
  showcase were re-checked in the browser with zero errors.

## Policy, audit and AI workspace pass (2026-12-02)

- Shared page-purpose icon/text alignment fixed.
- Policies now sit on a white sheet beside the floating nav, with grouped
  section headings and dividers; older `form-section` enterprise markup is
  supported too.
- Audit log gained actor/action/IP/date/context filters, action facets,
  server-side pagination, filter-aware exports, action/actor/IP table styling
  and a full event-detail modal. Date filters accept the browser timezone.
- Migration `0126_ai_provider_insights` adds provider labels and the
  `ai_usage_events` per-request analytics table.
- AI now supports 10 provider presets plus Other, a test-gated setup modal,
  automatic endpoints, dynamic key-prefix labels, an enabled analytics dashboard
  and webmail config refresh. Encryption copy was updated exactly as requested.
- Enterprise binaries were rebuilt with `-tags enterprise`; 156 new console
  phrases were translated; the mock provider and synthetic analytics rows were
  removed after verification.
