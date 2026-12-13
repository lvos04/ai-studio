#!/bin/bash
# Alleen het oude profiel wisselt procesidentiteiten bij de start.
set -Eeuo pipefail
umask 077
export PATH="/usr/local/bin:/usr/lib/postgresql/18/bin:/usr/sbin:/usr/bin:/sbin:/bin"
: "${LDS_ORIGIN:?Stel de publieke TLS-URL in}"
[[ $LDS_ORIGIN == https://* ]] || exit 78

# Het oude /data-profiel behoudt zijn gescheiden procesidentiteiten.
wizard=0
auth=(--auth-local=peer)
if [[ $EUID == 568 && $(id -g) == 568 ]]; then
  wizard=1
  awk '/^Cap(Inh|Prm|Eff|Amb):/ && $2 == "0000000000000000" {n++}
       /^NoNewPrivs:/ && $2 == 1 {n++}
       END {exit n != 5}' /proc/1/status || exit 78
  grep -q ' /appdata ' /proc/self/mountinfo || { echo "Koppel een eigen dataset aan /appdata." >&2; exit 78; }
  root=/appdata/lds
  git_user=apps
  studio_as=()
  smid_as=()
  postgres_as=()
  socket=$root/run
  # Geen chmod op de dataset. Test de overerving en schrijfbaarheid in een eigen map.
  opslag_ok() {
    local proef
    [[ ! -L $root ]] || return 1
    mkdir -p "$root" || return 1
    [[ $(stat -c '%u:%g:%a' "$root") == 568:568:700 ]] || return 1
    proef=$(mktemp -d "$root/.proef-XXXXXXXX") || return 1
    if chmod 0700 "$proef" && touch "$proef/test" && [[ $(stat -c %a "$proef/test") == 600 ]]; then
      rm "$proef/test" && rmdir "$proef" && return 0
    fi
    rm -f "$proef/test"
    rmdir "$proef"
    return 1
  }
  trap 'exit 0' INT TERM
  until opslag_ok 2>/dev/null; do
    echo "Wacht op private opslag. Controleer Apps-ACL, overerving en schrijfrecht voor 568." >&2
    sleep 5
  done
  for dir in studio smid db run studio/tmp smid/tmp; do
    [[ ! -L $root/$dir ]] || exit 78
    mkdir -p "$root/$dir"
    [[ $(stat -c '%u:%g:%a' "$root/$dir") == 568:568:700 ]] || exit 78
  done
  # Ook op de lokale socket is een apart beheerderswachtwoord vereist.
  [[ ! -L $root/pgpass ]] || exit 78
  if [[ ! -s $root/pgpass && ! -s $root/db/PG_VERSION ]]; then
    { printf '*:*:*:postgres:'; od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; echo; } > "$root/pgpass"
  fi
  [[ -f $root/pgpass && -s $root/pgpass && ! -L $root/pgpass && $(stat -c '%u:%g:%a' "$root/pgpass") == 568:568:600 ]] || exit 78
  for bestand in .instelling .geconfigureerd studio/db.url studio/forge.token smid/app.ini; do
    [[ ! -L $root/$bestand ]] || exit 78
    if [[ -e $root/$bestand ]]; then
      [[ -f $root/$bestand && $(stat -c '%u:%g:%a' "$root/$bestand") == 568:568:600 ]] || exit 78
    fi
  done
  auth=(--username=postgres --auth-local=scram-sha-256 --pwfile=/dev/stdin)
else
  root=/data
  socket=/var/run/postgresql
  git_user=smid
  studio_as=(setpriv --reuid=studio --regid=studio --clear-groups --)
  smid_as=(setpriv --reuid=smid --regid=smid --clear-groups --)
  postgres_as=(setpriv --reuid=postgres --regid=postgres --clear-groups --)
  # CHOWN, DAC_OVERRIDE, FOWNER, KILL, SETGID en SETUID. Weiger te ruime én te krappe profielen.
  awk '/^Cap(Bnd|Prm|Eff):/ && $2 == "00000000000000eb" {n++}
       /^Cap(Inh|Amb):/ && $2 == "0000000000000000" {n++}
       /^NoNewPrivs:/ && $2 == 1 {n++}
       END {exit n == 6 ? 0 : 1}' /proc/1/status || {
    echo "Onveilig of onvolledig rechtenprofiel voor de beheerlaag." >&2
    exit 78
  }
  [[ -d /data && ! -L /data ]] || { echo "Koppel een eigen gegevensvolume aan /data" >&2; exit 78; }
  for dir in studio smid db; do
    [[ ! -L /data/$dir ]] || { echo "Onveilig opslagpad" >&2;exit 78; }
  done
  install -d -m 0700 -o studio -g studio /data/studio /data/studio/tmp
  install -d -m 0700 -o smid -g smid /data/smid /data/smid/tmp
  install -d -m 0700 -o postgres -g postgres /data/db
  install -d -m 0750 -o postgres -g postgres /var/run/postgresql
fi
room=$(df -Pk "$root" | awk 'NR==2 {print $4}')
((room > 524288)) || { echo "Minder dan 512 MiB ruimte vrij" >&2;exit 78; }
export PGDATA="$root/db"
db() { "${postgres_as[@]}" env -i PATH="$PATH" HOME="$PGDATA" PGHOST="$socket" PGPASSFILE="$root/pgpass" TMPDIR="$PGDATA" "$@"; }
gitdienst() { "${smid_as[@]}" env -i PATH="$PATH" HOME="$root/smid" TMPDIR="$root/smid/tmp" GOMAXPROCS=2 forgejo -w "$root/smid" -c "$root/smid/app.ini" "$@"; }
stop_diensten() {
 trap - EXIT INT TERM
 set +e
 if [[ -n ${api_pid:-} ]]; then kill -TERM "$api_pid" 2>/dev/null; wait "$api_pid"; fi
 if [[ -n ${git_pid:-} ]]; then kill -TERM "$git_pid" 2>/dev/null; wait "$git_pid"; fi
 if [[ -n ${db_pid:-} ]]; then db pg_ctl -D "$PGDATA" stop -m fast -w -t 25; wait "$db_pid"; fi
}
trap stop_diensten EXIT
trap 'exit 0' INT TERM
if [[ ! -s $PGDATA/PG_VERSION ]]; then
 if (( wizard )); then cut -d: -f5 "$root/pgpass"; fi | db initdb -D "$PGDATA" --locale=C --encoding=UTF8 --auth-host=scram-sha-256 "${auth[@]}" >/dev/null
fi
[[ $(cat "$PGDATA/PG_VERSION") == 18 ]] || { echo "Onbekende databaseversie. Herstel een compatibele kopie." >&2;exit 78; }
"${postgres_as[@]}" env -i PATH="$PATH" HOME="$root"/db PGHOST="$socket" TMPDIR="$root"/db postgres -D "$PGDATA" -h localhost -k "$socket" -c log_statement=none -c log_min_error_statement=panic -c max_connections=50 -c shared_buffers=64MB &
db_pid=$!
for _ in {1..60};do if db pg_isready -q -U postgres;then break;fi;sleep 1;done
db pg_isready -q -U postgres
if [[ ! -s "$root"/.geconfigureerd ]];then
 if [[ ! -s "$root"/.instelling ]];then
  # Alleen bestemd voor de eerste start. Na initialisatie wordt dit bestand verwijderd.
  (
    umask 077
    for _ in 1 2; do
      od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
      echo
    done
  ) > "$root"/.instelling
 fi
 pw_studio=$(sed -n 1p "$root"/.instelling)
 pw_smid=$(sed -n 2p "$root"/.instelling)
 for role in studio smid;do
  value="pw_$role"
  [[ ${!value} =~ ^[0-9a-f]{64}$ ]] || exit 78
  db psql -X -U postgres -d postgres -v ON_ERROR_STOP=1 >/dev/null <<SQL
SELECT 'CREATE ROLE $role LOGIN' WHERE NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='$role') \gexec
ALTER ROLE $role WITH PASSWORD '${!value}';
SELECT 'CREATE DATABASE $role OWNER $role' WHERE NOT EXISTS(SELECT 1 FROM pg_database WHERE datname='$role') \gexec
REVOKE ALL ON DATABASE $role FROM PUBLIC;
SQL
 done
 printf 'postgres://studio:%s@localhost:5432/studio?sslmode=disable\n' "$pw_studio" | "${studio_as[@]}" tee "$root"/studio/db.url >/dev/null
 if [[ ! -s "$root"/smid/app.ini ]];then
  "${smid_as[@]}" tee "$root"/smid/app.ini >/dev/null <<INI
APP_NAME = Studio
RUN_USER = $git_user
RUN_MODE = prod
WORK_PATH = $root/smid
[database]
DB_TYPE = postgres
HOST = localhost:5432
NAME = smid
USER = smid
PASSWD = $pw_smid
SSL_MODE = disable
[server]
HTTP_ADDR = localhost
HTTP_PORT = 3000
ROOT_URL = http://localhost:3000/
DISABLE_SSH = true
OFFLINE_MODE = true
[service]
DISABLE_REGISTRATION = true
REQUIRE_SIGNIN_VIEW = true
[repository]
DEFAULT_PRIVATE = private
DEFAULT_BRANCH = main
[security]
INSTALL_LOCK = true
SECRET_KEY = $(gitdienst generate secret SECRET_KEY)
INTERNAL_TOKEN = $(gitdienst generate secret INTERNAL_TOKEN)
[oauth2]
JWT_SECRET = $(gitdienst generate secret JWT_SECRET)
[webhook]
ALLOWED_HOST_LIST = localhost
[actions]
ENABLED = true
[log]
MODE = console
LEVEL = Warn
INI
 fi
 unset pw_studio pw_smid
 gitdienst migrate >/dev/null
 if ! gitdienst admin user list | awk '$2=="werkplaats"{gevonden=1} END{exit !gevonden}';then
  gitdienst admin user create --username werkplaats --email werkplaats@lds.invalid --random-password --must-change-password=false >/dev/null
 fi
 if [[ ! -s "$root"/studio/forge.token ]];then
  gitdienst admin user generate-access-token --username werkplaats --token-name "studio-$(date +%s)" --scopes write:repository,write:user,write:issue --raw |tail -n1 |"${studio_as[@]}" tee "$root"/studio/forge.token >/dev/null
 fi
 printf '%s\n' '1' > "$root"/.geconfigureerd
 rm -f "$root"/.instelling
fi
"${smid_as[@]}" env -i PATH="$PATH" HOME="$root"/smid TMPDIR="$root"/smid/tmp GOMAXPROCS=2 forgejo -w "$root"/smid -c "$root"/smid/app.ini web &
git_pid=$!
for _ in {1..60};do if curl -q --noproxy '*' -fs --max-time 2 http://localhost:3000/api/healthz >/dev/null;then break;fi;sleep 1;done
curl -q --noproxy '*' -fs --max-time 2 http://localhost:3000/api/healthz >/dev/null || { echo "Forgejo niet beschikbaar" >&2; exit 1; }
"${studio_as[@]}" env -i PATH="$PATH" HOME="$root"/studio TMPDIR="$root"/studio/tmp GOMAXPROCS=2 \
 LDS_ORIGIN="$LDS_ORIGIN" LDS_LISTEN=:8443 LDS_DATA="$root"/studio LDS_FORGE_URL=http://localhost:3000 \
 LDS_WIZARD="$wizard" LDS_ACTIVATION_SHA256="${LDS_ACTIVATION_SHA256:-}" \
 LDS_CONTAINER_GUARD=1 LDS_HEALTH_FILE="${LDS_HEALTH_FILE:-}" \
 LDS_HOOK_PORT=8291 LDS_LOCAL_RUNTIME_FILE="${LDS_LOCAL_RUNTIME_FILE:-}" LDS_IMPORTS_FILE="${LDS_IMPORTS_FILE:-}" LDS_TRUST_FILE="${LDS_TRUST_FILE:-}" \
 LDS_MASTER_FILE="${LDS_MASTER_FILE:-}" LDS_TLS_CERT="${LDS_TLS_CERT:-}" LDS_TLS_KEY="${LDS_TLS_KEY:-}" lds-studio &
api_pid=$!
wait -n "$api_pid" "$git_pid" "$db_pid" || true
stop_diensten
echo "Een kerndienst stopte. Andere diensten worden afgesloten." >&2
exit 1
