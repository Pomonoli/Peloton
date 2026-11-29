# Peloton v1.0.0 Phase 5 release and PWA audit

**RELEASE READY — PUBLICATION PENDING.**

Audited on 29 November 2026. The release candidate is `eeb1ebd8ceb553c01bf8bfd516b50b390671b36d`. Work began at `3dff467317b0c7b3494a18048e01532e7c54b4d0` on `Pomonoli/Peloton` main. Phase 5 preserves schema 93, existing accounts and archives, Garmin and Strava integration contracts, member visibility, geographic privacy, and the eligibility of regular riders with administrative permissions. [Finalization sign-off](release-signoff.md)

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

Pull requests and main run the repository quality gate, unsuppressed Go lint and the six Chromium regressions. For a signed version tag on main, the release workflow builds a single linux/amd64 OCI archive with BuildKit provenance and an SBOM. It loads, verifies and smoke-tests the archived image against disposable services before handing the archive to the publishing job. That job checks the same registry digest, signs it with cosign, checks GitHub provenance and attaches a separate SPDX SBOM to the GitHub release. Version and full-commit tags point to the image in `ghcr.io/pomonoli/peloton`. The verification commands use the digest. The publishing job checks for an existing GitHub release before writing any registry tags. The first-release Protobuf check treats GitHub’s all-zero before SHA as an absent baseline and compares with a real source commit. An isolated first-tag test verified that path.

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
| `make check` | Passed with PostgreSQL-backed integration tests and the existing coverage thresholds. It ran protobuf generation, compatibility and lint, Go format and vet, web checks, race tests, audits and builds. Fleetlint reported zero errors and its existing architecture warning. |
| Go and PostgreSQL | The Go unit suite ran with the race detector and shuffled test order. PostgreSQL integration and coverage passed at 73.8% against the 57% minimum. A separate repository-wide lint run with both reporting caps disabled found zero issues. |
| Frontend | 294 Vitest tests passed. Svelte reported zero errors and warnings. Coverage was 98.06% statements, 95.32% branches, 98.00% functions and 98.76% lines. |
| Hosted quality check | The hosted check job passed `make check`, uncapped Go lint and all six browser suites on `317ff1f`, before the Makefile-only first-tag fix. The final candidate passed the complete local gate with the all-zero Protobuf baseline input. The separate scheduled/manual mutation job was still running at sign-off. [Hosted check](https://github.com/Pomonoli/Peloton/actions/runs/46219704104/job/141211453555) |
| Browser regressions | All six suites passed against the final candidate static bundle in pinned Chromium 151. Covered Head-to-Head, Heatmap and Territory, responsive Peloton views, segment detail, recorded routes and the planner, and ride comparisons. |
| Signing, permissions and workflow checks | `actionlint` and shell parsing passed. A local BuildKit OCI archive test verified provenance index selection and runtime loading. A separate Git fixture verified that the signature check distinguishes signed and unsigned tag objects. Hosted tag execution, registry signing and upload depend on the signed tag. |
| Security and dependencies | Govulncheck and npm reported zero vulnerabilities. Go and npm license checks, module tidiness, dependency usage and the redacted Gitleaks Git-history scan passed. |
| Production image | Built and started as UID/GID 65532 on linux/amd64. Liveness and readiness passed with PostgreSQL, JetStream and Silo. The fresh database reached schema 93. CLI, OCI labels, API and Settings agreed on version and commit. Local image ID `sha256:92a5fbb2e6042d8995798f010e004beb4c2e2989791e34ed0b706434fbdaf26d`. |
| Install, updates and connectivity | Chromium verified manifest MIME type, icon dimensions and maskable artwork, installation and launch, offline reload and retry, version and cache headers, and sign-out. A fixture with an unavailable route chunk exercised SvelteKit’s stale-build recovery. Replacing two running images preserved a signed-in deep link and an unsaved form until the user reloaded. |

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

| Item | Value |
| --- | --- |
| Candidate source commit | `eeb1ebd8ceb553c01bf8bfd516b50b390671b36d` |
| Git tag | `v1.0.0` remains uncreated and awaits the maintainer's signing key. The managed session could not access a configured key and GPG could not open its read-only home. |
| GitHub release | Pending at `https://github.com/Pomonoli/Peloton/releases/tag/v1.0.0` |
| Release image | `ghcr.io/pomonoli/peloton:v1.0.0` is pending. The local Docker image ID is a validation reference. |
| Main | The validated application commit is on main. The final audit follows in a documentation commit. |

Configure the maintainer's Git signing key on a workstation and use a GitHub session with push access. After the candidate is on main, publish the signed tag at the validated commit. The documentation commit contains the audit.

```sh
git fetch origin main --tags
candidate=eeb1ebd8ceb553c01bf8bfd516b50b390671b36d
git merge-base --is-ancestor "$candidate" origin/main
test -z "$(git ls-remote --tags origin refs/tags/v1.0.0)"
git tag -s v1.0.0 "$candidate" -m 'Peloton v1.0.0'
git verify-tag v1.0.0
git push origin refs/tags/v1.0.0
gh run list --repo Pomonoli/Peloton --workflow build-core.yml --branch v1.0.0
gh run watch --repo Pomonoli/Peloton --exit-status
gh release view v1.0.0 --repo Pomonoli/Peloton
```

Choose the Peloton release run for `v1.0.0` when prompted. Verify the image revision against the tag's dereferenced commit. Pull by the digest listed in the release, run `cairn version`, and verify the cosign and provenance commands in the release notes. Confirm the release SPDX SBOM is downloadable. If GHCR denies publication, use the Peloton package's **Manage Actions access** settings to grant the repository write access. Set package visibility to **Public** for anonymous pulls. The session could push main and dispatch checks, and received HTTP 403 for Actions policy, packages, CodeQL alerts, Dependabot alerts and repository security administration endpoints. Private vulnerability reporting currently requires a maintainer to enable it under the repository’s code security settings.

## Homelab deployment

The owner reported a healthy app, PostgreSQL and Silo, a ready JetStream connection, sufficient disk, private dependency ports and bounded logging for all four services. Cloudflare Tunnel forwards to the app's published port. The apparent client peer is the shared Docker gateway `192.168.32.1`. The owner leaves `CAIRN_HTTP_TRUSTED_PROXIES` unset and accepts shared per-IP rate limits and attribution. The owner also accepts the potential for permanent data loss without backup infrastructure. [Homelab operations](../homelab-operations.md)

After release verification, run the application-only update from the current Compose project. Preserve the environment file and volume mappings. Use the maintainer's signing public key when verifying the tag.

```sh
cd ~/homelab/peloton
docker compose config --quiet
docker compose ps -a
docker compose exec -T app /usr/local/bin/cairn version
docker compose exec -T app /usr/local/bin/cairn migrate version
previous_image=$(docker inspect --format '{{.Image}}' "$(docker compose ps -q app)")
docker image tag "$previous_image" "peloton:rollback-$(date +%Y%m%d-%H%M%S)"

git fetch --tags origin
git verify-tag v1.0.0
git switch --detach v1.0.0
read -r version revision epoch < <(scripts/build-metadata.sh)
test "$version" = v1.0.0
docker compose build --build-arg "VERSION=$version" --build-arg "COMMIT=$revision" \
  --build-arg "SOURCE_DATE_EPOCH=$epoch" app
docker compose up -d --wait --wait-timeout 180 --no-deps --no-build --pull never app
docker compose exec -T app /usr/local/bin/cairn healthcheck --ready
docker compose exec -T app /usr/local/bin/cairn version
docker compose logs --tail 80 app
```

Schema 93 stays in use. If an older instance needs pending migrations, follow the existing auto-migrate or explicit migration procedure. Compare schema compatibility before using the saved image for rollback. [Migration and rollback instructions](../homelab-operations.md#disk-usage-and-compatible-rollback)

After deployment, check an existing sign-in, deep link, Settings version, one signed-in share link and the same link signed out. Confirm private responses bypass Cloudflare caching, mutable PWA resources revalidate, old missing assets return 404, and an existing home-screen shortcut launches the new version. Install and relaunch from Android Chrome, iOS Safari and desktop Chromium, and check the compact layout on the owner's TV browser if used. Exercise an approved live Garmin sync and optional Strava sync, segment discovery, routing, basemap and weather with a test rider. Those physical-device and provider exercises remain manual.
