#!/usr/bin/env bash
# Smoke-test a loaded production image against fresh, disposable services.
set -euo pipefail
cd "$(dirname "$0")/.."

image=${1:?Pass the locally loaded candidate image}
version=${2:?Pass the expected build version}
commit=${3:?Pass the expected source commit}
compose=(docker compose -p "peloton-release-test-$$" -f docker-compose.dev.yml)
app="peloton-release-app-$$"
cleanup() {
    if [[ $1 != 0 ]]; then
        docker logs --tail 60 "$app" 2>/dev/null || true
        "${compose[@]}" ps -a >&2 || true
    fi
    docker rm -f "$app" >/dev/null 2>&1 || true
    "${compose[@]}" down -v >/dev/null
}
trap 'cleanup "$?"' EXIT

"${compose[@]}" up -d --wait --wait-timeout 180 postgres nats minio
network=$("${compose[@]}" ps -q nats | xargs docker inspect --format '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}}{{end}}')
metadata=$(docker run --rm "$image" version)
printf '%s\n' "$metadata"
grep -Fx "cairn version: $version" <<< "$metadata"
grep -Fx "commit:        $commit" <<< "$metadata"
test "$(docker inspect --type image --format '{{.Config.User}}' "$image")" = '65532:65532'
test "$(docker inspect --type image --format '{{index .Config.Labels "org.opencontainers.image.version"}}' "$image")" = "$version"
test "$(docker inspect --type image --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$image")" = "$commit"

password=$(openssl rand -hex 24)
docker run -d --name "$app" --network "$network" -p 127.0.0.1:18080:8080 \
    -e CAIRN_DATABASE_URL=postgres://cairn:cairn@postgres:5432/cairn?sslmode=disable \
    -e CAIRN_DATABASE_AUTO_MIGRATE=true \
    -e NO_PROXY=localhost,127.0.0.1,postgres,nats,minio \
    -e no_proxy=localhost,127.0.0.1,postgres,nats,minio \
    -e CAIRN_NATS_URL=nats://nats:4222 \
    -e CAIRN_STORAGE_ENDPOINT=http://minio:9000 \
    -e CAIRN_STORAGE_ACCESS_KEY_ID=cairn \
    -e CAIRN_STORAGE_SECRET_ACCESS_KEY=cairn-secret \
    -e CAIRN_STORAGE_BUCKET=peloton-release \
    -e CAIRN_HTTP_PUBLIC_BASE_URL=http://127.0.0.1:18080 \
    -e "CAIRN_AUTH_SESSION_SECRET=$(openssl rand -hex 32)" \
    -e "CAIRN_AUTH_MASTER_ENCRYPTION_KEY=$(openssl rand -hex 32)" \
    -e CAIRN_INSTANCE_BOOTSTRAP_ADMIN_EMAIL=admin@peloton.test \
    -e "CAIRN_INSTANCE_BOOTSTRAP_ADMIN_PASSWORD=$password" "$image" >/dev/null

for ((attempt = 0; attempt < 90; attempt++)); do
    if docker exec "$app" /usr/local/bin/cairn healthcheck --ready 2>/dev/null; then break; fi
    sleep 2
done
docker exec "$app" /usr/local/bin/cairn healthcheck
docker exec "$app" /usr/local/bin/cairn healthcheck --ready
curl -fsS http://127.0.0.1:18080/readyz |
    jq -e '.ready and (.checks == {"postgres":"ok","nats":"ok","blob_store":"ok"})'

PELOTON_TEST_ORIGIN=http://127.0.0.1:18080 PELOTON_TEST_PASSWORD=$password \
    PELOTON_TEST_VERSION=$version PELOTON_TEST_COMMIT=$commit node web/tests/pwa.browser.mjs
