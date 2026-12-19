# Peloton JTON for ChatGPT

This is an invite-only instance. Public listing makes the connector discoverable. Membership and sign-in still take place on Peloton. There is no separate API key, manual MCP configuration or paid-plan check in Peloton. OpenAI controls plan, region, account limits and workspace access. Verify availability on a Free account after publication.

## Member guide

Open Connections → ChatGPT. Once the listing is available, search the directory for **Peloton JTON**, install it and select Connect. Sign in only at peloton.jton.be and approve the read permission for both sports. Check status in Connections. Try “Compare my running distance in January and February 2026.” Use Revoke access to invalidate all ChatGPT grants for this account, then remove the connection in ChatGPT. Manage prior chats and memory separately.

## Data boundary

The provided public client uses authorization code with S256 PKCE, RFC 9207 issuer identification and rotating refresh tokens. Migration 96 registers the exact stable redirect at https://chatgpt.com/connector_platform_oauth_redirect. The ChatGPT audience is separate from both the ordinary API and legacy /mcp. The protected resource is https://peloton.jton.be/mcp/chatgpt. The sole scope is activities:read. The server resolves the account from the access token on every call. Tools cannot choose a user, load community profiles, read credentials or write training data.

For a private custom MCP plugin use OAuth with dynamic client registration at the same resource URL. Leave both static credential fields empty. The only registered redirect must be https://chatgpt.com/connector_platform_oauth_redirect. Peloton applies the same audience, consent and scope restrictions to matching existing registrations when loaded. Never identify ChatGPT by the display name. Connections lists access across these registrations and revokes each grant for the signed-in user.

All reports accept sport (cycling or run), from (inclusive) and until (exclusive) as UTC dates. Use limit 1–100 and offset, following next_offset when present. Omit dates to traverse the full eligible history except for training_load, which defaults to 28 days and accepts up to 366 days per query. Training load uses prior stress for warm-up. Other reports allow activity_id, required for measurements. Use activities for IDs and details, statistics for totals, records for best windows, segments for personal effort times, routes for matched route groups and heatmap for coarse visits. For long track histories, split periods on timeout. Sensor values may be absent. Training load and totals may differ from Peloton when sources are excluded.

The server excludes deleted, moderated, provider-restricted and Strava-linked activities including mixed recordings. Private activities owned by the consenting user are included. Heatmap samples inside privacy zones are omitted before rounding to 0.1 degrees. No raw tracks, addresses, free-text notes or contact data are returned. The OpenAI mark on Connections comes from Simple Icons v13, openai.svg. The listing uses Peloton's existing bicycle icon.

## Deployment and verification

Follow [the existing Compose procedure](homelab-operations.md) for a main build, retaining the current secrets, volumes and network. Review migration 96 before deployment. It adds one client and requires no backfill. Verify OAuth is enabled and CAIRN_HTTP_PUBLIC_BASE_URL is https://peloton.jton.be. Keep the existing app and database. Do not start a parallel production copy. Confirm readiness and the deployed Git revision.

Run the following against a disposable PostgreSQL 17 database with PostGIS and TimescaleDB after setting CAIRN_TEST_DATABASE_URL. The integration suite creates and drops its own databases.

```sh
go test ./...
go test -tags integration ./cmd/server -run '^TestAPI_(ChatGPT|EndToEnd|PelotonSportsRemainIsolated)$' -count=1
```

Generate TypeScript stubs with the repository's proto tooling. Run npm run check, npm test and npm run build:static in web. Then check production with these anonymous requests.

```sh
base=https://peloton.jton.be
curl -fsS "$base/api/version"
curl -fsS "$base/chatgpt.html"
curl -fsS "$base/.well-known/oauth-authorization-server"
curl -fsS "$base/.well-known/oauth-protected-resource/mcp/chatgpt"
curl -i -X POST "$base/mcp/chatgpt"
```

Expect issuer identification, S256 and activities:read in discovery and HTTP 401 with the resource metadata URL on the final request. When the portal issues its domain challenge, map CAIRN_HTTP_OPENAI_CHALLENGE to the exact token on the app service, redeploy and confirm the plain text at /.well-known/openai-apps-challenge. Keep credentials and reviewer access details out of Git and the archive.

## Directory review and recording script

The package source is under deploy/chatgpt. To rebuild from the repository root, run `(cd deploy/chatgpt && zip -X ../../peloton-jton.zip plugin.json mcp.json assets/peloton.png)` with a fresh output filename. The generic Agent Plugins 1.0.0 MCP schema rejects server extensions. The OpenAI [package guide](https://developers.openai.com/plugins/build/plugins) explicitly requires the OAuth extension in this location. Retain it and verify with the actual submission portal.

1. Confirm the verified publisher, permitted countries, brand rights, public support contact and privacy/terms coverage. Review the [sensitive data rules](https://developers.openai.com/plugins/plugin-guidelines) and provider agreements for the intended jurisdictions. This is a personal fitness feature. Do not use it to process protected clinical data.
2. Arrange an isolated review login with synthetic data only. Ordinary members can see other members in Peloton's social views. Never hand a regular production membership to reviewers without isolating those views. Use a reviewer-only environment with equivalent OAuth and sample data or a restricted account on the submitted service. Verify login works without personal MFA or email challenges.
3. Seed two rides on a repeated route and two runs, with heart rate, speed, recorded stress and a native segment. Include recent samples in the current month and the preceding two weeks. Keep a second synthetic owner's data separate. Compare the reports with the original fixture values.
4. Record the version, installation, Peloton sign-in without showing credentials, consent and connected status. Run the five positive and three negative prompts verbatim from plugin.json. Show separate lifetime totals, ten samples from the latest run, daily cycling load, running records and segments, then route groups and coarse cells. Show the negative requests returning no teammate data, deletion or precise address. Revoke in Connections and demonstrate that a fresh request needs authorization.
5. Supply a reviewer-accessible video URL, record the test outcomes and enter reviewer login details only in the portal's private fields. The sample data, video and external ChatGPT test results are separate from the automated server tests.
6. In [OpenAI Plugins](https://platform.openai.com/plugins), choose the verified developer, upload the ZIP, confirm the callback, verify the domain and connect. Resolve automated findings and test all tools. Check the listing, support link, release notes, countries and commerce declaration. The authorized publisher completes legal attestations. Submit for review and publish after approval. Replace the general directory link with the assigned listing URL once available.

References include [authentication](https://developers.openai.com/plugins/build/auth), [privacy](https://developers.openai.com/plugins/guides/security-privacy), [submission](https://developers.openai.com/plugins/deploy/submission) and [ChatGPT data controls](https://help.openai.com/en/articles/11487775-apps-in-chatgpt).
