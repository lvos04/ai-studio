#!/bin/bash
# Alleen vanuit de projectmap gebruiken. Alle tijdelijke gegevens in de eigen ketenmap.
set -euo pipefail
umask 077
export REPO
REPO=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
cd "$REPO"
: "${KETEN:=$REPO/.lds}"
if [[ $KETEN != /* || $KETEN == / || -L $KETEN || $KETEN == "$REPO" ]]; then
    echo "Kies een absolute eigen ketenmap naast het project of de standaardmap .lds." >&2
    exit 2
fi
mkdir -p "$KETEN"
if [[ ! -O $KETEN || ! -d $KETEN || $(stat -c %a "$KETEN") != 700 ]]; then
    echo "Gebruik een eigen ketenmap met rechten 0700." >&2
    exit 2
fi
export KETEN HOME="$KETEN/home" TMPDIR="$KETEN/tmp" TMP="$KETEN/tmp" TEMP="$KETEN/tmp"
export XDG_CACHE_HOME="$KETEN/cache" XDG_CONFIG_HOME="$HOME/.config" XDG_DATA_HOME="$HOME/.local/share"
export GOMAXPROCS=2 GOFLAGS='' GOTOOLCHAIN=local GOCACHE="$KETEN/cache/go" GOPATH="$KETEN/cache/gopath"
export npm_config_cache="$KETEN/cache/npm" npm_config_update_notifier=false npm_config_audit=false npm_config_fund=false
export PIP_CACHE_DIR="$KETEN/cache/pip" UV_CACHE_DIR="$KETEN/cache/uv" PYTHONDONTWRITEBYTECODE=1
export RUFF_CACHE_DIR="$KETEN/cache/ruff" PLAYWRIGHT_BROWSERS_PATH="$KETEN/cache/browsers"
export DOCKER_CONFIG="$HOME/.docker" SYFT_CHECK_FOR_APP_UPDATE=false
mkdir -p "$KETEN"/{home,tmp,logs,bin,tools,cache,downloads}
if ! command -v initdb >/dev/null && command -v pg_config >/dev/null; then
    PATH="$(pg_config --bindir):$PATH"
fi
export PATH="$KETEN/bin:$PATH"
# Op de gedeelde bouwmachine geldt altijd dezelfde vergrendeling voor stacks en browserproeven.
if [[ -f /home/transcode/truenas-v2/.lokaal/stack.lock ]]; then
    export LDS_STACK_LOCK=/home/transcode/truenas-v2/.lokaal/stack.lock
else
    export LDS_STACK_LOCK="${LDS_STACK_LOCK:-$KETEN/stack.lock}"
fi
