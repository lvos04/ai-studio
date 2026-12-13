# Een projectsjabloon toevoegen

In Studio heeft **Nieuw project → Sjabloon** een catalogus met kleine webapps. De eerste Git-versie bevat de gekozen definitie in `sjabloon.json`. Wie een doel opstelt, kan de veldnamen en typen aanpassen. De werker en de voorvertoning gebruiken dezelfde opzet. Het plan, de controle, het projectrapport en de uitgave horen bij de gekozen velden.

## De catalogus uitbreiden

1. Voeg in `internal/contract/starters.json` een object toe. Houd eerdere versies intact zodat bestaande projecten hun oorspronkelijke betekenis houden. De catalogus bevat hoogstens 32 objecten.
2. Kies een unieke `id` zoals `aanmeldingen-v1`. Gebruik kleine letters, cijfers en streepjes, begin met een letter en laat het achtervoegsel bij het hoofdversienummer passen. Kies een korte `name`, een `version` zoals `1.0` en één regel `goal` van maximaal 240 bytes.
3. Behoud `license` met waarde `NOASSERTION`. Dit veld geeft geen toestemming voor verspreiding. Gebruik `linux-docker-amd64` voor `profile` en `register` voor `recipe`.
4. Vul `fields` met twee tot zes objecten. Kies per object een unieke `label` van hoogstens 32 tekens, beginnend met een letter of cijfer. Voor `kind` mag je `tekst`, `aantal`, `bedrag`, `datum` of `keuze` gebruiken. Het eerste veld is altijd tekst.
5. Voer vanuit de bronmap `go run ./cmd/schema` uit in de voorbereide bouwomgeving. Controleer de contractspecificatie en draai `bash studio.sh testen bouwen statisch schema go browserworker sjablonen toegang`. De lijstproeven doorlopen alle catalogusitems. Voor een extra variant van dit formulier hoef je de kerncode niet te wijzigen.

## Wat de webapp bewaart

De lijst blijft in het geopende tabblad. Maak een tekstkopie voordat je vernieuwt of afsluit. In het los geopende pakket kun je ook de hele lijst downloaden als JSON-bestand. Open later dezelfde formulierindeling, kies het bestand of plak de kopie. Bij het kiezen van een bestand worden de inhoud en de velden lokaal gecontroleerd. De lijst wijzigt pas na **Regels inlezen**. Controleer de toegevoegde regels. Een ongeldige regel blokkeert de hele import. De tekstkopie kan persoonsgegevens bevatten. Behandel haar als een eigen bestand en deel haar alleen met de bedoelde ontvanger.

De catalogus bevat uitsluitend gegevens. Het vaste sjabloon `register.html` verwerkt invoer lokaal en voert geen meegeleverde programma's uit. Een nieuw recept dat andere rechten, netwerktoegang of opslag vereist, vraagt een afzonderlijke beoordeling en eigen tests.
