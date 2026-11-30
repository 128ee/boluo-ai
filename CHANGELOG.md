# Changelog

Notable changes to this project are documented here.

## Unreleased

### Fixed

- Prevent duplicate diamond refunds when a generation task has already reached a terminal state.
- Preserve image masks and video first and last frames when generation tasks are retried.
- Add backend validation and audit logging for inspiration content edits and visibility changes.
- Restrict payment reconciliation actions to administrators with the required permission.

### Added

- Add admin editing and publishing controls for approved inspiration content.
- Add bounded batch reconciliation for pending payment orders.
- Add paid retry handling for failed or expired image and video generations, including retry linkage, balance checks, and automatic refunds when task submission fails.
- Add database migration `029_add_generation_retry_link.sql` for retry relationships.

### Changed

- Load admin modules on demand and resolve Ant Design Vue components individually to reduce the initial admin bundle.
- Record admin package dependency changes in the lockfile for reproducible builds.

### Verification

- `go test ./...` passes in `backend`.
- `npm run build` passes in `frontend` and `frontend-admin`.
- Vite still reports large-chunk warnings for the user-facing Naive UI bundle and an admin shared bundle.

### Deployment

- The backend applies the new retry-link migration automatically on startup through the existing SQL migration runner.
