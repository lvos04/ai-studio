#!/bin/bash
set -euo pipefail
pg_isready -q -h localhost -p 5432 -U studio -d studio
curl -q -fsS --noproxy '*' --max-time 3 http://localhost:3000/api/healthz >/dev/null
# De interne bereikbaarheidsproef draagt geen sessie of gegevens.
curl -q -kfsS --noproxy '*' --max-time 3 https://localhost:8443/healthz >/dev/null
