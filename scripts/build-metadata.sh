#!/usr/bin/env bash
# Print the build version, full source revision and commit epoch for this checkout.
set -euo pipefail

commit=$(git rev-parse HEAD)
epoch=$(git show -s --format=%ct HEAD)
version="dev-${commit:0:12}"
tag=$(git describe --exact-match --match 'v[0-9]*' HEAD 2>/dev/null || true)
if [[ -n $(git status --porcelain --untracked-files=no) ]]; then
    version+=-dirty
elif [[ $tag =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$ ]]; then
    version=$tag
fi
printf '%s %s %s\n' "$version" "$commit" "$epoch"
