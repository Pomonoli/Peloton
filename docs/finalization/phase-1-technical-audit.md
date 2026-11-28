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

## Data and compatibility

The queue uses the existing `import_queue_account_status_idx` to count active items. The fix runs on the existing schema at version 93. It preserves every migration, source archive, account record, provider credential, visibility rule, and upstream attribution. Garmin and Strava code paths, owner-restricted originals, signed-in member sharing, and administrative routes remain supported. The `/api/friends` compatibility alias and old UI redirects still resolve to supported views.

For reverse-proxied installations, set `CAIRN_HTTP_TRUSTED_PROXIES` to the CIDRs of the reverse proxies. With the default empty value, requests are grouped by their socket peer. Metrics dashboards that filtered on concrete request paths should use the registered route patterns.

## Verification

| Check | Result |
| --- | --- |
| `make check` | **Failed** at repository-wide Go lint after protobuf generation, compatibility, protobuf lint, frontend lint and type checks, and Go formatting passed. Go lint reported 69 findings, down from 83 on the starting checkout. Changed-line Go lint reported zero findings. |
| Go unit tests and vet | **Passed.** Ran the full unit suite with `-race -shuffle=on -count=1` and vet with the `integration,embedweb` build tags. |
| PostgreSQL integration and coverage | **Passed on rerun.** `make cover` ran the full integration suite with PostgreSQL 18.3, TimescaleDB 2.27.0 and PostGIS 3.6.1. All 93 migrations applied. Go coverage was 73.3% against a 57% floor. The first standalone integration run timed out awaiting a Head-to-Head leaderboard update. The revised test passed three consecutive reruns. The concurrent queue regression also passed under the race detector against the database. The CI PostgreSQL 17 image exceeded the workspace's disk capacity. |
| Frontend unit tests and coverage | **Passed.** 285 Vitest tests, including new map, territory, chart, sorting and weather checks. Coverage was 98.04% statements, 95.27% branches, 98.00% functions, and 98.75% lines against the existing 95% thresholds. Svelte reported zero errors and warnings. |
| Browser regression suites | **Passed.** Head-to-Head, heatmap and Territory, Peloton views, segment detail, recorded routes and planner, and ride comparisons including share-link navigation. Ran against the static bundle in Chromium using fixture APIs. |
| `make audit` | **Passed.** Go vulnerability scan, both license checks, dependency tidiness, npm high-severity gate, unused dependency check, and redacted Git history secret scan. The production-only npm audit found zero advisories. |
| Build and supporting-tool checks | **Passed.** Node and static SvelteKit builds, Go binaries with and without the embed tag, Dockerfile checks, workflow lint, shell and Python syntax checks, Compose config validation and Fleetlint. Fleetlint reported one existing documentation-path warning. |
| Production Docker image | **Passed.** Built `docker/Dockerfile.core` and ran the image’s `version` command. The builder inherited the published toolchain image with the workspace CA added for registry and module downloads. The runtime image uses UID and GID 65532. Local image ID `sha256:b6932f44aa789dca8dcb146ba4112c9b8e49f394a6dc43a9fc8c4a15050eaf2b`. |

## Release blockers and later phases

- **Go lint gate.** The starting checkout reported 83 findings. The final full gate still reports 69 findings, chiefly cognitive complexity and function length, plus security-analyzer findings to resolve. Some are in the importer, heatmaps, and cycling calculations. Refactoring those paths requires preserving their current behavior and should be paired with the Phase 2 reference fixtures. The changed-line lint check passes.
- The production npm dependency audit found no advisories. The full npm audit reports 19 moderate advisories in the development-only license checker dependency tree. The supported high-severity gate passes. npm suggests a breaking downgrade to address the transitive findings.
- GitHub reports one moderate Dependabot alert. The connected credential received HTTP 403 when reading the alert details, so its package and relationship to the npm findings remain unverified. [Dependabot alert #2](https://github.com/Pomonoli/Peloton/security/dependabot/2)
- Full-size self-hosted query plans, live provider interoperability with production credentials, and nginx or Caddy forwarding behavior remain unverified. Phase 2 can use representative historical GPS data to validate calculation changes. Phase 4 can measure queries, verify ingress forwarding and metrics access, and exercise provider failures under load.
- The MapLibre code and worker remain the largest web assets. The existing builds warn about chunk size. Packaging and publication still reference the Cairn build-image namespace and are work for Phase 5.

## Git references

- Starting main [`820821bc`](https://github.com/Pomonoli/Peloton/commit/820821bc3c84b14c3d22efdc325a375340300baf)
- Phase 1 implementation [`d092000`](https://github.com/Pomonoli/Peloton/commit/d092000fc6abe0b875c7c78f0843193cd6bbbca2)
- Leaderboard test stabilization [`f08b12d`](https://github.com/Pomonoli/Peloton/commit/f08b12dd6b2b57fd5e4b91d570bb8a6b0ffb2e4b)
- Docker build isolation [`11b2ecd`](https://github.com/Pomonoli/Peloton/commit/11b2ecd654a74653a372abc045183094591e1985)

**FAIL** — The mandatory Go lint gate still fails.
