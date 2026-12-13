#!/bin/bash
# Startpunt voor de lokale ontwikkelversie. Zie README.md voor de vereisten.
set -euo pipefail
source "$(dirname -- "$0")/scripts/omgeving.sh"

lokale_proef() {
    (( EUID != 0 )) || { echo "Start het testlab als gewone gebruiker." >&2; exit 1; }
    for cmd in git flock python3 initdb pg_ctl psql forgejo lds-studio lds-worker; do
        command -v "$cmd" >/dev/null || { echo "Ontbrekend programma: $cmd" >&2; exit 1; }
    done
    # Een proef mag geen ingestelde diensten, sleutelpaden of foutinjecties overnemen.
    unset LDS_IMPORTS_FILE LDS_LOCAL_RUNTIME_FILE LDS_TRUST_FILE LDS_TLS_CERT LDS_TLS_KEY LDS_HEALTH_FILE
    unset LDS_TEST_BROWSERJOB LDS_TEST_SJABLOON
    unset LDS_CONTAINER_GUARD LDS_TEST_OFFLINE LDS_TEST_IMPORT LDS_TEST_SIGN LDS_TEST_INCIDENT LDS_TEST_GITSTORING
    local opslag=()
    if [[ ${1:-} == --bewaren ]]; then opslag=(--bewaren); shift; fi
    exec flock --no-fork "$LDS_STACK_LOCK" python3 scripts/lab.py "${opslag[@]}" python3 scripts/demolab.py "$@"
}

bouwen() {
    python3 scripts/haal-gereedschap.py forgejo
    npm ci --ignore-scripts --no-audit --no-fund
    npm run build
    local item tags=()
    for item in studio worker kluis koppeling mcp attest; do
        tags=()
        if [[ $item == studio && ${LDS_VOORBEELDEN:-0} == 1 ]]; then tags=(-tags voorbeelden); fi
        CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -mod=readonly -p 2 -trimpath -buildvcs=false \
          "${tags[@]}" -ldflags="-s -w -buildid=" -o "$KETEN/bin/lds-$item" "./cmd/$item"
    done
    cmp internal/workerkit/runtime/lds-worker "$KETEN/bin/lds-worker"
    echo "Lokale programma’s gebouwd in de ketenmap. De download en de losse Linux-worker zijn identiek."
}

case ${1:-hulp} in
    voorbereiden)
        python3 scripts/haal-gereedschap.py go forgejo-runner
        bouwen
        ;;
    bouwen) bouwen ;;
    proberen) lokale_proef ;;
    bewaren) lokale_proef --bewaren ;;
    starten)
        if [[ ! -x $KETEN/bin/lds-studio || ! -x $KETEN/bin/lds-worker || ! -x $KETEN/bin/forgejo ]]; then
            bash "$REPO/studio.sh" voorbereiden
        fi
        lokale_proef
        ;;
    browser)
        export LDS_TEST_SCHEMA=1
        lokale_proef npm run test:e2e
        ;;
    testen)
        shift
        exec python3 scripts/controle.py "$@"
        ;;
    wizard-image)
        exec flock "$LDS_STACK_LOCK" bash packaging/truenas/maak-image.sh wizard
        ;;
    image)
        exec flock "$LDS_STACK_LOCK" bash packaging/truenas/maak-image.sh
        ;;
    hulp|-h|--help)
        cat <<'GEBRUIK'
bash studio.sh starten       Eerste keer downloaden en bouwen, daarna tijdelijk lokaal proberen
bash studio.sh voorbereiden  Vastgelegde hulpmiddelen ophalen en bron bouwen
bash studio.sh bouwen        Webbouw, zes Studio-programma’s en de Git-dienst
bash studio.sh proberen      Alleen het tijdelijke lab starten met drie gekoppelde workers
bash studio.sh bewaren       Testsessies bewaren in de eigen werkplaats met vaste lokale poorten
bash studio.sh browser       De volledige eerste gebruikersroute in Chromium doorlopen
bash studio.sh testen        Lokale controles met bewijs. Zie ook testen --help
bash studio.sh wizard-image  Eén beheerimage met UID/GID 568 voor de nieuwe wizard
bash studio.sh image         Drie lokale images bouwen met de eigen tag uit LDS_IMAGE
GEBRUIK
        ;;
    *) echo "Onbekende keuze. Gebruik bash studio.sh hulp." >&2; exit 2 ;;
esac
