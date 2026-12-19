#!/usr/bin/env bash
# Deploy the checked-out revision to the existing peloton:latest Compose service.
set -euo pipefail
cd "$(dirname "$0")/.."
docker compose config --quiet
current=$(docker compose ps -q app)
if [[ -z "$current" || "$(docker inspect --format '{{.Config.Image}}' "$current")" != peloton:latest ]]; then
    echo "Expected a running app service using peloton:latest. No changes made." >&2
    exit 1
fi
previous=$(docker inspect --format '{{.Image}}' "$current")
read -r version revision epoch < <(bash scripts/build-metadata.sh)
if [[ "$version" == *-dirty ]]; then
    echo "Tracked files have local changes. No changes made." >&2
    exit 1
fi
candidate="peloton:git-$revision"
echo "Building $revision while the existing app stays online."
# Only committed files enter the build. Local Compose overrides stay on the host.
git archive --format=tar "$revision" | DOCKER_BUILDKIT=1 docker build \
    --file docker/Dockerfile.core --tag "$candidate" \
    --build-arg "VERSION=$version" --build-arg "COMMIT=$revision" \
    --build-arg "SOURCE_DATE_EPOCH=$epoch" -

verify_revision() {
    local output
    output=$("$@")
    echo "$output"
    if ! grep -Eq "^commit:[[:space:]]+$revision$" <<<"$output"; then
        echo "Unexpected application revision. Stopping deployment." >&2
        exit 1
    fi
}
verify_revision docker run --rm --network none "$candidate" version
if [[ "$(docker compose ps -q app)" != "$current" ]]; then
    echo "The live app changed during the build. Stopping deployment." >&2
    exit 1
fi
backup="peloton:rollback-$(date -u +%Y%m%d-%H%M%S)"
docker image tag "$previous" "$backup"
echo "Previous image saved as $backup"
docker image tag "$candidate" peloton:latest
docker compose up -d --wait --wait-timeout 180 --no-deps --no-build --pull never --force-recreate app
docker compose exec -T app /usr/local/bin/cairn healthcheck --ready
verify_revision docker compose exec -T app /usr/local/bin/cairn version
echo "Peloton is ready at revision $revision"
