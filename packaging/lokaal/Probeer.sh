#!/bin/bash
# Uit de uitgepakte release openen met bash Probeer.sh.
set -euo pipefail
umask 077
vanaf=$PWD
modus=proberen
archief=""
browser=0
unset LDS_BROWSERPROEF LDS_BROWSERPAKKET LDS_CHROMIUM
while (( $# )); do
    case "$1" in
        --bewaren)
            [[ $modus == proberen ]] || { echo "Gebruik --bewaren maar één keer." >&2; exit 2; }
            modus=bewaren
            shift
            ;;
        --browser)
            (( browser == 0 )) || { echo "Gebruik --browser maar één keer." >&2; exit 2; }
            browser=1
            shift
            ;;
        --archief)
            if [[ -n $archief || $# -lt 2 || -z $2 || $2 == --* ]]; then
                echo "Geef één pad naar het imagearchief op." >&2
                exit 2
            fi
            archief=$2
            if [[ $archief != /* ]]; then archief="$vanaf/$archief"; fi
            shift 2
            ;;
        *)
            echo "Gebruik bash Probeer.sh [--bewaren] [--browser] [--archief pad-naar-images.tar.gz]." >&2
            exit 2
            ;;
    esac
done
cd -- "$(dirname -- "$0")"
project=$(pwd -P)
if [[ $EUID -eq 0 || $(uname -sm) != "Linux x86_64" ]]; then
    echo "De snelle proef vereist Linux x86-64 en een gebruiker zonder beheerdersrechten." >&2
    exit 2
fi
[[ -f SHA256SUMS && -f bron/studio.sh ]] || { echo "Pak de volledige uitgave uit in een eigen lege map." >&2; exit 2; }
sha256sum --quiet --strict --check SHA256SUMS
echo "De bestandshashes van de uitgepakte versie komen overeen."
export KETEN="$project/.proef"
if [[ ! -e $KETEN ]]; then
    mkdir -m 700 -- "$KETEN"
    printf 'lds.lokaal/v1\n' > "$KETEN/uitgave"
fi
if [[ -L $KETEN || ! -O $KETEN || ! -f $KETEN/uitgave || $(cat "$KETEN/uitgave") != lds.lokaal/v1 ]]; then
    echo "De proefmap is al in gebruik. Kies een nieuwe map voor het uitpakken." >&2
    exit 2
fi
# shellcheck source=scripts/omgeving.sh
source "$project/bron/scripts/omgeving.sh"
for cmd in git python3 flock initdb pg_ctl psql; do
    command -v "$cmd" >/dev/null || { echo "Ontbrekend hulpmiddel $cmd. Zie bron/README.md." >&2; exit 2; }
done
for item in studio worker; do
    install -m 700 -- "$project/linux/lds-$item" "$KETEN/bin/lds-$item"
done
if (( browser )); then
    if [[ -n $archief ]]; then
        python3 scripts/browserpakket.py --naast "$archief"
    else
        python3 scripts/browserpakket.py
    fi
    export LDS_BROWSERPROEF=1 LDS_BROWSERPAKKET=1
fi
if [[ -n $archief ]]; then
    python3 scripts/haal-gereedschap.py --archief "$archief" "$project/UITGAVE.json"
else
    echo "De eerste proef heeft de vastgelegde openbare uitgave van Forgejo nodig."
    python3 scripts/haal-gereedschap.py forgejo
fi
exec bash studio.sh "$modus"
