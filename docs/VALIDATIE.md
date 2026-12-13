# Lokale validatie voor MP-B-05

De proeven hieronder horen bij het werk aan de integratietak op basis van `ddec89a`. Dit is een aanvulling op [de acceptatiematrix](../REQUIREMENTS.md). De resultaten zijn tijdens de bouw gemeten met synthetische gegevens. Het is geen nieuwe meting van de hele historische uitgave. De beheerapp behoudt Go en React met TypeScript.

## De tien grenzen uit de audit

| ID | Oordeel | Lokale waarneming | Nog nodig voor het oorspronkelijke criterium |
|---|---|---|---|
| I-01 | DEELS | Opstart onder 568, wachten op schrijfrecht, herstart na herstel, controlewaarde gebonden aan certificaat. Een verkeerde en een hergebruikte startcode zijn geweigerd | Het [formulier](../CUSTOM_APP.md) in een afzonderlijk lab met de werkelijke NFSv4-overerving, portal en register |
| G-01 | DEELS | Privéproject en proefpakket in het browserlab. Tijdens een Git-storing blijft de bron bewaard. Na herstel volgt synchronisatie van de juiste versie en één kopie van de uitgave | Een PR valt buiten de opdracht |
| G-02 | DEELS | Twee aparte private bronnen en leesrechten. Het lokale Forgejo-lab weigert hergebruik na intrekking. De andere bronadapter is lokaal toetsbaar met een simulator | Extern account en externe bron |
| A-01 | BLOCKED | De diagnose verleent geen taakrecht. Lokale teksthulp zonder abonnement is beschikbaar via een configureerbare server | Native accountaanmelding |
| A-02 | BLOCKED | Negatieve rechtenproeven en gecontroleerd deelresultaat in de eigen taakgraaf | Delegatie en wijziging via een extern account |
| A-04 | DEELS | F52–54 en F72 laten zeven toewijzingen, zes taken en één hervatting zien. De nieuwe tekstproef stuurt alleen de gekozen vraag naar een simulator | Twee gelijktijdige abonnementen en de externe wijzigingsroute |
| B-03 | DEELS | Windows-programma gebouwd. Installatie, twee starts, hervatten en verwijderen onder Wine. F66–69 ook via de lokale webinterface | Native Windows |
| B-05 | DEELS | Docker met private opslag, ingebouwde controle, ordelijke stop, koude versleutelde kopie naar leeg volume, gelijk certificaat en opnieuw aanmelden | Installeren, wisselen, terugkeren en verwijderen in de TrueNAS-interface met dit image. Het oude volume blijft een afzonderlijk profiel |
| B-07 | BLOCKED | `TestVirtueelMenu` tekent elke keuze in geheugen en controleert afmetingen, focus en openen | Fysieke beeld- en geluidsketen, CEC, HDR, AV1 en stand-by |
| O-01 | DEELS | 16 projecten, 80 taken, alarm en hervatting. Statuslatentie p95 was 5,943 ms bij aanvang en 8,386 ms bij acht gelijktijdige ontwerpers | Langdurige meting en capaciteitsgrenzen op de beoogde infrastructuur |

## Uitgevoerde controles

De lokale keten gebruikt `source scripts/omgeving.sh` met twee Go-threads, een eigen tijdelijke map, lokale PostgreSQL 16 en de vastgezette programma's. Voor de Python-controles stonden de projectmap en de eigen installatie van `openapi-spec-validator==0.7.2` in `PYTHONPATH`. `$H` is de lokale bronmap van de Hub. Een streep betekent geen uitvoer. De slotregel is de laatste niet-lege regel.

| Opdracht | Exit | Slotregel |
|---|---:|---|
| `git pull --rebase origin main` | 0 | Already up to date. |
| `bash studio.sh voorbereiden` | 0 | Lokale programma’s gebouwd in de ketenmap. De download en de losse Linux-worker zijn identiek. |
| `npm run typecheck` | 0 | > tsc -p ui |
| `npm run build` | 0 | Webinterface gebundeld met lokale lettertypen en PDF-lezer |
| `go test ./...` | 0 | ? studio.local/lds/ui [no test files] |
| `go vet ./...` | 0 | — |
| `go run ./cmd/schema -controleer` | 0 | 4 contracten en 84 HTTP-bewerkingen gecontroleerd |
| `python3 -B tests/integratie/redactie.py` | 0 | OK |
| `python3 -B tests/integratie/contract.py --schema --openapi` | 0 | 84 HTTP-bewerkingen, twee objectschema’s en negen gereedschappen gecontroleerd |
| `python3 -B tests/integratie/platformcontract.py "$H"` | 0 | Contract 1.5, herkomst van Peil en lokale Gateway-keuze gecontroleerd |
| `shellcheck -f gcc packaging/truenas/*.sh tests/integratie/custom_app.sh scripts/omgeving.sh` | 0 | — |
| `git diff --check` | 0 | — |
| `gitleaks git --staged --redact --no-banner` | 0 | 6:05PM INF no leaks found |
| `gitleaks git --redact --no-banner` | 0 | 6:05PM INF no leaks found |

De protocolreeks telde negen tests. De Python-controle voor het platform kreeg een eigen bestandsnaam na een importfout door een gelijknamige standaardmodule. De eerste volledige Go-labronde legde een ontbrekende database in de herstartproef bloot. Daarna strandde de hulpbuild voor MCP op de externe Git-map van de worktree. De test gebruikt nu dezelfde bouwinstelling voor Git-metadata als de andere programma's. De imagebouw legt de Git-revisie apart vast. De twee ShellCheck-meldingen zijn verholpen met een expliciet afsluitpad en een anonieme lusteller. Er is geen scanuitzondering toegevoegd.

### Geïsoleerde proeven

Voor de stack- en browserproeven stond `flock "$LDS_STACK_LOCK"` vóór de opdracht, na de omgevingsvariabelen. De browserproeven gebruiken één worker. De laatste regel van `scripts/lab.py` komt na het opruimen van de twee databases en de Git-dienst.

| Opdracht | Exit | Slotregel |
|---|---:|---|
| `python3 scripts/lab.py go test -count=1 -race -p 2 ./internal/studio -run 'Test(PlatformLab\|Webrechten\|Hub\|Proxy\|DiagnoseGeeftGeenTaakrecht\|Delegatielimiet\|LokaleRedactie)'` | 0 | Testlab gestopt en opgeruimd |
| `python3 scripts/lab.py python3 scripts/demolab.py npm run test:e2e` | 0 | Testlab gestopt en opgeruimd |
| `LDS_TEST_IMPORT=1 python3 scripts/lab.py bash -ec 'python3 scripts/bronnenlab.py maak && go test -count=1 -p 2 ./internal/upstream && python3 scripts/bronnenlab.py intrekken tuinboek'` | 0 | Testlab gestopt en opgeruimd |
| `LDS_TEST_GITSTORING=1 LDS_SCENARIO=functies python3 scripts/lab.py python3 scripts/demolab.py --gekoppeld npm run test:e2e -- -g 'Herstelbediening bij uitgevallen Git-dienst'` | 0 | Testlab gestopt en opgeruimd |
| `LDS_SCENARIO=functies python3 scripts/lab.py python3 scripts/demolab.py --gekoppeld npm run test:e2e -- -g 'Koppelingen blijven\|Afgeschermde delegatie'` | 0 | Testlab gestopt en opgeruimd |
| `python3 scripts/lab.py python3 scripts/demolab.py --gekoppeld python3 tests/integratie/belasting.py` | 0 | Testlab gestopt en opgeruimd |
| `node tests/e2e/mediaproef.mjs` | 0 | F69 PASS Herstel in één sessie levert dezelfde inhoud. Beide processen via de interface gestopt |
| `python3 tests/integratie/vensters.py` | 0 | Installatie, twee starts, vier mediacontroles en verwijdering in Wine bevestigd |
| `bash tests/integratie/custom_app.sh` | 0 | UID/GID 568, opslagwachtlus, TLS, eenmalige activering, herstart en koud herstel gecontroleerd |

De containerproef op een tussenbouw leverde viermaal HTTP 200 voor `/healthz`, `/readyz`, `/lifecycle/v1/status` en `/`. De vier stops met SIGTERM eindigden met exitcode 0. De browser mat de knoppen en velden van de kaarten op 320, 390, 768 en 1440 pixels in beide thema’s. De kleinste bedieningsmaat was minstens 44 pixels, zonder horizontale overloop. Het formulier weigerde een ongeldig proxyadres en een nieuw project bleef mogelijk zonder koppelingen.

De lokale dienstenproef controleerde onder meer verkeerde doelgroep, verlopen machtiging, herhaalde mutatie, geweigerde reservering, gewijzigde projectversie, uitval, intrekking en opnieuw koppelen. Zie [de precieze protocollen](INTEGRATIES.md). De controle van de bronhashes bewijst de herkomst van het contract en de stijlbron. Ze bewijst geen volledige uitwisselbaarheid.

## niet_gecontroleerd

- De tien resterende eindproeven in de tabel. De Docker-volumes hebben geen ZFS-ACL. Er is geen automatische omzetting van de oude procesidentiteiten. In het nieuwe profiel delen de processen één UID en dus toegang tot hun bestanden. De databasegebruikers blijven gescheiden.
- Gebruik tegen de echte Hub, Gateway, zoekdienst of hardwarebeheerder. Het lokale reserveringsprotocol is een adapterproef zonder gepubliceerde Studio-route. Er is geen GPU toegewezen. Verlenging en centrale prioriteitskeuze ontbreken.
- Automatische inschrijving vanuit de omgeving, centrale sleutelrotatie, duurzame gebeurtenislevering, opname in de centrale catalogus en de hele Gateway-route met streaming, downloads en certificaatwissel. De inschrijving gebeurt vanuit de webinterface. Alleen actuele metingen worden verzonden.
- Installatie van geïsoleerde uitvoerders zonder afzonderlijke inrichting, de volledige reeks van 58 controlestappen, alle toegankelijkheidscontroles, externe CI, publicatie en uitgave. De beschikbare selecties zijn hierboven vermeld.
