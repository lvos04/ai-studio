# Programma’s, delegatie en kosten

## Wat werkt in deze uitgave

De standaardopdracht gebruikt vaste lokale recepten met afzonderlijke rollen. Er wordt geen abonnement aangesproken. Optioneel kunnen twee verschillende officiële terminalprogramma’s één tekstvoorstel maken en controleren. In de gemeten route gebruikten beide programma’s een lokale rekenkern met hetzelfde lokale gegevensbestand. Dat onderscheid is belangrijk bij de beoordeling van onafhankelijkheid.

| Dienst | Gemeten programma voor Linux x86-64 | Uitgevoerde controle | Open |
|---|---|---|---|
| Multica | 0.15.0 | Versie, hulp en twee leesacties tegen gesimuleerde diensten | Live server, schrijfopdrachten en distributie |
| OpenAI | 0.177.3 | Versie, hulp en de afgeschermde lokale tekstproef | Native account, abonnement en live dienst |
| OpenCode | 2.4.2 | Versie, hulp en de afgeschermde lokale tekstproef | Externe dienst en account |
| Anthropic | 2.1.327 | Versie en hulp zonder profiel of netwerk | Login en taakuitvoering |
| Antigravity | 1.5.25 | Versie en hulp zonder profiel of netwerk | Officiële gedelegeerde accounttaak |
| GitHub Copilot | 1.0.125 | Versie en hulp zonder profiel of netwerk | Account- en repositoryrechten |
| Kiro | 3.10.2 | Versie en hulp zonder profiel of netwerk | Aanmelding en taakuitvoering |
| Cursor | 2.0.21 | Versie, hulp en hash van het gedeelde programma via `cursor-agent` in een leeg profiel | Aangemelde taak en oude zelfstandige CLI |

Een optie in de hulptekst is alleen een aanwijzing. Een geïmporteerde meting bewijst geen login, resterend tegoed of recht op het gebruik van een dienst. De geïsoleerde meetopstelling laadt geen bestaand gebruikersprofiel. Geen van de genoemde programma’s of lokale gegevensbestanden wordt als onderdeel van de Studio-bron verspreid.

## Een programmameting

Gebruik een aparte, lege runtime en een vooraf gecontroleerd, regulier uitvoerbaar bestand. De webserver kan zelf geen programma uit een gebruikerspad starten. `lds-koppeling` kan wél een programma uitvoeren. Draai het uitsluitend in de daarvoor ingerichte geïsoleerde omgeving.

```bash
umask 077
lds-koppeling -dienst opencode -programma /werk/programma > controle.json
```

Open de betreffende dienst in het koppelingenscherm en kies **Meting inlezen**. Selecteer het JSON-bestand en bevestig. De interface toont versie, platform, SHA-256, meetmoment en herkende opties. Het rapport mag maximaal 4 KiB groot zijn. Een ongeldige, meer dan 24 uur oude, meer dan één minuut vooruitlopende of verkeerd geadresseerde meting wordt geweigerd. Verwijderen van de meting trekt geen extern abonnement in.

De [officiële downloadpagina van Cursor](https://cursor.com/download) verwijst naar de [installatiebeschrijving](https://x.ai/cli/unified/install.sh). De opdracht `cursor-agent` gebruikt het gedeelde uitvoerbare bestand `agent-host`. De meting is uitgevoerd met de Linux-uitgave voor x86-64 met SHA-256 `c2e1e0e9b2fdc73e22ca750b739661e937f235ae5813dd2c4549c350f55bc08a`. Alleen de programmacontrole is uitgevoerd.

De proef in [adapterlab.py](scripts/adapterlab.py) draait de programma’s één voor één in tijdelijke, netwerkloze containers. Een deel van de Linux-programma’s verwacht glibc. De eigen meetomgeving gebruikt daarom Debian Trixie Slim, vastgelegd met de digest `sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0`. De beheerapp behoudt haar afzonderlijke basisimage. Bij de eerste uitvoering moet het meetimage lokaal beschikbaar zijn of opgehaald kunnen worden. De CLI krijgt alleen de benodigde meetprogramma’s en een lege tijdelijke werkmap. Voor de Multica-meting is alleen een synthetische sessie binnen die container beschikbaar. Het programma leest de lijst met agents en een begrensde lijst met meldingen. Het rapport houdt aantallen bij. De [officiële CLI](https://multica.ai/docs/cli), de [zelfhostuitleg](https://multica.ai/docs/self-host-quickstart) en de [licentietekst van de onderzochte versie](https://github.com/multica-ai/multica/blob/v0.15.0/LICENSE) zijn de referenties. Een Multica-server en de bijbehorende webinterface worden niet geïnstalleerd.

## Optionele tekstproef

1. Gebruik uitsluitend een afzonderlijke Linux-testomgeving die gebruikers- en netwerknaamruimten ondersteunt. Plaats de twee gecontroleerde uitvoerbare bestanden, de lokale rekenkern met bibliotheken en het toegestane gegevensbestand buiten de projectboom. Ze mogen niet door groep of derden beschrijfbaar zijn. Stel `LDS_EXEC_OPENAI`, `LDS_EXEC_OPENCODE`, `LDS_ENGINE_DIR` en `LDS_MATERIAAL` in op de absolute paden. Alleen de testbeheerder bepaalt deze paden. Stel voor een afzonderlijk bestand voor projectvragen ook `LDS_GESPREKSMATERIAAL` in bij het maken van de inventaris én bij iedere werkersessie. De beheerlaag registreert beide controlewaarden. Alleen het bestand dat bij de taak hoort wordt in de gast gelezen. De worker vergelijkt de inhoud vóór het uitvoeren van de taak. Na vervanging van een bestand zijn een nieuwe inventaris en koppeling nodig.
2. Maak met `umask 077` en `python3 scripts/ontwerper.py inventaris > programma.json` de inventaris. Die bevat versies en hashes. De beheerlaag leest de inventaris bij het starten via `LDS_LOCAL_RUNTIME_FILE`. De proefomgeving maakt het bestand automatisch. Bij een afwijkend programma of gegevensbestand weigert de koppeling.
3. Maak een nieuw lokaal webproject. Koppel naast de drie standaardrollen één tekstwerker voor het ontwerp en één andere voor het tegenlezen. Beperk beide tot dat project. Volg de getoonde handmatige opdracht op de eigen worker. Gebruik een gecontroleerd publiek certificaat en een afgeschermd bestand met de eenmalige code. Geef de gastprogramma’s geen workeridentiteit.
4. Kies beide programma’s in het opdrachtformulier. Reserveer minimaal zeven taakpogingen. De tekstproef vereist een onafhankelijke functionele beoordeling. Een aanvullend bronadvies kan niet met deze proef worden gecombineerd.
5. De eerste rol krijgt uitsluitend de opdracht en eisen. Het voorstel is beperkt tot titel, inleiding en accentkleur. De tweede beoordeelt drie kenmerken. Onverwachte velden, ongeldige uitvoer, een afwijzing of een ontbrekende meting blokkeren verdere verwerking. De gewone maker gebruikt alleen gevalideerde waarden en het vaste recept.
6. De gastomgeving heeft per taak een lege werkmap, alleen-lezen programmabestanden en een eigen netwerknaamruimte. Het lokale eindpunt bestaat uitsluitend binnen die omgeving. Er worden geen projectbestanden, accounts of tekenrechten aan de gast doorgegeven. De uitgave verwijst naar de betreffende controles en de programma-inventaris.

De [bronuitgave van de lokale rekenkern](https://github.com/ggml-org/llama.cpp/releases/tag/b12977) is gecontroleerd aan de hand van SHA-256 `59087e9af2e630a53bc41949c297b69a34d8c2b5aa6b60e1aa1fe11804d0a76b` voor het Linux-archief. De SHA-256 van het plaatselijke gegevensbestand was `9465e63a22add5354d9bb4b99e90117043c7124007664907259bd16d043bb031`. De gebruiker van de proef beheert deze gegevens zelf.

De getoetste werkwijze volgt de documentatie over [niet-interactief gebruik](https://learn.chatgpt.com/docs/non-interactive-mode), [lokale terminalopdrachten](https://learn.chatgpt.com/docs/developer-commands?surface=cli), [OpenCode](https://opencode.ai/docs/cli/), [aansluitingen](https://opencode.ai/docs/providers/) en de [lokale server](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md). De inventaris controleert identiteit van bytes. Het is geen garantie voor de betekenis of kwaliteit van tekst. De koppeling is getest met de builds uit [COMPATIBILITY.md](COMPATIBILITY.md).

## Een vraag aan een lokaal programma

Volg voor het koppelen de eerste drie stappen hierboven. Voor één vraag is één projectgebonden programma voldoende. Open **Gesprek → Lokaal programma** en kies de gekoppelde ontwerper of tegenlezer. Alleen de eigenaar stuurt vragen. Een lezer van het project kan het antwoord en bewijs bekijken. De functies voor bronzoeken, voortgang, eisen en notities werken ook zonder programma.

* De afzonderlijke gast ontvangt alleen de projectnaam en je tekstvraag van maximaal 500 bytes. Met **Vervolgvraag** kun je één gekozen eerdere vraag en het bijbehorende antwoord uit dezelfde versie meesturen. Je ziet vooraf welke tekst meegaat. Een ander programma kiezen of **Zonder eerdere beurt** verwijdert die context. Zonder die keuze gaat geen geschiedenis mee.
* De planner beperkt het gebruik tot één wachtende of actieve vraag per project en drie in de hele werkplaats. De normale capaciteitsgrenzen en het gezondheidssignaal blijven gelden. Een toegekende vraag wordt één keer geteld in **Integraties**. Het programma heeft geen bestands-, taak-, betaal- of goedkeuringsrechten.
* De gebeurtenisstroom meldt wanneer een vraag wacht, wordt opgepakt, in uitvoering is of is afgesloten. Je ziet alleen gecontroleerde definitieve tekst, tot 180 tekens. De kwaliteit hangt af van de lokale programmagegevens. Controleer alle inhoud zelf. De automatische proef valideert de gevraagde woorden en de lengte van het vervolg in één voorbeeld.
* Gebruik **Stop antwoord** om het tijdelijke recht meteen in te trekken. Een gestopte of verlopen beurt wordt niet automatisch herhaald. De geïsoleerde gast stopt bij de volgende controle van de machtiging. Bij ontbrekende heartbeats, een bronwijziging, intrekking of de termijn van tien minuten weigert de beheerlaag een laat antwoord.
* Download het antwoordbewijs. Daarin staan de vraag-ID, de SHA-256 van de vraagtekst, de broncommit, de programmacontrolesommen, de eventuele verwijzing naar de vorige beurt, de status en het antwoord. Een geslaagde verwerking bevat ook de door de worker gemeten duur. Behandel het bestand als projectinhoud.

De test gebruikt voor de projectvragen een afzonderlijke lokale gegevensset met SHA-256 `edabe01d973c31dce0d71eaf7e44628021b23b9bd2cbb93059846dad1cc4e153`. De werkers kiezen dit bestand voor gesprekken en het afzonderlijke ontwerpbestand voor het ontwerp en de beoordeling. Het antwoordbewijs bevat in `data_sha256` de voor de vraag aangewezen controlewaarde. Zonder `LDS_GESPREKSMATERIAAL` wordt hetzelfde bestand gebruikt voor beide taken. In een aanvullende proef met de kleinere ontwerpgegevens ging zelfs een gevraagde weekdag verloren. De proef beoordeelt het antwoord inhoudelijk, naast de overdracht en controlesommen. Lees ieder voorstel zelf na. De korte eigen instructietekst gebruikt de [gedocumenteerde configuratieoptie](https://learn.chatgpt.com/docs/config-file/config-reference) in een lege werkomgeving. De commandoregelprogramma’s en gegevensbestanden zijn geen onderdeel van de Git-bundel.

## Rechten van een deeltaak

De [catalogus](packages/contracts/tools.json) beschrijft negen functies. `lds-mcp -sessie /werk/sessie` levert ze via standaardinvoer en standaarduitvoer aan een bevoegde lokale client. Het tijdelijke sessiebestand bevat de TLS-bestemming, het openbare certificaat en het recht voor precies één toewijzing. Het hoort in een private map, buiten bron en bewijs. Een taakrecht is geen gebruikerssessie.

| Functie | Toepassing binnen een actieve opdracht |
|---|---|
| `request_agent` | Een begrensd lokaal bronadvies vragen |
| `get_job`, `wait_job` | Status of resultaat van toegestaan werk ophalen |
| `send_message` | Een gecontroleerde melding binnen de taakrelatie doorgeven |
| `request_build`, `request_review` | De toepasselijke bestaande bouw- of beoordelingsstap aanwijzen |
| `request_approval` | Vanuit de audit een menselijk besluit aanvragen voor precies deze kandidaat |
| `submit_result` | Een toegestaan adviesresultaat indienen |
| `cancel_job` | De opdracht van de eigen of een directe deeltaak afbreken. Ook de andere stappen vervallen. |

De moederstap laat de toewijzing los terwijl deze op advies wacht. De dienst weigert dubbelen, cyclische opdrachten, een andere commit, externe kosten en onbevoegde rollen. De grenzen zijn maximaal drie niveaus onder de hoofdtaak, acht kinderen per ouder en 32 taken per opdracht. Bij annulering vervallen ook oude leesrechten. De [protocolversie](https://modelcontextprotocol.io/specification/2025-11-25/server/tools) verleent zelf geen toestemming.

## Kosten, limieten en storingen

* Het extra geldbudget staat op nul. De API weigert een hoger bedrag en een externe uitvoerroute. Er is geen betaalde terugval. De telling in Studio registreert taakpogingen. Onbekend extern verbruik blijft onbekend.
* Bij `RATE_LIMITED` gebruikt de planner de opgegeven wachttijd of een begrensde wachttijd per poging. `QUOTA_EXHAUSTED` zonder betrouwbaar herstelmoment blokkeert de taak. Wachttijden buiten de deadline of langer dan een dag worden geweigerd.
* `AUTH_REQUIRED` vraagt om nieuwe aanmelding buiten de Studio. `COST_UNVERIFIED` en `POLICY_BLOCKED` geven geen uitvoering. Een netwerkfout en een verlopen toewijzing kunnen binnen het pogingbudget opnieuw worden ingepland. Een afgekeurde test vraagt om een inhoudelijke correctie.
* Een toekomstige live koppeling vereist een aparte beoordeling van bevoegdheden, accountvoorwaarden en kosten. Controleer onder meer de [voorwaarden](https://antigravity.google/terms/), de [plannen](https://antigravity.google/docs/plans/) en de [officiële FAQ](https://antigravity.google/docs/faq/). De huidige uitgave voert die koppeling niet uit.
