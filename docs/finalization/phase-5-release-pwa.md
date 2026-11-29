# Peloton v1.0.0 Phase 5 release and PWA audit

**PASS WITH LIMITATIONS.** Peloton `v1.0.0` is published. Physical-device checks, live provider checks and the owner's production deployment remain manual.

Audited on 29 November 2026. The release candidate is `ba7297258588be125ecfd613b105735013f0efd5`. Work began at `3dff467317b0c7b3494a18048e01532e7c54b4d0` on `Pomonoli/Peloton` main. Phase 5 preserves schema 93, existing accounts and archives, Garmin and Strava integration contracts, member visibility, geographic privacy, and the eligibility of regular riders with administrative permissions. [Finalization sign-off](release-signoff.md)

## Branding and installation

- The installed app, browser metadata, login and error pages, Settings, release notes and container labels identify Peloton. The light and dark blue bicycle identity and the existing Apple touch icon and favicons remain in use. The app and manifest share the product name and description.
- The manifest uses `/` for the stable ID, start URL and scope. Its standalone display preserves the previous start URL and origin. It provides regular 192 × 192 and 512 × 512 PNG icons and a separate opaque 512 × 512 maskable icon. The existing 180 × 180 iOS icon remains linked.
- Chromium installed and launched the app through DevTools. The mobile run exercised the Android-sized viewport, navigation, dark appearance, the viewport-fit declaration and the authenticated deep link after a required password change. The sign-in fix carries the requested destination through session invalidation, including passkey and second-factor completion.

## Connection, updates and privacy

- The small service worker handles app document navigation failures and gateway errors. It serves a public offline page with a retry link. Requests for credentials, APIs, activity data and assets continue through normal browser fetches. The worker has no Cache Storage writes, and a failed registration leaves browser use available.
- An open app reports a lost browser connection. The initial identity request has a deadline, and a failed identity check shows a retry page. If the browser cannot load the app entry assets, the initial shell displays a retry message. Retry preserves the requested URL.
- The HTML shell, manifest, worker, mutable icons and SvelteKit version document revalidate. Existing fingerprinted assets are immutable. A missing old asset returns an uncached 404. On an in-app navigation that needs a retired route chunk, SvelteKit checks the current version and can reopen the requested page. Idle sessions continue without polling or an update prompt. A reload or relaunch obtains the new shell.
- Private API, authentication, shares and content retain their server-side cache policies. In Chromium, Cache Storage remained empty through installation, offline recovery and logout. Revisiting Settings after logout returned to sign-in.

## Versioning and release pipeline

A clean version-tagged checkout supplies the SemVer tag, full commit and commit time. Untagged builds use a development version tied to the commit. Tracked working-tree changes add a dirty suffix. The documented local and CI Docker builds use the same metadata inputs. The `cairn version` command, OCI labels, `/api/version` and Settings describe the same application build. The SvelteKit version document identifies the embedded frontend build.

Pull requests and main run the repository quality gate, unsuppressed Go lint and the six Chromium regressions. The release workflow accepts an unsigned annotated version tag whose commit is on main. It checks the tag against the build metadata and requires matching changelog notes. It builds a single linux/amd64 OCI archive with BuildKit provenance and an SPDX SBOM, then verifies and smoke-tests that archive against disposable services. The publishing job checks for an existing release, copies the validated archive to the registry, compares the registry digest, signs and verifies the image with cosign, and verifies GitHub provenance. It attaches a separate SPDX SBOM to the GitHub release. The first-release Protobuf check treats GitHub’s all-zero before SHA as an absent baseline and compares with a real source commit. An isolated first-tag test verified that path.

The build-base workflow checks the inherited recipe without publishing. The core and CI use the verified public upstream build-base digest `sha256:2dbbf47ed13d89ec27f8e7dd75322a926d7995727a1890dd42feff986bf9bab7`. CodeQL retains its Go, JavaScript and TypeScript, and Actions analysis. The workflow passed static validation. GitHub returned HTTP 404 when the CodeQL workflow was queried by path. Hosted CodeQL and Dependabot alert results could not be verified in this session.

## Candidate validation

The first hosted run exposed a Stats layout overflow at 320 px. The By Sport
table measured 316 px in a 297 px container when reproduced with a wider
fallback font. The Stats-only compact spacing brings both tables inside the
same container while preserving one-line numeric values and the original
browser assertions. [Initial hosted check](https://github.com/Pomonoli/Peloton/actions/runs/46218232329)

Validation used Go 1.27.4, Node 26.13.1 for the local quality gate, Chromium 156.0.8078.79, Playwright’s pinned Chromium 151.0.7922.34, and disposable PostgreSQL 17.12, TimescaleDB 2.27.0 and PostGIS 3.5.2. The local Docker daemon's VFS storage prevented the large pinned PostgreSQL image from loading, so the embedded production candidate was tested against native PostgreSQL and the pinned Silo and NATS containers. The release workflow uses the pinned PostgreSQL image on the hosted runner. The production Docker build used the build-base Node 24.21.0 and mounted the workspace CA for build-only dependency access.

| Gate | Verified result |
| --- | --- |
| `make release V=v1.0.0` | Passed `make check` on the tagged commit with a disposable PostgreSQL instance and the first-tag Protobuf baseline input. It ran protobuf generation, compatibility and lint, Go format and vet, web checks, race tests, audits and builds. Fleetlint reported zero errors and its existing architecture warning. |
| Go and PostgreSQL | The Go unit suite ran with the race detector and shuffled test order. PostgreSQL integration and coverage passed at 73.8% against the 57% minimum. A separate repository-wide lint run with both reporting caps disabled found zero issues. |
| Frontend | 294 Vitest tests passed. Svelte reported zero errors and warnings. Coverage was 98.06% statements, 95.32% branches, 98.00% functions and 98.76% lines. |
| Hosted quality check | The tagged commit passed `make check` using the pinned PostgreSQL service, uncapped Go lint and all six Chromium suites. The domain mutation suite also passed. [Hosted check](https://github.com/Pomonoli/Peloton/actions/runs/46231431100/job/141247898039) · [Mutation suite](https://github.com/Pomonoli/Peloton/actions/runs/46231431100/job/141247898200) |
| Browser regressions | All six suites passed locally on the tagged source in pinned Chromium 151. Covered Head-to-Head, Heatmap and Territory, responsive Peloton views, segment detail, recorded routes and the planner, and ride comparisons. |
| Release policy and workflow checks | `actionlint` and shell parsing passed. The release-source step rejected a lightweight tag and accepted the unsigned annotated tag with the correct commit and changelog. A local BuildKit OCI archive probe verified lookup of the versioned index and its SLSA and SPDX predicate layers. |
| Security and dependencies | Govulncheck and npm reported zero vulnerabilities. Go and npm license checks, module tidiness, dependency usage and the redacted Gitleaks Git-history scan passed. |
| Local production build | Built from the tagged source and ran as UID/GID 65532 on linux/amd64. Liveness and readiness passed with PostgreSQL, JetStream and Silo. The fresh database reached schema 93. CLI, OCI labels, API and Settings agreed on the release version and commit. Local image ID `sha256:87675e666c58f558b168bec3e55c3565042c6f65f0b0beabafb317e679adc938`. |
| Published production image | The hosted job verified the imported image config against the OCI archive, matched its BuildKit provenance to the tagged commit, and checked non-root execution, version metadata, readiness and the Chromium PWA suite against the pinned disposable services. The publishing job used that archive. [Hosted image validation](https://github.com/Pomonoli/Peloton/actions/runs/46231431100/job/141251494740) |
| Install, updates and connectivity | Chromium verified manifest MIME type, icon dimensions and maskable artwork, installation and launch, offline reload and retry, version and cache headers, and sign-out on the tagged build. A fixture with an unavailable route chunk exercised SvelteKit’s stale-build recovery. During the earlier Phase 5 update test, replacing two running images preserved a signed-in deep link and an unsaved form until reload. |

### Production assets

The static output fell from **3,110,058 B to 3,065,758 B**. Moving the
Waasland engine to `web/waas-engine` removed **63,881 B** of duplicate public
files while keeping the lazy, fingerprinted production chunks. The new icon
and recovery assets account for most of the difference between duplicate bytes
removed and total savings.

On a fresh Chromium Pixel 7 viewport with simulated 100 ms latency and
400 KiB/s download throughput, the sign-in route requested 37 JavaScript and CSS
assets in both builds. Their size moved from **472,488 B to 473,124 B**
(**145,978 B to 146,243 B** when gzip-compressed for comparison). The app
did not request the MapLibre worker on sign-in. The largest map chunk
(1,076,571 B) and worker (518,989 B) remained route-level assets. Map,
recorded-route and planner fixtures passed. Compression at the public entry
point continues to use Cloudflare.

Read-only checks on the currently deployed `https://peloton.jton.be` returned HTTP 200 for liveness, the manifest and the SvelteKit version document. Cloudflare returned Brotli for the deployed bootstrap asset and marked the manifest and version document dynamic. Repeat cache and session checks on the release after the owner deploys it.

## Release publication

GitHub's first tagged run accepted the unsigned tag and built the OCI archive. It stopped after import because the runner's containerd image store reported a manifest digest where the comparison expected a config digest. The workflow on main now hashes the loaded config and checks it against the archive. Its first retry passed the production smoke test and signed the image in GHCR. GitHub rejected the custom SLSA predicate, so the workflow stopped before creating the release. The workflow now uses GitHub's native attestation for the same digest it signs and verifies with cosign. The signed OCI index contains the BuildKit provenance that the workflow checks against the tagged source. [Initial tagged run](https://github.com/Pomonoli/Peloton/actions/runs/46228275858) · [First retry](https://github.com/Pomonoli/Peloton/actions/runs/46229973583) · [Release run](https://github.com/Pomonoli/Peloton/actions/runs/46231431100)

| Item | Value |
| --- | --- |
| Tagged source commit | `ba7297258588be125ecfd613b105735013f0efd5` |
| Git tag | `v1.0.0`, annotated and unsigned. GitHub confirmed the tag object `b071887884d28bd3758cec4f1129b46c8d67a04c` and its target commit. |
| GitHub release | [Peloton v1.0.0](https://github.com/Pomonoli/Peloton/releases/tag/v1.0.0), published as a stable release on 29 November 2026 at 07:19 CET. |
| GHCR tags | `ghcr.io/pomonoli/peloton:v1.0.0` and `ghcr.io/pomonoli/peloton:sha-ba7297258588be125ecfd613b105735013f0efd5` resolved anonymously to the same linux/amd64 OCI index. |
| GHCR digest | `ghcr.io/pomonoli/peloton@sha256:fa1cf3b26ae404adadbaec2efce9fd8a81e439d7da986ebd69c10f13ed2632a0` |
| Release SBOM | [peloton-v1.0.0.spdx.json](https://github.com/Pomonoli/Peloton/releases/download/v1.0.0/peloton-v1.0.0.spdx.json) downloaded and matched GitHub's SHA-256 digest `37d90faa16f3b59a72bc11cd5fe4a28ee93d956eae5b1fd7e988797fa5c76215`. |
| Image verification | Cosign verified the index signature. GitHub's native provenance attestation verified in the publishing job and independently from its public registry bundle. The platform metadata and embedded BuildKit provenance matched the tagged source, and the embedded SPDX SBOM matched the platform manifest. [Publishing job](https://github.com/Pomonoli/Peloton/actions/runs/46231431100/job/141252265789) · [GitHub attestation](https://github.com/Pomonoli/Peloton/attestations/73627364) |

The publishing workflow ran from main at `0b55f8bc0a626e30895ba2b11c4a966fea00cf72`. The quality and build jobs checked out the source of `v1.0.0`. An anonymous pull by digest ran `cairn version` and reported `v1.0.0` with the tagged commit. Use the digest and verification commands in the release notes. Private vulnerability reporting requires a maintainer to enable it under the repository’s code security settings. [Release notes](https://github.com/Pomonoli/Peloton/releases/tag/v1.0.0)

## Homelab deployment

The owner reported a healthy app, PostgreSQL and Silo, a ready JetStream connection, sufficient disk, private dependency ports and bounded logging for all four services. Cloudflare Tunnel forwards to the app's published port. The apparent client peer is the shared Docker gateway `192.168.32.1`. The owner leaves `CAIRN_HTTP_TRUSTED_PROXIES` unset and accepts shared per-IP rate limits and attribution. The owner also accepts the potential for permanent data loss without backup infrastructure. [Homelab operations](../homelab-operations.md)

After release verification, run the application-only update from the current Compose project. Preserve the environment file and volume mappings. Compare the tag's commit with the verified release image revision.

```sh
cd ~/homelab/peloton
docker compose config --quiet
docker compose ps -a
docker compose exec -T app /usr/local/bin/cairn version
docker compose exec -T app /usr/local/bin/cairn migrate version
previous_image=$(docker inspect --format '{{.Image}}' "$(docker compose ps -q app)")
docker image tag "$previous_image" "peloton:rollback-$(date +%Y%m%d-%H%M%S)"

git fetch --tags origin
test "$(git cat-file -t refs/tags/v1.0.0)" = tag
expected_revision=ba7297258588be125ecfd613b105735013f0efd5
test "$(git rev-parse 'refs/tags/v1.0.0^{commit}')" = "$expected_revision"
git switch --detach v1.0.0
read -r version revision epoch < <(scripts/build-metadata.sh)
test "$version" = v1.0.0
test "$revision" = "$expected_revision"
docker compose build --build-arg "VERSION=$version" --build-arg "COMMIT=$revision" \
  --build-arg "SOURCE_DATE_EPOCH=$epoch" app
docker compose up -d --wait --wait-timeout 180 --no-deps --no-build --pull never app
docker compose exec -T app /usr/local/bin/cairn healthcheck --ready
docker compose exec -T app /usr/local/bin/cairn version
docker compose logs --tail 80 app
```

Schema 93 stays in use. If an older instance needs pending migrations, follow the existing auto-migrate or explicit migration procedure. Compare schema compatibility before using the saved image for rollback. [Migration and rollback instructions](../homelab-operations.md#disk-usage-and-compatible-rollback)

After deployment, check an existing sign-in, deep link, Settings version, one signed-in share link and the same link signed out. Confirm private responses bypass Cloudflare caching, mutable PWA resources revalidate, old missing assets return 404, and an existing home-screen shortcut launches the new version. Install and relaunch from Android Chrome, iOS Safari and desktop Chromium, and check the compact layout on the owner's TV browser if used. Exercise an approved live Garmin sync and optional Strava sync, segment discovery, routing, basemap and weather with a test rider. Those physical-device and provider exercises remain manual.
