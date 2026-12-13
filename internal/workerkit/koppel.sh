#!/bin/bash
# Voer dit bestand in de uitgepakte privémap uit als de afzonderlijke workergebruiker.
set +x
set -euo pipefail
umask 077
export PATH=/usr/bin:/bin
if (( EUID == 0 )) || [[ ! -O . || $(stat -c %a .) != 700 ]]; then
    echo "Gebruik een eigen map met rechten 0700 en een gebruiker zonder beheerdersrechten." >&2
    exit 1
fi
for f in SHA256SUMS lds-worker tls.crt koppel.sh doel LEESMIJ.txt; do
    [[ -f $f && -O $f && ! -L $f ]] || { echo "Onveilig of onvolledig workerpakket" >&2; exit 1; }
done
sha256sum --strict -c SHA256SUMS
{ read -r adres; read -r rol; read -r uitnodiging; } < doel
export GOMAXPROCS=1
opties=(-url "$adres" -role "$rol" -ca tls.crt -invitation "$uitnodiging" -state identiteit)
if [[ -n ${LDS_BROWSERMAP:-} || -n ${LDS_PLAYWRIGHTMAP:-} ]]; then
    [[ $rol == audit && ${LDS_BROWSERMAP:-} == /* && ${LDS_PLAYWRIGHTMAP:-} == /* ]] ||
        { echo "Geef voor de controleworker beide absolute browserpaden op." >&2; exit 1; }
    opties+=(-browsermap "$LDS_BROWSERMAP" -playwrightmap "$LDS_PLAYWRIGHTMAP")
fi
if [[ -f identiteit && ! -L identiteit ]]; then
    exec ./lds-worker "${opties[@]}"
fi
[[ ! -e identiteit && ! -L identiteit ]] || { echo "Onveilig identiteitspad" >&2; exit 1; }
IFS= read -rs -p "Eenmalige code uit de Studio: " -n 128 geheim
printf '\n' >&2
[[ -n $geheim && ${#geheim} -lt 128 ]] || { echo "Ongeldige invoer" >&2; exit 1; }
exec ./lds-worker "${opties[@]}" -code-file - <<< "$geheim"
