# Community and Enterprise Split Decision

**Date:** 2026-11-30
**Status:** Release decision documented; licensing catalog unchanged.
**Decision owner:** Alt8Mail product owner.

## Decision

The community tree ships **every feature built in Phases 1–7 with no license
gate**. This release is the community baseline. No feature key, seat check or
server-side gate is added as part of the enterprise-admin program.

The split below is a recommendation for a later release after operator usage
and support cost are measured. Adding gates now would make the community
release less useful and would force licensing risk into a hardening phase.

## Release baseline

| Capability | Current edition | Evidence / surface |
| --- | --- | --- |
| Groups: distribution, security, shared, dynamic, nested, aliases, moderation | Community | Groups admin, delivery policy and tenant-scoped APIs |
| Resources: rooms and equipment, booking, approval, conflict handling | Community | Resources admin and booking APIs |
| Message trace: tenant-scoped list, detail, filters, exports, saved shared queries | Community | Trace admin, `control.mail_events` tenant mapping |
| Transport rules: ordered conditions, actions, dry run, telemetry | Community | `a8m-flowd`, rules admin and reports |
| Connectors: inbound partner controls, outbound smart hosts, TLS/AUTH, validation mail | Community | Connector admin, policy daemon and generated Postfix state |
| Mail reports: core first-wave catalog, filters, artifacts, schedules | Community | Reports admin, worker and artifacts |
| Migration: IMAP/POP/manual/CSV, scheduled batches, resume | Community | Migration admin and workers |

## Recommended later split

These are candidates for a future paid edition only after the owner approves a
commercial model. They are not implemented gates today.

| Capability | Recommended future edition | Rationale |
| --- | --- | --- |
| Distribution, security, shared groups; basic dynamic groups | Community | Directory and collaboration basics. |
| Advanced group governance: nested moderation, exception-heavy dynamic policy, delegated lifecycle | Enterprise | Operational depth and support burden. |
| Resources: rooms, equipment, booking | Community | Calendar value with no mail-infrastructure cost. |
| Resource utilization analytics and scheduled compliance reports | Enterprise | Reporting depth. |
| Trace: short operational window and basic export | Community | Incident response necessity. |
| Trace: long retention, compliance exports, cross-site search | Enterprise | Storage and compliance cost. |
| Rules: simple allow/block/header/redirect set | Community | Basic mail-flow control. |
| Rules: unlimited rules, content moderation, approval workflows, rights protection | Enterprise | Advanced operations and support. |
| Connectors: one or two partner/smart-host connectors | Community | Interoperability requirement for small operators. |
| Connectors: unlimited connectors, certificate pinning at scale, managed relay support | Enterprise | Infrastructure routing and support burden. |
| Reports: core operational catalog and downloads | Community | Visibility into the service the customer already runs. |
| Reports: long retention, scheduled delivery to external systems, custom report builder | Enterprise | Compliance and reporting depth. |
| Migration: IMAP/POP/manual/CSV and resume | Community | Onboarding necessity. |
| Migration: cross-tenant, Graph/Google APIs, very large scheduled batches, white-glove migration | Enterprise | Scale and support services. |
| SSO/SCIM, advanced retention, legal hold, white-label and licensing portal integrations | Enterprise, as already shipped separately | Existing commercial surface; not re-gated in this program. |

## Rules for a future gate

1. The community tree keeps a complete, usable feature; a paid tier adds scale,
   governance depth, retention or managed support, not a crippled core.
2. Add a feature key only with a server-side enforcement point and a tested
   community fallback. Never rely on hidden UI alone.
3. Preserve the API shape and data model so a gate is additive.
4. Document the migration path and grace behavior for an existing deployment
   that exceeds a new community limit.
5. Update `docs/SYSTEM_CONTROL.md` license/seat guidance and the licensing
   catalog together.

## Out of scope for this decision

- Exchange hybrid, cross-tenant mail routing, arbitrary connector types.
- Native mobile apps, internal chat, video conferencing, shared-draft CRDT
  editing and PST export, as excluded from the original program.
- Re-pricing or changing the existing enterprise licensing portal.

## Verification for this release

- No `LicenseGate`, feature-key or seat check was added for the Phase 1–7 admin
  features.
- The settings/feature descriptors remain in the community admin bundle.
- The enterprise module still builds against the community backend.
- Licensing behavior is unchanged; the separate licensing portal remains the
  source of truth for any future paid entitlement.
