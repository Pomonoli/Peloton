# Peloton v1.0.0 release sign-off

| Phase | Outcome | Significant improvements |
| --- | --- | --- |
| [1. Technical audit](phase-1-technical-audit.md) | PASS | Canonical rate-limit keys, bounded metric labels and request bodies, atomic import claims, protobuf compatibility and dependency corrections. |
| [2. Data integrity](phase-2-data-integrity.md) | PASS WITH LIMITATIONS | Source identity, valid cycling time and distance, sensor coverage, historical efforts and rankings, training calculations and independent numerical references. |
| [3. UX and visual polish](phase-3-ux-visual-polish.md) | PASS WITH LIMITATIONS | Responsive views, keyboard navigation, comparisons and feedback. The dedicated system admin is omitted from rider views. Eligible regular riders with admin permissions remain visible. |
| [4. Production hardening](phase-4-production-hardening.md) | PASS WITH LIMITATIONS | Original-file archiving and retry handling, readiness, private caching and metrics, reliable jobs, bounded logs, startup and rollback. |
| [5. Release and PWA](phase-5-release-pwa.md) | PASS WITH LIMITATIONS | Installable Peloton branding, update and connectivity recovery, version metadata, compact Stats layouts across browser fonts, and a validated and signed production release. |

## Accepted operating conditions

The homelab continues the local Docker Compose build and deployment workflow. The owner accepts shared per-IP rate limiting and audit attribution through the shared Docker gateway, along with the risk of permanent data loss without backup infrastructure. The owner reported healthy services, private dependency ports, bounded logs and correct tunnel routing before release. Production deployment is a separate owner action.

Physical Android, iOS and TV exercises, live Garmin and Strava checks, and post-deployment checks through the public hostname remain manual. Prior phase reports record limits around representative production recordings and provider behaviour. The tagged source passed local and hosted checks, including production-image PWA testing with disposable services.

## Final assessment

**PASS WITH LIMITATIONS.** Peloton `v1.0.0` was published from the unsigned annotated tag at `ba7297258588be125ecfd613b105735013f0efd5`. All release gates passed. Both public GHCR tags resolve to `sha256:fa1cf3b26ae404adadbaec2efce9fd8a81e439d7da986ebd69c10f13ed2632a0`. The image signature, provenance and downloadable SPDX SBOM were verified. [GitHub release](https://github.com/Pomonoli/Peloton/releases/tag/v1.0.0) · [Release workflow](https://github.com/Pomonoli/Peloton/actions/runs/46231431100)
