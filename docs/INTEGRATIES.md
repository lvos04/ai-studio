# Studio als zelfstandige werkplaats

Kies als eigenaar **Integraties → Koppelingen**. Laat alle velden leeg voor een zelfstandige installatie. Sla per kaart één wijziging op. **Nu controleren** ververst de metingen. Studio controleert ingestelde diensten ook elke minuut op de achtergrond. Een meting ouder dan drie minuten geldt bij het ophalen als onbekend. De datum naast de status is het meetmoment. Een fout bij een optionele dienst blokkeert geen webrecept of lokale aanmelding.

De instellingen vereisen een lokale eigenaarssessie. Bij wijzigingen controleert Studio het CSRF-token en moet `Origin` exact overeenkomen met de HTTPS-naam en poort van het verzoek. Gebruik uitsluitend bekende lokale diensten. Studio controleert de bestemming opnieuw bij het verbinden, weigert publieke bestemmingen en doorverwijzingen en gebruikt geen omgevingsproxy. Gebruik DNS-namen, een basisadres zonder pad en voor HTTPS een vertrouwde certificaatketen. Plak geen toegangsgegevens in een adres. Beperk uitgaand verkeer ook op netwerkniveau. Een lokale dienst kan zelf externe verbindingen maken.

## Eigen API-key

Kies **API-key kopiëren**. Bij het eerste gebruik maakt Studio een willekeurige sleutel aan. De ontvangende app kan met die sleutel alleen de status opvragen via `GET /v1/integrations/status`. Gebruik één header, `X-API-Key` of `Authorization` met het schema `Bearer`. Een geldige sleutel geeft HTTP 200. Een ontbrekende, vervangen of ingetrokken sleutel geeft HTTP 401. Deze sleutel verleent geen toegang tot projecten of beheer.

Met **Vernieuwen** vervang je na bevestiging de sleutel direct. Kopieer hem daarna opnieuw naar de andere app. Met **Intrekken** vervalt de toegang. Alleen de eigenaar kan deze acties uitvoeren. De gewone status bevat geen sleutels. Als de browser kopiëren blokkeert, verschijnt de sleutel maximaal 30 seconden in een selecteerbaar veld. Wis je klembord na gebruik.

## Centrale Hub

1. Maak voor `ai-studio` een eenmalige API-key in de Centrale Hub aan. Gebruik de inschrijfsleutel met het voorvoegsel `enr_`. Gebruik geen beheerderssleutel.
2. Vul **URL** en **API-key** in. Neem de verplichte **Hub-vingerafdruk** over uit je vertrouwde Hub-sessie en kies **Verbinding testen en koppelen**. Studio controleert de TLS-keten en vergelijkt de berekende vingerafdruk met je invoer. Bij een afwijking weigert Studio de koppeling.
3. Studio slaat de koppeling eerst atomair op en vraagt daarna de Hub om bevestiging. Blijft de bevestiging uit, dan probeert Studio het opnieuw met het opgeslagen diensttoken. Met **Nu controleren** kun je dit ook zelf starten.
4. Het formulier verschijnt uitsluitend vóór de eerste koppeling. Ontkoppelen, intrekken en opnieuw koppelen gaan via de Centrale Hub. De eerste koppeldatum blijft bewaard.

### Contractgrens

[De herkomst](../packages/contracts/HERKOMST.json) legt de centrale bron voor contract 1.5 en Peil vast. De toevoegingen voor tv-apparaten geven de Studio-dienst geen apparaatrechten. De inschrijving gebruikt het bestaande antwoordformaat 1.3. De [OpenAPI-beschrijving](../packages/contracts/openapi.json) bevat ook de Studio-routes.

| Richting | Bericht en beperking |
|---|---|
| Studio → Hub | `POST /api/v1/services/enroll` met app-identiteit, versie, portaaladres, publieke Ed25519-sleutel en één code. Controle van antwoord, doelgroep en zelf berekende sleutelsetvingerafdruk. Bevestiging via `GET /api/v1/services/self` met het verkregen diensttoken |
| Studio → Hub | `POST /api/v1/monitoring/heartbeat` met UTC-meettijd, interval, status, wachtrij, aantal actieve taken en waar beschikbaar tijden van worker en afgeronde taak. De Hub ontdubbelt op meettijd. Er is geen overdracht van projecten, bron, vragen, logregels of gebruikerssessies |
| Hub → Studio | `GET /connector/v1/discover`, `health` en `hub-link` vereisen een ondertekende dienst-JWT met de gepinde sleutel, juiste doelgroep en registratie, rol `service` en maximaal 120 seconden geldigheid. Een inkomend diensttoken verleent geen recht. Elke reactie draagt een trace-ID |
| Hub → Studio | Alleen `POST /connector/v1/hub-link/unlink` kan de koppeling beëindigen. Een UUID als herhaalsleutel is vereist. Studio bewaart gebruikte JWT-identificaties van mutaties tot na verval. Na ontkoppeling verliezen ook eerdere leesrechten hun werking. Overige connectorfuncties antwoorden na authenticatie met 501 |
| Eigenaar → Studio | `GET` en `POST /v1/integrations` voor bediening en controle. `POST /v1/local-ai` voor een tijdelijke tekstvraag. Geen projecttoegang voor de Hub |

Studio versleutelt de registratie en de API-keys met AES-GCM. In het wizardprofiel staan de kluis en de afzonderlijke installatiesleutel in `/appdata/secrets`. Behoud de volledige dataset tijdens updates. Wie de hele dataset kan lezen, kan ook de kluis ontsleutelen. De koude export sluit deze map uit. Controleer oude toegangsrechten bij herstel. Bij onleesbare instellingen blijven de verbindingen uit.

Een 401 telt pas na een tweede 401 op `services/self` als intrekking. Studio blokkeert dan direct het vertrouwen en probeert een mislukte opslag opnieuw. Na iedere herstart vereist Studio een nieuwe bevestiging van de Hub voordat het dienstmachtigingen accepteert. Bij ontkoppeling annuleert Studio de lopende rapportage en wacht het op de beëindiging ervan.

Volledige interoperabiliteit, centrale sleutelrotatie, de centrale installatiecatalogus, automatische inschrijving via omgevingsvariabelen en een duurzame gebeurtenissenwachtrij zijn niet aangetoond. De huidige koppeling rapporteert actuele metingen. Gemiste meetintervallen worden niet achteraf ingevuld.

## Leon Gateway

Gebruik [het lokale registratievoorbeeld](../packaging/gateway/ai-studio.json). Vervang de twee voorbeeldnamen door de eigen upstream en portal. Behoud `kind=admin`, `access_mode=local_only`, TLS, toegangscontrole en het hoofdpad `/`. De Gateway moet het doel zelfstandig toelaten. Studio publiceert niets. De statische catalogus van de Gateway is in deze opdracht ongewijzigd.

- Kies bij voorkeur TLS-doorgifte met exact dezelfde naam, poort en certificaat als de directe route. Laat het proxyveld dan leeg.
- Voor een HTTP-proxy met TLS naar Studio configureer je het precieze privé-adres van de directe tussenserver. Behoud `Host` en `Origin`. Laat de proxy de velden `X-Forwarded-Proto` (https), `X-Forwarded-Host` (naam en poort van de portal) en `X-Forwarded-For` (één afzender) **vervangen**. Stuur geen keten of extra `Forwarded` mee. De app gebruikt het gecontroleerde afzenderadres voor de aanvraaglimiet. Koppen van andere afzenders krijgen geen vertrouwen.
- Laat de beveiligde hostcookie, CSRF, streaming van `/v1/events` en downloadgroottes intact. Schakel buffering en caching voor gebeurtenissen uit. Test het directe pad vóór een wijziging. Een afwijkend eindcertificaat kan de certificaatcontrole van een worker blokkeren.

## Lokale teksthulp en rekenruimte

Vul bij **Local AI Engine** de lokale HTTPS-URL en de API-key van de tekstdienst in. Kies **Verbinding testen en koppelen**. Studio stuurt de sleutel als Bearer-token mee naar `GET /v1/models` en kiest de eerste vermelding. Als de controle mislukt, blijft de vorige instelling behouden. De sleutel gaat alleen naar de geconfigureerde tekstdienst, ook bij `POST /v1/chat/completions`. Kies **Teksthulp ontkoppelen** om het adres en de opgeslagen sleutel te verwijderen. Loopback is alleen beschikbaar in het expliciete lokale testlab.

Bij een nieuw webproject verschijnt onder **Gesprek → Lokale teksthulp** een tijdelijke vraag. Studio controleert de projectversie, de actuele sessie, de noodstop en de capaciteit. Alleen de gekozen vraag van maximaal 500 bytes gaat naar `POST /v1/chat/completions`. Eén beurt tegelijk, maximaal 512 uitvoertokens en 25 seconden voor de aanvraag. Een onvolledig antwoord, een te lange tekst of een gewijzigde projectversie wordt geweigerd. Het antwoord is tekst, voert niets uit en wordt niet in de gespreksgeschiedenis bewaard. Stoppen annuleert de aanvraag. Er is geen betaalde uitwijkroute.

Het veld **Hardware en GPU** is optioneel. Het betreft een **lokale adapterproef**. Voor Studio is in de onderzochte Hub geen algemene reserveringsroute gepubliceerd. Gebruik hier alleen een adapter die de volgende afspraken ondersteunt. Laat dit veld anders leeg.

| Aanroep | Verwachting |
|---|---|
| `GET /readyz` | 200 met `status` gelijk aan `ok` of `ready`. Dit toont uitsluitend bereikbaarheid |
| `POST /v1/leases` | `app_id=ai-studio`, `workload=text`, `ttl=30`. De adapter levert 201, een UUID in `id` en UTC-eindtijd `expires_at` met nog minstens 20 seconden ruimte |
| `DELETE /v1/leases/{id}` | Vrijgave na antwoord, fout of annulering. Bij uitval begrenst de adapter de reservering via de vervaltijd |

Een beurt bij de tekstserver duurt maximaal 15 seconden. Studio verlengt de reservering niet. Bij een ontbrekende of geweigerde reservering gaat de vraag niet naar de tekstserver. De eigen webrecepten en de lokale drukbewaking blijven werken. GPU-keuze, prioriteiten en eventuele toestemming voor terugval naar CPU horen bij de beheerder van de adapter. Studio krijgt geen apparaat toegewezen.
