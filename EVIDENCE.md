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
