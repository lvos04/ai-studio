#!/bin/bash
# De gewone wizard kan extra rechten toekennen maar kan de standaardset niet verkleinen.
# Verklein die set vóór tini en alle dienstprocessen. Het startscript controleert het resultaat.
set -euo pipefail
export PATH=/usr/bin:/bin
if [[ $$ == 1 && $EUID == 568 && $(id -g) == 568 && $# == 0 ]]; then
  exec /bin/setpriv --no-new-privs -- /sbin/tini -- /usr/local/lib/lds/starten.sh
fi
[[ $$ == 1 && $EUID == 0 && $# == 0 ]] || {
  echo "Gebruik de standaardstart van dit image, zonder host-PID of extra argumenten." >&2
  exit 78
}
extra=()
huidig=$(awk '/^CapBnd:/ {print $2}' /proc/1/status)
[[ $huidig =~ ^[[:xdigit:]]{16}$ ]] || exit 78
if (( (16#$huidig & 0x200000) != 0 )); then
  echo "Installatie met systeembeheerrechten geweigerd." >&2
  exit 78
fi
if (( (16#$huidig & 0xeb) != 0xeb )); then
  echo "Ontbrekende initrechten voor de beheerlaag." >&2
  exit 78
fi
if (( 16#$huidig != 0xeb )); then
  # Alleen deze bevoegdheden zijn nodig voor de gegevensmappen, identiteitswissel en afsluiting.
  extra+=("--bounding-set=-all,+chown,+dac_override,+fowner,+kill,+setgid,+setuid")
fi
exec /bin/setpriv --no-new-privs --clear-groups --inh-caps=-all --ambient-caps=-all "${extra[@]}" \
  /sbin/tini -- /usr/local/lib/lds/starten.sh
