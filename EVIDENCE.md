# Bewijs van uitvoering

## Wat de meting betekent

De [acceptatiematrix](REQUIREMENTS.md) beschrijft het oordeel per criterium. De uitvoer van `bash studio.sh testen --alles` beschrijft de daadwerkelijk uitgevoerde opdrachten. Deze twee zaken blijven afzonderlijk zichtbaar. Een positieve test van geweigerde toegang betekent dat de weigering werkte. Een gesimuleerde login bevestigt geen echte accounttoegang.

De proeven gebruiken nieuwe lokale databases, eigen processen, fictieve projecten en tijdelijke accounts. Het rapport vermeldt welke testprogramma's zijn gebruikt en geeft de tijdstippen in UTC. Een gebruikersrol tijdens een proef is geen externe handtekening van een persoon. Controleer bij de interpretatie de [versies](COMPATIBILITY.md), de [testinstructies](TESTEN.md) en de [grenzen](KNOWN_LIMITATIONS.md).

## Van opdracht naar vastlegging

1. `scripts/controle.py` leest Git-commit en werkboom. De volledige meting weigert een gewijzigde bron. Elke stap heeft één opdracht, een tijdslimiet en een eigen logbestand. De volgorde wordt vooraf vastgelegd. Bij een fout stopt de reeks en blijft de tussenstand leesbaar.
2. De meetmap onder `$KETEN/logs/ci` bevat `meting.json`, tekstlogboeken en de beschikbare JUnit-XML. Begin, einde, commando, exitcode, laatste niet-lege uitvoerregel en SHA-256 horen bij dezelfde uitvoering. Een laatste opruimregel zegt op zichzelf niets over de testuitkomst. Controleer ook de exitcode en de deelcontroles.
3. De functienummers zijn gekoppeld aan concrete controles in de testcode. Een nummer verschijnt pas nadat de betreffende beweringen zijn getoetst. Het aantal handelingen is niet gelijk aan het aantal afzonderlijke browsertests. Eén gebruikersroute kan verscheidene controles bevatten.
4. De browser controleert relevante JSON-berichten tegen [de openbare contracten](packages/contracts/openapi.json). Binaire inhoud, een open gebeurtenissenstroom en afgebroken navigaties kunnen niet altijd in dezelfde controle worden gelezen. Afzonderlijke download- en gebeurtenistests vullen dit aan. Niet gevalideerde lichamen blijven apart herkenbaar. De contractmeting bewaart alleen routepatronen, statuscodes en aantallen.
5. Bij uitlevering zijn de bron, de resultaten per functie, de API-telling, de bewijsstukken en de softwarelijsten aan dezelfde bronversie gekoppeld. Ruwe sessiegegevens, identiteiten, codes, browserprofielen en databasekopieën blijven buiten de overdracht. Bij een geschoonde logweergave gelden de oorspronkelijke hash en de distributiehash voor verschillende bestanden.

Bij een hervatting controleert de meetopdracht eerst de eerder vastgelegde bestanden en de uitvoervolgorde. Het manifest vermeldt in `onderbrekingen` waar de volledige reeks is hervat. Een afgebroken stap wordt opnieuw uitgevoerd. De gedeeltelijke uitvoer komt niet in de bewijsset. Een meetreeks met een vastgelegde foutcode kan niet worden hervat.

## Zelf narekenen

Controleer eerst de externe controlesommen vanuit de map met de opleverbestanden.

```bash
sha256sum --check SHA256SUMS
git clone Leon-Development-Studio-0.1.0.bundle controle-bron
git -C controle-bron bundle verify ../Leon-Development-Studio-0.1.0.bundle
git -C controle-bron fsck --full
git -C controle-bron rev-parse HEAD
```

Vergelijk de laatste regel met de commit in het bewijsmanifest. Pak de ZIP uit in een lege map en controleer ook daarin `sha256sum --check SHA256SUMS`. De bijgeleverde softwarelijsten hebben hun eigen hashes. Vergelijk bij een nieuw gegenereerd testbewijs de gemeten eigenschappen. Tijdstippen, tijdelijke installatiecertificaten, sleutels, objectnamen en sommige digests veranderen tussen tests.

## niet_gecontroleerd

De lokale meetketen is geen onafhankelijke certificering. Het rapport bevat geen algemene beschikbaarheidsgarantie, verklaring over aangeleverde accounts of meting op een echt doelapparaat. Een ontbrekend extern bewijs blijft in de matrix zichtbaar, ook wanneer alle lokale commando's zonder fout zijn afgesloten.

## Een uitgave samenstellen

Gebruik in de volledige kloon een schone tak `main` met het definitieve, unieke versienummer van de broncommit. De bewaarde takken `feasibility` en `ontwikkeling` blijven in de bundel. Voer de [voorbereiding](TESTEN.md) en `bash studio.sh testen --alles` uit. Vervang `MEETMAP` door de mapnaam die die opdracht afdrukt.

```bash
source scripts/omgeving.sh
python3 scripts/uitgifte.py "$KETEN/logs/ci/MEETMAP"
```

De controle weigert een andere bronversie, gewijzigde bewijsbestanden, ontbrekende stappen, andere programma’s en een onvolledige API- of functietelling. Het script controleert de image-inhoud, maakt een nieuwe kloon, vergelijkt de bestanden met de bron in de ZIP en oefent zowel de browserstart als de weergave van het rapport. De map `dist/MEETMAP` wordt pas aan het einde geschreven. De ZIP bevat een interne controlesomlijst. De aparte lijst heeft ook betrekking op de ZIP zelf en de Git-bundel.

Voor de schermopname controleert de uitgave het videobestand, de ondertitels en de overeenkomst tussen broncommit van het voorbeeld, het gedownloade webpakket en de browserproef. Bij de formulierproef moeten de aanvraag, het nagebootste lokale registeradres en de werkelijke inhoud van het bijbehorende containerimage naar dezelfde versie verwijzen.

Bij de algemene Go-opdracht zijn twee proeven alleen in hun afzonderlijke omgeving uitvoerbaar. `invoer` moet de proef met de private bron succesvol uitvoeren. `koppelingen` moet het leesresultaat en de intrekking voor Multica in de netwerkloze container verifiëren. Andere overgeslagen Go-proeven verhinderen vrijgave.

## Installatiemeting en aanvullende praktijkproef

`bewijs/truenas/controle.json` bevat bij de aanvullende installatietest de vier versies, controlesommen van de bestanden, het project en de registratie van de opname. Gebeurtenissen staan in `handelingen.jsonl`. De eerste platformhandelingen horen bij de eenmalige inrichting van lege schijven. De volgende handelingen betreffen de appversies in dit pakket. Het tijdvak van de VM-proef staat daarom afzonderlijk in `van` en `tot`.

De controle vergelijkt de Studio-index met de commit en de registermeting, beide webappversies met het bijbehorende wizardprofiel en de drie downloads op vijf momenten. Na het verwijderen moet de app uit de lijst zijn verdwenen en de oude poort drie keer onbereikbaar zijn. Het afsluiten van de VM wordt via de interface vastgelegd. De [negatieve proef](tests/integratie/vmbewijs.py) gebruikt twaalf gewijzigde kopieën en controleert daarna opnieuw het origineel.

De afzonderlijke [praktijkproef](scripts/praktijk.py) gebruikt de reeds uitgegeven ZIP en bewaart de vingerafdruk daarvan in beide sessies. Controleer het eigen project via `Uitgiftebewijs.json`, de zip van het project en de daarin opgenomen `index.html`. De lijst met reparaties wordt als JSON-bestand ingelezen. De afzonderlijke webapp moet dezelfde bytes weer kunnen downloaden. Persoonlijke gegevens en productieaccounts zijn niet nodig.

Een overeenkomst tussen bestanden, gitversies en logboeken is een interne consistentiecontrole. De bewijslijst is geen externe ondertekening.
