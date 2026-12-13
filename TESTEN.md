# Tests herhalen

Werk op een geïsoleerd Linux-testsysteem als gewone gebruiker met een nieuwe kloon van de Git-bundel. De basismeting gebruikt geen apparaten, Docker of providerprofielen. De uitgebreide meetreeks gebruikt eigen tijdelijke testinstanties en virtuele gasten. Gebruik alleen synthetische gegevens. Installeer geen software op een productieserver om deze meting uit te voeren.

## Eerste browserroute

De eerste stap staat ook in de [inleiding](README.md). Aanvullend zijn `unzip`, de Linux-systeembibliotheken voor de geteste browsers en het Python-pakket `jsonschema` met `referencing` nodig. De test start en stopt PostgreSQL en een eigen Git-dienst. Voer de volgende opdrachten uit vanuit de bronmap.

```bash
source scripts/omgeving.sh
bash studio.sh voorbereiden
python3 -c 'import jsonschema,referencing'
node node_modules/playwright/cli.js install chromium --only-shell
bash studio.sh testen
```

De basismeting bevat bouw, versies, statische controle, tekstprotocol, Go-tests, broninvoer, de volledige eerste gebruikersroute, aanvullende API-proeven en het normale opstartpad. De gebruikersroute maakt via HTTPS de eerste beheerder, downloadt drie workerpakketten, registreert de rollen, maakt een project en een runner, start een opdracht en bedient de gebouwde app. De proef beoordeelt en downloadt de proefversie en controleert afmelding, aanmelding en noodstop.

Voor uitsluitend de start-tot-uitgaveroute op de actuele lokale bouw gebruik je `bash studio.sh testen browser`. Voor de overige reguliere schermen gebruik je `bash studio.sh testen functies`. Aanvullende scenario's zoals een tijdelijk defecte Git-dienst draaien afzonderlijk. De actuele keuzelijst staat onder `bash studio.sh testen --help`. Bij een bronwijziging is eerst `bash studio.sh bouwen` nodig.

## De werkplaats heropenen

`bash studio.sh testen bouwen bewaren` maakt een uitgave uit de lokale Git-commit, pakt die in de ketenmap uit en start vijf keer `bash Probeer.sh --bewaren` als gewone gebruiker. De lokale start houdt zelf de gedeelde vergrendeling vast. Tussen de fasen stopt de eigen procesgroep met Ctrl+C. Er worden geen diensten van de host gebruikt.

Playwright opent in iedere fase een schone browser. De eerste sessie maakt het project Leesclub en een runner, bedient de webpreview en geeft de beoordeelde versie uit. Na de eerste herstart controleert de proef de digest van het webpakket, de SBOM, het uitgiftebewijs en de Git-commit. Dezelfde workers verwerken een nieuwe opdracht. Na intrekking van één worker wordt nogmaals gestart. De derde sessie moet de intrekking en dezelfde uitgave tonen. In de vierde controleert F200 de bevestigingsnaam, de herhaalsleutel en de afzonderlijke vervanging van alle drie de rollen. Bij de vijfde start controleert F201 dat alleen de opvolgers inzetbaar zijn. De browser controleert dat een open beoordeling de volgende opdracht blokkeert, weigert de achterhaalde versie en opent via een nieuwe projectrunner de preview voor de derde leesavond. In elke sessie meet Chromium het daadwerkelijke gebruik van de interface en controleert de proef de HTTP-berichten. Een aparte Go-proef verschuift de testklok 24 uur en onderzoekt een geweigerde en een afgebroken overdracht. Negatieve proeven controleren ook ontbrekende, gewijzigde en gelinkte bestanden, verplaatsing en een bezette proefpoort. De tijdelijke werkplaats wordt daarna verwijderd.

## Afzonderlijke controles

| Onderwerp | Opdracht na voorbereiding | Benodigd |
|---|---|---|
| Go en gelijktijdigheid | `bash studio.sh testen go race` | GCC en ondersteuning voor de Go-racedetector |
| OpenAPI | `bash studio.sh testen schema` | Extra validator volgens de opdrachten hieronder |
| Aanmelding, eerste opdracht en API | `bash studio.sh testen browser aanroepen gebruik` | Chromium en Python-validatie |
| Project, Git en gebruikersrechten | `bash studio.sh testen functies ondertekening import` | Tijdelijke gebruikers en sleutels worden binnen het lab gemaakt |
| Fouten en herstel | `bash studio.sh testen incident gitstoring` | Alleen de eigen tijdelijke werkers en Git-dienst worden onderbroken |
| Toetsenbord en toegankelijkheid | `bash studio.sh testen toegang` | Chromium en de vastgelegde versie van axe-core |
| Browserengines | `bash studio.sh testen chromium firefox webkit` | De drie geïnstalleerde browsers |
| Uitgepakte proefuitgave | `bash studio.sh testen pakket` | Actuele programmabouw, een schone broncommit, Gitleaks en de vastgelegde [Git-dienst](release/forgejo/README.md) |
| Eerste start zonder internet | `bash studio.sh testen image archief` | Eigen lokale tags uit dezelfde broncommit, ZIP, Bubblewrap, Chromium en de twee browserarchieven. F222 start zonder extra archief. F198–F199 verwerken het imagearchief. F224–F225 gebruiken twee starts van een Linux-VM zonder netwerkkaart. Alleen de lokale netwerkinterface is beschikbaar. |
| Overstappen naar de nieuwe worker | `bash studio.sh testen workerwissel` | Volledige Git-geschiedenis met de eerdere werkerversie |
| Virtuele worker | `bash studio.sh testen werkvm` | Kernel en QEMU uit de eigen ketenmap |
| Webimage | `bash studio.sh testen bouwen image webimage appwizard webdienst` | Docker, de gecontroleerde wizard en Skopeo. Bewaar de volgorde voor twee echte downloads uit hetzelfde project |
| Beheercontainer | `bash studio.sh testen image software wizard afscherming herstel signaal` | Eigen tag, Docker, kernel, QEMU, gecontroleerde formulieren en softwarelijsten |
| Migratie | `bash studio.sh testen upgrade` | Zowel het getoetste image als de voorganger met de oorspronkelijke Git-dienst. Het voorgaande programma wordt apart uit de vastgelegde openbare uitgave opgehaald. De nieuwe versie blijft in de eigen map staan. |
| Aansluitingen | `bash studio.sh testen koppelingen cli-browser ontwerp projectvraag` | [Vastgelegd Debian-meetimage](PROVIDERS.md), programma’s en lokale rekenkern |
| Bron en geheimen | `bash studio.sh testen onderdelen geheimen` | Git-geschiedenis, Gitleaks en de vastgelegde bronpakketten |

## Automatische browserproef bij een opdracht

Voer na de eerste voorbereiding `bash studio.sh testen bouwen browserworker browserjob sjablonen` uit. Zie [de werkereisen](RUNNERS.md#een-controleworker-met-browserprofiel) voor de aanvullende onderdelen. De losse proef bestuurt alle vier ingebouwde webrecepten met Chromium op 1280 × 800 en 390 × 844. Een opzettelijk defect aan de teller wordt op beide breedtes gezocht. Een afwijkend bestand en een geïmporteerd script worden vóór uitvoering geweigerd. De twee bewaarde beelden bij F149 horen bij de verwachte negatieve proef.

F226 laat de eerste aanvraag voor het live logboek mislukken. Daarna moeten bestaande gebeurtenissen én een nieuwe projectgebeurtenis zonder herladen verschijnen. F227 verbreekt tijdelijk de statusverbinding, controleert de melding voor verouderde gegevens en onderscheidt mislukte afmelding van een werkelijk verlopen sessie.

F217–F221 bedienen **Plan lezen** met Playwright. Eerst wordt een korte selectie vervangen door een langer of leeg bestand. Daarna wordt via het toetsenbord één regel gekozen. In Chromium, Firefox en WebKit controleert de proef ook de pijltoetsen en het ongewijzigd blijven van de bron bij typen, Backspace en Delete. De test vergelijkt de verzonden eisen met die regel en let op verzending van een herkenbare tekst buiten de selectie. De grensgevallen zijn 450 en 451 tekens, een extra document na twaalf eisen, ongeldige invoer, een bestand boven 4 MiB en een gegenereerde PDF van 65 pagina’s.

De stap `sjablonen` start een nieuw lab en kiest de velden in de echte projectwizard. F188–F195 volgen dezelfde ingedeelde app van voorstel tot download. F187, F196 en F197 lezen de [sjablooncatalogus](internal/contract/starters.json) en controleren alle startindelingen op de browserworker en in drie browserengines. Een eigen gegevenskopie voor een ander formulier wordt geweigerd. De geautomatiseerde toegankelijkheidsmeting van deze voorbeeldapps staat los van de 42 toestanden van Studio zelf.

De tweede proef bedient Studio via HTTPS. Zij opent het plan, schakelt de controle in, vergelijkt de twee schermafbeeldingen met de gedownloade PNG-bestanden en controleert het projectrapport en het uitgiftebewijs. Twee tabbladen simuleren intrekking tijdens het plannen. Vervolgens start de proef de gedownloade worker voor één project en verwijdert een bestand uitsluitend uit diens tijdelijke testkopie. De opdracht zonder werkende browser mag geen vrijgave krijgen.

### Gebruik vanuit de ZIP

Met `bash studio.sh testen bouwen zipbrowser` toets je de uitgepakte proef met `--browser --bewaren`. De start gebruikt een ingeperkt zoekpad en een eigen privémap. Het uitgepakte pakket bevat geen `node_modules`. De eerste sessie installeert de browser na verificatie, voert een vast recept uit en downloadt de drie uitgavebestanden. F213–F216 controleren tevens foutieve invoer vóór de start, een gewijzigde browserkern, een afwijkend startprofiel, de herstart met dezelfde koppeling en een tweede opdracht. De meting omvat een daadwerkelijke HTTPS-sessie in Playwright en de afzonderlijke schermproeven van de worker. De latere negatieve test verandert uitsluitend een eigen tijdelijke kopie en herstelt die vóór de herstart.

## Toetsenbord en toegankelijkheid

De aparte route `toegang` opent het taaklog en een bevestigde leessessie, bedient die via Enter en controleert de weergave van de uitvoer op een telefoon. Het mobiele menu sluit de achterliggende inhoud tijdelijk uit van toetsenbordbediening. Na het sluiten moet de snelkoppeling naar de hoofdinhoud weer werken. Dezelfde route bedient de aanmelding, de inhoudslink, navigatie, de zoeker en modale schermen. Tab en Shift+Tab doorlopen het actieve venster en Escape geeft de focus terug. Ook de smalle weergave krijgt een toetsenbordproef. In Chromium controleert [axe-core](https://github.com/dequelabs/axe-core/blob/develop/doc/API.md) de gekozen regels voor WCAG A en AA en aanvullende adviezen. De afhankelijkheid is uitsluitend bestemd voor het testproces.

Per scherm rapporteert `toegang.json` de aantallen uitgevoerde regels, de aanwezigheid van een geopend dialoogvenster en de onbesliste gevallen. Na de wissel van telefoon naar desktop gaat de test met Ctrl+Home naar de projectkop. Op drie plaatsen wordt gemeten of de projectinformatie zichtbaar is onder de vaste balk. De test wacht voor beide planvensters op een bedienbare knop in het venster zelf. Een nieuw onbeslist geval stopt de stap. Het kleurverloop van de welkomstkaart krijgt een afzonderlijke contrastberekening met de laagste achtergrondwaarde. De uitkomst staat in `contrast.json`. De inhoud van de afgeschermde voorvertoning krijgt een eigen controle binnen het frame. De browser behoudt de gewone sandbox en netwerkbeperkingen. Een automatische scan vervangt geen volledige beoordeling door mensen met uiteenlopende hulpmiddelen.

## Opname van een echte browsersessie

`bash studio.sh testen bouwen rondleiding` gebruikt de browserworker en FFprobe. De aanmelding blijft buiten de opname. Playwright maakt een project *Buurtmarkt*, koppelt een runner, kiest een eis uit een synthetisch document en bedient de preview. Na het vrijgeven controleert de proef de gedownloade ZIP en de uitgiftegegevens. De opname, de Nederlandse WebVTT-ondertitels en de gekopieerde bestanden staan in `$KETEN/logs/rondleiding`. De rapportproef start beide video's, controleert de ondertitels en test de bediening vanaf schijf.

## Welke delen van de webinterface draaiden

Gebruik voor een beperkte meting `bash studio.sh testen bouwen browser functies schermdekking`. De volledige meting neemt ook de aanvullende Chromium-scenario's mee. Alleen de sessies uit dezelfde meetmap met exact dezelfde webbundel worden samengevoegd. De [Playwright-meting](https://playwright.dev/docs/api/class-coverage) verwerkt de browserposities en aantallen buiten de app. De bronkaart staat in de ketenmap. Ze wordt nooit aangeboden via de webdienst.

`SCHERMDEKKING.md` geeft het bereik per eigen bronbestand. In `schermdekking.json` staan ook de niet geraakte regels en de door Chromium gemelde functies zonder uitvoering. Voor de koppeling met de TypeScript-code gebruikt het script de bronkaart van dezelfde bouw en [SourceMap.findEntry](https://nodejs.org/api/module.html#sourcemapfindentrylinenumber-columnnumber). De functiematrix beschrijft de afzonderlijk getoetste gebruikershandelingen en hun uitkomst. Een hoge regeldekking op zichzelf zegt niets over de juistheid van het gedrag.

## Uitgebreid lab voorbereiden

1. Gebruik dezelfde shell met `source scripts/omgeving.sh`. De scripts beperken het aantal gelijktijdige bouwtaken en bewaren de caches, profielen en tijdelijke gegevens in de ketenmap. De opdrachten met een stack of browser houden de gedeelde vergrendeling `LDS_STACK_LOCK` vast. Start deze opdrachten één voor één. Gebruik de volledige reeks alleen met een schone Git-werkmap.
2. Installeer vooraf de hulpprogramma's in de [compatibiliteitslijst](COMPATIBILITY.md), inclusief Gitleaks, Docker met cgroup v2, Skopeo, Bubblewrap, squashfs-tools, dpkg-deb, Xvfb, GRUB voor EFI, xorriso, mtools, cpio, gzip, unzip, een JDK en de vereiste browserbibliotheken. De virtuele gasten gebruiken geen fysieke beeld- of opslagapparatuur. De Android-proef vereist toegang tot de virtualisatievoorziening KVM in een verder afgescheiden naamruimte.
3. De volgende voorbereiding haalt publieke, versiegebonden programma’s, schema’s en installatiebestanden op. Houd rekening met meerdere gigabytes aan vrije ruimte. De formulierproef pakt de benodigde webinterface en bibliotheken uit een gecontroleerd uitgavebestand. Hij installeert geen NAS-besturingssysteem.

```bash
node node_modules/playwright/cli.js install firefox webkit chromium --only-shell
python3 -m pip install --target "$KETEN/cache/openapi" 'openapi-spec-validator==0.7.2'
python3 scripts/haal-gereedschap.py syft multica trivy
python3 scripts/meldingen.py --ophalen
python3 scripts/software.py --ophalen
python3 templates/os/pakketten.py
python3 templates/windows/installatie/pakketten.py --ophalen
flock "$LDS_STACK_LOCK" python3 tests/integratie/formulier.py --ophalen
python3 tests/integratie/register.py --ophalen
```

Voor F224–F225 gebruikt de test ook `/usr/sbin/mke2fs`, `setpriv` en de systeembestanden van het getoetste Linux-profiel. Houd hiervoor circa 8 GiB vrije ruimte aan. De gast krijgt een alleen-lezen systeemschijf, een nieuwe virtuele werkschijf van 4 GiB en twee CPU's. Er is geen hostmap gekoppeld. In de eerste sessie wordt de ZIP met `--bewaren --browser --archief` gebruikt. Na het afsluiten van alle processen wordt de werkschijf ontkoppeld. De tweede start gebruikt dezelfde schijf met `--bewaren --browser`. De meetreeks vergelijkt de twee kernelstarts en controleert de certificaat-, identiteits- en uitgavegegevens. Het beperkte bewijs in `bewijs/stukken/archief/meting.json` bevat de vingerafdrukken van de starts, het proefpakket, de softwarelijst en het browserbewijs. De test ruimt beide tijdelijke schijven op. De eerste voorbereiding leest de twee [gecontroleerde downloads](scripts/browserpakket.py) uit `$KETEN/downloads` of haalt ze via HTTPS op vóór het opstarten van de gast.

4. Stel `ANDROID_HOME` in op een eigen al ingericht test-SDK met de vastgelegde versies, emulator en het x86-64-systeembeeld voor API 35. De proef draait in een aparte netwerknaamruimte zonder toegang tot USB. Gebruik geen bestaande gebruikers-AVD.
5. Kies een unieke lokale Docker-tag voor deze proef. Maak de oudere versie alleen wanneer die tag nog niet voor deze proef bestaat. Er wordt geen externe release gepubliceerd.

```bash
export LDS_IMAGE=lds-eigen-proef:0.1.0
export LDS_UPGRADE_FROM="$LDS_IMAGE-schema3"
flock "$LDS_STACK_LOCK" python3 scripts/bouw-voorganger.py
```

6. Gebruik voor de programmametingen reguliere, vooraf geverifieerde Linux-bestanden op absolute paden. Stel `LDS_EXEC_MULTICA` in op `$KETEN/bin/multica`. Stel ook `LDS_EXEC_OPENAI`, `LDS_EXEC_OPENCODE`, `LDS_EXEC_ANTHROPIC`, `LDS_EXEC_ANTIGRAVITY`, `LDS_EXEC_CURSOR`, `LDS_EXEC_KIRO` en `LDS_EXEC_COPILOT` in. Geef uitsluitend het pad naar een uitvoerbaar bestand. Deel geen bestaande accountprofielen, tokens of wachtwoorden. Voor de offline tekstproef moeten de twee gebruikte programma’s eigendom van de tester zijn en mogen anderen ze niet kunnen wijzigen.
7. Stel `LDS_ENGINE_DIR` in op de gecontroleerde lokale rekenkern, `LDS_MATERIAAL` op het gecontroleerde lokale ontwerpbestand en `LDS_GESPREKSMATERIAAL` op het afzonderlijke bestand voor projectvragen. Voor de volledige meetreeks moeten deze twee bestanden inhoudelijk verschillen. Zie [PROVIDERS.md](PROVIDERS.md). De gegevens en externe programma’s worden niet meegeleverd. Ontbrekende vereisten laten de volledige meetreeks stoppen. Gebruik in dat geval alleen de beschikbare deelproeven en vermeld het ontbrekende bereik.
8. Optioneel kan `LDS_PLAN_PATH` naar het lokale bouwplan verwijzen om het openen en bladeren in de PDF mee te nemen. Het document wordt in de browser geopend. De proef gebruikt een afzonderlijke fictieve eis voor het project.

```bash
bash studio.sh testen --alles
```

De proef met een afzonderlijke beoordelaar opent het gedownloade projectrapport in een tweede browsercontext zonder JavaScript, netwerk of aanmeldgegevens. F146–F148 controleren een leeg project, afwijzing en herbeoordeling, onveranderde hashes uit het uitgiftebewijs, de afdruk op A4 en een geblokkeerde opdracht. F22 controleert dat een lezer van een ander project ook deze download niet kan opvragen.

De losse opdracht `bash studio.sh testen windows media vensters` maakt de Linux- en Windows-bouw van de mediaproef. De eerste browserproef gebruikt de Linux-versie. De tweede begint met de installatie van de MSI in een nieuw, tijdelijk Wine-profiel binnen Bubblewrap met een eigen netwerk en Xvfb. Daarbij worden de Ubuntu-pakketten uit de cache nogmaals gecontroleerd op lengte en SHA-256. De proef vereist Bubblewrap met alleen-lezen overlayondersteuning. De host krijgt geen software geïnstalleerd.

De Windows-proef controleert de inhoud en de doelarchitectuur van de MSI. De installatie is beperkt tot de lokale profielmap van de testgebruiker. Na installatie vergelijkt zij de EXE met de losse bouw, voert alle vier mediaproeven in Chromium uit en controleert of het programma na het verwijderen weg is. `-browserproef` gebruikt de gewone lokale interface met een geïsoleerd browsertabblad. Het openen van de standaardbrowser via Windows valt hierbuiten. De MSI kan per bouw andere pakketgegevens hebben. De Studio-download wordt getoetst aan de exacte digest van de geïnstalleerde MSI uit dezelfde reeks.

Bij de volledige reeks komen eerst de platformproeven. De gecontroleerde voorbeelden worden pas daarna in de webdienst opgenomen. De softwarelijsten worden gemeten op de nieuw gebouwde images. De lokale meting eindigt met een afzonderlijke bron- en geheimencontrole. De [beschrijving van het bewijs](EVIDENCE.md) legt uit wat elk resultaat wel en niet aantoont.

## Dezelfde imageversie in formulier en register

Gebruik na de voorbereiding `bash studio.sh testen image wizard register` voor de gekoppelde proef. Hiervoor zijn ook OpenSSL, Skopeo, de standaardinstallatie van de containergereedschappen en Bubblewrap nodig. Het registerprogramma komt uit het op SHA-256 gecontroleerde Ubuntu-pakket. De test bewaart geen register, certificaat of data na afloop. De meetreeks koppelt de nieuwe Git-revisie aan de tag en de volledige OCI-index.

## Van webapp naar installatieprofiel

Gebruik na de voorbereiding `bash studio.sh testen bouwen image webimage appwizard webdienst`. De stap `webimage` maakt via de browser eerst een teller en daarna een informatiepagina in één project. De SHA-256-controle moet bij de verkeerde versie, een gewijzigd bestand en een leeg bestand falen. De browser mag voor het narekenen niets uploaden.

De stap `appwizard` vult twee officiële formulieren in en toetst de resulterende aanvragen met het sjabloon. De middleware is gesimuleerd. Alleen het sjabloon weigert een halve CPU. Dezelfde proef bewaart beide images in een afgescheiden register, verplaatst tijdelijk één tag en controleert of de oorspronkelijke digest nog steeds dezelfde inhoud geeft.

De stap `webdienst` gebruikt Docker zonder externe netwerkverbinding. Een tweede exemplaar kan dezelfde poort in dezelfde netwerkruimte niet innemen. De teller blijft bruikbaar. De proef wisselt naar de informatiepagina, keert terug naar de teller en controleert de weergave en bediening op computer en telefoon. De dienst stopt na elke fase. De test controleert na afloop zijn eigen tags, containers en de SHA-256 van beide downloads.

## Afzonderlijke projectvragen

`bash studio.sh testen bouwen projectvraag` start een nieuwe lokale Studio, twee afgeschermde programmaverbindingen, een eigenaar en een projectlezer. Gebruik de vastgelegde [programma-instellingen](PROVIDERS.md#een-vraag-aan-een-lokaal-programma). De proef opent echte antwoorden in twee browsersessies, controleert annulering en de gebruikstelling en verifieert de inhoud van de bewijsbestanden. Een vervolg moet korter zijn dan het eerste antwoord en de gekozen projectnaam bevatten. Er is geen beoordeling van willekeurige natuurlijke taal.

## Controle van softwareversies

Gebruik vooraf `python3 scripts/haal-gereedschap.py trivy` en `python3 scripts/meldingen.py --ophalen` voor de vastgelegde scanner, de publieke databank en de [Alpine-lijsten](https://secdb.alpinelinux.org/v3.25/) voor main en community. `bash studio.sh testen image software meldingen` inventariseert de drie eigen images en vergelijkt die en de bronlijst met de lokale databank. De scanner leest alleen de lokaal gecontroleerde image-ID’s. De vergelijking gebruikt geen externe profiel- of pakketdiensten en verzendt geen telemetrie. De scanner kent de einddatum van deze tak van Alpine nog niet. Een extra proef leest de pakketdatabase van hetzelfde image en vergelijkt die met de inventaris. Daarna controleert `apk version -t` de geïnstalleerde versies tegen de distributielijsten. Vier afwijzingsproeven voeren wijzigingen alleen door in een tijdelijke kopie van de invoer. De gegevensbronnen, tijdstippen, versies en controlewaarden staan in `meldingen.json`. Een geslaagde meetopdracht betekent dat alle vier inventarissen zijn gecontroleerd. De ernst, de pakketversie en een eventuele herstelversie staan per melding in `MELDINGEN.md`. Zie ook [opvolging en afbakening](THREAT_MODEL.md).

## Opdrachten onder belasting

`bash studio.sh testen bouwen belasting` maakt zestien synthetische Git-projecten met een aparte reservering per project. FFmpeg codeert tijdens de proef een lokaal gegenereerd testpatroon met één rekendraad. Er zijn geen videobestanden of apparaten nodig.

De rondes bieden achtereenvolgens één, twee, vier en acht opdrachten bij evenveel gekoppelde ontwerpers aan. Er zijn steeds een aparte controleworker en één bouwproces. De bestaande planner blijft maximaal drie gelijktijdige ontwerptaken, een vierde lichte taak voor controle en één zware taak toelaten. Het register in `belasting.json` onderscheidt gekoppelde en daadwerkelijk ingezette ontwerpers. Elke ronde eindigt bij de menselijke vrijgavegrens. De test vergelijkt per project de vijf stappen, het versienummer uit Git en de hash van de gedownloade web-ZIP.

De ronde duurt vanaf het aanbieden van de eerste opdracht tot de browser-API de laatste beoordelingsaanvraag toont. De statusmeting telt de volledige HTTPS-aanvraag inclusief verbindingsopbouw en het inlezen van de bytes, exclusief JSON- en schemacontrole. De wachttijd gaat in bij aanmaak van de opdracht of zodra de voorgaande taak klaar is. De Git-bevestiging na het teruggeven van een taak telt apart. Het piekgeheugen is de hoogste waargenomen RSS-steekproef van het Studio-proces. Het CPU-gemiddelde volgt uit de procestijd gedeeld door de rondeduur. De gegevensomvang groeit tussen de rondes. Dit is een lokale referentiemeting met beperkte aantallen.

Bij het laatste project wordt krap geheugen gemeld. De twee lichte stappen moeten doorlopen, de bouw wacht. Bij een gesimuleerd extern alarm mag geen nieuwe taak starten. De planning blijft geblokkeerd tijdens de afkoeltijd en hervat daarna zonder tweede bouwpoging. Productiebelasting, hardwareversnelling en afspeelkwaliteit zijn niet onderzocht.

## Diagnose en opruimen

Is de besturende terminal of het proces zelf onderbroken, wacht dan tot de eigen testinstantie is afgesloten. Geef daarna op dezelfde schone commit `bash studio.sh testen --alles --hervat MEETMAP`. Vervang `MEETMAP` door alleen de getoonde mapnaam. De opdracht controleert de volgorde, logboeken, programmabestanden, browsermetingen, images en bewijsstukken van de volledig vastgelegde stappen. Alleen de onderbroken stap begint opnieuw. Haar eventuele gedeeltelijke uitvoer verhuist buiten de bewijsset. Het manifest vermeldt de hervatting. Een geregistreerde foutcode, gewijzigde commit, actieve meting of reeds afgesloten rapport weigert hervatting.

Bij een fout staat de meetmap boven in de terminal. Houd de ruwe bestanden van die proef privé. Herhaal eerst de kleinste relevante stap. Wijzig bij een visuele afwijking de referentie alleen na handmatige beoordeling van beide beelden. Een lege of afgebroken meting levert geen positief resultaat.

De labs verwijderen hun eigen processen, tijdelijke volumes en containers. Alleen eigen lokale imagetags blijven beschikbaar voor herhaling. Controleer vóór handmatige verwijdering dat het unieke proefnamen van deze uitvoering zijn. Verwijder geen gedeelde lagen, volumes of globale caches. Bewaar bewijs en gewenste exports buiten de wegwerpmap.

## Van een echt miniproject naar een zelfstandig webpakket

De aanvullende praktijkproef opent de normale Linux-werkplaats uit de ZIP. De gebruiker van de proef doorloopt de webinterface met Playwright. De besturing schrijft geen projecten, opdrachten, beoordelingen of uitgaven rechtstreeks in de database. Er worden geen gebruikersaccounts van buiten het lab gebruikt.

Het project **Reparatiecafé De Brug** begint met het sjabloon Bijdragen. De browser maakt een eigen runner, kiest zes velden, bekijkt het voorstel en start pas na de plancontrole. Het project vereist ook de afzonderlijke controleworker. Na de bouw verwerkt de browser vier fictieve reparaties, wijzigt de kinderfiets, leest de totalen terug en controleert een ongeldige import. Na vrijgave opent de proef de gedownloade app als los bestand. Zij leest de kopie in, vergelijkt de JSON-download byte voor byte en controleert op telefoonbreedte zoeken, wissen en herstellen. De tweede sessie controleert de runner, Git-versie, de preview en beide downloads.

De praktijkproef gebruikt de programma’s en de al gecontroleerde twee browserarchieven uit de volledige voorbereiding. Voer haar uit met de officiële ZIP die je zojuist van dezelfde bron hebt gemaakt. `$pakket` is het absolute pad daarvan. De start gebruikt zelf de gezamenlijke vergrendeling voor de browserproeven. Kies steeds een nog niet gebruikte meetnaam.

```bash
source scripts/omgeving.sh
python3 scripts/praktijk.py praktijk-1 --zip "$pakket"
```

Met `--bekijken` bewaar je de gestopte werkplaats voor eigen inspectie in `$KETEN/bekijken/Studio`. Gebruik een ZIP van de gemeten commit. De map `$KETEN/bekijken` mag nog niet bestaan. Hervat met `bash Probeer.sh --bewaren --browser` vanuit die map. Houd het volledige lokale lab privé. Alleen het aparte testbewijs met het losse webpakket en de kopie van de fictieve reparaties is voor overdracht. Een opnieuw geopend formulier is leeg. Zet de regels terug met **Gegevens bewaren of terugzetten → Kopie uit bestand kiezen → Regels inlezen**. De regels worden toegevoegd. Een import vervangt de bestaande regels niet.

De elf waarnemingen M01 tot en met M11 staan los van de genummerde F-proeven. Ze tellen ook niet mee als nieuwe routes in het API-overzicht.

## Aanvullende installatie met de eigen middleware van de VM

Zie [de instructies voor de lege TrueNAS-testmachine](tests/integratie/truenas/README.md). De installatietest herhaalt geen platforminstallatie bij elke appversie. Hij bedient de gewone wizard, start de machine opnieuw met een open beoordeling en wisselt de beheerlaag en de webapp via de interface. Neem een aanvullende meting pas op met `--vmproef` na controle van de geselecteerde bestanden. Een andere versie van een van de betrokken pakketten stopt de uitgifte.
