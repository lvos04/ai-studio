# Studio in een lege TrueNAS-VM

Deze aanvullende proef installeert Studio en een door Studio gemaakte webapp. De bediening loopt via de normale webinterface van een tijdelijke TrueNAS-installatie. De virtuele schijven, gebruikers, sleutels en gegevens zijn uitsluitend voor deze lokale proef. Gebruik hier geen bestaande installatie, persoonlijke gegevens, echte accounts, fysieke schijven of hardwarekoppelingen.

## Wat de proef onderscheidt

* De vaste opdracht `wizard` stopt bij de afgevangen formulieraanvraag. De afzonderlijke VM voert die aanvraag via de middleware uit. De VM haalt de images zelf op, maakt een beheerd ixVolume en publiceert de poort uitsluitend in het afgesloten netwerk.
* QEMU draait met KVM, twee virtuele CPU’s en 8192 MiB. De host moet voldoende geheugen en vrije ruimte voor de proef hebben. Het startprogramma weigert bij minder dan 10600 MiB beschikbaar geheugen. De VM heeft een eigen 32 GiB systeemschijf, twee 48 GiB gegevensschijven en geen bestaande opslag.
* Alleen de afgescheiden lus is bereikbaar in de netwerknaamruimte. Het register bevat vier eigen OCI-indexen. De labdienst serveert uitsluitend de vastgelegde publieke catalogus via een lokale Git-kopie. Alle proefnamen en certificaten zijn tijdelijk. Een onbekende bestemming moet worden geweigerd. De browser en de virtuele gast hebben hier geen toegang tot externe systemen.
* De browser gebruikt **Apps → Discover Apps → Custom App**, **Edit**, **Restart App**, de portal en de console in de geïnstalleerde app. Het formulier voor Studio en dat voor de statische webapp hebben verschillende poorten en rechten. Er is geen host-SSH, aangepaste YAML of beheersocket nodig.
* Drie rollen starten in aparte omgevingen. Alleen het door Studio geleverde workerprogramma en het gecontroleerde koppelbestand mogen worden uitgevoerd. De workers kunnen uitsluitend met de eigen Studio praten. De tweede start hergebruikt de drie eigen identiteiten.
* Schemamigratie en herstel van een versleutelde kopie zijn afzonderlijke proeven. In deze VM wisselen twee versies die dezelfde opslag kunnen openen. Dit bewijst geen terugkeer over een incompatibele databasewijziging heen.

## Voorbereiding

Werk vanuit de projectmap met de voorbereidingen uit [TESTEN.md](../../../TESTEN.md), een eigen ketenmap en de gewone stackvergrendeling. Voer de proeven na elkaar uit. De scripts vereisen dezelfde gecontroleerde QEMU-, OVMF-, register-, Chromium- en Node-bestanden als de andere platformproeven. `ffmpeg` en `ffprobe` zijn nodig voor de film. De extra proef vraagt een eigen installatiemedium. Dat medium, de catalogus, testcertificaten en virtuele schijven zitten niet in de uitgave.

Lees vóór de installatie de [voorwaarden van TrueNAS](https://www.truenas.com/docs/scale/25.10/gettingstarted/useragreements/scaleeula/) en de [installatiehandleiding](https://www.truenas.com/docs/scale/25.10/gettingstarted/install/installingscale/). Gebruik alleen een wettig verkregen [installatiemedium van de uitgever](https://download.truenas.com/TrueNAS-SCALE-Goldeye/25.10.8/) met geldige ondertekening. De controle in `open.py` vergelijkt ook de SHA-256 van `TrueNAS-SCALE-25.10.8.iso` in `$KETEN/downloads`. Tijdens de proef is de ondertekening vooraf afzonderlijk gecontroleerd. De eigen sleutel van de testomgeving is niet de distributiesleutel.

Maak een nieuwe proefmap met drie lege bestanden. Alleen een afwezige labmap wordt geaccepteerd.

```bash
source scripts/omgeving.sh
proef=tests/integratie/truenas
export LDS_CHROMIUM="$KETEN/cache/browsers/chromium_headless_shell-1259/chrome-headless-shell-linux64/chrome-headless-shell"
python3 "$proef/open.py" voorbereiden
```

Maak op de bouwmachine één openbare, alleen-lezen cataloguskopie voor het testnet. Publiceer de eigen bron niet. De proefomgeving haalt het catalogussjabloon uitsluitend uit deze kopie.

```bash
catalogus="$KETEN/tmp/truenaslab/catalogus/apps"
vast=ca83c6a5a95b0825d1431d02cde121bfaedeb645
git init -q --bare --initial-branch master "$catalogus"
GIT_TERMINAL_PROMPT=0 GIT_CONFIG_NOSYSTEM=1 git -C "$catalogus" \
  -c credential.helper= -c fetch.fsckObjects=true -c pack.threads=1 \
  fetch -q --no-tags --depth=1 https://github.com/truenas/apps "$vast:refs/heads/master"
test "$(git -C "$catalogus" rev-parse HEAD)" = "$vast"
git -C "$catalogus" fsck --strict
git -C "$catalogus" show HEAD:trains/stable/ix-app/app_versions.json | cmp - "$KETEN/tools/formulier/controle/apps.json"
```

De volgende stap veronderstelt uitdrukkelijke aanvaarding van de voorwaarden door de gebruiker. De installatie in het gebruikte lab is eenmalig via het seriële menu uitgevoerd. De zes menucontroles zijn ook tegen de opgenomen schermvolgorde getoetst. Het hulpprogramma weigert beschreven schijven. Het selecteert alleen de eerste lege labdisk, kiest inrichting in de webinterface en sluit na de bevestiging af.

```bash
flock "$LDS_STACK_LOCK" python3 "$proef/installeren.py" --voorwaarden-aanvaard
```

## Twee versies van Studio

Bereid de voorgaande versie van Studio in een eigen eerdere kloon voor met een andere lokale tag. Gebruik dezelfde worker en een compatibel gegevensschema. Stel `LDS_VORIGE_VERSIE` in op de volledige commit van die voorversie en `LDS_VORIG_IMAGE` op de lokale tag. Maak de hoofdmeting op de beoogde versie met `bash studio.sh testen --alles`. Het nieuwe image moet de gemeten broncommit vermelden. De opdrachten verwachten de ongewijzigde bestanden van de meetstappen `wizard`, `register`, `webimage` en `appwizard`. Een hergebruikte imagecache geldt niet als bewijs dat het register is benaderd.

```bash
export LDS_VORIGE_VERSIE
LDS_IMAGE="$LDS_VORIG_IMAGE" flock "$LDS_STACK_LOCK" python3 "$proef/voorraad.py" vorige
flock "$LDS_STACK_LOCK" python3 "$proef/voorraad.py" nieuw
flock "$LDS_STACK_LOCK" python3 "$proef/open.py" diensten
flock "$LDS_STACK_LOCK" python3 -u "$proef/rondgang.py" --nieuw-platform
nice -n 10 python3 "$proef/film.py"
```

De eerste opstart in een nieuwe VM stelt de eigenaar via de webinterface in en maakt de mirror aan. Alleen voor een al ingerichte lege proefmachine met hetzelfde platformbewijs vervalt `--nieuw-platform`. De proef in deze uitgave heeft de platforminrichting behouden en de appmeting met een lege registervoorraad en drie nieuwe projectkoppelingen uitgevoerd. De eerste vier schermbeelden horen bij de eenmalige platforminrichting. De volgende schermen en de opname horen bij de installatie en bediening van de apps.

## Wat wordt gecontroleerd

1. De portal van de geïnstalleerde voorversie moet hetzelfde certificaat hebben als de appconsole toont. De eenmalige activeringscode moet verdwijnen. Maak **Uitleen voor de wijk**, koppel drie projectgebonden workers, maak een runner en start een taak. Sluit de VM via de interface af terwijl de vijf stappen op beoordeling wachten.
2. Open na de herstart de ongewijzigde Git-beginversie en de bewaarde opdracht. Bedien de voorbeeldapp, keur de proefversie goed en download webpakket, softwarelijst en uitgiftebewijs. Controleer de procesgrenzen in de geïnstalleerde container.
3. Wissel naar de nieuwe Studio, keer terug en wissel opnieuw. Lees telkens via **Edit** dezelfde geverifieerde digest terug. Vergelijk sessie, TLS, bron, taakbranch, beschikbaarheid van de runner en de drie downloads.
4. Installeer de bijbehorende teller. Bedien op twee breedtes de teller, de volgende informatiepagina en weer de teller. Controleer de versie ook via de gezondheidscontrole. Verwijder de webapp en test dat de poort drie keer achter elkaar geen dienst meer levert.
5. Herstart Studio, vergelijk opnieuw de drie bestanden en de effectieve procesrechten. Verwijder Studio inclusief het eigen volume. De gefilmde nieuwe installatie moet om activatie vragen en een nieuw certificaat hebben. Verwijder die installatie ook en sluit via de webinterface af.

## Bewijs en opruimen

Zet `meting` op de volledige meetmap onder `$KETEN/logs/ci`. Bij een afwijkende commit, bestandsinhoud, fasevolgorde, procesmachtiging of onvolledige schermreeks stopt de koppeling. Iedere negatieve proef gebruikt een eigen kopie. De oorspronkelijke set wordt ervoor en erna opnieuw gecontroleerd.

```bash
python3 scripts/vmproef.py "$meting"
PYTHONPATH="$PWD/scripts" python3 tests/integratie/vmbewijs.py "$meting"
python3 scripts/uitgifte.py "$meting" --vmproef
```

Alleen de geselecteerde, afgeschermde bestanden in `bewijs/truenas` zijn voor overdracht. Deel geen ruwe console, browserprofielen, virtuele schijven, sleutels of privémap. Controleer dat de eigen gast, workers en beide tijdelijke proefdiensten zijn afgesloten. Verwijder na de uitgifte alleen de eigen labmap inclusief de tijdelijke sleutels en schijfbestanden. De proef vereist geen verwijdering van gedeelde images, volumes of caches.
