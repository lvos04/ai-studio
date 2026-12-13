# Studio installeren met het Custom App-formulier

Dit profiel is voor een nieuwe, afgeschermde proef op x86-64. De beheerapp bevat Go, de webinterface, PostgreSQL 18 en Forgejo. De uitvoerders blijven afzonderlijke diensten. Je hebt alleen de webinterface van TrueNAS en een browser nodig voor de beheerapp.

## Voor je begint

- Zorg dat een beheerder het getoetste beheerimage in een bereikbaar register heeft klaargezet. Vraag om repository, tag en **registerdigest**. De lokale testtag is geen publicatie. Gebruik geen digest van een downloadarchief.
- Kies een eigen DNS-naam, vrije hostpoort en een netwerk dat alleen voor de proef bereikbaar is. Onderstaande namen eindigen op `.invalid` en moeten worden vervangen.
- Bewaar bij een wissel de vorige digest en instellingen. Houd het oude profiel met `/data` en gescheiden Linux-gebruikers apart. Koppel zo'n volume nooit aan dit profiel en wijzig de eigenaar ervan niet.
- Gebruik uitsluitend fictieve gegevens. Een echte installatie in de wizard met ZFS is nog niet aangetoond voor deze versie.

## 1. Eén eigen dataset

1. Kies **Datasets → Add Dataset**. Maak een lege dataset voor uitsluitend deze app. Kies **Apps** en controleer bij de geavanceerde instellingen **ACL Type NFSv4** en **ACL Mode Passthrough**. Controleer de overgenomen rechten vóór gebruik. De [datasetpresets](https://www.truenas.com/docs/scale/25.04/scaletutorials/datasets/datasetsscale/) kunnen ook rechten van de ouder overnemen.
2. Open **Permissions → Edit ACL** voor alleen dit nieuwe doel. Behoud beheer door de bevoegde beheerder. Geef gebruiker `apps` (568) **Modify** op de dataset en waar nodig doorlooprecht op de bovenliggende mappen. Beperk dit tot deze map met **No Inherit**. Controleer ook bestaande groepsregels van de preset. Verwijder overbodige brede toegang op het lege doel en voorkom dat extra benoemde gebruikers of groepen lees- of schrijfrechten erven in de private submappen. Gebruik geen gedeeld SMB- of NFS-pad. Laat de NFSv4-ACL intact en pas niets recursief toe.
3. Bewaar en controleer het gekozen pad. Laat **Force** en **Strip ACL** ongemoeid. Studio verandert de rechten op de dataset zelf niet. De eigen mappen `lds` en `secrets` moeten onder 568 met modus 0700 kunnen ontstaan, private bestanden met 0600. De POSIX-modus toont niet alle NFSv4-regels. De controle van de effectieve rechten in de [ACL-editor](https://www.truenas.com/docs/scale/datasets/permissions/configuringacls/) blijft belangrijk.

Start alleen op een eigen dataset die niet aan andere apps met dezelfde identiteit is gekoppeld. De drie processen delen hier één Linux-identiteit. De twee databasegebruikers hebben afzonderlijke rechten en wachtwoorden. Bestandsisolatie tussen processen met dezelfde UID is beperkt. De beheerapp krijgt geen toegang tot hostbeheer, apparaten of andere datasets.

## 2. Apps → Discover Apps → Custom App

De [velden voor SCALE 25.10](https://www.truenas.com/docs/scale/25.10/scaleuireference/apps/installcustomappscreens/) kunnen op andere versies anders heten. Kies het formulier en vul de volgende waarden in.

| Onderdeel | Waarde |
|---|---|
| Application Name | `ai-studio` |
| Repository en Tag | Eigen beheerrepository en `<tag>@sha256:<registerdigest>`. Pull Policy **Only pull if not present** |
| Hostname, Entrypoint, Command | Leeg |
| Timezone en Restart Policy | `Europe/Amsterdam` en **Unless Stopped** |
| Environment Variables | `LDS_ORIGIN` met bijvoorbeeld `https://studio.invalid:8443`. Geen pad of afsluitende slash. De activeringswaarde voor de eerste eigenaar volgt later. Laat alle velden voor koppelingen weg |
| Disable Builtin Healthcheck, TTY en STDIN | Alle drie uit |
| Security Context → Custom User | Aan, **User ID 568** en **Group ID 568**. Controleer beide na opslaan |
| Devices, GPU, Privileged en Capabilities | Geen toewijzingen of extra rechten, privileged uit |
| Host Network | Uit. Geen Docker-socket, extra netwerken of interne poorten publiceren |
| Ports | **Published**, TCP, vrije hostpoort naar containerpoort **8443**. Beperk bereikbaarheid tot het eigen testnet |
| Portal | **Web UI**, HTTPS, Use Node IP uit, dezelfde DNS-naam en hostpoort als `LDS_ORIGIN`, pad `/` |
| Storage | Eén **Host Path**. Selecteer de eigen dataset via de mapkiezer. Mount Path **`/appdata`**, Read Only uit. Laat **Enable ACL** bij deze koppeling uit omdat de rechten al op de dataset staan |
| Resource Limits | Begin met 2 CPU's en 4096 MB geheugen. Houd ruimte voor databases, Git en kopieën |

Kies **Install**. Open **Installed → ai-studio → Edit** en controleer identiteit, volume, digest en poort. Controleer in **Logs** of de app wacht op private opslag. Bij een wachtmelding controleer je de ACL van het gekozen doel. Studio probeert het elke vijf seconden opnieuw. Corrigeer een verkeerde koppeling via **Edit**. Wis bij een fout geen bestaande gegevens.

## 3. Eerste eigenaar zonder console

1. Gebruik de vertrouwde TrueNAS-beheersessie. Zoek in **Apps → Installed → Logs** de SHA-256 van het publieke TLS-certificaat. Controleer in de browser vóór invoer de overeenkomst met het certificaat van de portal, de naam en de geldigheidsduur. Stop bij verschil. Het ingebouwde certificaat is zelfondertekend en drie maanden geldig. Gebruik bij voorkeur een reeds vertrouwde keten met de [optionele TLS-bestanden](INSTALL_TRUENAS.md#4-optionele-beheerdersbestanden).
2. Open **Activeren via TrueNAS Apps → Nieuwe startcode maken**. Bewaar de privéstartcode tijdelijk in een wachtwoordkluis. De browser berekent een afzonderlijke controlewaarde voor dit certificaat. Een bezoeker kan hiermee pas activeren als een beheerder de bijbehorende waarde in TrueNAS opslaat.
3. Open in een ander venster **Installed → Edit → Environment Variables**. Voeg `LDS_ACTIVATION_SHA256` toe met **uitsluitend de controlewaarde** van 64 tekens. Deel geen privéstartcode of wachtwoord, ook niet via logs. Sla op en wacht op de herstart.
4. Open de portal opnieuw. Controleer het certificaat opnieuw. Vul binnen 30 minuten de privéstartcode, een beheerdersnaam en een unieke wachtzin van minstens 14 tekens in. Kies **Studio activeren**. Een gebruikte code werkt geen tweede keer. Bij verlopen vóór de eerste activering maak je een nieuwe code en vervang je de controlewaarde.
5. Verwijder de controlewaarde via **Edit** en wis de tijdelijke privéstartcode. Meld na herstart opnieuw aan. Controleer onder **Instellingen** de installatie. Maak een proefproject en controleer de synchronisatie met Git.

## 4. Controles en koppelingen

| HTTPS-pad | Betekenis |
|---|---|
| `/healthz` | De API kan de database bereiken. Bij database-uitval volgt 503 |
| `/readyz` | Na de migraties zijn database, geconfigureerde Git-dienst en schrijfbare eigen opslag beschikbaar. HTTP 200 of 503 |
| `/lifecycle/v1/status` | Dezelfde controle met app-identiteit, versie, mogelijkheden, portaalpad, meettijd en globale foutcategorie |
| `/` | Aanmelding en webinterface |

De ingebouwde controle loopt elke 30 seconden met een startperiode van 75 seconden. Geef bij herhaalde fouten geen extra rechten. Controleer eerst opslag, vrije ruimte, databaseversie en certificaat. Uitval van een optionele dienst verandert de lokale startcontrole niet.

Onder **Integraties → Koppelingen** kan de eigenaar de eigen API-key kopiëren, vernieuwen of intrekken. Vul bij **Centrale Hub** of **Local AI Engine** de HTTPS-URL en de API-key van die dienst in. Neem voor de Centrale Hub ook de verplichte **Hub-vingerafdruk** over uit je vertrouwde Hub-sessie. Kies **Verbinding testen en koppelen**. Er zijn geen koppelvariabelen, handmatige sleutelbestanden of herstarts nodig. De Gateway en het hardwarebeheer blijven optioneel. Zie [berichten, bediening en beperkingen](docs/INTEGRATIES.md). Alle koppelingen mogen leeg blijven. Bij **Runners → Worker koppelen** krijg je de afzonderlijke pakketten voor maker, bouw en audit. De uitvoering vereist nog een eigen geïsoleerde [workeromgeving](RUNNERS.md). De wizard start die omgeving niet.

## 5. Bijwerken en terugkeren

Stop de app via **Installed → Stop**. Maak via **Datasets** een koude momentopname van de volledige eigen dataset. Bewaar ook een versleutelde kopie apart. Start nooit twee schrijvers op dezelfde data. Houd de vorige instellingen bij de momentopname. Wijzig via **Edit** uitsluitend de gecontroleerde digest voor de nieuwe versie. Controleer de portal, de drie controles, projectversie, opdracht en downloadhash na starten en na een herstart.

Bij een fout stop je de app. Gebruik bij een gewijzigde database of ongelijk schema een **kloon naar een apart leeg doel** van de koude momentopname met de bijbehorende oude digest. Laat het oorspronkelijke doel intact. Houd de kloon afgeschermd, ook voor uitgaand verkeer. Een ZFS-kloon kopieert identiteiten, sessies en vertrouwen. Trek oude koppelingen in en valideer toegang en herstel afzonderlijk vóór gebruik. De versleutelde containerproef met 568 herstelt op een leeg volume en bewaart de Hub-koppeling buiten het archief. Deze kluisprocedure heeft nog geen eigen herstelknop in de wizard. Een volledige herstelproef met ZFS en intrekking blijft open.

De wizardkaart bij **Uitgaven** geldt voor een statische [projectapp](INSTALL_TRUENAS.md#5-een-webapp-uit-een-project) met een eigen poort en profiel. Installeer die nooit over de beheerapp heen.
