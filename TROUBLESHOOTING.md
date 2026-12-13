# Problemen oplossen

Start bij **Instellingen**, het **Logboek** en het detail van de betrokken taak. Noteer versie, tijd, taak, fase en eventuele foutcategorie. Laat gevoelige gegevens buiten een melding. Bij een afwijkende identiteit of onbekende vrijgave geldt direct de [noodprocedure](SECURITY.md).

## Start en toegang

| Waarneming | Onderzoek en herstel |
|---|---|
| De eerste lokale start stopt vóór de webdienst | Gebruik een gewone gebruiker. Controleer `node --version`, `npm --version`, `python3 --version`, `git --version`, `pg_config --bindir` en de toegangsrechten van de ketenmap. Draai `bash studio.sh voorbereiden` opnieuw na herstel van de oorzaak. |
| Een openbaar hulpmiddel heeft een afwijkende hash | Stop de voorbereiding. Controleer bron en versie. Verander de pin niet om de fout te laten verdwijnen. Gebruik voor een nieuwe controle een aparte lege ketenmap. |
| Er verschijnt nog geen URL | Op de gedeelde machine kan een andere proef de stacklock bezet houden. Een gewone labstart meldt het begin na het verkrijgen van de lock. Stop geen processen van anderen. |
| Het image start niet of eindigt met 78 | Controleer de standaardstart, de CPU- en geheugengrenzen, `/data`, de eerste opslagruimte en de ingestelde URL. Een geforceerde gebruiker of ontbrekende initrechten blokkeert de start. Voeg geen beheerrechten toe. |
| Imagearchief geweigerd | Kies het ongewijzigde bestand `Leon-Development-Studio-0.1.0-images.tar.gz` uit dezelfde uitgave. Controleer de controlesommen, leesrechten en vrije schijfruimte voor een tijdelijke kopie. Er wordt bij een fout geen programma gedownload. |
| Vaste worker ingetrokken | Kies in een bewaarde proef als beheerder **Runners → Lokale worker vervangen**. Hervat eerst de planning na een noodstop. Na een verbindingsfout sluit je met Ctrl+C af en open je dezelfde werkplaats opnieuw. Controleer vóór een volgende poging welke nieuwe identiteit aanwezig is. |
| De optie `--browser` stopt vóór de start | Controleer de [vereisten voor de browserproef](RUNNERS.md#een-controleworker-met-browserprofiel). Leg bij gebruik van `--archief` ook de twee originele testarchieven ernaast. Controleer bij een gewijzigde kern de bron van de download. Behoud eerder opgeslagen proefgegevens en gebruik voor een nieuwe installatie een afzonderlijke map. |
| Werkplaats geweigerd | Herhaal `bash Probeer.sh --bewaren` vanuit dezelfde map, met dezelfde gebruiker en opties. Wacht bij een bezette poort. Een afwijkende sleutel of een onvolledige eerste start vereist een afzonderlijke uitpakmap. Bewaar de oorspronkelijke map privé en intact. |
| Portal onbereikbaar | Controleer DNS en poortkeuze in het formulier. In de container blijft de poort 8443. Controleer de ingestelde hostnaam en de rechten op certificaat en sleutel. Vergelijk bij twijfel `lds-studio vingerafdruk` langs een onafhankelijk kanaal. |
| Ongezonde container | De container controleert PostgreSQL, Forgejo en `/healthz`. Het HTTPS-pad alleen zegt vooral iets over de API en database. Controleer dus ook de Forgejo-status en de open synchronisaties. |
| Startcode is verlopen of ontbreekt | Na de eerste activering is dit normaal. Zonder bestaande eigenaar kan een herstart na de geldigheidsduur een nieuwe code geven. Een geactiveerde eigenaar gebruikt de normale aanmelding. |
| Tweede factor wordt geweigerd | Controleer klok en tijdsynchronisatie en gebruik een nieuwe tijdstap. Controleer of de oorspronkelijke afzonderlijke beheersleutel aanwezig is. Er is geen omzeiling via de beheer-API. |
| Lege pagina na een bronwijziging | Voer `bash studio.sh bouwen` uit. De webbestanden, de webserver voor projectimages en de workerdownload worden bij de bouw ingesloten. Herstart het lab daarna. |

## De Git-versie of taak verandert niet

* **Niet gesynchroniseerd.** Controleer de versie en bereikbaarheid van de eigen Git-dienst. Laat een nog openstaande actie herstellen. Gebruik bij de repository **Opnieuw controleren** als die optie beschikbaar is. Bij een afwijkende referentie moet eerst de inhoud worden vergeleken. Duw nooit een versie geforceerd door.
* **Een ander tabblad heeft opgeslagen.** Bewaar het eigen concept, kies **Versies vergelijken** en los de conflicten op. Met **Concept terughalen** kun je terug naar de invoer. Controleer de nieuw getoonde commit vóór het opslaan.
* **Geen runner beschikbaar.** Controleer de rol, projectkeuze en laatste heartbeat. Een eenmalige runner is na één taak verbruikt. Een volledige bouw plus hercontrole vraagt dan nog een runner. Beoordeel of er ook een maker en controleur zijn.
* **Koppeling werkt niet.** Vergelijk rol, uitnodigingsnummer, TLS-naam, vingerafdrukken en werkerversie. Elke uitnodiging heeft een eigen pakket. Controleer rechten 0700 voor de map en 0600 voor de identiteit. Trek een verloren uitnodiging in.
* **Tijdelijke limiet of onderbreking.** Lees de wachttijd en resterende pogingen. Een nieuwe toewijzing heeft een ander recht. Een laat antwoord op de vorige poging kan daarom worden geweigerd. Meld nooit een taak kunstmatig als voltooid.
* **Broncontrole wijst af.** Open het bewijs van de betrokken stap. Verbeter een kapotte verwijzing, dubbele element-ID of onveilige import bij de bron. Start daarna een opdracht tegen de gecorrigeerde versie.
* **Akkoord ontbreekt.** Kijk of er nog eisen door de afzonderlijke beoordelaar moeten worden getest. Een geweigerde eis blokkeert de kandidaat. Bij een gewijzigde bron of verlopen besluit zijn nieuwe controles nodig.
* **Het bestaande project toont geen actieve preview-scripts.** De geïmporteerde bron is ingeperkt. Alleen de bekende ingebouwde recepten krijgen de voor een interactieve proef benodigde scripts.
* **Het programmadoel is geblokkeerd.** Bekijk de toepasselijke beperking bij het platform en de [compatibiliteitsmatrix](COMPATIBILITY.md). Een downloadbaar voorbeeld levert nog geen algemene bouwwerker voor dat platform op.

## Capaciteit van de beheercontainer

De dienst leest elke vijf seconden de eigen cgroup v2 en de beschikbare ruimte van het volume. Zonder bruikbare metingen of met een te oude meting wachten nieuwe taken. Bij meer dan 90% CPU, minder dan 1 GiB vrije opslag, kritiek geheugen of een alarm volgt een stop op nieuwe toewijzingen. Bij langdurig meer dan 75% CPU, minder dan 4 GiB vrije ruimte of beperkte geheugenreserve wachten nieuwe builds en lokale tekstprogramma’s. Een terugkeer naar normaal vraagt een minuut stabiele ruimte en belasting.

Het optionele `LDS_HEALTH_FILE` bevat `schema` met waarde `lds.health/v1`, `measured_at` als actuele UTC-tijd in RFC 3339 en `health` met `ok` of `alarm`. De beheerder van het lab levert het bestand. Een signaal ouder dan 30 seconden of ongeldige invoer blokkeert de toewijzing. Een niet ingesteld bestand laat de externe gezondheid onbekend. Dit is geen meting van de hele host.

## Herstel

Controleer of de actieve software het databaseschema ondersteunt. Verander eerder toegepaste migraties niet. Houd bij een twijfelachtige kopie of ontbrekende verificatiesleutel de installatie gestopt. Volg [BACKUP_RESTORE.md](BACKUP_RESTORE.md) en gebruik een aparte lege bestemming. Een vorige release in de interne testomgeving selecteren is een andere handeling dan het terugzetten van Studio zelf.
