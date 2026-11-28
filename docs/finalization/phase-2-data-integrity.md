# Peloton v1.0.0 Phase 2 data integrity

Audited 28 November 2026. The audit started from `Pomonoli/Peloton` main at `df6cfc6e70c340e601bab13c4ac5d1e5489023f7`, the Phase 1 sign-off. Validation used synthetic recordings, mock providers, a disposable PostgreSQL instance, and the production SPA build. [Phase 1 audit](phase-1-technical-audit.md)

## Calculation inventory

| Category | Inputs, precedence and transformation | Persistence and consumers |
| --- | --- | --- |
| Source identity and classification | Uploads use a file digest. Provider results use the account, provider and external ID. Imports and reclustering serialize by owner. Matching combines sport, time, distance and available route evidence plus the owner's link or split rules. Field-level precedence and pins choose summary values, independent data takes precedence for shared rides, and source selection independently chooses the primary stream. FIT supplies cycling discipline and virtual status from session metadata. | Original blobs, parsed sources, stream rows and canonical activities. A ride with multiple sources contributes one activity to totals and one primary recording to maps. |
| Distance and timing | A cycling stream validates elapsed intervals, coordinate continuity, odometer changes, speed and drift. The source total remains a fallback when coverage is absent, or when sparse movement corroborates it. FIT timer events and device timer totals precede GPS moving-time estimates. Elapsed and moving time are stored in seconds. Stopped time is their difference, and mean moving speed is metres per moving second. | Canonical activity, detail and list APIs, exports, stats, gear and training load. The timing estimate requires at least 70% observed duration. |
| Elevation and sensors | Valid FIT session readings take precedence over sample estimates. File HR, cadence and power averages integrate the pair of endpoint values on each covered interval. Peak readings come from available observations. Local elevation uses continuous sections with 3 m trend confirmation. The activity map derives gradient from continuous distance windows and shows measured power. Calories and normalized power require supported source fields. | Source and activity summaries, raw and downsampled stream APIs, charts, map layers, records and training. |
| Aggregate statistics | Home, activity lists and rider stats read live canonical activities. Filters use the ride start and half-open UTC intervals. Weekly cycling distance starts Monday. Sport speed uses summed paired distance divided by summed paired moving seconds. Gear totals use attached canonical activities. Speed vs Distance restricts points to eligible cycling distance and timing, then fits each rider's displayed points independently. | PostgreSQL activity, gear and comparison queries. Web converts m to km and m/s to km/h. Planned routes do not enter the activity tables. |
| Records and Head-to-Head | Valid recording sections are scanned in both directions. Distance pace uses interpolation on moving time, with a mapping back to the recording clock. Fixed-duration speed and sensor efforts keep elapsed time. Sensor windows integrate consecutive samples. Climbing accumulates confirmed gain and splits at elevation gaps and jumps. Downhill-filtered records require GPS and elevation and select a separate optimum subject to the documented grade and assisted-distance cutoffs. | Stored best efforts and their provenance feed personal records, history, community leaderboards and Head-to-Head. Cycling comparisons use visibility and the selected record variant. Shared segments compare eligible per-rider bests. |
| Segments and Local KOM | Cached discovery and spatial candidate selection precede directed corridor matching. Catalog geometry also receives an ordered path check. Catalog timing uses the original readings nearest each endpoint. The result uses elapsed seconds and the segment definition's distance. Ranking keeps repeat traversals from the chosen source and prefers the primary source per activity and segment. | Stored definitions and attempts feed activity details, segment detail, comparisons and catalog statistics. Locally timed speed reads use the same distance and elapsed time for historical efforts. |
| Training and athlete inputs | A valid source score, including zero, precedes estimates. The estimate uses historical FTP with normalized power or adjusted average power, historical threshold HR, or a duration fallback. Independent Estimated Power uses gradient, rolling resistance, drag, acceleration and rider/equipment mass. Zone intervals apply dated FTP, threshold HR or max HR. Daily loading sums cycling TSS and applies 42-day and 7-day recurrences in UTC. | Dated athlete profile, canonical score, daily metrics and Analysis. The older training-load endpoint uses the same recorded cycling history and eligibility. |
| Performance maps and Territory | Valid movement legs are split across projected cells and aggregate passages, distance, moving seconds and weighted sensors. The web uses visible features for numerical scales. Territory splits GPS legs at H3 resolution 8 boundaries, sums millimetres over 90 days, masks intersecting privacy cells and awards exact ties by rider ID. Area uses the individual H3 cells. | Cache signatures use the recording revision and source identity. Reads apply visibility and privacy rules. Inspection queries look up the same eligible passage bins. |
| Favorite Routes and planner | Recorded routes require two qualifying rides by one rider. The matcher uses 80% length and corridor overlap in both directions with a 35 m tolerance. The common representative maximizes average overlap. The featured rider is selected by completion count, earliest matching ride and rider ID. Planner metrics follow exported geometry, retain repeat passages, and use mapped surface and available elevation data. | Route processing queue maintains memberships and removes ineligible entries. The planner transfers geometry and profile to the renderer and GPX writer without adding a completed activity. |
| Shared rides and crossed paths | The service interpolates overlapping validated moving GPS legs on the recording clock. Shared movement uses approximately 50 m, within 60° of direction, and at least five minutes. Crossed Paths uses approximately 30 m. The result excludes stopped and missing intervals and geographic privacy zones. | Cache keys include source revisions, activity windows and masking inputs. Each query rechecks current activity eligibility and applies inclusive UTC date filters. |

Product behaviour and provider precedence are described in the activity, provider, route and visibility documentation. [Ride analytics](../ride-analytics.md) · [Garmin Connect](../garmin-connect.md) · [Strava Connect](../strava-connect.md) · [Member visibility](../visibility-model.md) · [Recorded routes](../recorded-routes.md) · [Waasland planner](../waasland-planner.md)

## Defects corrected

| Severity | Observed defect | Correction |
| --- | --- | --- |
| High | A summary-only update could discard the original archive reference. An explicit stream replacement could retain GPS provenance and materialized samples outside the new extent. | Kept the original across summary-only retries, cleared source geography on explicit stream removal, invalidated cached start coordinates on primary-source changes, and refreshed both the former and current aggregate extents. |
| High | The native instance leaderboard could return a moderated rider's effort. | Rechecked current moderation and provider restrictions. Instance ranks and segment-summary record counts use eligible efforts and deterministic ordering. |
| High | Training analysis included non-cycling scores. The older training endpoint could show stale training load or use a shorter warm-up for shared views. | Restricted cycling estimates and the analysed history to rides, preserved valid imported data, and read both training views from the same eligible UTC history. |
| Medium | File sensor averages depended on sampling cadence, and dense integer columns confused missing observations with coasting. FIT device summary fields were discarded. | Integrated continuous local sensor intervals and added optional Protobuf flags for presence. Retained supported FIT device fields and continued accepting legacy payloads. |
| Medium | Local ascent credited recording outages and small altitude fluctuations. | Split elevation trends at gaps and abrupt vertical changes, and counted a trend after 3 m. |
| Medium | Distance records counted standstill time inside otherwise valid recordings. | Used a moving clock for distance records and translated the result's start back to the original recording. |
| Medium | Zone totals credited a second at gaps and after the final sample and discarded zero power. | Counted continuous intervals, included coasting, and made the rounded buckets sum to the displayed total. |
| Medium | A recording outage could look like a measured zero distance. Sport averages discarded genuine zero distance, and invalid motion summaries could show implausible peaks. | Distinguished missing coverage from zero, preserved valid source fallbacks, and paired distance and time consistently. |
| Medium | Annual statistics depended on the PostgreSQL session timezone. Native segment detail and comparisons could use different speeds for the same elapsed effort. | Made both annual queries explicitly UTC and used segment distance divided by elapsed time for local efforts. |

## Independent numerical references

The baseline checkout at `df6cfc6` was tested separately from the implementation. The expected values use fixture timestamps, measurements, and closed-form arithmetic.

| Reference | Expected result | Baseline and corrected result |
| --- | --- | --- |
| Irregular TCX at 0, 2 and 10 s, followed by a 60 s outage | Power integral `2 × 130 + 8 × 80 = 900 J`. Mean/peak 90/160 W, 136/140 bpm, 46/80 rpm. Elevation 8 m ascent and 4 m descent. Measured zero and a missing observation remain distinct. | Baseline mean 86 W and 126 bpm, ascent 74 m, and zero substituted for missing sensors. Corrected fixture matches all values. |
| FIT device session | Raw 32,500 in 1/100 m is 325 m. Raw 8,500 in 1/1,000 m/s is 8.5 m/s. The 58 s timer, 184/260/220 W, 50/14 m and 42 kcal are retained. Raw training score 125 and intensity 850 decode to 12.5 and 0.85. | Corrected decoded session matches the recorded fields. |
| FTP zones with two seconds at 0 W and five seconds at FTP | Z1 2 s, Z4 5 s. Seven seconds of HR coverage and no coverage after the final sample. | Baseline put 7 s in Z4, zero in Z1 and reported 9 s of HR. Corrected totals match the reference. |
| Cycling at 6 m/s for 15 s, a 20 s stop, then 15 s at 6 m/s | A 150 m distance effort takes 25 moving seconds. A 40 s elapsed effort covers 120 m at 3 m/s. | Baseline distance effort took 45 s. Corrected distance and duration results match both references. |
| Annual filter and paired speed | A Dec 31 23:30 UTC start remains in 2025 even in a Brussels SQL session. `54 km ÷ 2 h = 27 km/h`, using the known zero-distance interval and omitting the unknown interval. | Corrected PostgreSQL year totals and scatter filter agree. The paired sport speed is 27 km/h. |
| Training stress and recovery | Normalized power, HR and duration examples yield 28.125, 42.1875 and 98 TSS. After 42 TSS, day `d` has CTL `(41/42)^d` and ATL `6(6/7)^d`. A recorded zero contributes coverage. | The reference unit and PostgreSQL tests match. The community curve excludes a hidden 42 TSS ride and retains an eligible zero. |
| Historical cycling record and ranking | A continuous 1 km at 9 m/s is `1000/9` seconds. A clean 10 m/s recording ranks ahead. | The fixture supplies a legacy 30 s result. Both historical recomputations replace it with `1000/9`, preserve the original stream, and put the faster rider first. |
| Planner shape and elevation | An equatorial out-and-back spanning 0.0001° each way is `2 × 6,371,008.8 × π × 0.0001 ÷ 180` metres. A 0 → 8 → 0 m profile has 8 m ascent and descent. | The route engine matches the independent distance and elevation reference. The browser exercises GPX export and recorded-track changes. |
| Shared motion and Territory | Two matched track portions at 8 m/s cover approximately 5,600 m in 700 s. Territory's two-cell split equals the independent H3 great-circle distance on each side of the boundary. | Covered by the existing proximity and H3 mathematical tests, including gap and opposing-direction controls. |

The integer file and chart assertions use exact expected outputs after rounding. Training formula assertions use `1e-9` or tighter for unrounded scalar values. Historical pace uses `0.001 s` to absorb floating-point interpolation. Shared GPS distance allows 2 m for the spherical-coordinate fixture. The H3 split allows 1 mm per cell for storage rounding. Existing domain tolerances still apply to cycling speed, detector geometry, downhill eligibility and sharing.

## Historical data and maintenance

The Protobuf field is additive. Database schema 93 remains in use. The changes do not require a new migration.

After deploying the corrected binary, use the existing instance configuration to rebuild historical cycling records so that the stored distance efforts adopt moving time. Run these commands on the deployment only after the new binary and any already pending schema migrations are in place.

```sh
docker exec peloton /usr/local/bin/cairn migrate up
docker exec peloton /usr/local/bin/cairn records recompute
```

The command deduplicates the work by existing activity and source identity, writes recomputed efforts per activity, recovers missing supported streams when archives are readable, and rebuilds training load and gear totals. It also clears legacy estimates for unsupported activities while retaining valid imported scores. A disposable workout seeded with an estimated 1,000 TSS was repaired on the first pass. A second pass made zero repairs and left both TSS and intensity unset. Existing manual classification, timing and distance overlays remain in effect. A previously parsed upload with a usable archive can also be re-uploaded through the existing file import to refresh its parser-produced summaries and sensor flags under the same source identity. Missing sensor flags cannot be inferred reliably from historical zero-filled rows.

## Verification

The full gate used Go 1.27.4, Node 26.13.1, and native PostgreSQL 17.12 with TimescaleDB 2.27.0 and PostGIS 3.5.2. The first target integration run used default disk durability. Later runs disabled WAL flushing and full-page writes on the disposable cluster to fit the shared workspace. The historical interruption fixtures verify transaction and restart behaviour at the application level. A coverage retry reclaimed transient Docker layers after JetStream reported insufficient workspace storage.

| Check | Result |
| --- | --- |
| `make check` | Passed end to end. Protobuf, lint, vet, tests, coverage, vulnerability and license checks, dependency checks, the redacted secret scan, Go and web builds, and Fleetlint all completed. Fleetlint reported its architecture-document warning. |
| Go unit, race and PostgreSQL integration tests | The full Go suite ran with the race detector. PostgreSQL-backed coverage was 73.5% against the 57% floor. A supplementary race-enabled integration run and its targeted continuation covered JetStream and the real mock-backed Strava worker. |
| Go lint, formatting and Protobuf compatibility | Zero Go lint findings with reporting caps removed. The optional sensor field passed generation, compatibility and lint checks. |
| Numerical reference tests | Passed for FIT, TCX, elapsed and moving record windows, measured zero, elevation noise, zone bucketing and training physiology. The regression ran with the race detector. |
| Provider and data lifecycle | Garmin fixture imports exercised history, segments and provider behaviour. PostgreSQL exercised both merge orders for Strava and independent sources. The pinned real Strava worker passed against its mock OAuth and data API with JetStream. Archive preservation, stream removal, and aggregate invalidation passed. |
| Historical data | A fresh server applied all 93 migrations. Historical cycling record and training stress jobs were run on disposable data. Existing tests exercise timing overlays, record replacement, retry checkpoints and per-rider isolation. |
| Browser regression | All six Chromium suites passed. A parallel heatmap run timed out during the regional zoom assertion and the standalone retry passed without test changes. |
| Live browser pipeline | Chromium signed in to the embedded Go app, uploaded an irregular TCX twice, confirmed a single activity and source, and rendered 90 W mean, 160 W peak and 4 m descent from PostgreSQL. |
| Node unit tests and audit | 287 tests passed. Frontend coverage was 98.04% statements, 95.27% branches, 97.99% functions and 98.75% lines. Both the full and production-only moderate-threshold npm audits found zero vulnerabilities. |
| Production Docker build | The final application image built with the workspace proxy CA supplied to the build stages. The distroless runtime remained unchanged. Its version command ran on linux/amd64 with Go 1.27.4 and runtime UID and GID 65532. Image ID `sha256:53e0cd433cb2eca7428179e4245bf24b31a3f1688ed260c2feca6eebfb235fa0`. |

## Remaining scope

Production Garmin and Strava credentials, real rider recordings, the production database, and live regional discovery and routing services were outside this environment. Synthetic provider and map fixtures were used. The optional archived Brussels-area GPX discovery test requires the original external research recording and was skipped. Assess deployment-scale cache convergence and matching accuracy against real-world recording variation in a controlled environment. The Phase 2 work does not change the sharing model or begin Phase 3.

## Git references

- Phase 1 starting point [`df6cfc6`](https://github.com/Pomonoli/Peloton/commit/df6cfc6e70c340e601bab13c4ac5d1e5489023f7)
- Calculation and integrity implementation [`9e4a472`](https://github.com/Pomonoli/Peloton/commit/9e4a47297d903d072d444cf3d414f0717335a324)
- Rider-view regression assertion [`30f0443`](https://github.com/Pomonoli/Peloton/commit/30f0443a1857f5d9bfcadf8109e5e11ca97dc7b6)
- Live segment summary ranks [`f39bd02`](https://github.com/Pomonoli/Peloton/commit/f39bd0251a3cd946cb1a38b1482308fa47ada191)

## Assessment

**PASS WITH LIMITATIONS.** The mandatory quality gate, browser suites, production image build, numerical reference tests and historical recomputation tests passed. Remaining checks require live services or representative production data. The validated work is confined to Phase 2.
