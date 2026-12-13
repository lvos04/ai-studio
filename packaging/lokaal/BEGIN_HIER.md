# Leon Development Studio

**Lokale proefversie 0.1.0 voor Linux x86-64**

## Probeer Studio

Gebruik een eigen Linux-testomgeving en een gewone gebruiker. Benodigd zijn Python 3.12 of hoger, PostgreSQL 16-servergereedschap, Git, Bash, GNU coreutils, util-linux en een pakket met CA-certificaten. De ZIP bevat de [eigen bouw van Forgejo](bron/release/forgejo/README.md). De gewone start werkt zonder Docker, imagearchief of internet.

1. Controleer de externe controlesommen van de uitgave. Pak de hele ZIP uit in een lege map.
2. Open een terminal in de uitgepakte map en voer `bash Probeer.sh` uit. Om ook de Git-dienst uit het gecontroleerde imagearchief te gebruiken kies je `bash Probeer.sh --archief ../Leon-Development-Studio-0.1.0-images.tar.gz` als het bijbehorende archief één map hoger staat. Pas het pad zo nodig aan.
3. Open de getoonde HTTPS-link. Vergelijk de SHA-256 van het certificaat met de vingerafdruk in de terminal. Meld aan als `beheer` met het wachtwoord uit het afgeschermde bestand dat de terminal aanwijst.
4. Maak een project en een runner. Volg de [korte oefening](bron/README.md#van-opdracht-tot-download). Gebruik alleen verzonnen testgegevens.
5. Download je resultaat vóór je afsluit. **Ctrl+C verwijdert de tijdelijke projecten, databases en accounts.**

Voor een aanpasbare app kies je **Nieuw project → Sjabloon → Bijdragen**. Bekijk in de [oefening voor een eigen formulier](bron/README.md#een-eigen-formulier-maken) hoe je de invoervelden wijzigt. De los meegeleverde `Buurtatelier.zip` bevat de met Studio gemaakte app. Pak die apart uit en open `index.html` in een browser. Gebruik in de app **Kopie maken** en bewaar de tekst voordat je het venster vernieuwt of sluit.

### Bewaren tussen twee sessies

Wil je de volgende keer je proefproject terugzien? Kies dan **vanaf het begin** `bash Probeer.sh --bewaren`. Je kunt `--bewaren` ook toevoegen aan de opdracht met `--archief`. Sluit af met Ctrl+C en wacht tot de werkplaats is bewaard. Herhaal voor elke sessie dezelfde opdracht in dezelfde map. De gewone start houdt zijn tijdelijke, lege lab.

De map `.proef/werkplaats` bevat het wachtwoord, de sleutels en de projectgegevens. Houd die privé. Een eerder ingetrokken koppeling blijft ingetrokken. Zie [gebruik en herstelgrenzen](bron/README.md#een-lokaal-testproject-bewaren) voor een bezette poort, ontbrekende sleutel of gewijzigde locatie.

Elke worker krijgt bij koppeling 24 uur toegang. Vervang een verlopen vaste koppeling onder **Runners → Lokale worker vervangen**. Typ de oude naam. Maak na vervanging van de bouwwerker ook een nieuwe projectrunner. Lees de [uitleg per rol](bron/RUNNERS.md#de-vaste-werkplaats-na-24-uur).

### Zelf de app laten testen zoals in de opname

Gebruik voor een **nieuwe** werkplaats `bash Probeer.sh --browser --bewaren`. Vereist Node en Bubblewrap in `/usr/bin`, gebruikersnaamruimten en de Linux-bibliotheken van de browser. De eerste start haalt twee gecontroleerde testonderdelen op van de openbare downloadlocaties. [Zonder internet starten](bron/RUNNERS.md#een-controleworker-met-browserprofiel) vereist de twee bestanden naast het imagearchief.

Controleer bij **Runners → Controle 01** of *Browserproef met Playwright* zichtbaar is. Vink voor een nieuw webproject onder **Grenzen en eisen** de optie **Automatische browserproef vereisen** aan. In het bewijs kun je de desktop- en telefoonweergave openen en vergelijken. Herhaal `--browser --bewaren` bij de volgende start. De drie normale rollen blijven ook zonder browseroptie beschikbaar.

Het script vervangt geen bestaande Studio-installatie. De hulpprogramma’s en de downloadcache van de proef staan hier in de map `.proef`. Voor een afzonderlijke container met herbruikbare opslag is er een [installatiehandleiding](bron/INSTALL_TRUENAS.md).

## Bekijk wat werkt

* [Rapport met filters en beeldmateriaal](RAPPORT.html) opent lokaal in een browser. Het bestand kan zonder internet worden gelezen.
* [Schermopname](bewijs/stukken/rondleiding/Studio.webm) volgt een testproject van de eerste opdracht tot de download. In het rapport staan de Nederlandse ondertitels. Het [voorbeeldpakket](bewijs/stukken/rondleiding/webpakket.zip) is de werkelijk gedownloade versie.
* [Tekstrapport](RAPPORT.md) bevat de meetopdrachten, uitkomsten en open controles.
* [Alle getoetste functies](bewijs/FUNCTIES.md) en [API-telling](bewijs/API.csv) laten zien wat werkelijk is aangeroepen.
* [Bekende versiemeldingen](bewijs/stukken/meldingen/MELDINGEN.md) laat zien welke onderdelen verdere controle vereisen vóór een bredere inzet.
* [Eisen en beperkingen](bron/REQUIREMENTS.md) en [uitgavenotities](bron/RELEASE_NOTES.md) geven het bereik van deze proef aan.

Gebruik voor het opnieuw bouwen en testen de meegeleverde Git-bundel. De map `bron` is een export zonder Git-geschiedenis. De map `linux` bevat de bij deze uitgave gebouwde programma’s. Alle resultaten hebben betrekking op de commit in `BRONCOMMIT`.
