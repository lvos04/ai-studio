#!/bin/bash
# Uitvoeren in de repository met een eigen ketenmap. Houd bij gedeelde tests de stacklock vast.
set -euo pipefail
: "${KETEN:?Kies een eigen ketenmap}"
: "${LDS_IMAGE:?Kies een lokale tag voor het experimentele image}"
case "$LDS_IMAGE" in *:latest|*' '*) echo "Gebruik een vaste testtag" >&2; exit 1 ;; esac
umask 077
export PATH="$KETEN/bin:$PATH" HOME="$KETEN/home" TMPDIR="$KETEN/tmp"
export GOMAXPROCS=2 GOCACHE="$KETEN/cache/go" GOPATH="$KETEN/cache/gopath" npm_config_cache="$KETEN/cache/npm"
mkdir -p "$HOME" "$TMPDIR"
ctx=$(mktemp -d "$KETEN/tmp/image-XXXXXX")
trap 'rm -rf -- "$ctx"' EXIT
sha=$(git rev-parse --verify HEAD)
test -s "$KETEN/bin/forgejo"
printf '%s  %s\n' 'b9efc90f33687a005662d47e6fc025525ce06b218633b6a03d67e28487e8696c' "$KETEN/bin/forgejo" | sha256sum -c
npm ci --ignore-scripts --no-audit --no-fund
npm run build
cp internal/workerkit/runtime/lds-worker "$ctx/lds-worker"
for item in studio kluis; do
  tags=()
  if [[ $item == studio && ${LDS_VOORBEELDEN:-0} == 1 ]]; then tags=(-tags voorbeelden); fi
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -p 2 -trimpath "${tags[@]}" -ldflags="-s -w" -o "$ctx/lds-$item" "./cmd/$item"
done
cp "$KETEN/bin/forgejo" "$ctx/forgejo"
python3 scripts/haal-gereedschap.py postgres-bron
cp "$KETEN/downloads/postgresql-18.7.tar.bz2" "$ctx/"
cp packaging/truenas/{Dockerfile,Worker.Dockerfile,Proef.Dockerfile,icon.svg,beperk.sh,controle.sh,starten.sh} "$ctx/"
if [[ ${1:-} == wizard ]]; then
  docker build --target wizard --build-arg REVISION="$sha" -t "$LDS_IMAGE" "$ctx"
  docker image inspect "$LDS_IMAGE" --format '{{.Id}} {{.Config.User}}'
  exit 0
fi
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -p 2 -tags acties -trimpath -ldflags="-s -w" -o "$ctx/lds-proefworker" ./cmd/worker
python3 scripts/haal-gereedschap.py forgejo-runner
printf '%s  %s\n' '6c0811d438454fa1bad41a4e354fd564a28e7764dba37f4a67ea820f99d6d14f' "$KETEN/bin/forgejo-runner" | sha256sum -c
cp "$KETEN/bin/forgejo-runner" "$ctx/forgejo-runner"
docker build --target beheer --build-arg REVISION="$sha" -t "$LDS_IMAGE" "$ctx"
docker build --build-arg REVISION="$sha" -t "$LDS_IMAGE-worker" -f "$ctx/Worker.Dockerfile" "$ctx"
docker build --build-arg REVISION="$sha" -t "$LDS_IMAGE-proef" -f "$ctx/Proef.Dockerfile" "$ctx"
docker image inspect "$LDS_IMAGE" "$LDS_IMAGE-worker" "$LDS_IMAGE-proef" --format '{{.Id}}'
