# Connectors

Connectors let a tenant route mail for selected recipient domains through a
partner, on-premises server or smart host, and let selected partners deliver
mail from allowlisted IP addresses and sender domains. The feature is
community-enabled and tenant-scoped; it is not a license-gated capability.

## Product model

| Direction | What it does | Enforcement |
| --- | --- | --- |
| Outbound | Routes only the configured recipient domains to a smart host. Every other domain keeps the existing default/relay route. | Postfix `transport_maps` plus a generated `smtp-c-*` master.cf transport per connector. |
| Inbound | Authorizes a partner's IPs and sender domains to deliver to the tenant. | The existing SMTP policy service on `127.0.0.1:10040` evaluates the connector before the unauthenticated external short-circuit. |

Out of scope: Exchange hybrid, cross-tenant mail flow and arbitrary connector
types. The connector wizard states this in the product UI.

Outbound source-IP selection remains in System Control's **Outbound IPs** and
sender-route screens. A connector's IP allowlist is an inbound partner control;
the API rejects IP allowlists on outbound connectors rather than silently
ignoring them.

## Data model

Migration `0123_mail_connectors.sql` creates:

- `public.mail_connectors` — tenant, direction, name, use case, enabled,
  priority, source/target organization type, domains, allowed IPs, smart host,
  port, TLS mode, auth type, username, sealed secret, certificate PEM,
  validation state/warnings, last test, audit timestamps.
- `public.mail_connector_tests` — one row per validation-mail attempt with the
  actual SMTP response.
- `control.mail_connector_state` — the last state Control rendered for each
  active connector (`applied`, `warning`, `error`).

Secrets are encrypted with AES-256-GCM under a dedicated key derived from
`/opt/a8m/secrets/connector_secret`. The admin API and root Control read the
same file; neither uses its session secret for connector credentials. The API
returns only `hasSecret`, never the plaintext or sealed value.

Validation states:

- `valid` — the connector may be enabled.
- `warning` — the connector may be enabled but has a security warning, usually
  opportunistic TLS.
- `invalid` — saved as a draft only. Enabling is rejected until the errors are
  fixed.

An enabled outbound connector may not claim a recipient domain that overlaps
another enabled outbound connector anywhere on the host. Postfix recipient
routing is host-global, so this check also covers cross-tenant conflicts.
Disabled drafts may overlap; enabling re-runs the conflict check. Inbound
conflicts are checked within the tenant.

## Postfix state

Control reconciles every five seconds. For each enabled outbound connector it
writes:

- `/etc/postfix/connector_transport` — exact domain and `.domain` entries that
  point at the generated transport. Control preserves any operator-managed
  `transport_maps` entries and removes only its own entry when the last
  connector is disabled.
- `/etc/postfix/connector-<id>.sasl` — a mode-0600 SMTP AUTH map keyed by the
  connector's bracketed smart host and port, rebuilt with `postmap`.
- `/etc/postfix/connector-<id>.crt` — the certificate bundle for
  `required_with_cert`.
- a `smtp-c-<id>` service block in `master.cf` under
  `# BEGIN ALT8MAIL CONTROL CONNECTORS`, with per-transport TLS, wrapper,
  authentication and certificate options.

The generated files are never hand-edited. Control runs `postfix check` before
reloading; a rejected configuration leaves the running Postfix instance on its
previous state and records `error` in `control.mail_connector_state`. A
connector that cannot be rendered (for example, an unreadable SMTP password)
does not receive a transport entry or master.cf block, so its domains fall back
to the default route while the error remains visible in the admin detail.

TLS mapping:

| Connector policy | Postfix setting | Behavior |
| --- | --- | --- |
| `opportunistic` | `smtp_tls_security_level=may` | Attempts TLS; logs a warning and permits cleartext fallback. |
| `required` | `smtp_tls_security_level=encrypt` | Fails closed if TLS is unavailable; encrypts without authenticating the remote certificate. |
| `required_with_cert` | `smtp_tls_security_level=verify`, `smtp_tls_CAfile`, `smtp_tls_verify_cert_match=hostname` | Fails closed unless the remote certificate validates against the supplied bundle and hostname. |

SMTP AUTH requires TLS required or required with certificate. Port 465 uses
implicit TLS; other ports use STARTTLS.

## Inbound policy

The policy service caches active inbound connectors for ten seconds and
evaluates each RCPT:

1. Loopback and authenticated submissions bypass connector scope.
2. The recipient domain resolves to a tenant through `mail_domains`.
3. If the client IP matches an inbound connector's allowlist (address or
   CIDR), the sender domain must match that connector's domains; otherwise
   Postfix rejects `550 5.7.1 Sender domain is not authorized`.
4. If the sender domain matches a connector but the client IP is not
   allowlisted, Postfix rejects `550 5.7.1 ... client IP is not authorized`.
5. TLS-required connectors reject a session without `encryption_protocol`.
   Opportunistic connectors accept cleartext but Control logs a warning once
   per connector per process.

Domain matching includes subdomains: `contoso.com` covers
`mail.contoso.com`. Empty envelope senders (bounces) are allowed from an
allowlisted IP but still obey the TLS policy.

Inbound client-certificate verification is not supported; the wizard offers
`required` or `opportunistic` for inbound connectors.

## Validation mail

`POST /api/admin/mail-flow/connectors/{id}/test` sends one message and records
the real SMTP replies:

- Outbound: connects to the smart host, applies TLS and AUTH, then records
  `MAIL FROM`, `RCPT TO` and `DATA` acceptance. `required` and
  `required_with_cert` fail closed; opportunistic TLS reports cleartext
  fallback.
- Inbound: injects a message through `127.0.0.1:25` to confirm the local
  mailbox path. Full partner validation requires the partner to send from an
  allowlisted address, which the UI states explicitly.

The response includes `smtpResponse` and a human-readable `detail` transcript.
Every attempt is stored in `mail_connector_tests` and shown in the detail
drawer.

## Admin API

```
GET    /api/admin/mail-flow/connectors
POST   /api/admin/mail-flow/connectors
GET    /api/admin/mail-flow/connectors/{id}
PATCH  /api/admin/mail-flow/connectors/{id}
DELETE /api/admin/mail-flow/connectors/{id}
POST   /api/admin/mail-flow/connectors/{id}/validate
POST   /api/admin/mail-flow/connectors/{id}/test
```

Read endpoints require `mailflow.read`; writes require `mailflow.manage`.
Every mutation writes `admin_audit_log` with `admin.mail_connector_*` actions.
DELETE cascades the connector's test history.

## Operations

- The shared key lives at `/opt/a8m/secrets/connector_secret`, owned by `a8m`
  with mode 0600. Root Control can read it. The installer creates it; the
  updater creates it on existing hosts before restart.
- Back up `connector_secret` together with the database archive. A database
  restore onto a host without the same key leaves stored SMTP passwords
  unreadable; re-enter them in the connector editor.
- Losing or rotating this key makes existing SMTP passwords unreadable. The
  connector remains saved but Control records `error`; re-enter the password in
  the admin connector editor to reseal it.
- To restore default routing immediately, disable the connector. Control
  removes the transport map entry and master.cf block within one refresh cycle;
  queued mail is not deleted.
- To inspect generated state without editing Postfix:

```bash
grep -n -A18 'BEGIN ALT8MAIL CONTROL CONNECTORS' /etc/postfix/master.cf
cat /etc/postfix/connector_transport
psql -d a8m -c 'SELECT connector_id,status,detail,applied_at FROM control.mail_connector_state'
```

- `postconf -h transport_maps` shows the active map list. Remove a connector
  from the admin console rather than editing the generated file; the next
  reconcile would overwrite a hand edit.

## Verification

- `go test ./internal/mailconnector ./internal/connectorcrypto`
- `go test ./internal/control -run 'Test(Inbound|Connector|PolicyTLS)'`
- `go test ./internal/httpapi -run 'Test(Connector|AdminConnectors)'`
- With `A8M_CONNECTORS_TEST_DSN` set, the PostgreSQL integration test covers
  tenant isolation, secret sealing, domain conflicts, update, validate and
  delete.
- Live staging checks: create an outbound connector, confirm only its domains
  use the generated transport, send validation mail, enable/disable, then
  create an inbound connector and verify an unauthorized sender domain is
  rejected with `550 5.7.1`.
