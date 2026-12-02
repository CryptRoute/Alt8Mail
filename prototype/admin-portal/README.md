# Alt8Mail Admin Portal — Concept Prototype

Status: standalone design concept for the **customer-facing Admin Portal**. Synthetic data, no API calls, no production actions. It does not modify the live admin under `admin/`, and it is not the separate system Control Plane.

## Open it

Double-click `index.html` (the prototype needs internet access for the Public Sans / Spline Sans Mono webfonts), or serve the folder:

```bash
cd prototype/admin-portal
python -m http.server 8123
# http://127.0.0.1:8123/
```

Routes:
- `index.html#/dashboard` — three dashboard presets, dashboard customizer, plan locks
- `index.html#/users` — user register with add-user modal
- `index.html#/users/u1` — full user record: mini mail dashboard, settings, mail activity, security and audit
- `index.html#/domains` — domain register and DNS detail
- `index.html#/policies` — sectioned tenant policy form with dirty/save state
- `login.html` — SSO-first customer sign-in concept

Try:
- Switch **Pro · Essentials**, **Business · Mail operations** and **Enterprise · Security & compliance**.
- Open **Customize**, remove/reorder widgets and save **My dashboard**; it survives refresh.
- Click the pulsing **N** or the organization name to open the organization switcher. Selecting a tenant updates the organization context, role, region and plan; selecting a Community tenant shows the enterprise locks.
- Use the top-bar **Plan** selector: choose **Community** to see enterprise menu and widget locks. Paid plans do not show the locks.
- The rail starts collapsed as a group-name rail. Expand it with the chevron; the expanded or collapsed choice survives reload. Click a group icon to open its floating menu, move into it to keep it open, and move away to close it. The active group and item stay marked.
- Open a user from Users; switch Overview, Mail activity, Settings and Security & audit.
- Click **Add user**, fill fields, drag the header, minimize to the dock, refresh the page and resume the draft.
- Use command search (`⌘K` / `Ctrl+K`), the theme toggle, 390px mobile and the mobile navigation.

## What this is testing

The Admin Portal is a tenant operations workspace, not the system-maintenance Control Plane. It uses a ruled, flat, legible grammar:

- **Three dashboard intents:** Essentials for a Pro team getting healthy; Mail operations for a Business operator; Security & compliance for an Enterprise IT/security team. Shared widgets, separate starting layouts.
- **A real dashboard builder:** choose widgets, order them and save the first view; the preset tab and custom dashboard are persisted.
- **Entitlement in place:** enterprise items live beside their functional peers and carry a lock for Community tenants. The former Enterprise menu group is gone; items belong to Directory & Identity, Mail Management, Governance, Migration, Reports, Integrations or Workspace.
- **A user record, not a drawer:** identity, mailbox/access settings, inbound/outbound telemetry, message log, sign-in history, sessions and admin audit.
- **A productive modal:** draggable, minimizable, responsive full-height sheet on mobile, autosaved draft, refresh recovery, inline discard confirmation and short purpose tips.
- **Group-level navigation:** Home / Directory & Identity / Mail Management / Governance / Migration / Reports / Integrations / Workspace, with Settings at the rail foot. Each group owns one icon and a flyout of its items.
- **Raised group rail:** the navigation sits above the workspace with a soft cast shadow and rounded outer edge. It starts collapsed: one larger, centered icon per group with the group name beneath it. Clicking opens a floating menu that closes when the pointer leaves the group area. Active group and active item stay marked. Expanding is an explicit action, and the expanded or collapsed choice persists.
- **Live organization context:** the organization initial pulses, and clicking it opens a selectable organization menu. The shell name, role, region, plan and entitlement locks follow the selection.
- **Contextual guidance:** page purpose tips, field hints, modal tips, plan tooltips and action titles.

## Screenshots

`shots/` contains the current review set:

- `dashboard-pro.png`, `dashboard-business.png`, `dashboard-security.png`
- `dashboard-community-locks.png`, `dashboard-builder.png`, `builder-locks.png`
- `dashboard-dark.png`, `dashboard-mobile.png`
- `nav-collapsed.png`, `nav-expanded.png`, `nav-collapsed-flyout.png`, `nav-mobile.png`, `org-switcher.png`, `org-switcher-rail.png`, `org-switcher-mobile.png`
- `users.png`, `users-mobile.png`
- `user-detail-overview.png`, `user-detail-mail.png`, `user-detail-settings.png`, `user-detail-security.png`, `user-detail-mobile.png`
- `add-user-modal.png`, `add-user-dragged.png`, `add-user-dock.png`, `add-user-restored.png`
- `add-user-mobile.png`, `add-user-mobile-dock.png`
- `domains.png`, `policies.png`, `command.png`
- `login.png`, `login-mobile.png`

## Files

- `index.html` + `styles.css` + `portal.css` + `app.js` — interactive Admin Portal prototype
- `login.html` — sign-in concept
- `brand/` — copies of the Alt8Mail mark, wordmark and favicon from `admin/brand/` for visual fidelity
- `shots/` — review captures

## Deliberately not wired

No authentication, API, telemetry feed, user creation, DNS check or policy save. The dashboard layout and add-user draft use `localStorage` only to demonstrate the interaction contract; production needs per-admin/tenant persistence and server-backed drafts. Plan locks are an illustrative preview, not a confirmed entitlement matrix. Data is synthetic (Northstar Group) and figures are not performance claims. The prototype uses Google Fonts for convenience; production should self-host the fonts and reuse the existing `admin/` assets and API contracts.

The review, merged IA and phased plan are in `docs/plans/2026-11-30-admin-portal-redesign.md`. The production overhaul is still gated on explicit approval; this folder is the pre-overhaul demo only.
