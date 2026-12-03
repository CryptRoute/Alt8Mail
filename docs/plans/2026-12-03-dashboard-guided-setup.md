# Admin Dashboard — Guided Setup and Default Tabs

**Status:** Implemented and deployed as enterprise 3.13.5 on 2026-12-03.

## Goal

Make the admin dashboard feel like an operating console rather than a static
report: a clearer tier switcher, a guided first-run checklist, and a default
tab that follows the customer's setup progress without hiding their choice.

## Behavior

- The dashboard has three tier tabs: **Pro Essentials**, **Business Mail
  Operations** and **Enterprise Security & Compliance**.
- Until every setup step is complete, `Auto` opens **Pro Essentials**.
- Once all five steps are complete, `Auto` opens **Business Mail Operations**
  on every future visit.
- Customize now saves a default tab: Auto, Pro, Business, Enterprise or a saved
  custom layout. An explicit choice overrides Auto.
- Clicking a tab is a view change only; it does not rewrite the default. The
  default is changed deliberately in Customize.
- A floating setup guide appears beside the checklist with a left arrow. It can
  be dismissed or snoozed for 24 hours. The checklist footer can restore it.
- The guide disappears automatically when setup is complete.

## Setup steps

1. Add a verified domain.
2. Verify DNS and DMARC.
3. Invite your team (more than one account).
4. Reach 90% MFA coverage.
5. Delegate administration (more than one administrator).

## Backend contract

- `GET /admin/api/me/dashboard`
  - `dashboard`: saved preset/layout/hidden/defaultTab
  - `defaultTab`: `auto | essentials | operations | security | custom`
  - `effectiveTab`: the tab to open now
  - `setup`: `complete`, `completed`, `total`, `percent`, `next`, `steps`,
    `reminder` (`visible`, `dismissed`, `remindAfter`)
- `PUT /admin/api/me/dashboard`
  - accepts `preset`, `layout`, `hidden`, `defaultTab`
- `POST /admin/api/me/dashboard/setup`
  - `{ "action": "dismiss" | "remind_later" | "reset" }`

Preferences are stored per administrator and per organization in
`users.preferences`:

- `adminDashboard[tenantId]` — preset, layout and default tab.
- `adminDashboardSetup[tenantId]` — dismissed and remind-after state.

Checklist completion is derived server-side from `adminTenantStats`, so every
device, browser and login sees the same completion signal.

## Verification

- `go test ./internal/httpapi -run TestDashboard` covers setup progress,
  effective-tab resolution and reminder snoozing/dismissal.
- Playwright verifies Auto → Essentials while incomplete, Auto → Operations
  after completion, tab clicks not persisting, the 24-hour snooze surviving a
  reload, the restore action, and the Customize default-tab save.
- Desktop light, mobile 390 px and mobile dark have zero horizontal page
  overflow; the mobile guide becomes a bottom sheet.
- Console phrase gate is clean across all 33 catalogs.
