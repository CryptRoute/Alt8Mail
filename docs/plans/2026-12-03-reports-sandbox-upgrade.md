# Reports Sandbox Upgrade Fix

**Status:** Implemented in 3.13.6; validated on a 3.12.3 host.

## Failure

Updating a 3.12.3 host to 3.13.5 failed after migrations with:

```text
a8m-server.service: Failed to set up mount namespacing:
/var/lib/a8m/reports: No such file or directory
a8m-server.service: Main process exited, code=exited, status=226/NAMESPACE
```

The 3.13.5 units added `/var/lib/a8m/reports` to a non-optional
`ReadWritePaths`. That directory is new in 3.13.x and does not exist on a
3.12.x host.

The 3.13.5 updater does create the directory, but a host runs its **installed
updater** during a self-update. A 3.12.3 host therefore installs the 3.13.5
unit files with the old 3.12.3 updater, which has no reports-directory step.
systemd refuses to start both core services, readiness times out, and the
updater rolls back.

## Fix

- `a8m-server.service` and `a8m-admin.service` now declare:

  ```ini
  StateDirectory=a8m/reports
  StateDirectoryMode=0700
  ReadWritePaths=/opt/a8m/uploads
  ```

  systemd creates `/var/lib/a8m/reports` as `a8m:a8m` before starting the
  service and makes it writable. This works even when the older updater is the
  one installing the new unit files.

- The updater still creates the directory explicitly before installing units,
  so a future upgrade from 3.13.6+ has the same behavior and logs it.
- On a readiness failure, the updater now logs each service's active state and
  its last eight journal lines before rolling back, so the next failure is
  actionable instead of a generic 60-second timeout.
- Regression tests:
  - both units must use `StateDirectory` and must not put the reports path in
    `ReadWritePaths`;
  - the updater must create the directory before the restart loop and log
    service diagnostics before rollback.

## Verification

- On `172.17.10.25` (3.12.3), `/var/lib/a8m/reports` was removed, the new units
  were installed, `daemon-reload` and restart completed, and both services
  started healthy.
- The created directory is `drwx------ a8m:a8m`.
- `go test ./internal/control` passes the new regression tests.
- Community 3.13.6 release built with the corrected units and updater.
