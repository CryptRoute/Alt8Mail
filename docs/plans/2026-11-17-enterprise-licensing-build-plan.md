# Enterprise Licensing Build Plan

Date: 2026-11-17
Source architecture: `docs/plans/2026-11-17-enterprise-licensing-architecture.md`
Status: accepted by owner. Build in this order. Each phase must leave the
product releasable and the OSS core fully usable.

## Phase 0 — Trust anchor, catalog, community cap, upgrade surface

Goal: make the current public build honest and server-enforced before the
portal exists.

### 0.1 Compile-time license trust anchor

- Add a build-time public key variable in `internal/licensing` populated by
  `-X` at build time.
- Use it for webmail and Control verification.
- Allow the existing environment key only in development/test or with the
  explicit `*_LICENSE_ALLOW_CONFIG_KEY=1` migration switch.
- Expose the trust-anchor source in the license status (`builtin`, `config`,
  `missing`) so the UI can warn.
- Inject the key from `A8M_LICENSE_PUBLIC_KEY` in `scripts/build-release.sh`
  and the GitHub release workflow.
- Tests: builtin wins over config; config is rejected in production; missing
  anchor disables paid licenses but never core mail.

### 0.2 Canonical paid-feature catalog

- Extend `internal/licensing/features.go` into one catalog with key, label,
  group, plan and upgrade metadata.
- Add the ten missing keys: `sso`, `saml`, `scim`, `white_label`,
  `shared_inbox`, `shared_drafts`, `team_templates`, `automation`,
  `mail_merge`, `booking_pages`.
- Fix `campaign_tracking` so the campaign report uses its own key, with a
  compatibility decision for existing licenses.
- Expose the catalog in webmail entitlements and Control license status.
- Tests: every paid key has metadata; no duplicate keys; catalog includes every
  key used by `entitled(...)`.

### 0.3 Twenty-five-user community seat policy

- Add `communitySeatLimit = 25`.
- Effective limit: valid/grace license seats; otherwise 25.
- Community is global across tenants; a tenant-scoped license limits only its
  tenant while valid/grace.
- Enforce in webmail/admin/SCIM (already transactional) and in Control
  mailbox create, status activation, postmaster provisioning, shell import and
  sync import.
- Remove the Control operational override for the community edition.
- Add a defense-in-depth PostgreSQL trigger/constraint.
- Existing over-limit users stay active; new activations are blocked.
- Tests: 25/26 through every path, concurrent activation, expiry fallback,
  tenant scope, over-limit grandfathering, direct SQL documented as a bypass.

### 0.4 Close paid gate gaps

- Gate Control backup/restore with a paid `backup_restore` entitlement.
- Add and gate `data_residency` and `client_encryption` only after the product
  decision; until then document them as ungated.
- Decide API keys/webhooks: OSS or paid. Recommended OSS for adoption; if paid,
  gate the admin API and webhook routes.
- Add a route/worker coverage test that lists every paid route and asserts
  unlicensed returns a structured `FEATURE_REQUIRED`, valid license allows and
  expired disables.

### 0.5 Community upgrade surface

- Control License page: community 25-seat meter, feature catalog, plan
  comparison, trial/upgrade CTA, token upload, trust-anchor/source notice.
- Webmail/admin license gates: structured `FEATURE_REQUIRED` with label,
  feature key and upgrade URL.
- Add `ALT8MAIL_LICENSE_PORTAL_URL` and `CONTROL_LICENSE_PORTAL_URL`.
- No dead ends, no hidden paid features; show the value and the upgrade path.

### 0.6 Verification

- Go unit/integration tests for trust anchor, catalog, seats, gates and UI
  contract.
- PostgreSQL migration smoke and rollback.
- Full `go test ./...`, `go vet ./...`, `npm test`, version checks.
- Staging upgrade test after the next release.

## Phase 1 — Private enterprise module boundary

Goal: make paid implementations absent from the public source without a
big-bang rewrite.

- Define public extension interfaces for feature catalog, route registration,
  worker registration, paid UI descriptors and seat policy.
- Add a public stub provider used by the community build.
- Create the private module repository/workspace (separate from this repo) and
  an enterprise build entry point that imports the core plus the private module.
- Move one self-contained paid slice first (recommended: AI governance or
  compliance) and prove gating, builds and signed artifacts.
- Add a signed-release build pipeline with checksums and a public verification
  key.
- Keep the OSS build free of private imports; CI must fail if it references
  them.

## Phase 2 — Licensing portal MVP (private workspace)

Goal: issue, reissue, trial and bill licenses without a manual signing script.

- Create `alt8mail-licensing` private workspace/repository.
- Portal web: pricing, upgrade, sign-in, license download, trial signup.
- Portal API: organizations, plans, seats, subscriptions, deployments,
  licenses, reissue, audit.
- Signer: isolated Ed25519 signing service backed by KMS/HSM; no key export.
  Development key only in local test fixtures.
- Stripe checkout, invoices, subscription webhooks, seat upgrades.
- License schema v2 with `kid`, plan, limits, deployment ID, trial and grace.
- Admin console: customer lookup, reissue, revoke, key rotation, audit.
- End-to-end test: buy/trial -> sign -> upload -> product verifies -> seat meter
  -> reissue.

## Phase 3 — Distribution, trials, detection and support

Goal: make enterprise distribution and renewal operationally complete.

- Signed enterprise tarballs/binaries; checksums; release channel.
- Trial tokens with short expiry and feature limits.
- Optional privacy-reviewed usage heartbeat: license ID, deployment ID,
  version, active seats, feature counts; no mail content. No kill switch.
- Deployment binding (`deploymentId`) for support and overage detection, not as
  a hard security boundary.
- Key rotation/revocation, old-key verification window and portal audit.
- Support bundle shows license ID/trust anchor without secrets.
- Document the honest limits: public source and root access cannot be made
  tamper-proof; paid code privacy and commercial terms are the real boundary.

## Guardrails

- Never commit a private signing key, Stripe secret or portal database dump.
- Never make core mail, backup/export, login or data access depend on a license
  server.
- Never hide a paid feature without a visible upgrade path.
- Never claim the community seat cap is technically unbypassable.
- Every paid route is enforced server-side, not by UI alone.
- Every phase ships with tests and a rollback path.
