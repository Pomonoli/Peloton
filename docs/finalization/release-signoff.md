# Peloton v1.0.0 release sign-off

| Phase | Outcome | Significant improvements |
| --- | --- | --- |
| [1. Technical audit](phase-1-technical-audit.md) | PASS | Canonical rate-limit keys, bounded metric labels and request bodies, atomic import claims, protobuf compatibility and dependency corrections. |
| [2. Data integrity](phase-2-data-integrity.md) | PASS WITH LIMITATIONS | Source identity, valid cycling time and distance, sensor coverage, historical efforts and rankings, training calculations and independent numerical references. |
| [3. UX and visual polish](phase-3-ux-visual-polish.md) | PASS WITH LIMITATIONS | Responsive views, keyboard navigation, comparisons and feedback. The dedicated system admin is omitted from rider views. Eligible regular riders with admin permissions remain visible. |
| [4. Production hardening](phase-4-production-hardening.md) | PASS WITH LIMITATIONS | Original-file archiving and retry handling, readiness, private caching and metrics, reliable jobs, bounded logs, startup and rollback. |
| [5. Release and PWA](phase-5-release-pwa.md) | RELEASE READY — PUBLICATION PENDING | Installable Peloton branding, update and connectivity recovery, version metadata, a production-tested image, compact Stats layouts across browser fonts and a gated Peloton publishing workflow. |

## Accepted operating conditions

The homelab continues the local Docker Compose build and deployment workflow. The owner accepts shared per-IP rate limiting and audit attribution through the shared Docker gateway, along with the risk of permanent data loss without backup infrastructure. The owner reported healthy services, private dependency ports, bounded logs and correct tunnel routing before release. Production deployment is a separate owner action.

Physical Android, iOS and TV exercises, credentials for live Garmin and Strava services, and post-deployment checks through the public hostname remain manual. Prior phase reports record limits around representative production recordings and provider behaviour. Local coverage, synthetic data and Chromium checks apply to the candidate documented in Phase 5.

**RELEASE READY — PUBLICATION PENDING.** The implementation and mandatory local verification are complete on `eeb1ebd8ceb553c01bf8bfd516b50b390671b36d`. The release workflow accepts an annotated Git tag and verifies container image signatures and provenance. The GitHub release and GHCR digest remain pending until the tag workflow succeeds.
