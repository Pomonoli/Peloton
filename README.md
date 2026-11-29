# Peloton

Peloton is an invite-only, self-hosted cycling and running platform for a small group of friends. Switch between **Peloton Cycling** and **Peloton Run** from the profile menu. Both environments use the same account and installed web app. Open **Social → Riders** or **Social → Runners** to browse member activity in the selected sport. [Member visibility](docs/visibility-model.md) · [Peloton Run](docs/peloton-run-implementation.md)

## Features

- **Invite-only sharing.** Compare cycling records and segment efforts in Head-to-Head, see shared rides and crossed paths, and apply geographic privacy zones to shared maps. Browse Favorite Routes and recordings from riders who share with the group.

- **Recorded routes.** Explore routes automatically discovered from repeat rides. Browse rider leaderboards, open a recording in the Route Planner, or export GPX. [Recorded routes](docs/recorded-routes.md)

- **Waasland route planner.** Public route planning for climbs, cobbles, gravel and uninterrupted riding, up to 200 km, with wind, named places, direction preferences and GPX export. [Planner documentation](docs/waasland-planner.md)

- **Garmin Connect sync.** Connect a Garmin Personal API key in **Settings → Connections → Garmin Connect** to import available cycling and running history and check for new activities. Use **Sync Now** to start a check yourself. Garmin activities without a usable recording are imported as summaries. [Garmin Connect setup](docs/garmin-connect.md)
- **Optional Strava sync.** Connect an authorized Strava account, import cycling and running history, and check for new activities. Peloton combines matching Garmin, Strava, and file recordings from the same sport into one activity. [Strava setup and access requirements](docs/strava-connect.md)
- **File imports.** Upload FIT, GPX or TCX files from **Activities**. File imports work independently of Garmin.
- **Shared segments.** Peloton discovers Strava segment definitions along imported GPS routes and caches them locally. **All Segments** shows the group catalog. **My Segments** filters it to segments you’ve completed. Each Local KOM leaderboard ranks members by their fastest valid effort, calculated from their Peloton rides. The catalog, leaderboards and activity details show average speed in km/h.
- **Running analysis.** View pace in min/km, personal and community running records, dated training load, Local KOM efforts and running-only heatmaps, Territory and Favorite Routes. [Running calculations and limitations](docs/peloton-run-implementation.md)
- **Cycling analysis.** Review ride statistics, elevation and sensor charts, personal records, training load and time in zone. Use the personal heatmap to see where you ride most often, or switch to Territory to see who has ridden the farthest in each area over the last 90 days. [Territory heatmap](docs/ride-analytics.md#territory-heatmap)

External cycling segment discovery uses the public Tailwind KOMpass map feed. Use native running segments for local running matches. Coverage varies by area, and provider changes, outages or request limits can prevent discovery. Peloton queries geographic bounds and matches the GPS tracks locally. Cached definitions remain available for local matching. Segment discovery needs a recorded GPS track. [Provider research](experiments/strava-segments/DYNAMIC_DISCOVERY.md)

## Install the web app

Open your Peloton HTTPS address in a supported browser. On Android and desktop
Chromium, use **Install Peloton** or **Add to Home screen** in the browser menu.
On iPhone or iPad, open the site in Safari and use **Share → Add to Home Screen**.
Launch Peloton from the app icon and sign in if prompted. An installation
uses its own browser or device session where the platform isolates app data.

Peloton needs the running server for sign-in, rides, maps and analysis. If the
connection drops, reconnect and retry. Normal deployments keep the same app
URL. Reload or reopen the app to pick up the latest build. Find the version and
source commit at the bottom of **Settings**.

## Run with Docker

Install Docker Engine or Docker Desktop with the Docker Compose plugin. The repository’s Compose file supplies PostgreSQL with TimescaleDB and PostGIS, NATS with JetStream, and S3-compatible object storage. Build the Peloton image from the repository. It serves the web app and API from one container.

```sh
git clone https://github.com/Pomonoli/Peloton.git
cd Peloton
git fetch --tags origin
git switch --detach v1.0.0
read -r version revision epoch < <(scripts/build-metadata.sh)
docker build -f docker/Dockerfile.core -t peloton:local \
  --build-arg "VERSION=$version" --build-arg "COMMIT=$revision" \
  --build-arg "SOURCE_DATE_EPOCH=$epoch" .
docker compose -f docker-compose.dev.yml up -d --wait postgres nats minio
```

On first setup, generate secrets into a file outside the checkout. Keep this file for future updates.

```sh
(umask 077; set -C; docker run --rm peloton:local gen-secrets > ../peloton.env)
```

Add these settings to `../peloton.env` as plain `KEY=value` lines. Replace the placeholders. Use the database and object storage credentials from [the Compose file](docker-compose.dev.yml) for this local setup.

```dotenv
CAIRN_DATABASE_URL=postgres://<postgres-user>:<postgres-password>@postgres:5432/cairn?sslmode=disable
CAIRN_DATABASE_AUTO_MIGRATE=true
CAIRN_NATS_URL=nats://nats:4222
CAIRN_STORAGE_ENDPOINT=http://minio:9000
CAIRN_STORAGE_ACCESS_KEY_ID=<object-storage-user>
CAIRN_STORAGE_SECRET_ACCESS_KEY=<object-storage-password>
CAIRN_STORAGE_BUCKET=cairn
CAIRN_HTTP_PUBLIC_BASE_URL=http://localhost:8080
CAIRN_INSTANCE_BOOTSTRAP_ADMIN_EMAIL=<admin-email>
CAIRN_INSTANCE_BOOTSTRAP_ADMIN_PASSWORD=<temporary-admin-password>
CAIRN_SEGMENT_DISCOVERY_ENABLED=true
```

Start Peloton on the network created by the Compose file.

```sh
docker run -d --name peloton --restart unless-stopped \
  --network peloton-dev_cairn --env-file ../peloton.env \
  -p 127.0.0.1:8080:8080 peloton:local
```

The published release also provides a version tag and immutable digest for
`ghcr.io/pomonoli/peloton`. See the [GitHub releases](https://github.com/Pomonoli/Peloton/releases)
for availability, verification commands and the SPDX SBOM. The release image targets
`linux/amd64`. To build an unreleased revision, use a clean `main` checkout with the
same commands and omit the tag checkout.

Open `http://localhost:8080`, sign in with the bootstrap admin account and change its temporary password. The bundled dependency stack uses development credentials and unauthenticated NATS. For a shared instance, secure the dependencies, keep their ports private, put Peloton behind an HTTPS reverse proxy, and set `CAIRN_HTTP_PUBLIC_BASE_URL` to the address members use. Use `docker run --rm peloton:local config help` to list settings. Existing configuration keys retain the `CAIRN_` prefix.

Behind a reverse proxy, set `CAIRN_HTTP_TRUSTED_PROXIES` to a comma-separated
list of proxy CIDRs so request limits and audit records can use each client's
address. Leave it empty for direct connections. Forwarding headers are only
used for connections from the configured proxies.

For the existing single-host deployment, see the [homelab operations guide](docs/homelab-operations.md).

### Update

Back up the database and object storage, and keep the environment file and master encryption key. From the same checkout, fetch the desired release tag and repeat the stamped build
above before replacing the application container. Use the same storage services
and environment file.

```sh
docker stop peloton
docker rename peloton peloton-previous
```

Repeat the `docker run` command above, then check `docker exec peloton cairn healthcheck --ready`.
Keep the previous image until you have verified the upgrade and confirmed schema compatibility for rollback. Peloton applies pending migrations on startup with `CAIRN_DATABASE_AUTO_MIGRATE=true`. The Compose volumes hold the database and activity files. The removal of the legacy social and notification features uses the existing schema and preserves historical rows. Account verification and password-reset email still use the configured mail adapter.

### Rebuild cycling records

After deploying the updated server and applying migration 84 (downhill variants) and migration 85 (catalog index), run `docker exec peloton /usr/local/bin/cairn records recompute` with the existing deployment configuration. Existing records must be recomputed to pick up the updated downhill selection and the cumulative-ascent calculation. The command rebuilds historical records for every rider, validates cycling distance and speed, and rematches cycling segments with stored GPS. It can be rerun and preserves original files, activities, and existing raw streams. When stored samples are missing, it can recover them from archived FIT, GPX, or TCX files that are still accessible to the instance. Activities without the necessary measurements may have fewer record categories.

### Backfill activity moving time

After deploying the updated server, run the timing backfill with the deployment's existing database and archive configuration. This command can be rerun.

```sh
docker exec peloton /usr/local/bin/cairn activities backfill-moving-time
```

It uses stored GPS tracks and available FIT or GPX archives to fill in moving time for earlier imports. It refreshes activity average speed, time-based training stress estimates, and gear totals. It preserves elapsed time, source data, imported training stress, manual timing edits, personal records, and segment efforts.

Garmin FIT imports use complete timer start and stop events or the device's timer total. GPS can exclude stops while the timer is running when the track has adequate coverage. GPX imports estimate motion from coherent GPS displacement over windows of about eight seconds. Separate thresholds for starting and continuing movement help distinguish stops from slow climbing. The estimator also detects sustained near-stationary periods, rejects implausible jumps, and omits gaps above the recording's cadence-based limit of 5–15 seconds. At least 70% of the reference duration must be observed. With less coverage, Peloton retains the available source or previously stored time. Very slow movement, short stops, and sustained GPS drift can still be ambiguous.

**Exclude downhills** reads a separate set of verified cycling speed and distance efforts. Peloton smooths altitude over 50 metres and requires continuous GPS and elevation through each eligible effort. An effort is excluded if it drops at least 3 metres at an average grade of at least 1.5%, or if 20% or more of the effort is on a sustained descent of at least 3%. The standard records remain available. Route comparisons use versioned GPS streams and refresh when an import or recovery changes the underlying recording.

Climbing records report the most elevation gained within each continuous time window. Descents contribute zero gain, small altitude fluctuations are ignored, and recording gaps break the window.

## Maintenance

Peloton uses Semantic Versioning. Patch releases contain compatible fixes,
minor releases add compatible functionality, and major releases may introduce
incompatible changes. See the [changelog](CHANGELOG.md) for upgrade notes,
[release conventions](CONTRIBUTING.md#releasing) for maintainers, and the
[security policy](SECURITY.md) for private vulnerability reporting.

## Attribution and license

Peloton is a fork of [Cairn](https://github.com/opencairn-org/cairn-core).

Copyright 2025-2026 The Cairn Authors. See [NOTICE](NOTICE) and [AUTHORS](AUTHORS) for attribution and third-party notices.

Peloton is distributed under the [GNU Affero General Public License v3.0](LICENSE). The API contract is distributed under the [Apache License 2.0](api/proto/LICENSE).
