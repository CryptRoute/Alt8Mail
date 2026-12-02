# Licensing Portal Feature Catalog Fix

**Goal:** Make the licensing portal's plan editor and license issuance accept the new paid feature catalog, while keeping existing enterprise restore entitlements working.

**Status:** Implemented and deployed to `161.97.183.90` on 2026-12-02. Public core commit `9b8ef532321d2b5fb8b78975141e467c1151e138`; portal commit `730b70a12951c1422de587f238364f896330dfb3`.

## Engineering approach

- **Public catalog** (`backend/internal/licensing/features.go`): canonical 41-key list in the requested order. `backup_restore` is removed from `FeatureCatalog` and `PaidFeatureKeys`.
- **Public exports** (`backend/pkg/licensing/api.go`): re-export the Lens sub-keys (`analytics_compliance`, `analytics_benchmarks`, `analytics_warehouse`) alongside the other catalog constants.
- **Portal startup** (`alt8mail-licensing/internal/store/plans.go`, `cmd/portal/main.go`): `ReconcileEnterpriseFeatures` updates the Enterprise plan's `features` JSONB to `licensing.PaidFeatureKeys()` on every start, adding new keys and removing retired keys.
- **Strict input validation** (`cmd/portal/issue.go`, `cmd/portal/console.go`): unknown feature keys now produce a visible error instead of being silently dropped. Applies to plan save, console issue/reissue, and API issue/reissue.
- **Legacy alias** (`cmd/portal/issue.go`): `backup_restore` input normalizes to `support_ops`, so older plans, scripts and saved forms keep working.
- **Restore compatibility** (`cmd/portal/signer.go`): every signed license that contains `support_ops` also carries a hidden `backup_restore` claim. Enterprise binaries up to 3.12.3 still gate restore on that key. The stored plan and license record keep only the public `support_ops` key.
- **Tests**: catalog snapshot/has-feature tests, plan reconciliation test, unknown-key and alias tests, and signing-claim tests.

## Design approach

- No new layout. The existing plan editor textarea now contains the canonical keys after startup reconciliation.
- Invalid keys are rejected with the existing console error flash (`role="alert"`), preserving the plan instead of saving a truncated feature list.
- All existing empty/error/success states and responsive behavior are unchanged.

## Verification

- `go test ./cmd/portal ./internal/store` passes.
- `go test ./internal/licensing ./pkg/licensing` passes.
- A clean export of portal commit `730b70a` builds successfully against public core `9b8ef53`.
- Live `/api/v1/catalog`: 41 exact keys, no `backup_restore`.
- Live Enterprise plan: 41 features, includes `support_ops`, excludes `backup_restore`.
- Live console plan save: `Plan updated`, feature list still matches the catalog.
- Live license issue from the Enterprise plan: 41 stored features, 42 signed claims (`support_ops` plus hidden `backup_restore`).
- Live API with `features: ["backup_restore"]`: stored as `support_ops`, signed as `support_ops` plus `backup_restore`.
- Live API with an unknown key: HTTP 400 `FEATURES` error.
- Test licenses were revoked after verification.

## Open items

- The live portal `.env` is pinned to public core `9b8ef53`. The running portal image carries the verified local build of portal `730b70a`; the next image rebuild should use the pinned Dockerfile/compose reference.
- The live Enterprise plan is product-owned and is reset to the compiled catalog on each portal start. Operator edits to that plan's feature list are intentionally overwritten.
- Licenses issued before this change with `support_ops` but without `backup_restore` need a reissue to receive the compatibility claim.
- Enterprise bundle 3.12.3 was built before the catalog change; it may render the older feature catalog in its license page. Its verifier accepts the new keys and the restore claim.
