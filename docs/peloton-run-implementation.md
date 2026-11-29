# Peloton Run for v1.1.0

Peloton Run shares the application, session, account settings, privacy rules, deployment and installed PWA with Peloton Cycling. The profile menu switches environments. Running uses emerald accents, kilometres and pace in minutes per kilometre. The launch preference is saved locally. Each sport remembers its own last page and activity filters in the current browser session.

## Sport isolation

- The existing canonical activity types, `ride` and `run`, identify the sport. Discipline and custom subtype describe specializations such as gravel, trail, track and treadmill. Historical source and activity IDs retain their existing meaning.
- The SPA sends the selected sport with member and dashboard requests using `X-Peloton-Sport`. Direct links can carry `?sport=run` or `?sport=ride`. Page transitions between sports start a new document. Existing cycling URLs retain their paths. Activity and authenticated share links can resolve their sport from the canonical item. Legacy unscoped APIs retain their generic compatibility contracts.
- Sport-scoped reads validate the selector and constrain database queries for lists, totals, trends, personal and community records, map results, route results, gear, and comparisons. Current activity type and source eligibility are rechecked when reading derived efforts.
- Source matching rejects clusters containing both a run and a ride, including clusters joined through an ambiguous third source or through user link constraints. Source identities and original storage keys follow the existing per-owner deduplication rules.
- Heatmap signatures include the running algorithm namespace. Territory has separate snapshots and activity algorithm versions, with the same rolling 90-day ownership rule. Head-to-Head signatures incorporate the sport. Persisted Favorite Routes and representative tracks carry the activity type and immediately stop matching if an activity is reclassified.
- Geographic privacy zones, ownership, moderation and provider restrictions apply to both sports. The dedicated system account `admin` stays outside member competition. Regular members with admin permissions remain eligible.

## Imports and classification

Garmin queries history and incremental pages through the existing connection, then uses supported Garmin activity keys to choose a sport. Unsupported activities are skipped while pagination advances. FIT timer information takes precedence when available. Unparseable originals can fall back to Garmin summaries. A recording whose explicit supported type conflicts with the Garmin summary is skipped.

The optional Strava Compose worker uses parser 1.3 with `CAIRN_STRAVA_PELOTON_SPORTS=true`. It accepts rides and runs, retains the existing OAuth and synchronization paths, and preserves the limits on publishing Strava-derived data. The core applies the supported-sport check as well. The worker continues to omit Strava’s separate gear, photo, and segment data.

FIT session and sub-sport metadata, TCX sport labels, and recognized GPX track labels classify independent uploads. GPX numeric type codes and files with blank or generic metadata can use the selected sport through the upload control. A conflicting explicit label is rejected when the user supplies a hint. Speed does not choose a sport. The same uploaded bytes reuse their original source and keep the assigned sport on retry. Use the activity editor for a deliberate correction.

## Running calculations

| Measurement | Definition |
| --- | --- |
| Moving pace | Moving seconds divided by distance in kilometres. Periods pool eligible time and distance before division. Whole-activity pace uses positive, finite distance and positive moving time within elapsed time, up to 12.5 m/s. An unavailable pace does not remove the activity from counts, distance or time totals, or Favorite Routes. Running displays distance in metres or kilometres and pace in minutes per kilometre. |
| Valid running motion | Consecutive valid samples must agree with recorded continuity and remain within 12.5 m/s. Outdoor recordings validate GPS and check odometer advances against displacement. Indoor recordings may use a footpod, treadmill odometer or measured speed. Running motion estimates require at least 70% observed coverage. |
| Best pace and distance efforts | Best pace in the activity summary uses the fastest valid measured interval. Distance records interpolate exact endpoints on the elapsed clock. Stops count and recording gaps split effort windows. Running distances include 400 m, 1 km, 1 international mile, 3 km, 5 km, 10 km, 15 km, half marathon, 30 km, and marathon. The integer category IDs 1609 and 21097 represent 1,609.344 m and 21,097.5 m. Lower elapsed time or pace wins. |
| Heart rate and power | Running time in zone uses only dated running heart-rate thresholds. FIT running cadence converts strides per minute to steps per minute. Source power marked as estimated is omitted from the derived running power channel. Unknown Strava running power provenance is also excluded. Cycling estimated-power calculations apply only to rides. |
| Training load | A usable imported running score takes precedence. Otherwise, with a dated running threshold HR, the estimate is `100 × moving hours × min(avg HR / threshold HR, 1.2)²`. A valid 30-minute run at 135 bpm against a 180 bpm threshold yields 28.125 points. With usable distance and moving time but insufficient heart-rate inputs, the duration estimate uses moving minutes. Insufficient measurements leave the score unavailable. Average HR represents a whole-session estimate. The interface separates imported, HR-based, duration-based, and unavailable coverage. Fitness and fatigue use the existing 42-day and 7-day recurrences on running-only history. |
| Segments and routes | Native running segments use validated recording sections, directed matching, a default 12 m corridor and 15 m endpoint radii. Leaderboards rank elapsed time. Running Favorite Routes use a 20 m overlap corridor and the existing 80% eligibility ratio. The catalog requires at least two qualifying activities from one member. Route IDs, filtering, recent completions, and GPX exports are sport-specific. |

## Activity filters and review

Activities and Heatmap use UTC calendar days. The selected end day is inclusive, and requests and existing links retain the exclusive following boundary. Activity timestamps still display in local time. Range filters store physical thresholds in SI separately for each sport and display them in the selected units. If an older saved filter did not record its unit system, its distance, elevation and speed bounds are cleared. Date, gear, sort, duration, heart rate and power settings are retained.

Borrowed tracks remain available for viewing on activities. Record, Head-to-Head and local segment ranking reads require an independent eligible source, so historical copied efforts are filtered immediately without moving or deleting stored activities. Newly copied tracks do not generate competitive efforts.

The Review queue reloads after a merge. A disposable PostgreSQL fixture linking three activities reproduced an obsolete suggestion: the server reattached the third activity’s suggestion to the surviving first activity, while attempting to keep it separate from the dissolved second activity returned 404.

## Upgrade and operations

Migrations 94 and 95 upgrade schema 93. Migration 94 resets Garmin discovery cursors for all connected accounts and schedules history discovery with the existing encrypted credentials. Discovery deduplicates previously imported sources. Migration 95 adds sport columns to recorded routes and their tracks, keeps existing entries as cycling, queues eligible historical runs, and invalidates derived legacy running records. Accounts, credentials, source archives, cycling records and route IDs require no conversion.

After the owner completes practical validation and deploys the approved application image through the existing Compose service, run the migrations and record rebuild with the deployment configuration already provided to that service.

```sh
docker compose exec -T app /usr/local/bin/cairn migrate up
docker compose exec -T app /usr/local/bin/cairn records recompute
docker compose exec -T app /usr/local/bin/cairn healthcheck --ready
```

When automatic migrations are enabled, the explicit migration command confirms that the schema is current. The historical rebuild reads the existing sources and replaces derived records. Leave the route worker running to process queued tracks. Existing Garmin connections will discover running history automatically. After rebuilding the optional Strava worker, use the account’s existing activity backfill controls to discover historical runs. If an unlabelled recording never entered the new sport history, upload its original with a sport selection. Use a disposable copy to validate the upgrade and historical processing first.

No extra application, database, domain, credentials, or services are required for Peloton Run.

## Limits

- External discovery continues to supply cycling segment definitions. Running uses local matching against running-specific native segments. The running route planner displays an availability notice and links to recorded running routes and their GPX exports.
- Heart-rate and duration training estimates describe relative load. Imported scores can differ by provider methodology.
- Live Garmin and Strava authorizations and production rider data are outside the validation fixtures. Indoor records depend on the quality of their device distance measurements.

## Verification

The source baseline was tag `v1.0.0` at `ba7297258588be125ecfd613b105735013f0efd5` and the synchronized `main` commit `23643143a6c36ec9a159003d95eeacd9b99eac3a`. The intervening changes were release workflows and documentation. The earlier finalization reports and full baseline `make check` established the cycling reference. Implementation commit `b42b2f7` adds the sport environment. Commit `e336582` refreshes derived records, segments, and mileage after reclassification.

| Check | Result |
| --- | --- |
| Full quality gate | `make check` passed on `e336582` with disposable PostgreSQL 17, TimescaleDB, and PostGIS. The gate included Go race tests, PostgreSQL integration, protobuf compatibility, frontend checks, dependency audits, and the build. Go statement coverage was 73.7% against the existing 57% minimum. All 304 frontend tests passed with 98.11% statement, 95.57% branch, 98.09% function, and 98.83% line coverage. Uncapped repository-wide Go lint returned zero issues. Go and npm vulnerability audits reported zero vulnerabilities. |
| Cycling reference | The baseline and candidate fixtures returned 4 rides, 54 km, 3 hours of moving time, and a weighted mean of 27 km/h over activities with paired measurements. The 18 km ride that began before midnight UTC stayed in the previous year. Historical records, Garmin history discovery, account eligibility, training history, reimports, Head-to-Head, Territory, and Favorite Routes passed. |
| Populated upgrade | `TestAPI_PelotonPopulatedV1Upgrade` applied migrations 94 and 95 and returned byte-identical scoped Cycling overview responses before and after the upgrade. Cycling route migration replay passed. |
| Sport isolation | `TestAPI_PelotonSportsRemainIsolated` checked two members, separate totals, weighted pace, records, segments, heatmaps, Territory, training load, gear mileage, and Head-to-Head. Identical streets produced distinct route IDs and separate exports. Switching back to a warm cycling cache returned cycling results. Reimports kept activity and source identities. A race-enabled reclassification test verified rebuilding recorded efforts and refreshing equipment mileage. |
| Independent running references | Tests checked the elapsed time of a 400 m effort with a 20-second stop, interpolation at the exact international mile and half marathon distances, a weighted pace of 5:40/km over 15 km in 85 minutes, and the 28.125-point heart-rate training load reference. |
| Chromium | The existing Head-to-Head, Heatmap, Views, Segment Detail, Favorite Routes, and Ride Comparisons suites passed. The new Run suite passed at 360, 834, and 1440 px in both themes. It exercised sport-aware deep links, pace rendering, and switching during a delayed cycling request. |
| Installed PWA | Chromium installed the production-built embedded frontend and reopened in Peloton Run. Manifest, responsive layout, offline recovery, update, and private cache checks passed against a disposable server and database. |
| Provider fixtures | Garmin history and import tests passed. The pinned Strava worker built with the Peloton patch and passed the race-enabled worker round trip against a mock provider. A worker-side test in Peloton multisport mode accepted rides and runs, including trail and virtual runs, and rejected walking, swimming, and weight training. |
| Production Docker build | The pinned production Dockerfile built a Linux amd64 image with the static SPA embedded. The CLI and OCI label reported revision `e3365826628a2ea18426a957ab7c80db3a73bdd6`, and the image runs as `65532:65532`. The local image ID was `sha256:15ee06b258cf5854d5398c247fd1cc53b44b1df9eefae030882be0b04210372d`. |
| Production image smoke test | The image passed liveness, readiness for PostgreSQL, NATS, and Silo, and the installed PWA test. The initial all-container run applied all 95 migrations before local disk space prevented NATS from allocating its transient store. The successful run used the same PostgreSQL binaries and extensions in a fresh local database, with the image, NATS, and Silo running in containers. |

**PASS WITH LIMITATIONS**. Running uses native segments and recorded GPX routes. External running segment discovery, running route generation, and live provider validation remain outside this candidate's verified scope. The official release awaits the owner's practical validation.
