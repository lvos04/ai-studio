#!/bin/bash
# Eigen geïsoleerde rookproef. Start onder de gedeelde stackvergrendeling.
set -euo pipefail
umask 077
image=ai-studio:v3-test
[[ $(docker image inspect "$image" --format '{{.Config.User}}') == 568:568 ]]
volume=$(docker volume create)
bron=$volume
doel=
cid=
opruimen() {
  if [[ -n $cid ]]; then docker rm -f "$cid" >/dev/null; fi
  docker volume rm "$bron" >/dev/null
  if [[ -n $doel ]]; then docker volume rm "$doel" >/dev/null; fi
}
trap opruimen EXIT
start() {
  # Eerst de standaardrechten van het formulier, daarna ook de strengere variant.
  local opties=()
  if [[ -n ${cert:-} ]]; then opties=(--cap-drop ALL --security-opt no-new-privileges); fi
  cid=$(docker run --network none "${opties[@]}" \
    --memory 1g --cpus 2 -d -v "$volume:/appdata" \
    -e LDS_ORIGIN=https://localhost:8443 "$@" "$image")
}
status() {
  docker exec "$cid" curl -qsS --noproxy '*' --cacert /appdata/lds/studio/tls.crt \
    -o /dev/null -w '%{http_code}' --max-time 4 "https://localhost:8443/$1"
}
wacht() {
  for _ in {1..75}; do
    if [[ $(status readyz 2>/dev/null || true) == 200 ]]; then
      docker exec "$cid" /usr/local/lib/lds/controle.sh
      for pad in healthz readyz lifecycle/v1/status ''; do
        antwoord=$(status "$pad")
        echo "GET /$pad $antwoord"
        [[ $antwoord == 200 ]]
      done
      docker exec "$cid" bash -ec '
        [[ $(id -u):$(id -g) == 568:568 ]]
        for d in lds lds/db lds/studio lds/smid secrets; do
          [[ $(stat -c "%u:%g:%a" "/appdata/$d") == 568:568:700 ]]
        done
        [[ ! -e /appdata/lds/studio/startcode ]]
        for f in /appdata/lds/{pgpass,studio/db.url,studio/forge.token,smid/app.ini}; do
          [[ $(stat -c %a "$f") == 600 ]]
        done'
      return
    fi
    [[ $(docker inspect -f '{{.State.Running}}' "$cid") == true ]] || break
    sleep 1
  done
  echo "De eigen testinstantie startte niet." >&2
  exit 1
}
stop() {
  docker stop -t 45 "$cid" >/dev/null
  [[ $(docker inspect -f '{{.State.ExitCode}}' "$cid") == 0 ]]
  echo "SIGTERM · exit 0"
  docker rm "$cid" >/dev/null
  cid=
}
# Eerste start zonder activeringswaarde.
start
wacht
cert=$(docker exec -e LDS_DATA=/appdata/lds/studio "$cid" lds-studio vingerafdruk | awk 'NR==1 {print $2}')
[[ $cert =~ ^[0-9a-f]{64}$ ]]
stop
docker run --rm --network none --cap-drop ALL --user 568:568 --entrypoint chmod \
  -v "$volume:/appdata" "$image" 0500 /appdata/lds
code=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
waarde=$(printf '["start","%s","%s"]' "$cert" "$code" | sha256sum | cut -d' ' -f1)
start -e LDS_ACTIVATION_SHA256="$waarde"
sleep 2
docker logs "$cid" 2>&1 | grep -q 'Wacht op private opslag'
docker exec "$cid" chmod 0700 /appdata/lds
wacht
[[ $(docker exec -e LDS_DATA=/appdata/lds/studio "$cid" lds-studio vingerafdruk | awk 'NR==1 {print $2}') == "$cert" ]]
activeer() {
  printf '{"login":"beheer","password":"%s","code":"%s"}' "$wachtzin" "$1" |
    docker exec -i "$cid" curl -qsS --noproxy '*' --cacert /appdata/lds/studio/tls.crt \
      --max-time 5 -H 'Content-Type: application/json' --data-binary @- \
      -o /dev/null -w '%{http_code}' https://localhost:8443/v1/bootstrap
}
wachtzin=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
[[ $(activeer "$wachtzin") == 403 ]]
[[ $(activeer "$code") == 200 ]]
[[ $(activeer "$code") == 403 ]]
stop
start
wacht
[[ $(activeer "$code") == 403 ]]
stop
# Koude, versleutelde kopie via een pijp, zonder gegevens op de bouwmachine.
doel=$(docker volume create)
sleutel=$(head -c 32 /dev/urandom | base64 | tr '+/' '_-' | tr -d '=\n')
kluis() {
  docker run --rm -i --network none --cap-drop ALL --user 568:568 --memory 512m --cpus 1 \
    --entrypoint lds-kluis -v "$1" "$image" "$2"
}
{
  printf '%s\n' "$sleutel"
  printf '%s\n' "$sleutel" | kluis "$bron:/appdata:ro" bewaar
} | kluis "$doel:/appdata" herstel
unset sleutel
volume=$doel
start
wacht
[[ $(activeer "$code") == 403 ]]
[[ $(docker exec -e LDS_DATA=/appdata/lds/studio "$cid" lds-studio vingerafdruk | awk 'NR==1 {print $2}') == "$cert" ]]
printf '{"login":"beheer","password":"%s"}' "$wachtzin" |
  docker exec -i "$cid" curl -qfsS --noproxy '*' --cacert /appdata/lds/studio/tls.crt \
    --max-time 5 -H 'Content-Type: application/json' --data-binary @- \
    -o /dev/null https://localhost:8443/v1/login
stop
echo "UID/GID 568, opslagwachtlus, TLS, eenmalige activering, herstart en koud herstel gecontroleerd"
