# Leon Development Studio

**TrueNAS V2/V3** · Start met het [Custom App-formulier](CUSTOM_APP.md). Onder [Integraties](docs/INTEGRATIES.md) beheer je de optionele Hub, Leon Gateway, lokale teksthulp en hardwareadapter. Bekijk het [lokale bewijs en de open grenzen](docs/VALIDATIE.md).

**0.1.0 · Experimentele lokale uitgave voor Linux x86-64**

In Studio maak je een webproject, geef je een opdracht, volg je het werk op een taakbord en open je een werkende preview. De uitgave vermeldt de Git-versie, de eisen, de uitgevoerde controles en de SHA-256 van het downloadbare pakket. Je kunt op een telefoon beoordelen en op een desktop verder werken.

De beheerlaag bestaat uit één webinterface met een Go-dienst, PostgreSQL en een eigen Forgejo. Drie afzonderlijke rollen halen werk op. In het tijdelijke lab worden die rollen automatisch gestart. Bij de containerinstallatie koppel je zelf de workers via de webinterface. Hiervoor kan een geïsoleerde Linux-VM op dezelfde machine worden gebruikt.

**Gebruik alleen testgegevens.** Deze versie bouwt afgebakende statische webapps. De overige doelplatformen hebben afzonderlijke proeven en beperkingen. De installatieproef gebruikte een tijdelijke TrueNAS-VM met lege virtuele schijven. Er is geen verbinding met betaalde accounts, productieapparaten of de eigen NAS. Lees vóór installatie [wat is aangetoond en wat openstaat](KNOWN_LIMITATIONS.md).

## Bekijk het gebruik

De uitgave bevat een schermopname en Nederlandse ondertitels. Open in de uitgepakte ZIP `RAPPORT.html` en kies **Schermbeelden → Studio van opdracht tot download**. In de opname maak je kennis met een webproject, de runner, een eis uit een document, de twee browsercontroles en de beoordeling van het resultaat.

### Zelf met het miniproject werken

De [praktijkproef](TESTEN.md#van-een-echt-miniproject-naar-een-zelfstandig-webpakket) maakt **Reparatiecafé De Brug** in Studio. In de aparte praktijkbijlage staan de werkelijk gedownloade webapp en vier fictieve reparaties. Open `Reparatiecafe.html` in een browser. Kies **Gegevens bewaren of terugzetten → Kopie uit bestand kiezen**, selecteer `Reparaties.json` en kies na de controle van de vier regels **Regels inlezen**. Voor een tweede proef begin je met een leeg venster. Een import voegt regels toe.

Controleer de totalen van 105 minuten en € 14,50 en zoek op `fiets`. Bewerk een reparatie. Maak met **Download JSON** een kopie voordat je vernieuwt of afsluit. Open de pagina opnieuw en lees je eigen bestand in. In de afgeschermde preview van Studio kun je het bestand ook kiezen. Voor het opslaan vanuit die preview kopieer je de JSON-tekst.

## Starten vanuit de ZIP

Pak de ZIP uit en controleer de externe controlesommen. Open de uitgepakte map op Linux x86-64. Met Git, PostgreSQL 16-servergereedschap, Python 3.12 of hoger, Bash, GNU coreutils en util-linux kun je direct starten. De ZIP bevat de [gecontroleerde Git-dienst](release/forgejo/README.md). Voor de gewone eerste start heb je geen internetverbinding, imagearchief of Docker nodig.

```bash
bash Probeer.sh --bewaren
```

Gebruik telkens dezelfde map. Laat `--bewaren` weg voor een tijdelijke proef. De SHA-256 van de Git-dienst en alle meegeleverde bestanden wordt gecontroleerd. De optie `--archief ../Leon-Development-Studio-0.1.0-images.tar.gz` haalt dezelfde Git-dienst uit het afzonderlijke imagearchief en controleert ook dat archief. Zie `BEGIN_HIER.md` in de ZIP.

Wil je dat Studio de webapp zelf bedient zoals in de opname? Kies bij de **eerste** start van een aparte werkplaats `bash Probeer.sh --bewaren --browser`. Hiervoor zijn Node, Bubblewrap, de browserbibliotheken en bij de eerste start de vastgezette downloads nodig. De [instructie voor de controleworker](RUNNERS.md#een-controleworker-met-browserprofiel) beschrijft ook de route zonder internet. Herhaal de gekozen opties bij het heropenen.

## Zelf uitproberen

Gebruik een gewone gebruiker op een afzonderlijk Linux-testsysteem. Vereisten zijn Bash, Git, Python 3.12 of hoger met de standaardbibliotheek, Node.js 22.22 of nieuwer binnen de geteste hoofdlijn, npm, util-linux met `flock`, GNU coreutils, een pakket met CA-certificaten en de PostgreSQL 16-serverprogramma’s `initdb`, `pg_ctl` en `psql`. Een al draaiende PostgreSQL-server is overbodig. De eerste bouw vereist toegang tot de openbare downloadlocaties voor Go, Forgejo, de runner, Go-modules en npm-pakketten.

De snelste route met de uitgepakte ZIP staat in de [uitgavenotities](RELEASE_NOTES.md). Voor de bouw vanaf bron open je in de ZIP de uitgepakte map `bron` met `studio.sh`. Voor de volledige geschiedenis kun je de Git-bundel klonen in een nieuwe map.

```bash
git clone Leon-Development-Studio-0.1.0.bundle leon-studio
cd leon-studio
bash studio.sh starten
```

1. De eerste keer verifieert het script drie vastgelegde downloads en bouwt het de programma’s. Alle verdere proefgegevens staan in een eigen ketenmap. Standaard is dat `.lds` in het project. Een vooraf ingestelde absolute `KETEN` met rechten 0700 heeft voorrang.
2. Open de getoonde lokale HTTPS-URL. Vergelijk in de certificaatdetails de SHA-256 met de vingerafdruk in de terminal. Stop bij verschil. Het tijdelijke installatiecertificaat is zelfondertekend.
3. Meld aan als `beheer` met het eenmalig voor dit lab gegenereerde wachtwoord. De terminal noemt het afgeschermde bestand waarin het staat. Voer het wachtwoord alleen op de gecontroleerde lokale pagina in.
4. Houd de terminal open. **Bij Ctrl+C worden de labdatabases, de Git-dienst en alle tijdelijke projecten verwijderd.** Download eerst de gewenste bestanden. Voor de bewaaroptie gelden de afzonderlijke instructies hieronder.

## Een lokaal testproject bewaren

Start na de bouw met `bash studio.sh bewaren`. In de uitgepakte gebruiksversie kies je vanaf de eerste start `bash Probeer.sh --bewaren`. Stop met **Ctrl+C** en wacht op de melding dat de werkplaats is bewaard. Gebruik bij iedere volgende sessie dezelfde opdracht vanuit dezelfde map. De standaardproef blijft tijdelijk en opent een ander, leeg lab.

Deze optie bewaart onder `$KETEN/werkplaats` de twee databases, Git, certificaten en drie workeridentiteiten. In de ZIP staat de werkplaats onder `.proef/werkplaats`. Het gebruikerswachtwoord uit het afgeschermde bestand blijft geldig. Zet hier uitsluitend verzonnen gegevens in en deel deze map met niemand. Gebruik een eigen account op het testsysteem. Geef een ingetrokken worker alleen via een nieuwe, bewuste koppeling toegang.

Een ontbrekende of gewijzigde sleutel, een verplaatste map of een bezette poort stopt de start. Geef bij een poortconflict de eigen proef tijd om af te sluiten. Laat de bestaande map intact als de inrichting voortijdig is gestopt. Een nieuwe, lege uitpakmap geeft je een afzonderlijke werkplaats. Deze lokale optie vervangt geen back-up. Voor de afgescheiden container zie het [profiel met een eigen gegevensvolume](INSTALL_TRUENAS.md).

De lokale workers krijgen per koppeling 24 uur toegang. Vervang een verlopen of ingetrokken koppeling onder **Runners → Lokale worker vervangen**. Typ de oude naam. De nieuwe worker krijgt dezelfde rol en een nieuwe identiteit. Na vervanging van de bouwwerker maak je per project een [nieuwe runner](RUNNERS.md#een-projectrunner). De oude koppelingen blijven ingetrokken.

## Een eigen formulier maken

Kies **Nieuw project → Sjabloon**. Bij **Uitleenlijst**, **Voorraad** en **Bijdragen** zie je de startvelden vóór het aanmaken. In de werkruimte kun je de namen en soorten aanpassen. Begin met een tekstveld en kies maximaal vijf andere velden. Je kunt ook in een leeg webproject het recept **Formulier en lijst** kiezen.

Geef je project bijvoorbeeld de naam *Buurtatelier*. Begin met *Bijdragen*. Verander het eerste veld in *Workshop*, kies **Veld toevoegen** en voeg *Plekken* als aantal en *Betaald* als ja of nee toe. Laat het voorstel zien en controleer de volgorde. Als je een veld wijzigt, moet je het voorstel bijwerken of loslaten voordat je kunt starten.

Volg de bouw en vrijgave zoals hieronder. Open het webpakket en vul twee proefregels in. Het overzicht telt per kolom alleen de zichtbare resultaten op. Met de zoekbalk filter je de lijst. **Gegevens bewaren of terugzetten** maakt een kopie van alle regels, ook de verborgen regels. Kopieer de geselecteerde tekst zelf naar een privébestand. Bij inlezen voegt de app de regels toe. Een ongeldige regel weigert de hele import. De lijst heeft ruimte voor 200 regels.

In een los geopend webpakket kun je onder **Gegevens bewaren of terugzetten** ook **Download JSON** kiezen. Gebruik bij een volgende start **Kopie uit bestand kiezen**, controleer het aantal regels en kies **Regels inlezen**. Dit kan in de losse app en in de Studio-preview. Het bestand blijft op dit apparaat. Deze actie voegt de regels toe aan de huidige lijst. Begin met een lege lijst om duplicaten te voorkomen.

**Bij het sluiten of verversen van de voorbeeldapp verdwijnen de ingevulde regels.** De keuze voor `--bewaren` bewaart het Studio-project, de bron en de uitgave. De inhoud van je geopende formulier blijft in dat ene venster.

## Van opdracht tot download

1. Kies **Projecten → Nieuw project**. Vul bijvoorbeeld *Mijn takenlijst* in, bekijk het manifest, bevestig en kies **Project maken**. Wacht op **Gesynchroniseerd**.
2. Kies **Runner maken**. Controleer het voorgestelde profiel, bevestig de reservering en kies **Runner aanmaken**. Controleer bij **Runners** of de runner beschikbaar is.
3. Open je project. Kies het recept voor de takenlijst. Geef als opdracht `/goal Houd bij wat je deze week wilt doen.` Voeg eventueel de eis *Een taak toevoegen en afronden* toe door de tekst in een lokaal document te selecteren en **Eis toevoegen** te kiezen. **Plan lezen** accepteert een leesbare PDF of een tekstbestand in UTF-8 met de extensie `.md` of `.txt`. De bestandsgrens is 4 MiB. Een PDF heeft maximaal 64 pagina’s. Per opdracht kun je twaalf eisen kiezen met maximaal 450 tekens per eis. De teller volgt de selectie. Bij het openen van een ander bestand vervalt de vorige selectie.
4. Kies **Bekijk voorstel** voor de eisen, afhankelijkheden, controles en beperkingen. Met **Start volgens plan** leg je deze versie vast. Je kunt ook direct **Start opdracht** kiezen. Het bord toont bronanalyse, uitvoering, bouw, hercontrole en audit. De voortgang blijft zichtbaar als je een andere pagina opent. Bij een blokkade kun je de oorzaak en de betrokken taak opzoeken.
5. Kies **Bekijk preview**. Voeg een taak toe, rond hem af en controleer of hij verdwijnt. Bij een verplichte tweede beoordeling legt een afzonderlijke projectbeoordelaar eerst vast wat er per eis is waargenomen.
6. Kies **Beoordelen**. Leg de bevinding vast. Wijs bij afwijkingen af. Voor vrijgave controleer je de getoonde versie en bevestig je **Proefversie vrijgeven**. Download bij **Uitgaven** het webpakket en uitgiftebewijs. Controleer de SHA-256. Wacht ook op de terugleesbevestiging van Forgejo.

Onder **Eisen → Uitvoeringsplan** kun je het plan teruglezen en als JSON downloaden. De hash van dat bestand staat in het uitgiftebewijs. Na een aanpassing kies je **Voorstel bijwerken** of laat je de koppeling met het eerdere voorstel bewust los.

Voor de ingebouwde webrecepten kun je onder **Grenzen en eisen** de optie **Automatische browserproef vereisen** inschakelen. Daarvoor moet een [controleworker met browserprofiel](RUNNERS.md#een-controleworker-met-browserprofiel) beschikbaar zijn. In het testresultaat open je **Desktop bekijken** of **Telefoon bekijken** om de meting te controleren en de PNG te downloaden. De proef bedient vaste functies. Controleer zelf of de uitkomst aan je eigen eisen voldoet.

Open **Terminal** voor het actuele taaklog. Na de onafhankelijke controle kan een beheerder op de originele herbruikbare runner een [leessessie](RUNNERS.md#een-versie-narekenen-op-de-worker) openen. Typ de projectnaam, kies bijvoorbeeld `herbouw` en vergelijk de uitkomst met de SHA-256 van het gedownloade pakket. Kies daarna **Sessie sluiten**.

De knop **Projectrapport** downloadt één afdrukbaar HTML-bestand. Open het zonder netwerk en gebruik desgewenst de afdrukfunctie van de browser om een PDF te bewaren. Je ziet de bewaarde plannen, taakstatussen, uitgevoerde proeven, oordelen en bestandscontroles per proefuitgave. Onder **Rapport als JSON** staat de projecttoestand voor verdere verwerking. Deel beide alleen met leden van het project.

Kies **Preview** om te wisselen tussen de versies die de technische controles en de afzonderlijke regelcontrole hebben doorlopen. **Bekijk deze versie** opent de gekozen oudere uitgave. De testomgeving verandert pas na een afzonderlijk plaatsingsbesluit.

Voor hulp bij een tekst kun je na het [koppelen van een lokaal programma](PROVIDERS.md#een-vraag-aan-een-lokaal-programma) in het project **Gesprek → Lokaal programma** openen. Wijs zelf een eerdere beurt aan als je een vervolgvraag stelt. Gebruik **Stop antwoord** om die ene beurt te stoppen.

Opdrachten blijven binnen de gekozen recepten voor een takenlijst, teller, informatiepagina, zelf ingedeeld formulier of bestaande webbron. Opdrachttekst geeft geen toegang tot een shell. Bij geïmporteerde bron is het scriptgedrag van de preview beperkt. Voor de afzonderlijk in te schakelen lokale tekstbewerking gelden de voorwaarden in [PROVIDERS.md](PROVIDERS.md).

## Een Linux-image van je webapp controleren

Vink vóór de opdracht **Ook als Linux-image bouwen** aan. Open na de vrijgave **Uitgaven → Linux-image · amd64**. Bewaar het **OCI-archief**, de **Softwarelijst image**, de **Installatiekaart** en het **Wizardprofiel** samen met het uitgiftebewijs.

Kies je TAR-bestand bij **Archief controleren**. De browser rekent de SHA-256 lokaal na. Stop bij een verschil. Open **Velden voor de Custom App-wizard** voor de instellingen die bij deze versie horen. Het getoonde register is een voorbeeld. Studio publiceert of installeert hier niets. Lees ook [de grenzen van de webapp en de proef met twee versies](INSTALL_TRUENAS.md#5-een-webapp-uit-een-project).

## Zelf controleren

```bash
bash studio.sh hulp
bash studio.sh bouwen
bash studio.sh testen --help
```

`bouwen` gebruikt al aanwezige hulpmiddelen en de lockfiles. `voorbereiden` haalt eerst de vastgelegde hulpmiddelen op. `starten` hergebruikt de lokale programma’s. Voer na bronwijzigingen opnieuw `bouwen` uit. De opdracht `testen` verwacht een Git-checkout. Zie [TESTEN.md](TESTEN.md) voor de aanvullende browserinstallatie, afhankelijkheden, testgrenzen en lokale bewijsbestanden.

## Wegwijzer

| Doel | Document |
|---|---|
| Wizardvelden, eerste start en beheer | [Installatie](INSTALL_TRUENAS.md) |
| Koppelen, testen, intrekken en een runner registreren | [Workers en runners](RUNNERS.md) |
| Lokale programma’s, quota, gedelegeerd werk en Multica | [Providers](PROVIDERS.md) |
| Processen, API, Git en opslag | [Architectuur](ARCHITECTURE.md) en [besluiten](docs/adr/README.md) |
| Toegang, dreigingen en incidenten | [Beveiliging](SECURITY.md) en [dreigingsmodel](THREAT_MODEL.md) |
| Behoud van gegevens en diagnose | [Herstel](BACKUP_RESTORE.md) en [problemen oplossen](TROUBLESHOOTING.md) |
| Versies, randvoorwaarden en beschikbaarheid | [Compatibiliteit](COMPATIBILITY.md) en [beperkingen](KNOWN_LIMITATIONS.md) |
| Acceptatie, tests en bewijsketen | [Eisen](REQUIREMENTS.md), [meetwijze](EVIDENCE.md) en [tests](TESTEN.md) |
| Wijzigingen en distributie | [Uitgavenotities](RELEASE_NOTES.md) en [afhankelijkheden](DEPENDENCIES.md) |

Het volledige testrapport en de controlesommen horen bij de uitgave. De bronboom bevat de programma’s waarmee je die metingen zelf kunt herhalen.
