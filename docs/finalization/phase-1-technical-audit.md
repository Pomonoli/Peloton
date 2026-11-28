# Peloton v1.0.0 Phase 1 technical audit

Audited 28 November 2026 against `Pomonoli/Peloton` main at `820821bc3c84b14c3d22efdc325a375340300baf`. The review covered the Go server and adapters, worker dispatch, PostgreSQL migrations and queries, SvelteKit routes and lifecycle, dependencies, and build and test tooling.

## Findings and implementation

| Severity | Finding and impact | Change |
| --- | --- | --- |
| High | HTTP rate accounting could key requests on an unverified session cookie or forwarding header. Socket ports separated requests from the same peer, and the limiter table could grow without a hard bound. | Keyed limits and audit attribution on canonical client IPs. Forwarded addresses are accepted through configured proxy CIDRs. The limiter bounds its table and expires idle buckets. |
| High | HTTP metrics accepted variable route and method labels. This could retain member identifiers and signed link paths and grow memory use. | Metrics now use registered route patterns and a finite set of methods. Unknown routes and methods use bounded labels. |
| High | File uploads could silently accept truncated activity originals or photos. | Both upload paths enforce the file and request limits, return HTTP 413 for oversized input, and clean multipart temporary files. |
| Medium | Concurrent worker processors could exceed the account’s import limit. A publish timeout could mark an item failed even if it reached JetStream. A new import within the deduplication window could be suppressed. | PostgreSQL serializes claims per account and counts occupied slots under the same lock. A claim has its own publish key. Unconfirmed publishes use the existing bounded stale-item retry, whose update now runs atomically. |
| Medium | The JSON decoder could accept trailing values, and some HTTP responses included internal error details or omitted private caching directives. | Enforced one size-bounded JSON value, sanitized readiness and internal import errors, and set private no-store policies on share responses and downloads. Attachment filenames use standard MIME encoding. |
| Medium | In-app navigation between share links could keep showing the first ride. Loading the rider directory triggered a redundant speed-versus-distance request. | The share view reloads on token changes and aborts obsolete requests. Scatter data loading depends on the selected riders and filters, independently of directory and color updates. |
| Medium | The protobuf compatibility gate failed before Peloton's first tag. The container used a different Go stub generator from the quality gate and installed npm packages before reading the repository's install policy. | Defined a pre-release compatibility baseline, made CI install the pinned protobuf tools, and built the container with the verified committed Go stubs. The Node stage applies `.npmrc` before installation. Build mounts keep working sources and caches out of intermediate layers. Local env files and preview credentials are excluded from the build context. |
| Low | A retired federation-era HTTP helper and a PostgreSQL utility had no callers. Transaction rollback could wait indefinitely after request cancellation. | Removed the unused code and bounded rollback to five seconds. Verified the historical secret-scan match was an in-memory test object key and scoped the ignore to its original fingerprint. |

### Follow-up hardening

The follow-up started at `fde5e2d7893a906c9de3b14ed7ecbc1770ba369e`. The earlier report counted 69 Go lint findings with the default reporting caps. With both caps removed, the same checkout reported 56 cognitive complexity, six function length, ten security analyzer, and 13 staticcheck findings, for a total of 85.

- Bounded the Strava experiment's local file opens to the resolved directory while preserving symlink input. Removed unchecked narrowing conversions from heatmap storage and lookup. pgx validates parameters for PostgreSQL's `smallint` columns, and tile lookups decode signed coordinates directly from the existing binary format.
- Refactored imports, FIT timing, cycling calculations, heatmaps, segment matching and rankings, and historical record rebuilds. Kept existing file-format fallbacks, transaction and post-commit boundaries, ranking order, and cache encoding. Added and ran regressions for overlapping GPS timing sections and signed heatmap coordinates before refactoring those paths. Added a local-file symlink regression.
- Kept the development license checker and its allowlist. Scoped npm overrides to its dependency tree, upgrading `glob` from 13.0.6 to 14.0.6 and `minimatch` from 10.2.6 to 11.0.9. These address cancellation handling and pattern matching resource use. Verified that an intentionally restricted allowlist still rejects a disallowed license. [glob advisory](https://github.com/advisories/GHSA-3g3m-2fjr-6pw4) · [minimatch advisory](https://github.com/advisories/GHSA-g3hv-75wg-m249)

## Data and compatibility

The queue uses the existing `import_queue_account_status_idx` to count active items. The fix runs on the existing schema at version 93. It preserves every migration, source archive, account record, provider credential, visibility rule, and upstream attribution. Garmin and Strava code paths, owner-restricted originals, signed-in member sharing, and administrative routes remain supported. The `/api/friends` compatibility alias and old UI redirects still resolve to supported views.

For reverse-proxied installations, set `CAIRN_HTTP_TRUSTED_PROXIES` to the CIDRs of the reverse proxies. With the default empty value, requests are grouped by their socket peer. Metrics dashboards that filtered on concrete request paths should use the registered route patterns.

## Verification

The initial audit stopped at repository-wide Go lint. The follow-up ran the full quality gate twice with `CAIRN_TEST_DATABASE_URL` set to a disposable PostgreSQL 17 database. The second run verified the final source and regression tests.

| Check | Result |
| --- | --- |
| `make check` | **Passed.** Protobuf generation, compatibility and lint, web lint and types, Go formatting, lint and vet, unit and integration tests, coverage, audits, builds, and Fleetlint all completed. Fleetlint reported zero errors and its existing `docs/architecture` warning. |
| Repository-wide Go lint | **Passed with zero findings.** Independently repeated with `--max-issues-per-linter=0 --max-same-issues=0` and the configured `integration,embedweb` build tags. Linter configuration and thresholds were retained. |
| Go unit and targeted regression tests | **Passed.** The complete unit suite ran with `-race -shuffle=on -count=1`. The standalone PostgreSQL repository suite and 16 race-enabled server integration tests passed, covering historical FIT timing, Garmin import, cycling distance and records, segment discovery and catalog queries, and heatmap aggregation and privacy. The concurrent queue claim and signed heatmap lookup regressions also passed under the race detector. |
| PostgreSQL integration and coverage | **Passed.** `make cover` ran the full integration suite on native PostgreSQL 17.12, TimescaleDB 2.27.0, and PostGIS 3.5.2. The built binary applied all 93 migrations to a separate empty database. Go coverage was 73.4% against a 57% floor. The workspace's Docker VFS storage exhausted available disk while creating a container from the pinned CI image, so validation used native packages. The initial audit also passed against PostgreSQL 18.3. |
| Frontend unit tests and coverage | **Passed.** All 285 Vitest tests passed. Coverage was 98.04% statements, 95.27% branches, 98.00% functions, and 98.75% lines against the existing 95% thresholds. Svelte reported zero errors and warnings. |
| Browser regression suites | **Passed.** Chromium exercised the rebuilt static bundle with fixture APIs across all six suites, covering Head-to-Head, heatmap and Territory, Peloton views, segment detail, recorded routes and planner, and ride comparisons with share-link navigation. |
| Dependency, license, and secret audits | **Passed.** The Go vulnerability scan and both moderate-threshold npm audits reported zero vulnerabilities. The full npm tree previously reported 19 moderate findings from two advisories. License checks, dependency tidiness and usage checks, and redacted Git history and staged secret scans passed. |
| Build | **Passed.** The quality gate rebuilt the Node and static SvelteKit bundles and the Go server. A separate `embedweb` build compiled and ran its `version` command. The initial audit built `docker/Dockerfile.core` and verified the image's `version` command and nonroot UID and GID 65532. Initial image ID `sha256:b6932f44aa789dca8dcb146ba4112c9b8e49f394a6dc43a9fc8c4a15050eaf2b`. |

## Manual verification and later phases

- **Dependabot alert #2 (moderate).** The GitHub REST request `GET /repos/Pomonoli/Peloton/dependabot/alerts/2` returned HTTP 403 (`Resource not accessible by integration`). A maintainer with Dependabot alert read access must open the alert and record the ecosystem, package, manifest, development or runtime scope, GHSA or CVE, affected version range, first patched version, and current alert state. Compare those details to the resolved dependencies on `main` after GitHub reevaluates the updated lockfile. If the alert remains open and the affected version is present, update the affected dependency and rerun its audit and regression tests. Until those details are verified, the alert could describe a separate dependency and its runtime exposure is unknown. [Dependabot alert #2](https://github.com/Pomonoli/Peloton/security/dependabot/2)
- Full-size self-hosted query plans, live provider interoperability with production credentials, and nginx or Caddy forwarding behavior remain unverified. Phase 2 can use representative historical GPS data to validate calculation changes. Phase 4 can measure queries, verify ingress forwarding and metrics access, and exercise provider failures under load.
- The MapLibre code and worker remain the largest web assets. The existing builds warn about chunk size. Packaging and publication still reference the Cairn build-image namespace and are work for Phase 5.

## Git references

- Starting main [`820821bc`](https://github.com/Pomonoli/Peloton/commit/820821bc3c84b14c3d22efdc325a375340300baf)
- Phase 1 implementation [`d092000`](https://github.com/Pomonoli/Peloton/commit/d092000fc6abe0b875c7c78f0843193cd6bbbca2)
- Leaderboard test stabilization [`f08b12d`](https://github.com/Pomonoli/Peloton/commit/f08b12dd6b2b57fd5e4b91d570bb8a6b0ffb2e4b)
- Docker build isolation [`11b2ecd`](https://github.com/Pomonoli/Peloton/commit/11b2ecd654a74653a372abc045183094591e1985)
- Follow-up starting point [`fde5e2d`](https://github.com/Pomonoli/Peloton/commit/fde5e2d7893a906c9de3b14ed7ecbc1770ba369e)

**Technical quality gate PASS.** Phase 1 release sign-off is pending manual verification of Dependabot alert #2.
