# Studio installeren op TrueNAS

**Nieuw profiel voor V2/V3** · Gebruik de [volledige Custom App-handleiding](CUSTOM_APP.md). Het formulier gebruikt Custom User 568:568, een eigen Apps-dataset op `/appdata`, HTTPS en een eerste aanmelding via de browser. Bewaar bestaande installaties met `/data` afzonderlijk.

### Voor de bouwer

Maak op de afgeschermde bouwmachine met de vastgelegde gereedschappen alleen het nieuwe beheerimage. De beheerder die het formulier invult heeft hiervoor geen terminal nodig.

```bash
bash studio.sh voorbereiden
LDS_IMAGE=ai-studio:v3-test bash studio.sh wizard-image
```

De laatste inspectieregel moet eindigen op `568:568`. Het standaarddoel van de Dockerfile heet `wizard`. De oude opdracht `image` kiest expliciet het eerdere doel `beheer` en bouwt ook de twee losse uitvoerders.

## Bestaand profiel voor het oorspronkelijke VM-lab

De volgende historische metingen en bouwinstructies gelden voor het gescheiden profiel met `/data`. De uitkomsten zijn niet overdraagbaar op 568.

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

Volg voor een nieuwe installatie de [velden voor Custom App](CUSTOM_APP.md). Gebruik alleen de beheerlaag. Laat de drie workerrollen buiten de app. De oude VM-proef gebruikte een ixVolume op `/data`, zonder Custom User. Het image ondersteunt dit oude startpad afzonderlijk. Geef een bestaand ixVolume nooit een nieuwe identiteit via Edit.

## 3. Eerste start

Controleer het publieke certificaat, maak in de browser een privéstartcode en sla uitsluitend de controlewaarde in **Apps → Edit** op. De [activeringsstappen](CUSTOM_APP.md#3-eerste-eigenaar-zonder-console) gelden voor het profiel met 568. De SHA-256 van het publieke certificaat verschijnt in het app-log. De controles staan op `/healthz`, `/readyz` en `/lifecycle/v1/status`.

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
