# Alt8Mail Enterprise Licensing, Seat Enforcement and Portal Architecture

Date: 2026-11-17
Status: proposal for owner decision. This document does not change runtime behavior.

## 1. Bottom line

A self-hosted product whose complete source is public cannot make a local license
check or a 25-seat limit impossible to bypass. The operator can edit the source,
replace the binary, change configuration, alter PostgreSQL, or replace the
public key. Any design that claims otherwise is security theater.

The practical split is:

- **Paid feature code must not be in the public source** if you want real
  protection. Keep the open-source core public, put paid implementations in a
  private enterprise module, and distribute signed enterprise builds. This is
  the HashiCorp/GitLab-style open-core boundary.
- **The 25-user community limit remains a commercial and UX boundary**, not a
  cryptographic one. Enforce it consistently in every supported path so honest
  operators cannot exceed it accidentally, make bypass a deliberate act, and
  keep paid features unavailable to someone who only patches the seat counter.
- **The license portal is a separate private service** that signs entitlement
  tokens with a key the customer never receives. The community edition contains
  the upgrade page and token verifier, not the portal, payment code or signing
  key.
- **Do not spend engineering time on obfuscation, anti-debugging, hidden checks
  or encrypted strings.** They do not survive a motivated operator, annoy
  enterprise security reviewers, and add no durable protection.

Pattern A (private enterprise module) plus Pattern D (signed offline license)
is the recommended foundation. Pattern B alone is a speed bump. Pattern C
(signed plugins/WASM) is useful only for optional extensions, not for deeply
integrated mail, compliance and identity features. Pattern D alone is not
protection.

## 2. The current build is easier to bypass than the source-code discussion suggests

The existing verifier is well structured, but the deployment currently allows a
customer to defeat licensing **without modifying source code at all**:

- `ALT8MAIL_LICENSE_PUBLIC_KEY` and `CONTROL_LICENSE_PUBLIC_KEY` are read from
  environment files (`/etc/a8m/app.env`, `/etc/a8m/control.env`). A root
  operator can generate their own Ed25519 key pair, put their public key in
  those variables, sign an `all`/`*` license with unlimited seats, upload it,
  and the product accepts it.
- All paid code is shipped in the public repository. Even after the public key
  is compiled in, `s.entitled()` is a single boolean patch in public source.
- The feature catalog is incomplete. Ten paid checks use keys that are not in
  `licensing.PaidFeatureKeys`: `sso`, `saml`, `scim`, `white_label`,
  `shared_inbox`, `shared_drafts`, `team_templates`, `automation`, `mail_merge`
  and `booking_pages`. Licenses that list only catalog keys will fail these
  checks; the Control page will not report them as missing.
- The 25-user community limit does not exist yet. Without a license,
  `seatEnforced()` returns false and user creation is unlimited.
- System Control mailbox/provisioning actions are explicitly documented as a
  platform-operator override. They can exceed the licensed seat count.
- Several roadmap-paid surfaces have no entitlement gate at all: Control
  backup/restore, data residency policy, client-side encrypted folders, calendar
  resource approvals, a longer undo window and others. `campaign_tracking`
  exists as a key but the campaign report checks `deliverability`.
- Direct PostgreSQL access always bypasses application checks. Root can also
  replace the binary. This cannot be fixed by more local checks.

**Immediate security fix:** compile the vendor public key(s) into the release
binary, support key IDs, and disallow runtime public-key replacement in
production. Allow an override only in explicit development/test builds. This is
necessary but not sufficient; the source is still public.

## 3. Assessment of the four patterns

| Pattern | Verdict | Use |
|---|---|---|
| A. Separate private enterprise module | Strongest practical protection | Recommended long-term. Paid code is not shipped to non-payers. Distribute signed enterprise builds. |
| B. Build tags in the public repo | Speed bump only | Useful as a build mechanism only when the enterprise implementation is private. Not a protection by itself. |
| C. Signed plugins / WASM | Stronger than a local boolean, but complex | Possible for optional add-ons. Not recommended for core mail, compliance, SSO/SCIM or shared-inbox logic. The loader is still patchable. |
| D. Signed offline license + seat claims | Necessary but not sufficient | Required for entitlements, offline activation, seat limits, expiry and the portal. Pair with A. |
| Obfuscation / anti-debug / hidden checks | Poor return on investment | Do not use. It does not stop a determined operator and harms legitimate audits. |

The pasted analysis is directionally correct. Its most important missing point
is that the **verifier trust anchor must be compiled into the binary**; a
configurable public key makes Pattern D meaningless. Its second missing point is
that a 25-seat limit in public source cannot be made tamper-proof; it has to be
designed as enforcement-by-friction plus contract, not as a security boundary.

## 4. Recommended target architecture

### 4.1 Editions

**Community (public source)**
- Core mail, calendar, contacts, files/Cabinet, tasks, notes, DAV, Sieve, PWA,
  basic administration, backups, imports, audit, basic AI with a tenant-provided
  model key, and the OSS MCP seed.
- Maximum **25 active users**. Existing users are never deactivated when a
  license expires or a deployment is downgraded; new activations are refused
  while over the limit.
- Contains the license page, feature catalog, upgrade CTA, token upload and
  trial activation surface. It does not contain the portal, payment logic or
  signing key.
- The public key(s) are compiled into the build. No production env override.

**Enterprise (private module + signed build)**
- Paid identity, team, revenue, AI, compliance and ecosystem modules.
- Signed offline license with seats, features, plan, expiry and grace.
- Distributed as a signed tarball/binary with checksums. Source access only
  under a commercial agreement or escrow, never in the public repository.
- Optional online heartbeat/usage reporting for customers who want revocation
  and support telemetry. Air-gapped deployments use long-lived offline tokens
  and signed usage reports. Core mail never depends on a network call.

### 4.2 Repository and build split

Recommended:

```
CryptRoute/Alt8Mail                 public core, interfaces, OSS features
CryptRoute/Alt8Mail-enterprise      private Go module with paid implementations
CryptRoute/Alt8Mail-licensing       private portal, signer, plans, billing, admin
```

The core exposes stable interfaces for paid registration:

- feature catalog and entitlement checks
- HTTP route registration for enterprise modules
- background-worker registration
- paid UI asset registration or a server-provided feature descriptor
- seat-policy extension point and audit hooks

The enterprise build imports both the core and the private module. The public
build links a stub provider that registers only the upgrade surface.

This is a large refactor. Do it in slices, starting with the most self-contained
paid packages (AI governance, compliance, analytics, CRM) and finishing with
deeply integrated SSO/SCIM and shared inbox. Until the split ships, paid code
remains source-available under a commercial license and the product must not
claim technical anti-tamper protection.

### 4.3 Entitlement catalog

Create one canonical, versioned catalog shared by the product and portal:

```json
{
  "schema": 1,
  "features": [
    {
      "key": "sso",
      "label": "Single sign-on (OIDC)",
      "group": "Identity",
      "plans": ["enterprise"],
      "upgradeUrl": "https://license.alt8mail.example/upgrade?feature=sso"
    }
  ]
}
```

Every paid route, worker and UI element uses this catalog. The catalog is
embedded in the product and signed/served by the portal. It removes the current
drift between backend constants, admin labels, webmail labels and feature keys.

Immediate catalog additions: `sso`, `saml`, `scim`, `white_label`,
`shared_inbox`, `shared_drafts`, `team_templates`, `automation`, `mail_merge`,
`booking_pages`. Fix `campaign_tracking` to use its own key or explicitly bundle
it with `deliverability`. Add keys for any paid surface that currently has none.

### 4.4 Seat policy and the 25-user community limit

Use one seat policy for every edition and every activation path:

```
valid/grace license  -> license.Seats
unlicensed           -> 25
invalid license      -> 25 (paid features disabled; core mail continues)
expired              -> 25 (paid features disabled; existing users grandfathered)
```

Behavior:

- Existing active users are never silently deactivated if usage is above the
  effective limit. New activations are refused until usage is below the limit.
- Count active, non-deleted, non-system-admin users. Decide explicitly whether
  platform system administrators and suspended/invited users consume seats.
- A tenant-scoped license limits only that tenant; a global license counts all
  tenants. The community 25-user cap is global.
- Enforce in one transaction-safe seat package used by:
  - webmail/admin user create, invite activation, restore, bulk activate;
  - CSV/spreadsheet imports;
  - SCIM create/reactivate;
  - organization creation owner;
  - System Control mailbox create/status/provision/import/sync;
  - future API and provisioning paths.
- Use the existing tenant row lock plus a global advisory lock for global
  licenses. Add a PostgreSQL trigger/constraint as defense-in-depth against a
  missed application path. Document that direct SQL by a root operator remains
  a deliberate bypass.
- Remove the System Control "operator override" for the free edition. If a
  break-glass override is kept for enterprise support, make it an explicit,
  audited enterprise capability, not a silent path around the 25-user cap.
- Add tests for 25/26 users through every path, concurrent activations,
  tenant-scoped licenses, expiry fallback, over-limit grandfathering and
  direct-DB bypass documentation.

What this achieves: accidental overage is prevented; honest operators get a
clear upgrade path; bypassing the cap requires a deliberate source patch, binary
replacement or direct database edit. What it cannot achieve: preventing a
determined self-hoster from doing exactly that. If you need a stronger technical
boundary, the enterprise paid features must live outside the public source, and
even then root can patch the core. There is no cryptographic way to enforce a
seat count on a machine the customer controls.

### 4.5 License portal (separate private workspace)

Create a dedicated private workspace/repository, for example
`C:\Users\Uyiosa\claude-workspace\alt8mail-licensing` or
`CryptRoute/Alt8Mail-Licensing`. Do not put payment code or signing keys in the
public product repository.

Suggested layout:

```
licensing-portal/
  portal-web/          pricing, upgrade, sign-in, license download
  portal-api/          organizations, plans, seats, subscriptions, licenses
  signer/              isolated Ed25519 signing service (KMS/HSM backed)
  admin/               support, reissue, revocation, audit
  catalog/             versioned feature/plan catalog
  migrations/          PostgreSQL
  docs/
```

Core flows:

1. Customer selects Community (free), Team or Enterprise, or starts a trial.
2. Portal records organization, plan, seats, features, deployment ID, expiry,
   grace and billing state.
3. Signer signs a canonical payload with the online signing key and a `kid`.
4. Customer downloads the token or copies it into System Control → License.
5. Product verifies with the compiled-in public key(s), checks tenant/seat
   claims and enables features. No mandatory phone-home.
6. Reissue, upgrade/downgrade, renewal and trial expiry create a new token; the
   customer uploads it and restarts the webmail service.

Portal MVP scope:

- plans and feature catalog
- organization/customer accounts
- Stripe checkout, invoices, subscription webhooks
- seat quantities and upgrades
- trial licenses (short-lived, feature-limited, optional no-grace)
- license issue/download/reissue
- deployment ID collection
- admin console with audit and key-rotation controls
- email delivery and support notes

Key management:

- Private signing keys live in KMS/HSM or an offline hardware key, never in the
  repository, portal environment or product.
- The signing service is isolated and audited; it exposes "sign this canonical
  payload", never "export key".
- The product embeds one or more public keys with `kid` values. Old keys remain
  for verification during rotation.
- Development/test keys are generated locally and never used for customer
  licenses.

License schema v2 (backward compatible with v1):

```json
{
  "schema": 2,
  "kid": "2026-11",
  "licenseId": "lic_...",
  "customerId": "cus_...",
  "deploymentId": "optional-deployment-id",
  "tenant": "optional-tenant-id",
  "edition": "enterprise",
  "plan": "enterprise",
  "seats": 100,
  "features": ["sso", "scim", "shared_inbox", "..."],
  "limits": {"seats": 100, "instances": 1},
  "trial": false,
  "issuedAt": "2026-11-17T00:00:00Z",
  "expiresAt": "2027-11-17T00:00:00Z",
  "graceDays": 30
}
```

Sign the canonical JSON plus a version/key prefix. Keep the existing `A8M1`
format readable; introduce `A8M2` or a `schema` field for the new claims.

### 4.6 Community edition upgrade surface

The community edition must make upgrading obvious without hiding the product:

- **Plans & Upgrade** page in System Control: current edition, active users /
  free limit, feature comparison, "Start trial", "Upgrade", "I have a license"
  token upload, deployment ID and version.
- Paid features remain visible in webmail/admin with a lock badge and an
  "Upgrade" action. The server returns a structured denial:
  `{code: "FEATURE_REQUIRED", details: {feature, label, upgradeUrl, plan}}`.
- No dead-end "license required" page; show the value, the plan and the next
  step.
- The page works offline: token upload always available; the portal link opens
  when the customer has connectivity.
- The community edition never contains the private key, payment secret or
  portal database.

### 4.7 Anti-piracy measures that are worth doing

- Compile public keys into the binary; no production override.
- Keep paid code out of the public source (or accept source-available legal
  enforcement).
- Sign release artifacts and publish checksums; make updates/support contingent
  on a valid license.
- Optional, privacy-reviewed usage reports: license ID, deployment ID, version,
  active seat count, feature use counts; no mail content. Use for support,
  renewal and overage detection, never as a kill switch.
- Watermark license IDs in audit/support bundles so leaked licenses can be
  traced.
- Clear commercial terms and an audit clause.
- Do not implement remote disable, hidden time bombs or destructive checks.

## 5. Paid Enterprise inventory (current code + roadmap)

Legend: **Gated** = an entitlement check exists; **Catalog gap** = key is used
but missing from `PaidFeatureKeys`; **Gate gap** = roadmap-paid surface has no
entitlement check found; **Decision** = OSS/paid boundary still needs an owner
decision; **Partial** = feature exists but roadmap scope is not complete.

### 5.1 Identity, administration and enterprise entry

| Paid capability | License key(s) | Current state |
|---|---|---|
| OIDC SSO | `sso` | Gated; catalog gap |
| SAML 2.0 SSO | `saml` | Gated; catalog gap |
| SCIM 2.0 users/groups | `scim` | Gated; catalog gap; admin token routes rely on permissions, actual SCIM endpoints are gated |
| White-label branding, custom webmail hosts | `white_label` | Gated; catalog gap |
| Per-mailbox/folder backup restore and DR UI | none | Gate gap (Control backup/restore routes are permission-only) |
| Tenant usage analytics | `analytics` | Partial; admin usage analytics gated |
| Licensing, seat metering and upgrade surface | free infrastructure | Must remain in community; portal is vendor-side |
| Session/group policy and IdP role mapping | part of `sso`/`scim` | Partial/gated through identity modules |

### 5.2 Team operations

| Paid capability | License key(s) | Current state |
|---|---|---|
| Shared inbox, assignment, SLA, collision, round-robin | `shared_inbox` | Gated; catalog gap |
| Shared drafts v1 (lease, comments, versions) | `shared_drafts` | Gated; catalog gap |
| Team templates and versioned canned responses | `team_templates` or `shared_inbox` | Gated; catalog gap; bundled entitlement needs a decision |
| Visual automation builder and async worker | `automation` | Gated; catalog gap |
| Team task assignment, kanban, approvals | none | Gate gap/decision; roadmap paid parts are not catalogued |
| Shared notes/wiki/backlinks | none | Decision; roadmap is OSS/paid ambiguous |
| File approvals, versioning, comments, share DLP | partly `file_governance` | Partial; some collaboration routes are ungated |

### 5.3 Scheduling, revenue and deliverability

| Paid capability | License key(s) | Current state |
|---|---|---|
| Recipient-local-time scheduling | `recipient_scheduling` | Gated |
| Longer configurable undo-send window | none | Gate gap/decision |
| Follow-ups / boomerang / reply nudges | `mail_followups` | Gated |
| Mail merge, suppression, unsubscribe | `mail_merge` | Gated; catalog gap |
| Booking pages, public slots, round-robin | `booking_pages` | Gated; catalog gap; review public page behavior on expiry |
| Template gallery and payment links | `template_gallery` | Gated |
| DMARC ingestion, polling, deliverability dashboard | `deliverability` | Gated |
| Campaign tracking / read/link tracking | `campaign_tracking` | Key exists but the report checks `deliverability`; fix or bundle |
| Calendar resource approvals and utilization | none | Gate gap/partial |
| Native mail merge throttling/bounce reporting | `mail_merge` | Partial |

### 5.4 AI and MCP

| Paid capability | License key(s) | Current state |
|---|---|---|
| AI triage / priority inbox | `ai_triage` | Gated |
| AI obligations / follow-up tracker | `ai_obligations` | Gated |
| Natural-language mail search | `ai_search` | Gated |
| AI meeting prep and sender intelligence | `ai_meeting_prep` | Gated |
| AI document assistant in OnlyOffice | `office_ai` | Gated |
| AI policy / DLP assist | `ai_policy_assist` | Gated |
| MCP governance, governed scopes, action approvals | `mcp_governance` | Gated; core MCP read/search/draft is OSS |
| AI budget/quota control | `ai_budget` | Usage endpoint gated; verify worker enforcement |
| Basic user-triggered AI with BYO model key | none | OSS by design |

### 5.5 Compliance and data governance

| Paid capability | License key(s) | Current state |
|---|---|---|
| Advanced DLP, reviews, simulation, classification actions | `dlp_advanced` | Gated |
| eDiscovery, legal hold, review, MBOX/JSON production | `ediscovery` | Gated |
| BYOK / per-tenant encryption keys | `byok` | Gated |
| File governance: holds, retention, share requests, index/search | `file_governance` | Gated; some file versioning/comments remain ungated |
| Audit export, HMAC bundles, SIEM integration | `audit_export` | Gated |
| Data residency policy enforcement | none | Gate gap; policy exists and S3 region is checked, but no entitlement |
| Client-side encrypted Cabinet folders | none | Gate gap/decision; implemented as a policy mode |
| Retention by classification / legal classification policy | none | Gate gap/partial |
| Watermarking and prevent-forward | partly `dlp_advanced` | Partial; no separate key |

### 5.6 Ecosystem, scale and operations

| Paid capability | License key(s) | Current state |
|---|---|---|
| CRM sync (HubSpot, Salesforce, Zoho, Pipedrive) | `crm_sync` | Gated |
| Migration/importers (Gmail, Microsoft Graph, mail import) | `migration` | Gated |
| Tenant/usage analytics | `analytics` | Gated (admin usage); full analytics partial |
| Security awareness / phishing simulation | `security_awareness` | Gated |
| Support ops, telemetry, support bundle | `support_ops` | Gated |
| Public API v1, API keys, webhooks | none | Ungated; roadmap says OSS/Paid, needs a decision |
| White-label/custom domains | `white_label` | Gated; catalog gap |
| Add-on marketplace | removed | Out of scope |
| Native apps, chat, native video, CRDT, PST | excluded | Out of scope |

### 5.7 Current `PaidFeatureKeys` (23 keys)

`recipient_scheduling`, `mail_followups`, `template_gallery`, `deliverability`,
`campaign_tracking`, `ai_triage`, `ai_obligations`, `ai_search`,
`ai_meeting_prep`, `office_ai`, `ai_policy_assist`, `mcp_governance`,
`ai_budget`, `dlp_advanced`, `ediscovery`, `byok`, `file_governance`,
`audit_export`, `crm_sync`, `migration`, `analytics`, `security_awareness`,
`support_ops`.

Missing from that catalog but already used by paid checks:

`sso`, `saml`, `scim`, `white_label`, `shared_inbox`, `shared_drafts`,
`team_templates`, `automation`, `mail_merge`, `booking_pages`.

## 6. Fix order before building the portal

1. **Remove the runtime public-key override in production.** Compile vendor
   public key(s) into the binary; support `kid` rotation; keep an explicit
   development/test override only.
2. **Complete the feature catalog** and make it the single source of truth.
   Add the ten missing keys; fix `campaign_tracking`; add keys or explicit
   decisions for the gate gaps above.
3. **Implement the 25-user community cap** in the central seat package and in
   every activation path. Remove the Control override. Add a DB trigger as
   defense-in-depth. Update `docs/LICENSING.md` and the License page, which
   currently document unlimited OSS user creation and a Control override.
4. **Close entitlement gaps** and add a test that enumerates paid routes and
   workers: unlicensed returns `FEATURE_REQUIRED`; valid license allows;
   expired disables; no paid route is accidentally left open.
5. **Add the in-product Plans & Upgrade surface** with feature comparison,
   usage, trial CTA, portal link and token upload.
6. **Build the portal MVP** in the separate private workspace with KMS/HSM
   signing, Stripe, trials, reissue and admin audit.
7. **Extract paid modules into the private enterprise module** and ship signed
   enterprise builds. Do this before claiming strong anti-piracy protection.

## 7. What cannot be guaranteed

Do not tell customers or investors that the community seat cap is technically
unbypassable. It is not, and cannot be, when the customer has source, root and
the database. The honest claim is:

- the community edition enforces 25 active users in every supported path and
  makes upgrading straightforward;
- paid features require a signed license and, in the enterprise edition, code
  the customer does not have;
- bypassing the license is a deliberate contract violation and loses support,
  updates and the right to use the enterprise edition;
- we detect overage through optional usage reporting and audit, not through a
  remote kill switch.

That is the same practical position as other open-core, self-hosted products.
The goal is to make paying easier than cracking for legitimate organizations,
not to win an unwinnable local-tamper contest.
