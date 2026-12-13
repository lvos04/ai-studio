# Studio installeren via Custom App

**Doelomgeving voor de proef** is TrueNAS SCALE 25.10.8 met `stable/ix-app` 1.4.11 op x86-64. De webinterface uit de officiële distributie is lokaal doorlopen met Playwright. De aanvraag aan `app.create` is opgevangen in een simulator. Het catalogussjabloon is met de aanvraag gerenderd. Het resulterende containerprofiel is apart gestart en herstart op een lokale Docker-testmachine.

**Daarnaast getest in een eigen VM.** Na installatie op drie lege virtuele schijven is de normale wizard bediend met werkende middleware, een eigen cataloguskopie en een afgeschermd register. De proef omvat een versiewissel via **Edit**, terugkeer, herstart, verwijderen van de testapps en een lege herinstallatie van Studio. De schemawijziging en het herstel uit een versleutelde kopie zijn afzonderlijk gemeten in Docker. Zie [opstelling en herhaling](tests/integratie/truenas/README.md).

**Open** blijven de eigen NAS, een extern register, aangepaste volume-ACL’s en productiebelasting. Deze instructie is voor een afzonderlijk wegwerplab. Gebruik geen bestaande NAS of persoonlijke gegevens als proefomgeving.

## 1. Voorbereiden op een eigen bouwmachine

Gebruik de Git-bundel en de vereisten uit [README](README.md). De beheerlaag bevat de webinterface, de API, PostgreSQL, Forgejo en een gecontroleerde download van de Linux-worker. De uitvoerders horen buiten de beheercontainer. Multica en de programma’s van externe aanbieders zitten er niet in.

```bash
bash studio.sh voorbereiden
export LDS_IMAGE=lds-eigen-proef:0.1.0
bash studio.sh image
docker image inspect "$LDS_IMAGE" --format '{{json .Descriptor}}'
```

Het bouwrecept controleert de hashes van de twee Forgejo-programma’s, gebruikt vastgelegde basisimages en maakt ook `$LDS_IMAGE-worker` en `$LDS_IMAGE-proef`. De laatste twee zijn voor geïsoleerde uitvoerders. Installeer alleen de beheerlaag in dit formulier. Gebruik geen bestaande tag van een andere bouwer. Zie [release-instructies](RELEASE_NOTES.md) voor een lokale export en controle.

De wizard verwacht een **voor het lab bereikbaar register**. Een beheerder moet het gecontroleerde image daar vooraf beschikbaar hebben gemaakt. De meetreeks gebruikt uitsluitend een eigen tijdelijk register. Het openbare voorbeeld `register.invalid` levert geen image op. Gebruik uit het eigen register exact de repository en de manifest- of indexdigest van de gewenste versie. De SHA-256 van het exportbestand, de configuratie van een container en het registermanifest kunnen verschillen. Sla de digest van de vorige uitgave op voor herstel.

De aanvullende proef [met het lokale register](tests/integratie/register.py) gebruikt de aanvraag uit het officiële formulier. Skopeo bewaart de volledige OCI-index, de herkomstverklaring en alle lagen in een tijdelijk [Distribution-register](https://distribution.github.io/distribution/about/configuration/). De proef leest de vaste versie en de afzonderlijke digest via TLS terug. Een onbekende digest moet worden geweigerd. De netwerknaam geldt alleen binnen de geïsoleerde proef. Op de bouwmachine opent de proef geen poort.

## 2. Het formulier

Open **Apps → Discover Apps → Custom App**. De [beschrijving van het formulier](https://www.truenas.com/docs/scale/apps/installcustomappscreens/) en de [versie van het sjabloon](https://github.com/truenas/apps/tree/ca83c6a5a95b0825d1431d02cde121bfaedeb645/trains/stable/ix-app/1.4.11) horen bij de gekozen route. Controleer bij een andere versie de velden opnieuw. De kolom hieronder geeft de lokaal ingevulde waarden. Vervang de twee aangewezen voorbeeldnamen en de digest.

| Veld | Invullen of controleren |
|---|---|
| Application Name | `leon-studio` |
| Repository | `register.invalid:5443/ontwikkeling/leon-studio` vervangen door de eigen proefrepository |
| Tag | `0.1.0@sha256:<64 hextekens>` met de werkelijke registerdigest |
| Pull Policy | Alleen ophalen als het image ontbreekt, waarde `missing` |
| Hostname, Entrypoint, Command | Leeg laten |
| Timezone | `Europe/Amsterdam` |
| Add Environment Variables | Name `LDS_ORIGIN`, Value `https://studio.invalid:8443`. Vervang de hostnaam door de TLS-naam van het lab. Geen slash achteraan. |
| Restart Policy | `Unless Stopped` |
| Disable Builtin Healthcheck, TTY en STDIN | Alle drie uit |
| Devices, Privileged, Capabilities | Geen apparaat, geen extra bevoegdheden, privileged uit |
| Run As Custom User | Uit. De init wisselt zelf van identiteit. |
| Host Network | Uit |
| Add Ports | `Published`, Host Port `8443`, Container Port `8443`, Protocol `TCP`. Host IPs bleef in de offline proef leeg. |
| Networks, DNS en Labels | Geen extra waarden |
| Portal Configuration → Add | Name `Web UI`, Protocol `HTTPS`, Use Node IP uit, Host dezelfde TLS-hostnaam, Port `8443`, Path `/` |
| Add Storage | Type `ixVolume`, Read Only uit, Mount Path `/data`, Dataset Name `studio`, ACL uit |
| Enable Resource Limits | Aan, CPUs `2`, Memory (in MB) `4096` |
| GPU | Geen toewijzing |

Kies een vrije hostpoort en een eigen DNS-naam vóór de eerste start. Wijzig bij een andere hostpoort ook de URL in `LDS_ORIGIN` en de portalpoort. Houd de containerpoort op 8443. Beperk bereikbaarheid van de beheerpoort vooraf tot het testsegment. Een leeg hostadresveld garandeert geen netwerkgrens. Publiceer PostgreSQL, Forgejo, de webhook en hostbeheer nergens. Er is geen afzonderlijke Git-SSH-poort. Het gecontroleerde sjabloon zet het beheerde ixVolume intern om in een padkoppeling. Kies zelf geen hostpad.

Kies **Install** alleen in een gemachtigde testomgeving. De formulierproef stopt bij de aanvraag. In de VM haalt de middleware het image zelf op en publiceert de poort in het afgeschermde testnet. Wacht daar op **Running** en controleer de portal.

De interface kan waarschuwen dat de beveiligingsoptie `no-new-privileges` ontbreekt. Het formulier stelt dit niet voor de hele container in. Studio beperkt de eigen processen bij het starten. In de container toonde de controle `NoNewPrivs: 1` voor PID 1 en de drie diensten. Dat resultaat dekt geen apart geopende consoleprocessen of losse gezondheidscontrole. Beperk ook de beheerrechten in het lab.

## 3. Eerste start

1. Controleer de healthcheck in **Apps → Installed**. Init controleert de procesrechten, het opslagpad, de databaseversie en de beschikbare ruimte. PostgreSQL draait als `postgres`, Forgejo als `smid` en de beheerlaag als `studio`. Het startproces heeft beperkte rechten voor mappen, identiteiten en afsluiting. De drie diensten hebben geen effectieve Linux-capabilities.
2. Open via de [containerknop Shell](https://www.truenas.com/docs/scale/25.10/scaleuireference/apps/) uitsluitend de console **in de app**. Kies bij voorkeur de identiteit `studio` als het scherm dat toelaat. Gebruik geen hostterminal. Zorg dat niemand meekijkt of de sessie opneemt.
3. Voer `lds-studio vingerafdruk` uit. Vergelijk de getoonde SHA-256 met het openbare certificaat in de browser. Controleer ook hostnaam en einddatum. Stop bij verschil. Het lokaal aangemaakte certificaat geldt drie maanden. Plan vervanging vóór de vervaldatum.
4. Lees in dezelfde afgeschermde containerconsole de initiële code met `cat /data/studio/startcode`. Zet hem nooit in een ticket, opdracht, logboek of screenshot. Open de portal en kies een beheerlogin van 3 tot 40 tekens die begint met een kleine letter. Toegestaan zijn kleine letters, cijfers, punt, liggend streepje en lage streep. Gebruik een unieke wachtzin van minstens 14 tekens.
5. Activeer binnen 30 minuten. Na activatie verdwijnt het codebestand. Bij verlopen van een ongebruikte code geeft een herstart zonder bestaand eigenaarsaccount een nieuwe code. Dezelfde route kan een bestaande eigenaar niet vervangen.
6. Ga onder **Instellingen** de versie, opslag, synchronisatie en capaciteit na. **Runners → Worker koppelen** levert het afzonderlijke [workerpakket](RUNNERS.md). Voor een project zijn ten minste de rollen maker, bouw en audit nodig. De installatiewizard maakt geen VM aan.
7. Maak één proefproject en vergelijk na een gecontroleerde herstart de projectversie, opdracht en sessie. Test daarna [bewaren en herstellen](BACKUP_RESTORE.md) op een apart leeg volume. Zet de installatie bij een onbewezen herstelpad niet in voor belangrijk werk.

## 4. Optionele beheerdersbestanden

Alle paden zijn absoluut in de container. Geef alleen bestandsnamen mee via de omgeving. Gevoelige bestanden vereisen een afzonderlijke gecontroleerde voorziening met juiste eigenaar en rechten. Het standaardformulier in de proef voorziet die extra bestanden niet. Laat de variabelen dan weg.

| Variabele | Betekenis |
|---|---|
| `LDS_TLS_CERT` en `LDS_TLS_KEY` | Een eigen certificaatketen en bijbehorende sleutel als paar. De hostnaam moet kloppen. |
| `LDS_MASTER_FILE` | Afzonderlijke versleutelingssleutel voor de tweede factor. Zonder sleutel blijft de optie uit. |
| `LDS_TRUST_FILE` | Alleen de publieke verificatiesleutel voor ondertekende uitgaven. Na activering is de vingerafdruk vastgelegd. |
| `LDS_IMPORTS_FILE` | Door de beheerder beperkte bronnen en verwijzingen naar leesrechten. |
| `LDS_LOCAL_RUNTIME_FILE` | Gecontroleerde lokale programma-inventaris voor een afzonderlijke tekstworker. |
| `LDS_HEALTH_FILE` | Optioneel lokaal signaal van de testomgeving. Bij een geconfigureerd maar ontbrekend of verlopen signaal stopt nieuwe toewijzing. |

De webapp heeft geen sleutel voor TrueNAS, geen toegang tot de Docker-socket en geen functie om de actieve Studio te vervangen. Zie [problemen oplossen](TROUBLESHOOTING.md) als de container een onveilig of onvolledig profiel weigert.

## 5. Een webapp uit een project

Gebruik de kaart bij de specifieke uitgave. De velden hierboven gelden voor Studio zelf. Een statische webapp van een gebruiker heeft een ander profiel, zonder gegevensvolume of beheerpoort. Doe de proef alleen in een eigen afgeschermd lab met testgegevens. In de VM volgde na de afzonderlijke profielproef een installatie met dit formulier. De browser heeft de teller bediend, de informatiepagina geopend en de teller na terugkeer opnieuw gebruikt.

1. Controleer het archief in **Uitgaven → Linux-image · amd64** met **Archief controleren**. Vergelijk ook de manifestdigest, het versienummer en de hash van het wizardprofiel met het vertrouwde uitgiftebewijs.
2. De voorbeeldrepository in het profiel hoort bij een tijdelijk, afgezonderd register. Controleer bij gebruik van een eigen labregister eerst of de tag en de digest daar naar exact dezelfde getoetste inhoud verwijzen. Een tag kan later wijzigen. Bewaar ook het originele archief.
3. De [installatiekaart](internal/webimage/profiel.go) vermeldt voor dit profiel één CPU, 128 MB in de wizard, gebruiker en groep 16324 en TCP van hostpoort 18080 naar containerpoort 8080. Controleer de beschikbaarheid van de poort, toegang tot het lab en de isolatie. Het formulier laat een halve CPU toe, maar het sjabloon weigert dit. De aparte, strengere Docker-proef kan wel met een halve CPU starten.
4. Houd uitgebreide rechten, hostnetwerk, hostpaden en apparaten uit. De dienst gebruikt geen blijvende opslag en heeft zelf geen TLS of aanmelding. Beperk de bereikbaarheid tot de eigen testomgeving. Controleer de status op `/healthz` en bedien de hoofdfunctie.
5. Bewaar voor iedere wissel de vorige gecontroleerde kaart en digest. Bewaar eventueel ingevoerde lijstgegevens met de kopieerfunctie van de webapp. Test na de wissel de status en hoofdfunctie opnieuw. Keer bij een afwijking terug naar de oude digest. Verwijder bij afronding alleen de eigen testinstantie en controleer de poort.

Het [testverslag](TESTEN.md#van-webapp-naar-installatieprofiel) beschrijft de geautomatiseerde proef met twee uitgaven, de registercontrole en de terugkeer in Docker.
