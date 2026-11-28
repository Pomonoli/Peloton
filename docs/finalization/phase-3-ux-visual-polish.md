# Peloton v1.0.0 Phase 3 UX and visual polish

Reviewed the Peloton web application against main at `92e6a45c6ef13b5f01a7e386f8cec725f356b090`. The 28 November 2026 review followed the Phase 1 and Phase 2 reports and used an isolated instance with generated riders and recordings. [Technical audit](phase-1-technical-audit.md) · [Data integrity](phase-2-data-integrity.md)

## Page inventory

| Area | Pages, components and interactions reviewed |
| --- | --- |
| Application shell | Desktop navigation, mobile bottom navigation and subsection links, profile popover, active states, signed-in member indicator, email verification banner, progress bar, skip link, theme, shared fields, buttons, tables and focus styles. |
| Home | Personal and member greetings, weather including the unavailable state, lifetime totals, weekly distance, shortcuts, recent ride links and empty history. |
| Activities | Personal and member activity lists, upload and drop target, manual entry, activity filters and mobile sheet, sorting, pagination, review queue and duplicate-match actions. |
| Activity details | Headline and secondary metrics, route and metric map, GPS and sensor availability, elevation, speeds and activity streams, achievements and attempts, effort history, zone breakdown, photos and gear prompts. Subpages include full map, streams, 3D replay, similar routes, edit and manage. Manage includes estimated power, source metadata and actions, exports, original download, sharing and maintenance. |
| Explore | Heatmap layer controls, rider and date selection, regional scales, Territory, road inspection, selected activity and map/list views. Segment catalog filters, sort priorities, list and discovery map. Segment overview, leaderboard, attempts and rider rivalry. Favorite Routes list, rider filters, discovery map, selected-road matches, route detail sheet and desktop panel. Public Waasland Route Planner and recorded route editor, elevation, routing controls, GPX and route navigation. |
| Insights | Stats by year and sport, personal and member totals, top ride records and Speed vs Distance. Analysis date ranges, form status, load and TSS history, coverage, zones and chart readouts. Records, community leaderboards, downhill exclusion, record bucket links and individual best-effort history. |
| Social | Riders directory and search, sort, expanded rider links and activity links, rider profile redirection, personal and shared views. Head-to-Head rider selection, scores and comparison bars, segment and record comparisons, shared rides and crossed paths, date filters and detail maps. |
| Account | Settings, account display name, theme, format and units, privacy zones, merge policy, password, passkeys, API tokens and authorized applications. Health and Athlete Profile use the same dated metric and recalculation view. Gear includes assigned, pending, default and retired equipment. Connections includes Garmin Connect, Strava and existing provider link, sync, history and import status views. |
| Admin | User list and role changes, invitation creation and revocation, moderation list and filters, OIDC configuration, worker enrollment and pools, provider registry and owner-side activity maintenance. |
| Authentication and states | Login, temporary password, recovery request, reset form, email verification feedback, invite-only signup, application authorization and device verification. Signed-in share links, invalid and revoked links, forbidden pages and missing pages. Legacy redirects cover `/a/:id`, `/u/:username`, `/athlete`, `/friends`, `/clubs`, `/clubs/:slug`, `/feed` and `/notifications`. |

## Shared component inventory

- Navigation and layout use `BrandMark`, `Icon`, `SportIcon`, `ActivityNav`, `MemberNav`, `SectionTabs` and `LoadingBar`.
- Filtering and tables use `ActivityFilterBar`, `FilterSheet`, `SortControls`, `SortHeader`, `ExcludeDownhills`, `MapViewToggle` and `MapResultsHeader`.
- Ride and chart surfaces include `ActivityList`, `ActivityMap`, `ElevationProfile`, `StreamChart`, `ChartAxes`, `HistoryBars`, `MetricStrip`, `MetricReadout`, `WeeklyDistance`, `CyclingWeather`, `EstimatedPower`, `SpeedDistance`, `RecordLeaderboards` and the Analysis page’s `AnalysisChart` and `FormScale`.
- Explore and Social also use `HeatmapResults`, `SegmentCatalogMap`, `SegmentMetadata`, `SegmentRivalries`, `RecordedRouteCard`, `RecordedRouteDetail`, `RecordedRouteThumbnail`, `RecordedRoutesMap`, `RoutePreview`, `RouteRiderAvatar`, `WaasRouteMap`, `PlannerMapPreview`, `PlannerElevation`, `PlannerStats`, `PlannerTrim`, `RecordedPlannerRoute`, `ComparisonRider`, `ComparisonTable`, `SharedActivities` and `EncounterMap`.
- Account and admin also use `AccountsSync`, `AthleteSettings`, `AuthorizedApps`, `GarminConnection`, `GearPicker`, `GearPrompt`, `InviteManager`, `LocaleSwitcher`, `MapPicker`, `MergePolicyEditor`, `PasskeyManager`, `PrivacyZonesSettings`, `ProviderRegistry`, `TokenManager`, `WorkerOnboarding` and `WorkerPools`.

## Findings and changes

| Finding | Change |
| --- | --- |
| A 320 px device verification form extended 70 px beyond the viewport. Its code field had no accessible name. | Made the code input shrink and the actions wrap, used the common field and action styles, labelled the field and added status and alert semantics. Applied the same action and wrapping rules to application authorization. Routed the three device API endpoints through the existing development proxy. |
| The segment catalog used desktop cell spacing in the narrow tablet content column beside the sidebar. A small-screen leaderboard could also scroll for a long date. | Reduced tablet padding and allowed column headings to wrap. Small leaderboards can wrap dates while times, distances and speeds keep their units together. |
| Interactive maps suppressed attribution from the basemap and enabled overlays. | Enabled MapLibre’s attribution control on the shared map factory. Source credits open on narrow maps and remain visible on larger maps. Map canvas and controls have an explicit keyboard focus outline, and built-in navigation controls have larger touch targets. |
| The Streams page trapped scrolling in a second scroll container. Chart values were difficult to inspect without a pointer, and a failed stream loaded the same view as a ride with no recording. | Put stream cards in page scroll, used normal heading hierarchy and added repeatable error states on the stream and map pages. Flows through the shared chart now support keyboard inspection with announced values, and standalone charts respond to touch. |
| The activities feed treated failed requests as an empty history. Changing a date could bypass the intended debounce. | Separated loading, filter misses, expired sessions and other request failures. Added retry and clear-filter actions, bounded the request, dropped superseded responses and retained filter inputs when returning with browser history. The upload handler rejects a second submission while active and resets the chooser so the same file can be selected again. |
| After saving a ride, the detail route could reuse the previous data from its parent layout. Manual activity entry treated numeric zero as blank. | Refreshed activity data as part of successful save navigation and blocked duplicate saves. Preserved explicit zero distance or elevation in the manual form and rendered missing shared distance as a dash. |
| Some protected routes lost the target after sign-in. Shared and recorded links used a parameter the login page did not read, and a rejected password discarded even a valid destination. | Standardized return targets across gated pages, retained query filters and carried valid destinations through password retries, passkeys and OIDC. Applied the existing same-origin rule on both client and server. Protected direct navigation to the manual form. |
| Detaching the final source from the manage page left the deleted activity open and did not explain that deletion was about to occur. | Both source views now disclose the effect in the confirmation, return to Activities after deletion, and refresh the retained activity after other detachments. |
| Some shared and account-related pages exposed raw failures, left errors silent or lacked a return action. | Added a themed route error page, recovery actions for shared activities, similar routes, Home and the review queue, and success or error feedback for profile actions, invitations and admin roles. |
| The review queue appeared in two navigation positions. The desktop Gear account link followed the viewed rider while the mobile account menu opened personal Gear. | Kept the review queue reachable from Activities, kept Activities active while reviewing, and provided a back link. Both account menus open personal Gear. Shared activity navigation preserves the rider context. |
| Athlete metrics used small controls and text that described retired running calculations. Loading and saving could fail silently. | Used the existing field and action styles with native input validation and state feedback. Updated metric descriptions to reflect the cycling calculations and retained dated measurements. |

## Visual evidence

All screenshots use disposable preview accounts or static fixtures and synthetic recordings.

| View | Before | After |
| --- | --- | --- |
| Device verification at 320 × 568, light | [Before](phase-3-evidence/device-before.png) | [After](phase-3-evidence/device-after.png) |
| Streams at 320 × 568, light | [Before](phase-3-evidence/streams-before.png) | [After](phase-3-evidence/streams-after.png) |
| Segment catalog at 768 × 1024, light | [Before](phase-3-evidence/segments-before.png) | [After](phase-3-evidence/segments-after.png) |
| Forbidden Admin page at 320 × 568, dark | [Before](phase-3-evidence/forbidden-before.png) | [After](phase-3-evidence/forbidden-after.png) |

## Browser validation

Chromium 156 used responsive viewport emulation at 320 × 568, 390 × 844, 430 × 932, 768 × 1024, 1024 × 768, 1366 × 768, 1920 × 1080 and 2560 × 1440, in light and dark appearance. The test suite additionally covers 360, 424, 900, 1440 and 1536 px. The preview used Vite, the Go application, PostgreSQL 17.12 with PostGIS 3.5.2 and TimescaleDB 2.27.0, Silo, NATS and Mailpit. The Docker VFS backend exceeded available storage when creating the PostgreSQL container, so the same preview seed and local Compose services ran with an isolated native PostgreSQL cluster.

- The live PostgreSQL-backed viewport sweep rendered 716 pages before and 716 after the layout fixes, split equally between light and dark. The corrected sweep recorded zero document-level horizontal overflow and zero uncaught page exceptions. The 768 px segment catalog and 320 px compact leaderboard no longer required their incidental horizontal scroll. Inherently wide similar-route comparisons retained their local scroller.
- The populated preview started with three riders and 18 GPX recordings. Browser journeys used an invited rider with no history, a new ride carrying explicit zero values, and a 55-ride synthetic history with long labels and a second page. The browser checked invitation redemption, Mailpit email verification and password recovery, and a rider’s Admin access denial.
- Live journeys verified returning through password sign-in after a rejected attempt, the shared rider Records filter, Home, activity filters after browser back, cycling replay, irregular TCX ingestion, editing a title and seeing it immediately, keyboard sensor inspection, an original-file download, share sign-in and revocation, keyboard access to segment Attempts, recorded-route GPX, shared Analysis and Head-to-Head filters. At 2560 × 1440, keyboard navigation verified the skip link and its focus target. A disposable owner cancelled and then confirmed detaching the last source, observed navigation back to Activities and verified the ride was unavailable. A session-expiry check exercised the sign-in recovery link.
- Garmin and Strava settings were exercised with intercepted browser API fixtures. Garmin displayed invalid-key feedback, import history and disconnect state. Strava accepted setup fields when a fixture worker was available.
- The six original Chromium suites cover Heatmap and Territory, Peloton views and responsive charts, segment detail, route discovery and planning, Head-to-Head, and ride comparisons. Added assertions cover activity failure and retry, filter restoration, keyboard stream readouts, the 320 px device form, forbidden routes, and basemap attribution. The unmodified heatmap suite encountered one transient resize assertion during concurrent checks and passed on an isolated rerun.

## Automated quality gates

| Check | Result |
| --- | --- |
| Complete `make check` | Passed. Protobuf generation, compatibility and lint, Go format, lint and vet, Node and Svelte checks, unit and integration tests, coverage, dependency and license audits, redacted secret scan, builds and Fleetlint all ran. Fleetlint reported its existing architecture-document warning. |
| Go and PostgreSQL | Go unit tests ran with the race detector and shuffled order. The full PostgreSQL integration gate measured 73.5% statement coverage against the 57% floor. A separate password guard and temporary-password integration run passed. The disposable integration cluster used the same PostgreSQL and extensions as the preview, with disk-durability settings relaxed inside the test process. |
| Frontend | 294 Vitest tests passed. Coverage was 98.06% statements, 95.32% branches, 98.00% functions and 98.76% lines against the existing thresholds. Repeated lint, type and unit tests after the final frontend changes passed. Svelte reported zero errors and warnings. |
| Browser regressions | All six Chromium suites passed against the completed static bundle. A concurrent browser attempt overlapped the bundle rebuild and reported missing generated assets. The suites were repeated against a stable bundle. |
| Dependency and secret checks | Go vulnerability checks and npm audit reported zero vulnerabilities. License, module tidiness, dependency-use and redacted secret checks passed. |
| Production Docker image | Built successfully for linux/amd64 with Go 1.27.4. The version command passed with the distroless image configured for UID and GID 65532. The workspace proxy CA was mounted as a BuildKit secret in dependency steps and compiler scratch used a temporary filesystem. The build contained the final source-detach update. Image ID `sha256:06b19aaa9c296b0a42d1012c7088bc9748e2daf7cf93497baae02132d5d5693f`. |

## System account rider eligibility

The dedicated username `admin` is excluded from the Riders directory, member lookups and profiles, Heatmap and Territory, segment attempts and leaderboards, Favorite Routes, community Records, Head-to-Head, Speed vs Distance and activity feeds selected by rider. Backend member resolution and SQL aggregations share the same username rule. Rider pickers use the backend directory, replacing the former Riders-page filter and removing defaults that could reintroduce the system account.

Administrative permissions are independent of cycling eligibility. The system account retains sign-in, Admin → Users and private access to its own rides. Regular riders with administrative permissions remain eligible wherever their activity is visible under the existing moderation, provider and geographic privacy rules. No account, recording or source was removed.

Existing recorded route IDs and stored matches are preserved. When the stored representative belongs to the system account, Favorite Routes uses an eligible matched ride for the displayed track, name and export. Counts, recent rides, featured riders and best speeds use eligible rides. Existing segment efforts also use current rider eligibility when the application reads their instance ranks.

- PostgreSQL regression tests verified the system and a named admin account with real cycling data. They checked username and ID lookups, sign-in and user management, private activity access, map and route results, segment ranks and counts, community Records, comparisons and member activity filters.
- All six Chromium suites passed on the updated static build. Heatmap, Head-to-Head and Speed vs Distance include dedicated system-account sessions that exercise the eligible rider pickers.
- The complete `make check` gate passed with 73.6% Go statement coverage against the 57% floor and 294 passing Vitest tests. Go and npm audit found zero vulnerabilities. Fleetlint reported the existing architecture-document warning.

## Remaining limitations

- External weather and basemap requests from Chromium encountered the managed browser’s certificate trust error. Fixture suites exercised maps and chart flows with deterministic tiles or styles, weather and router responses. Retest real basemap and weather access in the deployment’s browser and network environment.
- Live Garmin Connect and Strava authorization, a real OIDC identity provider, a hardware passkey, and physical touch, assistive-technology and TV remote devices were outside this environment. The 2560 × 1440 check used Chromium with keyboard input.
- Vite continues to report large chunks for the map stack. Broad initial-bundle and PWA behavior are appropriate for the later release phase.

## Phase 4 and Phase 5 considerations

- Phase 4 can exercise routing, basemap and provider failures from the production ingress and browser network, and measure app and database behavior on a deployment-scale history.
- Phase 5 can validate the app on installed PWA and real-device viewport and safe-area configurations, including offline behavior, update handling and keyboard navigation on a TV browser. Check the Peloton image namespace when preparing publication.

## Git references

- Starting main [`92e6a45`](https://github.com/Pomonoli/Peloton/commit/92e6a45c6ef13b5f01a7e386f8cec725f356b090)
- UX implementation and regressions [`178ec2f`](https://github.com/Pomonoli/Peloton/commit/178ec2f622ce198b02b34f5e64c1fa338f65d9bb)
- System account rider eligibility [`87b95e8`](https://github.com/Pomonoli/Peloton/commit/87b95e82fa2266ad490568561adcaf8170c1e44b)

## Assessment

**PASS WITH LIMITATIONS.** The responsive and interaction changes passed the required suites, the complete quality gate and the production image build. The system-account correction passed the rerun of the complete quality gate and all six Chromium suites. The remaining checks concern external service interoperability and physical devices.
