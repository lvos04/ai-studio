# Leon Development Studio

**Lokale proefversie 0.1.0 voor Linux x86-64** · Gebruik uitsluitend testgegevens.

## Eerst kijken

Open [het interactieve rapport](RAPPORT.html) zonder internet. Onder **Schermbeelden** kun je de rondleiding met Nederlandse ondertitels afspelen. Onder **Functies** staan de controles op de bediening. Zoek in de eisen naar een nummer uit het bouwplan om het bewijs en de grenzen te vinden.

Je kunt ook [de opname](Studio.webm) afspelen met [losse ondertitels](Studio.vtt), [de werkruimte](Werkruimte.png) bekijken of het [afdrukvoorbeeld van een project](Voorbeeldproject.pdf) openen. Voor een voorbeeld zonder installatie pak je [Buurtatelier.zip](Buurtatelier.zip) of [Buurtmarkt.zip](Buurtmarkt.zip) apart uit. Open `index.html` in een browser. Dit zijn afzonderlijke resultaten die met Studio zijn gemaakt.

## De bestanden controleren

Voer in deze map `sha256sum --check --strict SHA256SUMS` uit. Alle genoemde bestanden moeten aanwezig zijn. Stop bij iedere afwijking. De lijst controleert de inhoud ten opzichte van de ontvangen lijst. Bewaar ook het [uitgiftemanifest](UITGAVE.json) met de broncommit en hashes.

## Studio gebruiken

Pak [de ZIP](Leon-Development-Studio-0.1.0.zip) uit in een nieuwe lege map. Het [imagearchief](Leon-Development-Studio-0.1.0-images.tar.gz) bevat de afzonderlijke containers. De gewone werkplaats kan ook zonder dat archief starten. Open `BEGIN_HIER.md` in de uitgepakte map voor de vereisten. Je hebt onder meer de PostgreSQL 16-serverprogramma’s en Git nodig. Start vanuit de uitgepakte map als gewone gebruiker.

| Gewenste proef | Eerste start |
|---|---|
| Zonder internet, werkplaats bewaren | `bash Probeer.sh --bewaren` |
| Met automatische browsercontroles zoals in de opname | `bash Probeer.sh --bewaren --browser` |
| Tijdelijk, met een nieuwe lege werkplaats | `bash Probeer.sh` |

Alleen de browseroptie haalt bij de eerste start twee vastgezette onderdelen op. Voor een offline proef met browser kun je deze bestanden vooraf naast het imagearchief zetten. Zie `BEGIN_HIER.md`. De browseroptie vereist ook Node, Bubblewrap en browserbibliotheken. Gebruik de HTTPS-link uit de terminal en controleer de vingerafdruk. Meld aan als `beheer` met het wachtwoord uit het aangegeven privébestand. Kies **Nieuw project** en maak een runner. De oefening staat in `bron/README.md` in de ZIP.

Sluit af met Ctrl+C. Bij `--bewaren` kun je dezelfde map opnieuw openen met `bash Probeer.sh --bewaren` en de eerder gekozen browseroptie. De verborgen map `.proef` bevat je privégegevens. Deel die map nooit. Bij een tijdelijke proef verdwijnen de projecten na afsluiting.

## De bron openen

De [Git-bundel](Leon-Development-Studio-0.1.0.bundle) bevat de volledige lokale geschiedenis. Kies voor de kloon een nog niet bestaande doelmap.

```bash
git clone Leon-Development-Studio-0.1.0.bundle leon-studio
git -C leon-studio bundle verify ../Leon-Development-Studio-0.1.0.bundle
git -C leon-studio fsck --full
git -C leon-studio rev-parse HEAD
```

Vergelijk de laatste regel met `commit` in het uitgiftemanifest. De primaire tak is `main`. Zie in de bron `TESTEN.md` voor de lokale meetreeks en `INSTALL_TRUENAS.md` voor de afzonderlijke wizardproef.

## Bereik

De uitgave bouwt afgebakende webapps. De overige doelplatformen hebben hun eigen voorbeelden en beperkingen. De vaste proef gebruikt de officiële wizard met gesimuleerde middleware. Staat er ook `bewijs/truenas/controle.json` in de ZIP, dan bevat het rapport de aanvullende installatie in een draaiende TrueNAS-VM. De eigen NAS, persoonlijke provideraccounts en fysieke hardware vallen buiten de proef. Bekijk de [versiecontrole](MELDINGEN.md) en `bron/KNOWN_LIMITATIONS.md` in de ZIP vóór gebruik. De proef is niet vrijgegeven voor productie.
