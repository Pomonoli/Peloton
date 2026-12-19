# Peloton homelab operations

Run these commands from `~/homelab/peloton` on the homelab. They assume the app service is named `app`, uses a local build of `peloton:latest`, and belongs to the existing Compose project. Confirm that the dependency services are named `postgres`, `nats`, and `minio` before using service-based commands. Silo runs under the `minio` service name. Keep the current Compose project name, volume mappings, and environment file.

```sh
cd ~/homelab/peloton
docker compose config --quiet
docker compose config --services
docker compose ps -a
```

## Update Peloton

For the existing local `peloton:latest` service with automatic migrations enabled, run `git pull --ff-only origin main && bash scripts/deploy-homelab.sh` after reviewing the incoming changes. The script builds directly from committed files using Docker BuildKit, checks the binary revision before cutover, retains the previous image and verifies the running app. It works when Compose has only an image reference. It does not roll back schema changes. The following manual procedure assumes Compose defines a build for the app.

Read the changes between the deployed commit and the new commit, especially the migrations and any new settings. Record the schema version and tag the running image by ID before replacing it. This keeps a local rollback candidate even after `peloton:latest` points to the new build.

```sh
docker compose exec -T app /usr/local/bin/cairn version
docker compose exec -T app /usr/local/bin/cairn migrate version
previous_image=$(docker inspect --format '{{.Image}}' "$(docker compose ps -q app)")
docker image tag "$previous_image" "peloton:rollback-$(date +%Y%m%d-%H%M%S)"

git fetch --tags origin
test "$(git cat-file -t refs/tags/v1.0.0)" = tag
git switch --detach v1.0.0
read -r version revision epoch < <(scripts/build-metadata.sh)
test "$version" = v1.0.0
docker compose build \
  --build-arg "VERSION=$version" \
  --build-arg "COMMIT=$revision" \
  --build-arg "SOURCE_DATE_EPOCH=$epoch" app
docker compose up -d --wait --wait-timeout 180 --no-deps --no-build --pull never app
docker compose exec -T app /usr/local/bin/cairn healthcheck --ready
docker compose exec -T app /usr/local/bin/cairn version
docker compose logs --tail 80 app
```

Run the example after the GitHub release is available. Compare the checked-out
commit with the release image provenance. For a future release, substitute its tag. For a
development build, use `git switch main` and `git pull --ff-only origin main`
before reading the metadata. The local image can stay `peloton:latest`.

The build needs the pinned toolchain, locked dependencies and registry access on the first build. If the builder uses a private TLS inspection CA, pass the approved PEM as the BuildKit `build_ca` secret. The runtime uses its standard trust store.

Use `CAIRN_DATABASE_AUTO_MIGRATE=true` if this single app owns migrations and you intend the upgrade to apply reviewed migrations at startup. With explicit migrations, stop `app` after building the new image and run `docker compose run --rm --no-deps app migrate up` with the new image and existing environment before bringing `app` up. Check `docker compose logs app` and `cairn migrate status` from the candidate image if migration fails. A binary refuses to serve against a schema newer than it supports.

## Health, logs, and restarts

```sh
docker compose ps -a
docker compose exec -T app /usr/local/bin/cairn healthcheck
docker compose exec -T app /usr/local/bin/cairn healthcheck --ready
docker compose logs --since 20m --tail 150 app postgres nats minio
docker compose logs -f --tail 100 app
```

`/healthz` checks the HTTP process. `/readyz` probes PostgreSQL, the JetStream job stream, and the configured S3 bucket. Expect HTTP 503 and the affected service marked `unavailable` during an outage. When a dependency recovers the same app process should report readiness again. A failed dependency at initial startup can cause the app to exit and rely on Compose's restart policy. Docker reports `unhealthy` after repeated failed probes. Restart policies act on process exit and daemon startup.

The distroless image includes a liveness healthcheck that needs no shell. `healthcheck --ready` prints readiness details and exits nonzero on failure. For direct app TLS with a certificate issued for a hostname, override the Compose probe to pass `--base-url` with a locally resolvable certificate name. Verify the certificate normally. At the public origin `/metrics` requires an administrator session or administrator personal access token. Review `/api/admin/health` from a signed-in operator session if the endpoint is enabled for your build. Keep administrative tooling and dependency monitors private.

To inspect a single failing dependency locally, substitute the deployment's PostgreSQL role and database. The Silo and NATS commands assume their usual internal ports and the tools supplied by the repository's example images.

```sh
docker compose exec -T postgres pg_isready -h 127.0.0.1 -U '<role>' -d '<database>'
docker compose exec -T nats wget -Y off -qO- 'http://127.0.0.1:8222/healthz?js-enabled-only=true'
docker compose exec -T minio curl --noproxy '*' -fsS http://127.0.0.1:9000/minio/health/ready
```

Use `docker compose restart app` for a process restart. For a planned complete restart, stop the app first and bring the dependencies back on their existing volumes before starting the app.

```sh
docker compose stop app
docker compose stop postgres nats minio
docker compose up -d --wait postgres nats minio
docker compose up -d --wait --wait-timeout 180 --no-deps app
docker compose exec -T app /usr/local/bin/cairn healthcheck --ready
```

If there is a separate Strava worker, stop it before the dependencies and start it after readiness returns. Use its actual Compose service and profile. Changes to Compose or the environment require `docker compose up -d` for the affected services to recreate them.

## Current homelab configuration

The owner reported that `peloton.jton.be` routes through Cloudflare Tunnel to
the app's published port. The app, PostgreSQL, NATS and Silo all use
`restart: unless-stopped` and Docker's local logging driver with `10m` and
three files. PostgreSQL, Silo and the app were healthy, app readiness confirmed
all three dependencies, and disk capacity was sufficient. The database,
JetStream and Silo ports stay private. The public base URL is
`https://peloton.jton.be`.

The immediate peer is the shared Docker gateway at `192.168.32.1`. The owner
is leaving `CAIRN_HTTP_TRUSTED_PROXIES` unset and has accepted shared
per-IP rate-limiting and client-IP attribution. The homelab has no separate
trusted-proxy network or managed backups. The owner has accepted the risk of
permanent data loss if a persistent store fails or a migration is irreversible.

## Local configuration to verify

### Mandatory for the public origin

- Set `CAIRN_HTTP_PUBLIC_BASE_URL` to the HTTPS origin riders use, without a path. This sets the Secure attribute on session cookies and supplies the origin for password resets, sign-in callbacks, share links and webhooks. Use Cloudflare's HTTPS redirect and an origin route restricted to the tunnel or the verified local proxy. Recreate the app after editing the environment, then test sign-in, a reset email, and a signed-in share link. Revert an incorrect change by restoring the previous working HTTPS origin and redirect configuration.
- For a deployment with a verified, dedicated proxy peer, use that peer's
  CIDR in `CAIRN_HTTP_TRUSTED_PROXIES`. The homelab should leave it unset and
  continue to group requests by the Docker gateway.
- Keep PostgreSQL (5432), NATS (4222 and 8222) and Silo (9000 and 9001) private. The app and local worker can use service DNS on an existing private Docker network. From the host, check `docker ps --format '{{.Names}} {{.Ports}}'` and verify the tunnel routes only the intended application origin. Use a loopback management binding where host tools need one. Recreate only the affected service after confirming its persistent mount, then check readiness and the worker connection. Restore a necessary private binding using its previous interface and port if connectivity breaks.
- Preserve `CAIRN_AUTH_MASTER_ENCRYPTION_KEY` and `CAIRN_AUTH_SESSION_SECRET` during upgrades. Development values in `dev.env.example` and `docker-compose.dev.yml` are for local fixtures. Keep the production env file out of Git, with owner-only access, and keep provider keys in their documented configuration. After verifying a permanent administrator sign-in, remove `CAIRN_INSTANCE_BOOTSTRAP_ADMIN_EMAIL` and `CAIRN_INSTANCE_BOOTSTRAP_ADMIN_PASSWORD` from routine startup. Recreate `app` and verify sign-in again.

For a planned credential change, create a separate service identity with the required permissions where supported. Add it before retiring the existing credential, change the corresponding app or worker setting in a maintenance window, and verify readiness and a normal operation before revoking the old credential. If the new credential fails, restore the previous setting while it is still valid. Database and Silo volume credentials are established separately from Compose startup variables. Never assume an environment change updates existing service accounts. If the master key needs deliberate rotation, follow `cairn rotate-key --help` and run its dry-run first. Stop app and worker traffic for the re-encryption, retain both keys securely, then start the stack with the new key and verify stored integrations. Switching the environment back after the transaction would leave rows encrypted with the wrong key. A reverse rotation requires a second successful re-encryption.

An enrolled Strava worker uses the documented NATS auth-callout setup and restricted pool subjects. On deployments with workers, keep NATS authenticated, preserve the account signing key, and verify the worker's connection and compatible status after changing NATS settings. See [Strava Connect](strava-connect.md) and [production readiness](production-readiness.md).

### Identify the trusted proxy peers

1. In Cloudflare Tunnel, inspect the Peloton hostname's origin service and confirm where `cloudflared` runs. If it points to a local reverse proxy, verify that proxy's Peloton upstream and incoming access controls. Follow the chain to the app before changing trust.
2. Inspect the app's network and each candidate proxy's network. Use the actual container names. Physical hosts and published ports can introduce a Docker gateway as the immediate peer.

   ```sh
   docker inspect --format '{{range $n,$v := .NetworkSettings.Networks}}{{printf "%s IPv4=%s IPv6=%s gateway=%s\\n" $n $v.IPAddress $v.GlobalIPv6Address $v.Gateway}}{{end}}' peloton-app-1
   docker inspect --format '{{range $n,$v := .NetworkSettings.Networks}}{{printf "%s IPv4=%s IPv6=%s\\n" $n $v.IPAddress $v.GlobalIPv6Address}}{{end}}' '<proxy-container>'
   docker network inspect --format '{{range .IPAM.Config}}{{println .Subnet}}{{end}}' '<verified-network>'
   ```

3. Confirm the socket peer at the app during a known request. On the Docker host, inspect the app network namespace with the command below. Adjust the filter if the app listens on a different port. Use a specific IPv4 `/32`, IPv6 `/128`, or a dedicated network CIDR used exclusively by the verified proxies. For container IPs that change, use a stable network assignment or an isolated proxy-only subnet. A gateway address is suitable only when origin access controls prevent arbitrary clients from reaching the app through that gateway.

   ```sh
   app_pid=$(docker inspect --format '{{.State.Pid}}' peloton-app-1)
   sudo nsenter --target "$app_pid" --net ss -nt state established '( sport = :8080 )'
   ```

4. Have the nearest proxy **overwrite** `X-Forwarded-Proto` with the original scheme and ensure the trustworthy portion of `X-Forwarded-For` contains the verified client and any intervening trusted hops. If a local proxy derives the client from `CF-Connecting-IP`, restrict that origin route to the verified tunnel first and emit a fresh `X-Forwarded-For`. Peloton traverses `X-Forwarded-For` from right to left, stopping at the first untrusted address. It uses `X-Real-IP` only when the trusted peer supplies no `X-Forwarded-For`. Peloton reads neither `CF-Connecting-IP` nor RFC `Forwarded` for client identification. Set the comma-separated CIDRs locally and recreate `app`. Never trust a broad LAN or all Docker networks.
5. Verify from two distinct networks with consented test clients. Confirm audit attribution and independent rate limits, HSTS on HTTPS, and Secure session cookies. For a direct test use a peer outside the trust list. If all requests still have the same IP, check whether the last proxy appended an untrusted intermediate address or rewrote the chain incorrectly.

### Cloudflare and origin proxy settings

Keep Cache Rules in bypass mode for the hostname unless you explicitly allowlist static assets. In particular, bypass `/api/*`, `/cairn.v1.*/*`, `/auth/*`, `/oauth/*`, `/share/*`, `/content/*` and operational paths in any rule that could cache them. Remove response-header overrides that make authenticated data cacheable. Verify an authenticated private read and the same request signed out. Only explicitly public assets and the public Waasland dataset should use normal caching. Revalidate document responses, `/manifest.webmanifest`, `/service-worker.js` and `/_app/version.json` on each request. Serve existing `/_app/immutable/*` content with long-lived caching, and preserve the origin's `no-store` on missing assets. Where Cloudflare compresses static responses, check `Vary: Accept-Encoding` and fetch an asset through both the public hostname and the origin. Ensure external webhooks reach their specific routes and keep their provider checks. Use a private network or access rules for management endpoints without adding a challenge to provider webhooks.

Allow at least 65 MiB of request body for the app's 64 MiB activity limit and multipart overhead. Attachments are limited to 32 MiB per file. Verify the Cloudflare plan limit and any downstream limit. Increase `CAIRN_HTTP_READ_TIMEOUT` above the 30-second default only if a legitimate slow upload requires it. Check origin proxy read timeouts against streaming Connect responses and disable buffering for streams if your local proxy buffers them. Validate in a real browser with a long-lived event stream and a near-limit test file. If a proxy override breaks uploads or streaming, restore the previous rule and retest. Apply a stricter Content Security Policy in report-only mode first and exercise sign-in, maps, terrain, routing and downloads before enforcing it.

### Recommended Compose settings

If the app or worker uses an outbound HTTP proxy, include the private Silo hostname or IP in `NO_PROXY` and `no_proxy` on those services. Verify object-storage readiness and an upload after recreating them. Restore the previous bypass list if the change prevents access to a service that genuinely requires the proxy.

Keep `restart: unless-stopped` on the app and dependencies. Where available, use `depends_on` with `condition: service_healthy` for startup ordering. Check the pinned image healthchecks in [the development example](../docker-compose.dev.yml) and adapt their commands to the current images. Use `stop_grace_period: 45s` on `app` with the default 30-second HTTP shutdown timeout. Confirm all persistent mounts before recreating any service. The app runs as UID/GID 65532 and needs writable temporary space for larger multipart uploads. With `read_only: true`, supply a writable `/tmp` mount sized for simultaneous uploads. Preserve the existing app network and mounts.

Keep `CAIRN_LOG_LEVEL=info` and `CAIRN_LOG_FORMAT=json`. For each service that uses ordinary Docker logging, the following settings cap retained logs and preserve `docker compose logs`.

```yaml
logging:
  driver: local
  options:
    max-size: "10m"
    max-file: "3"
```

After editing Compose, validate it and recreate one service at a time. Confirm `docker compose ps`, readiness, log rotation settings, and normal operations. To revert any of these optional Compose changes, restore the affected service's previous stanza and recreate it.

## Imports and background jobs

- For a failed file import, retry with the same original under the same rider. A repeated upload deduplicates by owner and file digest. Retry with the same original if an older build saved a ride during a storage outage without its archive. For connection imports, use the connection's import status to distinguish provider throttling, expired authorization, and failed items. Wait for the advertised retry window before retrying throttled requests. Reconnect an expired provider account before retrying.
- In the admin ops interface, inspect maintenance jobs and the JetStream dead-letter queue. The corresponding read endpoints are `/api/admin/maintenance/jobs` and `/api/admin/dlq`. Repair the underlying outage before replaying, and use the provider import action if the worker's temporary transfer object has expired.
- The Strava queue claims at most five items per account. In-progress claims older than 30 minutes are checked at startup and every five minutes during normal operation. The processor retries under its existing cap. Route processing and the training repair use PostgreSQL transactions and saved checkpoints. For interrupted admin maintenance, check the persisted status before repeating the operation. Never repeat a destructive maintenance operation as a generic restart step.
- When a provider or map service is down, existing local rides and statistics remain readable if PostgreSQL is available. An unavailable tile or routing service can affect map context, previews, or new plans. On a disposable rider, verify Garmin authorization and sync, optional Strava worker enrollment and import, segment discovery, a Waasland route and GPX export, basemap and elevation display, weather, and reverse geocoding after a deployment.

Run historical records recomputation only if an upgrade note calls for it or records and comparable efforts require a deliberate repair. Run it off-peak and let it finish.

```sh
docker compose exec app /usr/local/bin/cairn records recompute
```

## Disk usage and compatible rollback

```sh
df -h .
docker system df -v
docker buildx du
docker stats --no-stream
docker inspect --format '{{range .Mounts}}{{println .Destination .Type .Name}}{{end}}' \
  peloton-postgres-1 peloton-minio-1 peloton-nats-1
```

Use your private PostgreSQL client for `pg_database_size(current_database())`, and the Silo and NATS admin views for object and JetStream usage. The app's upload staging uses `/tmp` and normally removes multipart files after each request. Clean abandoned staging only after confirming it belongs to a stopped app and is outside any data store. JetStream items and S3 `transfer/` objects have operational retention. Activity originals and attachment data are persistent. Cached map snapshots and heatmap data can be regenerated, but removing them can add CPU and provider load. Use an application-supported cache action if one exists for the specific cache. Avoid deleting storage files by path or treating all objects in a bucket as cache.

Clean only unused build cache after reviewing `docker buildx du`. For example, `docker builder prune --filter 'until=168h'` asks for confirmation and leaves tagged rollback images and persistent volumes in place. Keep the explicitly tagged rollback candidates you need. Review the committed schema version and the running database schema before a rollback.

```sh
docker image ls peloton
previous_tag='peloton:rollback-YYYYMMDD-HHMMSS'
docker run --rm "$previous_tag" version
docker image tag "$previous_tag" peloton:latest
docker compose up -d --wait --wait-timeout 180 --no-deps --no-build --pull never --force-recreate app
docker compose exec -T app /usr/local/bin/cairn healthcheck --ready
```

Use the rollback commands only after confirming schema compatibility. Redeploying a prior image leaves the database schema at its current version. If the migration made the old binary incompatible, leave persistent state in place and deploy a corrected forward version that supports the applied schema. Consider any manual down migration only after project-specific review of its data effects and testing on a disposable database. The deployment owner has accepted the risk that hardware failure, corruption, or an irreversible migration can cause permanent data loss. Upstream backup and restore guidance remains available as an option for other deployments.
