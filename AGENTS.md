# Peloton project instructions

Peloton is an invite-only, self-hosted cycling and running platform for a small group of friends. The responsive SvelteKit SPA is served by the Go application. See [PROJECT_PLAN.md](PROJECT_PLAN.md) for the current scope and validation priorities.

## Product and data

- Keep **Social → Riders** in Cycling, **Social → Runners** in Run, and **Social → Head-to-Head** in both. Signed-in members can browse one another's available profiles, activities, and derived data in the selected sport. Keep ownership checks for edits, original sources, and credentials.
- Preserve geographic privacy zones, moderation, and provider restrictions. A sign-in is required for activity media and share links. [Member visibility](docs/visibility-model.md)
- Preserve Garmin Connect Personal API import, optional Strava worker sync, and independent FIT, GPX, and TCX uploads. Matching and duplicate detection are scoped to the account that owns the recordings. Source clusters cannot contain both a cycling and a running recording. [Garmin](docs/garmin-connect.md) · [Strava](docs/strava-connect.md)
- Preserve segment timing, Local KOM, records, training analytics, and heatmaps. The Waasland planner offers public cycling route planning and GPX export. Recorded route discovery and exports use the active sport. [Planner](docs/waasland-planner.md)

- Scope sport-specific read queries, derived writes and cache signatures to the sport. The app sends the sport with API requests. Keep cycling URLs and legacy API contracts compatible. [Multisport implementation](docs/peloton-run-implementation.md)

## Development

- Use English in the UI, code, and documentation. Use Paraglide for new user-facing strings and keep locale-sensitive dates and measurements consistent.
- Follow the existing domain, port, use case, and adapter boundaries. Wire infrastructure in `cmd/server`. [Architecture ADR](docs/adr/0002-hexagonal-architecture.md)
- Keep existing migration files and historical data intact. Use forward migrations for schema changes and test against a disposable PostgreSQL instance with TimescaleDB and PostGIS.
- Use the Makefile and existing targeted tests. Keep generated Go protobuf stubs in sync. Follow Cairn's DCO sign-off convention when committing. [Contributing](CONTRIBUTING.md)
- Keep credentials and local environment files out of Git. Preserve `LICENSE`, `NOTICE`, `AUTHORS`, the Apache-2.0 API license, and applicable upstream attribution and source obligations.

## Homelab MCP deployment

1. Test and push to Pomonoli/Peloton main. Record the full remote SHA. Probe inspect_source_application(target="peloton", probe=true). Require frozen_service app, image_verified, healthy /readyz and no recovery_required. Save current commit, image ID and origin. For the first legacy baseline compare /api/version to GitHub. Verify database and object storage backups before migrations.
2. Keep the existing private environment, LAN port 18080 and network. Build only docker/Dockerfile.core. Leave PostgreSQL, MinIO and NATS running. Never start a second stack.
3. For each action propose_admin_batch with a fresh UUID and one step on target peloton. Check the plan and authorization. Use execute_approved_batch when authorized and poll admin_batch_status with that UUID until complete. Never bypass local approval.
4. Run app_git_fetch with repository Pomonoli/Peloton, branch main and the full commit. Check staged SHA and recipe. Run app_git_deploy with only that commit. Re-probe and verify current.commit, build, image_verified, container health, unchanged origin, https://peloton.jton.be/readyz and /api/version against the SHA. Check dependent containers.
5. Check automatic recovery before intervening. Use app_git_rollback with empty parameters for pending recovery or an unhealthy new release with verified previous image. Verify old image, version, readiness and dependencies. Rolling back an image does not revert data or migrations.
