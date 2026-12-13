# Studio als zelfstandige werkplaats

Kies als eigenaar **Integraties → Koppelingen**. Laat alle velden leeg voor een zelfstandige installatie. Sla per kaart één wijziging op. **Nu controleren** ververst de metingen. Studio controleert ingestelde diensten ook elke minuut op de achtergrond. Een meting ouder dan drie minuten geldt bij het ophalen als onbekend. De datum naast de status is het meetmoment. Een fout bij een optionele dienst blokkeert geen webrecept of lokale aanmelding.

De instellingen vereisen de lokale eigenaarssessie en CSRF-controle. Gebruik uitsluitend bekende lokale diensten. Studio controleert de bestemming opnieuw bij het verbinden, weigert publieke bestemmingen en doorverwijzingen en gebruikt geen omgevingsproxy. Gebruik DNS-namen, een basisadres zonder pad en voor HTTPS een vertrouwde certificaatketen. Plak geen toegangsgegevens in een adres. Beperk uitgaand verkeer ook op netwerkniveau. Een lokale dienst kan zelf externe verbindingen maken.

## Centrale Hub

1. Maak voor `ai-studio` in de Hub een korte koppelcode of inschrijftoken aan. Noteer de vingerafdruk van de sleutelset via je vertrouwde Hub-sessie.
2. Voer het lokale HTTPS-basisadres, de vingerafdruk en de code in. Kies **Hub koppelen**. Controleer of de statusrapportage is bevestigd. Bij uitval blijft de koppeling bewaard en volgt een nieuwe meting. Bij een afwijkende vingerafdruk stopt het inschrijven. Controleer de dienst en maak zo nodig een nieuwe code aan.
3. Trek bij vervanging de registratie in de Hub in. Je kunt ook **Lokaal ontkoppelen** kiezen en de registratie daarna in de Hub intrekken. Koppel opnieuw met een verse code. Verouderde of vervangen sleutels krijgen geen stilzwijgend vertrouwen.

### Contractgrens

[De herkomst](../packages/contracts/HERKOMST.json) legt de centrale bron voor contract 1.5 en Peil vast. De toevoegingen voor tv-apparaten geven de Studio-dienst geen apparaatrechten. De inschrijving gebruikt het bestaande antwoordformaat 1.3. De [OpenAPI-beschrijving](../packages/contracts/openapi.json) bevat ook de Studio-routes.

| Richting | Bericht en beperking |
|---|---|
| Studio → Hub | `POST /api/v1/services/enroll` met app-identiteit, versie, portaaladres, publieke Ed25519-sleutel en één code. Controle van antwoord, doelgroep en zelf berekende sleutelsetvingerafdruk. Bevestiging via `GET /api/v1/services/self` met het verkregen diensttoken |
| Studio → Hub | `POST /api/v1/monitoring/heartbeat` met UTC-meettijd, interval, status, wachtrij, aantal actieve taken en waar beschikbaar tijden van worker en afgeronde taak. De Hub ontdubbelt op meettijd. Er is geen overdracht van projecten, bron, vragen, logregels of gebruikerssessies |
| Hub → Studio | `GET /connector/v1/discover`, `health` en `hub-link` vereisen een ondertekende dienst-JWT met de gepinde sleutel, juiste doelgroep en registratie, rol `service` en maximaal 120 seconden geldigheid. Een inkomend diensttoken verleent geen recht. Elke reactie draagt een trace-ID |
| Hub → Studio | Alleen `POST /connector/v1/hub-link/unlink` kan de koppeling beëindigen. Een UUID als herhaalsleutel is vereist. Studio bewaart gebruikte JWT-identificaties van mutaties tot na verval. Na ontkoppeling verliezen ook eerdere leesrechten hun werking. Overige connectorfuncties antwoorden na authenticatie met 501 |
| Eigenaar → Studio | `GET` en `POST /v1/integrations` voor bediening en controle. `POST /v1/local-ai` voor een tijdelijke tekstvraag. Geen projecttoegang voor de Hub |

Het wizardprofiel bewaart de registratie en het lokale sleutelmateriaal in `/appdata/secrets`, buiten de database. Bij onleesbare instellingen blijven de verbindingen uit. Een 401 telt pas na een tweede 401 op `services/self` als intrekking. Volledige interoperabiliteit, centrale sleutelrotatie, de centrale installatiecatalogus, automatische inschrijving via omgevingsvariabelen en een duurzame gebeurtenissenwachtrij zijn niet aangetoond. De huidige koppeling rapporteert actuele metingen. Gemiste meetintervallen worden niet achteraf ingevuld.

## Leon Gateway

Gebruik [het lokale registratievoorbeeld](../packaging/gateway/ai-studio.json). Vervang de twee voorbeeldnamen door de eigen upstream en portal. Behoud `kind=admin`, `access_mode=local_only`, TLS, toegangscontrole en het hoofdpad `/`. De Gateway moet het doel zelfstandig toelaten. Studio publiceert niets. De statische catalogus van de Gateway is in deze opdracht ongewijzigd.

- Kies bij voorkeur TLS-doorgifte met exact dezelfde naam, poort en certificaat als de directe route. Laat het proxyveld dan leeg.
- Voor een HTTP-proxy met TLS naar Studio configureer je het precieze privé-adres van de directe tussenserver. Behoud `Host` en `Origin`. Laat de proxy de velden `X-Forwarded-Proto` (https), `X-Forwarded-Host` (naam en poort van de portal) en `X-Forwarded-For` (één afzender) **vervangen**. Stuur geen keten of extra `Forwarded` mee. De app gebruikt het gecontroleerde afzenderadres voor de aanvraaglimiet. Koppen van andere afzenders krijgen geen vertrouwen.
- Laat de beveiligde hostcookie, CSRF, streaming van `/v1/events` en downloadgroottes intact. Schakel buffering en caching voor gebeurtenissen uit. Test het directe pad vóór een wijziging. Een afwijkend eindcertificaat kan de certificaatcontrole van een worker blokkeren.

## Lokale teksthulp en rekenruimte

Stel als eerste keuze het basisadres van de lokale OpenAI-compatibele tekstserver in. De onderzochte zoekdienst is zelf een afnemer van dit protocol. Kies dus de **tekstserver achter de zoekdienst** als de zoekdienst deze routes niet aanbiedt. De detectie leest `GET /v1/models` en kiest de eerste vermelding. Er is geen netwerkzoektocht. HTTP is alleen bedoeld voor een geïsoleerd lokaal testnet. Kies zo mogelijk HTTPS. Alleen een lokale dienst zonder verplichte sleutel wordt ondersteund.

Bij een nieuw webproject verschijnt onder **Gesprek → Lokale teksthulp** een tijdelijke vraag. Studio controleert de projectversie, de actuele sessie, de noodstop en de capaciteit. Alleen de gekozen vraag van maximaal 500 bytes gaat naar `POST /v1/chat/completions`. Eén beurt tegelijk, maximaal 512 uitvoertokens en 25 seconden voor de aanvraag. Een onvolledig antwoord, een te lange tekst of een gewijzigde projectversie wordt geweigerd. Het antwoord is tekst, voert niets uit en wordt niet in de gespreksgeschiedenis bewaard. Stoppen annuleert de aanvraag. Er is geen betaalde uitwijkroute.

Het veld **Hardware en GPU** is optioneel. Het betreft een **lokale adapterproef**. Voor Studio is in de onderzochte Hub geen algemene reserveringsroute gepubliceerd. Gebruik hier alleen een adapter die de volgende afspraken ondersteunt. Laat dit veld anders leeg.

| Aanroep | Verwachting |
|---|---|
| `GET /readyz` | 200 met `status` gelijk aan `ok` of `ready`. Dit toont uitsluitend bereikbaarheid |
| `POST /v1/leases` | `app_id=ai-studio`, `workload=text`, `ttl=30`. De adapter levert 201, een UUID in `id` en UTC-eindtijd `expires_at` met nog minstens 20 seconden ruimte |
| `DELETE /v1/leases/{id}` | Vrijgave na antwoord, fout of annulering. Bij uitval begrenst de adapter de reservering via de vervaltijd |

Een beurt bij de tekstserver duurt maximaal 15 seconden. Studio verlengt de reservering niet. Bij een ontbrekende of geweigerde reservering gaat de vraag niet naar de tekstserver. De eigen webrecepten en de lokale drukbewaking blijven werken. GPU-keuze, prioriteiten en eventuele toestemming voor terugval naar CPU horen bij de beheerder van de adapter. Studio krijgt geen apparaat toegewezen.
