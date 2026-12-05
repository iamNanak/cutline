#!/usr/bin/env bash
# Proves each module can be built on its own: copies ONLY go.mod/go.sum,
# pkg/, every module's public api/ and the module itself into an empty folder,
# then builds and vets the module there. If a module secretly depends on
# something else in the repo, this fails. It is the same cut a future
# Dockerfile (or a separate repo) for that module would make.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

modules=("$@")
if [ ${#modules[@]} -eq 0 ]; then
  for d in modules/*/; do modules+=("$(basename "$d")"); done
fi

status=0
for m in "${modules[@]}"; do
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  cp go.mod go.sum "$tmp/"
  cp -R pkg "$tmp/pkg"
  mkdir -p "$tmp/modules"
  for api in modules/*/api; do
    [ -d "$api" ] || continue
    mkdir -p "$tmp/$(dirname "$api")"
    cp -R "$api" "$tmp/$api"
  done
  rm -rf "$tmp/modules/$m"
  cp -R "modules/$m" "$tmp/modules/$m"
  if (cd "$tmp" && go build "./modules/$m/..." && go vet "./modules/$m/...") ; then
    echo "modcheck: $m builds on its own"
  else
    echo "modcheck: $m does NOT build on its own" >&2
    status=1
  fi
  rm -rf "$tmp"
  trap - EXIT
done
exit $status
