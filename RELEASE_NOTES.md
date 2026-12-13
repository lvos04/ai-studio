# Uitgavenotities 0.1.0

**Experimentele lokale uitgave voor Linux x86-64**

De Git-bundel bevat de geschiedenis vanaf de eerste haalbaarheidsproef. In de ZIP staan de bron, instructies, lokale Linux-programma’s, bewijs per functie en een softwarelijst. De aparte containerexport is voor een afgeschermde lokale testomgeving. De [acceptatiematrix](REQUIREMENTS.md) en [bekende beperkingen](KNOWN_LIMITATIONS.md) bepalen het bereik. Er is geen publieke registerpublicatie of productieautorisatie.

## Merkbaar bij het uitproberen

* Als de eerste aanvraag van het logboek uitvalt, probeert Studio opnieuw verbinding te maken. F226 controleert oude én nieuwe gebeurtenissen zonder herladen. F227 toetst de melding bij een onderbreking en de terugkeer naar de aanmelding als de sessie is verlopen.
* In een los geopende lijst maakt **Download JSON** een draagbare kopie. Kies een bestand van maximaal 512 KiB met dezelfde velden en bevestig het inlezen. De app controleert alle regels voordat hij iets toevoegt. Bestaande regels blijven staan. Ook in de preview kun je een kopie inlezen.
* Een aanvullende installatieproef doorloopt de gewone webinterface van een tijdelijke TrueNAS-machine met Studio en twee versies van een gegenereerde webapp. De afzonderlijke praktijkproef maakt en heropent Reparatiecafé De Brug.

## Veranderingen per fase

| Fase | In deze uitgave | Belangrijkste regressiecontrole |
|---|---|---|
| 0 | Formulierproef met de officiële interface, afgescheiden TLS-register, eigen Forgejo, native testworkflow en afgeschermde rollen | Formulierrechten, aanvraag en effectieve containerrechten |
| 1 | Eerste activering, TLS, toegangsrollen, lokaal Git, broninvoer, gesprek en bestandsbewerking | Webaanmelding, twee gebruikers, twee tabbladen, gelijktijdige bronwijziging |
| 2 | Wissel van worker 0.1.0 naar 0.1.1, projectrunners, reproduceerbaar webpakket en optionele Linux-container | Download en koppeling vanuit de browser, aparte VM en controle van de werkende download |
| 3 | `/doel` en `/goal`, taakbord, voorstel en planhash, advies, beperkt tekstontwerp, herroeping en herstel | Aparte rollen, ongeldige invoer, uitval tijdens een schrijfactie en verlies van de Git-dienst |
| 4 | Windows-proefprogramma, Android-voorbeelden, virtueel opstartdoel en afzonderlijk installatielab | PE-controle, MSI-installatie met Wine, browserbediening, emulatorupdate en virtuele terugval |
| 5 | Eisenrapport, beoordeling, vrijgave, integriteitsbewijs, optionele handtekening, proefplaatsing en terugzetten | Gewijzigde gegevens en verlopen of gebruikte besluiten geweigerd. Koude kopie en migratie getoetst |
| 6 | Afzonderlijke programma- en platformprofielen, verbruiksmeting en mogelijkheden per omgeving | Afgeschermde CLI-meting en browsercontrole van de ingelezen resultaten |

De beheercontainer gebruikt een vaste Alpine-basis en een eigen PostgreSQL-bouw met een kleinere selectie bibliotheken. De databasegebruiker behoudt zijn numerieke identiteit. De pakketcontrole vergelijkt de uitvoer van de scanner met de distributielijsten. De [eenmalige proefrunner](release/runner/README.md) gebruikt bijgewerkte afhankelijkheden. De uitgave vermeldt de bekende versiemeldingen per pakket en de nog te beoordelen risico’s.

**Nieuw project → Sjabloon** biedt een uitleenlijst, voorraadlijst en bijdragenoverzicht. Het recept **Formulier en lijst** gebruikt twee tot zes instelbare velden. Het plan, de taakversie, het afdrukbare rapport en de goedkeuring horen bij dezelfde indeling. Het webpakket gebruikt voor ingevoerde regels een afzonderlijke tekstkopie. De keuzeschermen en de app zijn lokaal te bedienen.

De eigenaar kan een projectvraag aan een van de gekoppelde lokale programma’s sturen. Vervolgcontext, stoprecht, leesruimte en het downloaden van bewijzen zijn op desktop en mobiel onderzocht.

De schermopname in het rapport toont de opdracht, de voortgang van de taken, de automatische browserproef op twee breedten en de goedkeuring. De ondertiteling staat ook apart bij de opname. De belastingstabel beschrijft vier lokale rondes met gelijktijdige videoverwerking. De onderliggende metingen blijven per ronde beschikbaar.

## Uitpakken en proberen

Controleer eerst de externe controlesommen. Pak de ZIP alleen in een nieuwe map uit. Controleer binnen die map het tweede controlesombestand. Gebruik `bash Probeer.sh` voor een tijdelijke lokale installatie. De ZIP bevat naast de zes eigen Linux-programma’s ook [Forgejo 15.0.13+lds.1](release/forgejo/README.md). De gewone eerste start werkt zonder download, lokale Docker-installatie of afzonderlijk imagearchief. Git, PostgreSQL 16-servergereedschap, Python, GNU coreutils, Bash, util-linux en een geldig CA-pakket moeten al beschikbaar zijn. Om vanaf bron te bouwen volg je [README.md](README.md).

De optie `--archief` gebruikt het bijgeleverde imagearchief na verificatie met `UITGAVE.json`. Alleen het vastgelegde Forgejo-programma wordt overgenomen. Het script pakt geen bestandspaden uit de imagelagen uit. Een fout breekt de start af, ook als er een internetverbinding is. De offlineproeven F198–F199 en F222–F225 gebruiken alleen de lokale netwerkinterface. Chromium bedient Studio vanuit de uitgepakte ZIP, met en zonder imagearchief. De combinatie van `--archief`, `--browser` en `--bewaren` is beproefd in een tijdelijke Linux-VM. Na uitschakelen en herstarten controleert Playwright opnieuw de uitgave, bouwt een volgende versie en bedient de voorvertoning. De meetreeks bewaart alleen de vingerafdrukken van beide kernelstarts en de downloadgegevens van het proefproject.

Na intrekking of na 24 uur kan de beheerder elke vaste worker vanuit de bewaarde werkplaats vervangen. De vervanging kan geen oude runners of sessies herstellen. De vijfde browsersessie controleert een nieuwe bouw naast de ongewijzigde eerdere uitgave.

Met Ctrl+C sluit de tijdelijke proef af en vervallen de labgegevens. Bewaar gewenste downloads vooraf. Met `bash Probeer.sh --bewaren` vanaf de eerste start blijft een aparte lokale werkplaats behouden. Gebruik op iedere volgende dag dezelfde opdracht op dezelfde plek. Containerproeven bewaren de data in een eigen volume. Zie de [installatiehandleiding](INSTALL_TRUENAS.md) en [herstelprocedure](BACKUP_RESTORE.md).

De uitgepakte werkplaats ondersteunt een optionele Playwright-worker met `--browser`. De browser wordt apart op de eigen testmachine voorbereid. Kies het profiel bij de eerste start. Zie [gebruik, offline bestanden en vereisten](RUNNERS.md#een-controleworker-met-browserprofiel).

## Containerexport

In het uitgiftemanifest staan de precieze tags, digests en de broncommit van de drie lokale images. Controleer dat de betreffende tags in het eigen geïsoleerde lab vrij zijn. Een bestaande tag kan anders naar een ander image gaan wijzen. Uitpakken en inspecteren vergt geen toegang tot een externe registry.

```bash
sha256sum --check SHA256SUMS
docker image load --input Leon-Development-Studio-0.1.0-images.tar.gz
```

Gebruik de tag van de beheerlaag uit het manifest voor `LDS_IMAGE`. Controleer de image-identiteiten en het bronlabel voordat je verdergaat.

```bash
for tag in "$LDS_IMAGE" "$LDS_IMAGE-worker" "$LDS_IMAGE-proef"; do
  docker image inspect "$tag" --format '{{.Id}} {{index .Config.Labels "org.opencontainers.image.revision"}}'
done
```

Om zelf een lokale export te maken na `bash studio.sh image` gebruik je in de Git-kloon een nieuwe bestandsnaam in de eigen ketenmap.

```bash
source scripts/omgeving.sh
set -o pipefail -C
flock "$LDS_STACK_LOCK" docker image save "$LDS_IMAGE" "$LDS_IMAGE-worker" "$LDS_IMAGE-proef" \
  | gzip -n -2 > "$KETEN/eigen-images.tar.gz"
sha256sum "$KETEN/eigen-images.tar.gz"
```

Een lokaal geladen image op een andere machine maakt het nog niet bereikbaar voor een wizard. Die route vereist een eigen bereikbaar testregister met de juiste digest. Alleen het beheerimage hoort in de wizard. Geef geen enkele container toegang tot de beheersocket of bestaande hostbestanden.

## Twee webappversies terugvinden

In de uitgepakte ZIP bevat `bewijs/stukken/webimage` de bestanden `webapp.tar` en `nieuw-webapp.tar` van hetzelfde proefproject, beide met de bijbehorende installatiekaart, softwarelijst, het wizardprofiel en het uitgiftebewijs. De eerste versie is een teller, de tweede een informatiepagina. Zie `bewijs/stukken/appwizard` voor de aanvragen, sjablooncontrole en registerproef. In `bewijs/stukken/webdienst` staat het gemeten verloop van de wissel en de terugkeer. De afzonderlijke voorbeelden maken geen deel uit van de drie beheerimages.

Bij de aanvullende [installatieproef](tests/integratie/truenas/README.md) staan het meetbewijs en de schermopname in `bewijs/truenas`. Deze proef plaatst Studio en de webapp via de gewone Custom App-wizard in een afgeschermde TrueNAS-VM. De browser vergelijkt bovendien de downloads na een wissel naar de nieuwe versie, terugkeer, opnieuw wisselen en herstart.

## Migreren

De vrijgave opent de gekozen uitgave bovenaan de lijst. Een link naar een ontbrekende uitgave toont een aparte melding. Hiermee is een probleem verholpen waarbij een eerder pakket van een ander project kort bovenaan kon staan.

De lokale herstelproef zet een kopie ook in een nieuwe Linux-VM terug. Een afzonderlijke gast moet de ongeldige invoer afwijzen. De netwerkproef controleert met twee eigen testdiensten of de omgeving van een worker afgesloten is van het gesimuleerde beheernet en LAN.

Gebruik alleen een vooraf geteste koude kopie voor terugkeer. De oudere proefversie heeft drie migraties. De nieuwere versie voegt verbruik, gesprekken en programmakoppelingen toe. De oudere programmatuur hoort te stoppen tegen het nieuwere schema. Zet de oorspronkelijke koude kopie op een afzonderlijk leeg volume terug voordat je met de eerdere versie verdergaat. Testproeven met een gegevensvolume zijn geen toestemming om een bestaande installatie te wijzigen.
