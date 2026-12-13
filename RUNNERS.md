# Workers koppelen en een runner gebruiken

Een **worker** is een actief programma met één identiteit en één rol. Een **runner** reserveert een bouwplek op zo'n worker voor één project. Een nieuwe reservering geeft geen beheertoegang tot de machine. De Linux-worker verwerkt alleen het vaste webrecept. De programmabestanden van een project worden nooit als shellopdracht uitgevoerd.

## De eerste drie workers

Gebruik voor een eigen proef een afzonderlijke Linux-VM met een lege gebruikersomgeving. Pas de grenzen van CPU, geheugen, opslag en netwerk buiten de worker toe. Geef de gast alleen toegang tot het TLS-adres van de Studio en de strikt noodzakelijke naam- en tijdvoorzieningen. Houd beheernetwerken, gedeelde mappen, sleutels, apparaten en een eventuele Docker-socket buiten bereik. Gebruik aparte gebruikers en privéwerkmappen. Kies voor verschillende vertrouwensniveaus aparte gasten.

| Rol in de Studio | Interne naam | Werk |
|---|---|---|
| Ontwerp en implementatie | `maker` | Bronanalyse en het gekozen recept toepassen |
| Bouw en verificatie | `ci` | Webpakket maken, opnieuw opbouwen en vergelijken |
| Regelcontrole | `audit` | Beoordeling in een apart proces en eventueel bronadvies |

1. Maak het proefproject aan. Open **Runners → Worker koppelen**. Kies een herkenbare naam, de rol en bij voorkeur alleen dit project. Laat bij de eerste proef **Standaardworker** staan.
2. Kies **Eenmalige code maken**. De code is tien minuten geldig. Download de ZIP via **Download Linux-worker** terwijl de uitnodiging open is. Het pakket is voor Linux x86-64. Het bevat het programma, het openbare certificaat, de rol, het doel, het uitnodigingsnummer, een controlelijst en een startscript. De koppelcode en privésleutels staan er niet in.
3. Breng de ZIP over naar de geïsoleerde worker. Pak uit in een lege map van de gewone workergebruiker. Voor de bouwrol zijn de lokale handelingen als volgt.

```bash
mkdir -m 700 werk-bouw
cd werk-bouw
unzip ../lds-worker-ci-linux-amd64.zip
sha256sum -c SHA256SUMS
sha256sum lds-worker
openssl x509 -in tls.crt -noout -fingerprint -sha256
```

4. Vergelijk de programmavingerafdruk met **Vingerafdrukken controleren** en de TLS-vingerafdruk met `lds-studio vingerafdruk` uit de afzonderlijke beheerconsole. OpenSSL kan dezelfde hextekens met hoofdletters en scheidingstekens tonen. Controleer ook het vaste startscript en de regels in `doel`. Een controlelijst die met het archief meekomt, bewijst zelfstandig geen herkomst.
5. Start `bash koppel.sh` vanuit de privémap en typ de code bij de verborgen vraag. Het script weigert root en een te ruime map. Na koppeling staat de tijdelijke identiteit in het bestand `identiteit` met rechten 0600. De browser toont **Beschikbaar** na de eerste bevestiging. Het programma moet blijven draaien.
6. Herhaal voor de twee andere rollen. Herstart een gekoppelde worker met hetzelfde script en in dezelfde map. Een identiteit verloopt na 24 uur. Trek de koppeling in, verwijder daarna alleen de bijbehorende lokale identiteit en maak een nieuwe uitnodiging. Werkt de code niet meer, hergebruik dan geen pakket met een ander uitnodigingsnummer.

In het tijdelijke lab van `bash studio.sh starten` zijn deze drie rollen al gekoppeld als aparte lokale processen. Ze delen daar dezelfde systeemgebruiker. Deze gemaksroute is alleen geschikt voor de synthetische proef.

## De vaste werkplaats na 24 uur

In de uitgepakte proef met `--bewaren` zie je onder **Runners** bij elke vaste lokale worker tot wanneer de koppeling geldig is. Na 24 uur of een eerdere handmatige intrekking verschijnt de status **Ingetrokken**. Na de noodstop moet de eigenaar eerst de planning hervatten.

1. Meld aan als eigenaar. Kies bij de bedoelde vaste rol **Lokale worker vervangen**. Typ exact de naam van de oude worker. Een andere naam annuleert de handeling.
2. De starter koppelt een nieuwe worker met dezelfde rol voor 24 uur. Wacht tot die **Beschikbaar** is. Herhaal voor andere verlopen rollen. De ingetrokken vermeldingen blijven zichtbaar als geschiedenis.
3. Na vervanging van de bouwwerker zijn de oude projectrunners ook ingetrokken. Kies **Nieuwe runner**, hetzelfde project en de nieuwe bouwwerker. Test een opdracht. Een eerdere uitgave blijft downloadbaar.

Alleen dit vaste lokale proefprofiel biedt deze knop. De gewone workerpakketten hebben een eigen uitnodiging nodig. De bovengrens is 150 geregistreerde workeridentiteiten per proefomgeving, inclusief ingetrokken exemplaren. De werkplaats is bedoeld voor lokale beproeving. Exporteer je werk voordat de grens bereikt is.

## Een controleworker met browserprofiel

**In de gebruiksklare ZIP** kun je deze controle vanaf de eerste start inschakelen met `bash Probeer.sh --browser --bewaren`. Er is geen bronbouw of npm-installatie nodig. Gebruik de Linux-vereisten hieronder en een gewone gebruiker. Getest met Node 22.22.1. De eerste start haalt ongeveer 135 MiB extra op voor de [afzonderlijke headless browser](https://playwright.dev/docs/browsers#chromium-headless-shell) en de Playwright-kern. De browserbestanden worden per werkplaats bewaard in `.proef/browser`. De worker rekent ze bij iedere start na en bedient een eigen pagina op twee breedtes voordat de koppeling begint. Alleen de controleworker krijgt deze mogelijkheid.

* Gebruik **Runners → Controle 01** om te controleren of *Browserproef met Playwright* wordt genoemd. Kies in het project bij **Grenzen en eisen** de verplichte proef. Een eerder aangemaakte werkplaats behoudt haar profiel. Gebruik voor een ander profiel een nieuwe, lege uitpakmap.
* Voor de eerste start zonder internet leg je de [Playwright-kern](https://registry.npmjs.org/playwright-core/-/playwright-core-1.66.0.tgz) en [Chrome Headless Shell](https://cdn.playwright.dev/builds/cft/160.0.8195.19/linux64/chrome-headless-shell-linux64.zip) met hun originele bestandsnamen naast het imagearchief. De namen zijn `playwright-core-1.66.0.tgz` en `chrome-headless-shell-linux64.zip`. Gebruik `bash Probeer.sh --browser --bewaren --archief ../Leon-Development-Studio-0.1.0-images.tar.gz`. Het script [browserpakket.py](scripts/browserpakket.py) controleert beide archiefhashes vóór het uitpakken. Bij een afwijking of ontbrekend bestand stopt deze route zonder alternatieve download.
* Na het bewaren open je dezelfde werkplaats weer met `bash Probeer.sh --browser --bewaren`. Zet vóór een andere installatie je testresultaten apart. Wijzig de programmabestanden van een bestaande werkplaats niet.

**Op een afzonderlijke worker** zijn de volgende stappen van toepassing.

Voor de optionele Playwright-proef heb je een aparte Linux-worker nodig met de rol **Controleur**, Node in `/usr/bin/node`, Bubblewrap in `/usr/bin/bwrap`, ondersteuning voor gebruikersnaamruimten en de Linux-bibliotheken van de geteste Chromium-versie. De browser en de Playwright-kern worden apart geïnstalleerd. Het standaardpakket kan ook zonder deze onderdelen werken.

1. Bereid in een eigen bronkloon de eerste browserroute uit [TESTEN.md](TESTEN.md) voor. De vastgezette Playwright-versie is 1.66.0. De onderdelen staan in `node_modules/playwright-core` en in de Playwright-cache onder `chromium_headless_shell-1259`. Beide mappen moeten uitsluitend gewone bestanden en mappen bevatten en mogen alleen door de eigen gebruiker beschrijfbaar zijn.
2. Maak in **Runners → Worker koppelen** een uitnodiging met de rol **Controleur**. Beperk de toegang waar mogelijk tot één project. Download het pakket, controleer de onafhankelijke vingerafdrukken en pak het uit in de eigen afgeschermde map.
3. Bewaar in de shell van de bronkloon de absolute paden. Geef bij het koppelen en bij elke herstart dezelfde twee omgevingsvariabelen mee.

```bash
source scripts/omgeving.sh
export LDS_BROWSERMAP="$PLAYWRIGHT_BROWSERS_PATH/chromium_headless_shell-1259/chrome-headless-shell-linux64"
export LDS_PLAYWRIGHTMAP="$PWD/node_modules/playwright-core"
# Ga daarna naar de afgeschermde map met het gecontroleerde workerpakket.
cd "$WORKERMAP"
bash koppel.sh
```

Stel `WORKERMAP` vooraf in op de uitgepakte privémap. De worker controleert vóór koppeling en vóór elke meting de inhoud van beide programmamappen. Bij afwijkingen is een nieuwe, gecontroleerde installatie nodig. In het lokale bronlab volstaat na voorbereiding `LDS_BROWSERPROEF=1 bash studio.sh proberen`. De optionele proef staat uit bij de gewone start.

Bij **Beschikbaar** staat nu *Browserproef met Playwright*. De controleworker mag de aangeleverde webpagina pas openen als de pakketcontrole en de vergelijking met het ingebouwde recept kloppen. De werkruimte laat de uitslag per breedte en de eerste afwijking zien. Bij een uitgevallen worker blijft een al gekozen proef verplicht. Na intrekken moet je een nieuwe, geschikte controleworker koppelen om de proef te hervatten. Bij een definitief mislukte proef begin je na herstel een nieuwe opdracht.

## Een projectrunner

Ga naar **Runners → Nieuwe runner** of **Runner maken** in het project. Kies een vrije werker met rol Bouw, een unieke naam, 1–4 cores en 512–8192 MiB. Dit zijn planningswaarden. De limieten van de VM of container blijven bepalend. Bevestig het projectbereik en kies **Runner aanmaken**.

* **Herbruikbaar binnen project** verwerkt bouw en verificatie na elkaar. Dit is de eenvoudigste route voor een eerste project.
* **Eenmalig voor één taak** wordt direct na het vrijgeven van die taak ingetrokken. Voor de volgende verificatie is een volgende runner nodig. De onderliggende worker blijft gekoppeld.
* **Laten leeglopen** verhindert nieuwe opdrachten. De lopende taak mag eindigen. De runner gaat daarna op pauze. **Hervatten** en **Opnieuw toetsen** vereisen een nieuwe bevestiging van de worker.
* **Intrekken** vereist de juiste naam. Een bezette runner moet eerst leeglopen. Wie de hele worker intrekt, trekt ook de afhankelijke runners in. Het taakrecht van een reeds lopende poging vervalt.
* Een taak krijgt een tijdelijk recht voor 30 seconden. Alleen de aangewezen worker mag dit verlengen. Na 45 seconden zonder heartbeat geldt een worker als onbereikbaar. Een vertraagd resultaat van een oude poging wordt geweigerd. Per taak zijn maximaal drie pogingen beschikbaar.

## Een versie narekenen op de worker

In het project toont **Terminal** eerst het taaklog. Een beheerder kan na verificatie en onafhankelijke controle een eigen leessessie openen via **Interactieve modus**. Typ de exacte projectnaam en kies **Leesmodus openen**. De runner van de verificatietaak moet herbruikbaar zijn. Hij blijft gekoppeld aan dezelfde actuele Linux-worker, dezelfde Git-versie en hetzelfde project.

| Leesopdracht | Werkelijke uitvoering |
|---|---|
| `ls` | Namen in de vastgelegde bron, gesorteerd |
| `wc -c index.html` | Aantal bytes van het gekozen bestand |
| `sha256sum index.html` | SHA-256 van het gekozen bestand |
| `git rev-parse HEAD` | Volledige Git-commit van de taak |
| `herbouw` | Nieuw webpakket in het workergeheugen met een vergelijking van de SHA-256 |

Deze vijf ingebouwde bewerkingen gebruiken geen programma van het besturingssysteem. Bestandsnamen mogen alleen verwijzen naar de gecontroleerde projectversie. Het programma voert geen tekst uit een bestand als commando uit. De externe VM-proef vergelijkt de resultaten met de werkelijke browserdownload. Het controleprogramma in de VM bevestigt daarnaast precies vijf leesopdrachten, één bouw en één onafhankelijke herbouw.

De sessie geldt voor dezelfde browseraanmelding, ook bij meerdere tabbladen. Ze is beperkt tot twaalf opdrachten en vijf minuten. Er staat maximaal één opdracht tegelijk uit. Elke toewijzing krijgt een nieuw nummer en een apart kortlopend recht. Afmelden, een nieuwe bron, een ingestelde pauze, intrekking of een noodstop beëindigt de toegang. De algemene gebeurtenissen tonen alleen de overgang en de begrensde status. De leesregels worden bij sluiten uit de actieve status verwijderd. Dit garandeert geen fysieke verwijdering uit bestaande back-ups.

## Wat Forgejo controleert

Het gewone pakket voert de gecontroleerde webtaken zelf uit. Het afzonderlijke proefimage bevat ook de officiële Forgejo Runner. Bij een gekoppelde proefworker maakt de wizard voor een bevestigde privérepository automatisch een tijdelijke registratie met een eigen label. Een vaste werkstroom draait op een aparte proeftak. De Studio leest de bijbehorende commit en de uitslag terug en verwijdert de registratie. Controleer op de runnerkaart **Registratie opgeruimd**. Een geslaagde registratie zonder voltooide werkstroom telt niet.

De koppeling gebruikt een afgeschermde route voor het runnerprotocol. De proef laat geen willekeurige Actions uit een geïmporteerde repository draaien. Het testimage krijgt een eigen tijdelijk werkpad en geen hostsocket. Registreer dit image nooit als algemene shellrunner. Het testscript in [tests/integratie/image.py](tests/integratie/image.py) controleert de proef met een tijdelijke eigen omgeving.

## Grenzen

Een reservering start geen nieuwe TrueNAS-VM en wijzigt geen hostinstellingen. Er is geen algemene uitvoerder voor eigen Dockerfiles, gedeelde schrijfcache of beheershell. De knop voor opnieuw toetsen installeert geen software. Gebruik voor de getoetste versieovergang de onderstaande procedure.

## Een eigen Linux-runner bijwerken

De reservering hoort bij het project. De nieuwe worker krijgt een eigen identiteit. Studio 0.1.0 kent de oorspronkelijke worker 0.1.0 en de opvolger 0.1.1. De overstap is getest met de [eerdere versie uit Git](scripts/worker-voorganger.py) en het actuele pakket uit de browser.

1. Kies **Runners → Laten leeglopen**. Wacht tot de reservering op pauze staat. De oude en de nieuwe worker mogen geen andere actieve reserveringen hebben. Eenmalige en native proefregistraties sluit je af en maak je opnieuw aan.
2. Open **Worker bijwerken naar v0.1.1** bij de reservering. Kies **Opvolger koppelen** als de geschikte projectworker ontbreekt. Kies de rol **Bouw** en laat de toegang beperkt tot het betreffende project. Download het nieuwe pakket en gebruik een aparte lege map op de aangewezen worker.
3. Controleer het programma, het installatiecertificaat en de SHA-256 op de worker via een onafhankelijk kanaal. Koppel de worker. De zelf gerapporteerde hash van de worker is op zichzelf geen bewijs over de integriteit van het gastsysteem.
4. Selecteer de nieuwe projectworker bij de gepauzeerde reservering. Controleer de hash, vink de controle aan en typ de exacte runnernaam. Kies **Bevestig wissel**. De dienst controleert in één transactie de huidige identiteit, versie, gemelde hash, het ingebouwde pakket, projectrechten, bezetting en bereikbaarheid.
5. De oude identiteit verliest direct haar toegang. Na een nieuwe bevestiging van de opvolger komt de bestaande reservering weer beschikbaar. Controleer de versies en het aantal toewijzingen na een bouw en hercontrole. Een mislukte overstap vóór bevestiging laat de oude reservering ongewijzigd.

De oude programmabestanden worden niet op afstand overschreven. De vorige identiteit is na een bevestigde wissel ingetrokken. Een terugkeer vraagt een gecontroleerde nieuwe koppeling. De worker krijgt geen beheerrechten op de host.

## Afzonderlijke VM-proef

De opdracht `bash studio.sh testen werkvm` gebruikt de Linux-kernel en QEMU uit de gecontroleerde pakketten. Zie [testvoorbereiding](TESTEN.md). Playwright haalt de ZIP zelf op. Het testharnas controleert het certificaat, de uitnodiging en de SHA-256 van het programma en maakt een tijdelijke opstartomgeving in het geheugen. Eenmalige code en identiteit worden niet in het opstartarchief opgenomen.

De gast krijgt één virtuele CPU, 512 MiB geheugen, uitsluitend de interne teruglusinterface en een virtuele seriële poort. Er is geen netwerkkoppeling, gedeelde map of gegevensschijf. Het harnas verbindt één TLS-stroom met de bijbehorende lokale Studio. De gast kan geen andere bestemming kiezen. Het startprogramma controleert de Linux-identiteit, de procesrechten en het werkelijke resultaat van bouw en verificatie. Na de noodstop moet het proces de intrekking melden en de gast zichzelf uitschakelen.

Deze proef meet het werk in een aparte kernel. De twee overige rollen draaien op de lokale testmachine. Dit bewijst geen automatische VM-installatie op een NAS of netwerkbeleid op een extern systeem.
