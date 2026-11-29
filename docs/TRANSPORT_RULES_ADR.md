# Transport rules engine ADR

Status: accepted — 2026-11-30

## Decision

Alt8Mail evaluates tenant transport rules at the SMTP edge in a dedicated Go
milter, `a8m-flowd`. The daemon is registered in Postfix
`smtpd_milters`/`non_smtpd_milters` before Rspamd. The existing Control policy
daemon remains responsible for envelope-only rate caps and security report
blocks; it does not evaluate transport rules.

The alternative, generating Postfix `header_checks`/`body_checks`, was rejected
because it cannot express ordered Boolean conditions, exceptions, redirects,
added recipients or message-body modifications. Rspamd Lua rules remain useful
for content scoring, but cannot express approval, recipient or loop semantics
without duplicating the rule model.

## Architecture

```
Postfix SMTPD ──► a8m-flowd:11331 ──► Rspamd:11332 ──► delivery
                         │
                         └── PostgreSQL: rules, domains, group membership, run telemetry
```

- `backend/internal/mailflow` owns the strict allowlisted condition/action
  schema and deterministic evaluator.
- `backend/internal/flowd` owns the milter session, rule cache, tenant
  resolution, loop guard and telemetry writer.
- `backend/cmd/flowd` is the service binary.
- The admin API and dry-run use the same `mailflow` evaluator as the daemon.
- Rules are cached and refreshed every two seconds; database failures leave the
  previous cache active. `milter_default_action=accept` keeps mail flowing if
  the daemon is unavailable, while the service health check reports the failure.
- Rule changes are audited with `admin.mailflow_rule_*`. Matches and action
  results are written to `mail_flow_rule_runs` and retained for 30 days.

## Supported schema

Conditions (all must match): apply to all, direction, sender, any recipient,
subject, body, header, attachment name, message size, recipient count,
sender/recipient domain pair, sender domain and recipient domain.
Operators include equality, containment, prefix/suffix, regex, domain lists,
group membership, attachment extension, numeric comparisons and
same/different-domain checks.

Exceptions are OR-ed; any matching exception suppresses the rule.

Actions: add recipients, redirect, save a copy, block, discard, quarantine,
prepend subject, add/replace header, disclaimer, incident report and security
label. Actions that require unsupported infrastructure (approval workflow,
rights protection/OME, standalone recipient notification, header deletion) are
saved as `unsupported` drafts with an explicit reason and are never loaded by
the daemon.

Redirect/add-recipient/save-copy actions add `X-Alt8Mail-Flow-Rule` so a
message that re-enters the edge cannot re-apply the same recipient-changing
rule. The loop guard is only honored for internally originated or outbound
traffic, so an external sender cannot spoof the header to bypass a rule.

## Operational requirements

- `a8m-flowd` runs as the `a8m` service user with `app.env`.
- `a8m-flowd.service` binds the loopback milter address
  `ALT8MAIL_FLOWD_LISTEN` (default `127.0.0.1:11331`).
- Control's `CONTROL_FLOWD_LISTEN` must match. The Control config reconciler
  ensures the Postfix milter list contains the flowd address before Rspamd.
- Rules are never applied across tenants. A message addressed to local
  domains in more than one tenant is passed through without rule evaluation.
- Dry-run is read-only and records its sample/result in
  `mail_flow_rule_dry_runs`.

## Verification

- Unit tests cover deterministic priority, stop-processing, exceptions,
  negative recipient conditions, regex, base64 body text, MIME attachments,
  group membership, active windows, action planning and unsupported schema
  rejection.
- PostgreSQL integration tests cover tenant isolation, CRUD, dry-run and run
  telemetry.
- Live SMTP integration verifies a matching rule blocks before Rspamd and that
  disabling the rule restores delivery.
