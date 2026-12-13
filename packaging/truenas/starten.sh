#!/bin/bash
# Alleen init draait kort met bevoegdheid om eigenaars en procesidentiteiten te wijzigen.
set -Eeuo pipefail
umask 077
# CHOWN, DAC_OVERRIDE, FOWNER, KILL, SETGID en SETUID. Weiger te ruime én te krappe profielen.
awk '/^Cap(Bnd|Prm|Eff):/ && $2 == "00000000000000eb" {n++}
     /^Cap(Inh|Amb):/ && $2 == "0000000000000000" {n++}
     /^NoNewPrivs:/ && $2 == 1 {n++}
     END {exit n == 6 ? 0 : 1}' /proc/1/status || {
  echo "Onveilig of onvolledig rechtenprofiel voor de beheerlaag." >&2
  exit 78
}
export PATH="/usr/local/bin:/usr/lib/postgresql/18/bin:/usr/sbin:/usr/bin:/sbin:/bin"
: "${LDS_ORIGIN:?Stel de publieke TLS-URL in}"
[[ $LDS_ORIGIN == https://* ]] || exit 78
[[ -d /data && ! -L /data ]] || { echo "Koppel een eigen gegevensvolume aan /data" >&2; exit 78; }
for dir in studio smid db; do
  [[ ! -L /data/$dir ]] || { echo "Onveilig opslagpad" >&2;exit 78; }
done
room=$(df -Pk /data | awk 'NR==2 {print $4}')
((room > 524288)) || { echo "Minder dan 512 MiB ruimte vrij" >&2;exit 78; }
install -d -m 0700 -o studio -g studio /data/studio /data/studio/tmp
install -d -m 0700 -o smid -g smid /data/smid /data/smid/tmp
install -d -m 0700 -o postgres -g postgres /data/db
install -d -m 0750 -o postgres -g postgres /var/run/postgresql
export PGDATA=/data/db
db() { setpriv --reuid=postgres --regid=postgres --clear-groups -- env -i PATH="$PATH" HOME=/data/db PGHOST=/var/run/postgresql TMPDIR=/data/db "$@"; }
gitdienst() { setpriv --reuid=smid --regid=smid --clear-groups -- env -i PATH="$PATH" HOME=/data/smid TMPDIR=/data/smid/tmp GOMAXPROCS=2 forgejo -w /data/smid -c /data/smid/app.ini "$@"; }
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
 db initdb -D "$PGDATA" --locale=C --encoding=UTF8 --auth-host=scram-sha-256 --auth-local=peer >/dev/null
fi
[[ $(cat "$PGDATA/PG_VERSION") == 18 ]] || { echo "Onbekende databaseversie. Herstel een compatibele kopie." >&2;exit 78; }
setpriv --reuid=postgres --regid=postgres --clear-groups -- env -i PATH="$PATH" HOME=/data/db PGHOST=/var/run/postgresql TMPDIR=/data/db postgres -D "$PGDATA" -h localhost -k /var/run/postgresql -c log_statement=none -c log_min_error_statement=panic -c max_connections=50 -c shared_buffers=64MB &
db_pid=$!
for n in {1..60};do if db pg_isready -q -U postgres;then break;fi;sleep 1;done
db pg_isready -q -U postgres
if [[ ! -s /data/.geconfigureerd ]];then
 if [[ ! -s /data/.instelling ]];then
  # Alleen bestemd voor de eerste start. Na initialisatie wordt dit bestand verwijderd.
  (
    umask 077
    for _ in 1 2; do
      od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
      echo
    done
  ) > /data/.instelling
 fi
 pw_studio=$(sed -n 1p /data/.instelling)
 pw_smid=$(sed -n 2p /data/.instelling)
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
 printf 'postgres://studio:%s@localhost:5432/studio?sslmode=disable\n' "$pw_studio" | setpriv --reuid=studio --regid=studio --clear-groups -- tee /data/studio/db.url >/dev/null
 if [[ ! -s /data/smid/app.ini ]];then
  setpriv --reuid=smid --regid=smid --clear-groups -- tee /data/smid/app.ini >/dev/null <<INI
APP_NAME = Studio
RUN_USER = smid
RUN_MODE = prod
WORK_PATH = /data/smid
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
 if [[ ! -s /data/studio/forge.token ]];then
  gitdienst admin user generate-access-token --username werkplaats --token-name "studio-$(date +%s)" --scopes write:repository,write:user,write:issue --raw |tail -n1 |setpriv --reuid=studio --regid=studio --clear-groups -- tee /data/studio/forge.token >/dev/null
 fi
 printf '%s\n' '1' > /data/.geconfigureerd
 rm -f /data/.instelling
fi
setpriv --reuid=smid --regid=smid --clear-groups -- env -i PATH="$PATH" HOME=/data/smid TMPDIR=/data/smid/tmp GOMAXPROCS=2 forgejo -w /data/smid -c /data/smid/app.ini web &
git_pid=$!
for n in {1..60};do if curl -q --noproxy '*' -fs --max-time 2 http://localhost:3000/api/healthz >/dev/null;then break;fi;sleep 1;done
curl -q --noproxy '*' -fs --max-time 2 http://localhost:3000/api/healthz >/dev/null || { echo "Forgejo niet beschikbaar" >&2; exit 1; }
setpriv --reuid=studio --regid=studio --clear-groups -- env -i PATH="$PATH" HOME=/data/studio TMPDIR=/data/studio/tmp GOMAXPROCS=2 \
 LDS_ORIGIN="$LDS_ORIGIN" LDS_LISTEN=:8443 LDS_DATA=/data/studio LDS_FORGE_URL=http://localhost:3000 \
 LDS_CONTAINER_GUARD=1 LDS_HEALTH_FILE="${LDS_HEALTH_FILE:-}" \
 LDS_HOOK_PORT=8291 LDS_LOCAL_RUNTIME_FILE="${LDS_LOCAL_RUNTIME_FILE:-}" LDS_IMPORTS_FILE="${LDS_IMPORTS_FILE:-}" LDS_TRUST_FILE="${LDS_TRUST_FILE:-}" \
 LDS_MASTER_FILE="${LDS_MASTER_FILE:-}" LDS_TLS_CERT="${LDS_TLS_CERT:-}" LDS_TLS_KEY="${LDS_TLS_KEY:-}" lds-studio &
api_pid=$!
wait -n "$api_pid" "$git_pid" "$db_pid" || true
echo "Een kerndienst stopte. Andere diensten worden afgesloten." >&2
exit 1
