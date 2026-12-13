# Architectuur van de lokale Studio

Het [wizardprofiel](CUSTOM_APP.md) gebruikt één Linux-identiteit 568:568 met afzonderlijke databaserollen, `/appdata/lds` voor de beheerlaag en `/appdata/secrets` voor de [optionele koppelingen](docs/INTEGRATIES.md). Verwijzingen naar `/data` gelden voor het oudere profiel. De webserver bedient beide profielen.

De beheerlaag beslist **wie** met **welke versie** **welk werk** mag doen. Een geïsoleerd proces haalt één taak op, meldt voortgang en levert een resultaat aan. De beheerlaag controleert het antwoord voordat de volgende stap kan beginnen. Projecten en opdrachten zijn na een herstart terug te vinden in PostgreSQL en in de lokale Git-opslag.

```text
Browser van eigenaar, lezer of beoordelaar
          │ HTTPS, sessie, CSRF, gebeurtenissen
          ▼
╭────────────────── beheercontainer ───────────────────╮
│ Go-dienst met lokale webbestanden en versie-API        │
│   ├─ planning, bewijs, rechten, Git-objecten            │
│   ├─ PostgreSQL · database studio                       │
│   └─ uitgaande wachtrij → Forgejo → database smid       │
│                   ↑ lokale ondertekende pushmelding    │
╰──────────────────────────┬───────────────────────────╯
                           │ HTTPS, korte taakrechten
           ┌───────────────┼────────────────┐
        maker           bouwwerker         audit
           │                │                 │
       recept         bouw + herbouw        regels
           └─────── optionele tekstproef ─────┘

Afzonderlijke beoordelaar → waarnemingen per eis
Eigenaar → één besluit per uitgave of wijziging van de testomgeving
Externe ondertekenaar → alleen het ondertekende bewijs terug
```

De tijdelijke ontwikkelopstelling gebruikt lokale processen en willekeurige vrije poorten. De containeropstelling publiceert alleen de TLS-poort. Beide gebruiken dezelfde dienst en transacties. De losse VM-proef vervangt uitsluitend de bouwrol. De gewone beheercontainer start geen worker of containers van gebruikers.

## Plaats van de code

| Pad | Verantwoordelijkheid |
|---|---|
| `cmd/studio`, `ui/src` | TLS, opstartcontrole, webinterface en ingesloten lokale bestanden |
| `internal/studio` | Accounts, projectrechten, planning, Git-synchronisatie, audit, beleid en uitleesroutes |
| `migrations` | Oplopende schemawijzigingen, controle bij herstart en blokkade van een onbekend nieuwer schema |
| `internal/artifact`, `internal/contextual` | Gegevensgrenzen, manifest, deterministische verpakking, bronverwijzingen en overdracht |
| `internal/gitstore`, `internal/forge`, `internal/upstream` | Lokale Git-objecten, privéspiegel, tickets, registraties, teruglezen en gecontroleerde bronimport |
| `cmd/worker`, `internal/worker`, `internal/workerkit` | Workerproces, vaste taken, onafhankelijke controles en downloadbaar Linux-pakket |
| `internal/contract`, `internal/checkedjson`, `cmd/schema` | Gedeelde typen, begrensde invoer en vier gegenereerde contractbestanden |
| `internal/broker`, `cmd/mcp` | Taakgebonden gereedschappen via HTTPS en een lokale standaardinvoer- en uitvoerkoppeling |
| `cmd/koppeling`, `internal/runtimecheck`, `scripts/ontwerper.py` | Programmameting en twee afzonderlijke optionele lokale tekstrollen |
| `internal/webimage`, `cmd/webapp` | Statische webserver, OCI-archief, manifest en softwarelijst van het gebruikersproject |
| `internal/capacity`, `internal/attest`, `internal/vault` | Capaciteitsgrenzen, externe ondertekening en versleutelde koude kopieën |
| `templates`, `tests`, `packaging/truenas` | Platformproeven, regressietests en installatieprofielen |

## Een opdracht door het systeem

1. **Bron.** Een nieuw project krijgt een manifest en een basiscommit. Een ZIP of geconfigureerde bron doorloopt dezelfde bestandscontrole. Bij import uit een privérepository leest de adapter een vaste revisie van `main`. De kopie krijgt een eigen geschiedenis. De adapter kan niets naar de oorspronkelijke repository schrijven.
2. **Plan.** De UI stuurt een opdracht naar `POST /v1/goals` of voor een bestaande webbron naar `POST /v1/builds`. De planner controleert bronversie, doelplatform, eisen, kosten, looptijd en maximaal aantal pogingen. Een niet beschikbaar platform krijgt een verklaring. Zonder geschikte capaciteit blijven taken wachten.
3. **Uitvoering.** Het standaardplan bevat analyse, implementatie, bouw, verificatie en regelcontrole. Afhankelijkheden staan op de taak zelf. Optioneel komen er een bronadvies of twee teksttaken bij. De planner toetst project, rol, versie, beschikbare runner en actuele toewijzing. Elke toewijzing heeft een volgnummer, een tijdelijk recht en een vervaldatum. De ontvangen programmauitvoer wordt per rol gecontroleerd.
4. **Versiebeheer.** Een maker krijgt een afgebakende bronversie. De beheerlaag berekent het verwachte recept zelf opnieuw. Git gebruikt aparte tijdelijke indexen en taakreferenties. Voor een schrijfactie moet de verwachte vorige versie nog actueel zijn. Een afwijkende hoofdversie verhindert stilzwijgend overschrijven. De editor kan drie versies vergelijken en lokaal een samenvoegvoorstel tonen. De gebruiker moet conflicten oplossen en expliciet opslaan.
5. **Verificatie.** Het webpakket wordt opnieuw opgebouwd en de hashes worden vergeleken. De audit controleert ook inhoudelijke regels zoals verwijzingen in de HTML. Het webimage heeft een apart manifest, configuratie, lagen en softwarelijst. Een technische controle bewijst op zichzelf geen vrije gebruikerswens. Voor een functionele beoordeling legt een afzonderlijk projectaccount per eis de procedure, waarneming en het oordeel vast.
6. **Vrijgave.** Het besluit omvat onder meer de projectversie, het doel, het recept, de getoetste inhoud, de eisverwijzingen en een eenmalige waarde. De uitgave bewaart het pakket, de controlesommen, de softwarelijst en het bewijs. Forgejo krijgt een proefuitgave en een tag. De dienst leest de versie en drie bestanden terug. De externe ondertekening en de wijziging van de lokale testomgeving hebben eigen controles.

### Het plan bij een opdracht

`POST /v1/goals/proposal` gebruikt dezelfde validatie en taakplanning als een start. Alleen de eigenaar mag de aanvraag doen. De transactie voor inzage schrijft geen taken, versies of besluiten weg. Het resultaat bevat het genormaliseerde doel, de basiscommit, het platformprofiel, de eisen, grenswaarden, controles en uitsluitingen. Afhankelijkheden verwijzen naar de taaksoort. Wisselende taaknummers en kloktijd blijven buiten de berekening. Bij een niet-beschikbaar doel beschrijft het voorstel de ontbrekende proeven en blijft de takenlijst leeg.

De beheerlaag vergelijkt de optionele `plan_sha256` bij starten met het opnieuw berekende voorstel. De controle gaat vooraf aan het vastleggen van de opdracht. Na een directe start is er ook een plan, met `previewed` op `false`. Deze vlag zegt alleen dat de aanroep de juiste hash heeft meegestuurd. Zij is geen inhoudelijke goedkeuring. Het plan valt onder de reguliere toegangscontrole van projectbestanden. De hash en verwijzing horen bij het uitgiftebesluit en keren terug in het bewijs. Een opdracht van vóór deze uitbreiding kan zonder historische planverwijzing blijven bestaan.

## Consistentie en herstel

Een PostgreSQL-transactie vergrendelt de planning bij wijzigingen. De toestand, de gebeurtenissen, de gebruiksregistratie en de uitgaande acties worden binnen diezelfde transactie bijgewerkt. Dit vereenvoudigt herstel bij beperkte paralleliteit. Het lezen en herschrijven van deze toestand is geen ontwerp voor onbeperkte schaal.

Git en externe HTTP-acties kunnen geen onderdeel zijn van de PostgreSQL-transactie. Git-bewerkingen gebruiken versiecontroles en herhaalbare referenties. Een nog open synchronisatieactie krijgt pas zijn eindstatus na teruglezen van de gewenste versie. Een onbereikbare Git-dienst geeft uitstel of een blokkade. Een ander bestaand doel wordt niet overschreven. De ondertekende pushmelding en periodieke referentiecontrole signaleren afwijkingen.

De opslag bevat afzonderlijke mappen binnen het appvolume voor de databasecluster, Forgejo en Studio. `/data/studio/git` bevat de lokale bronopslag. De actieve configuratie verwijst naar afgeschermde bestanden. De [herstelprocedure](BACKUP_RESTORE.md) behandelt een koude kopie als één geheel en houdt externe beheersleutels apart.

## API en gebeurtenissen

* [OpenAPI](packages/contracts/openapi.json) beschrijft de HTTP-bewerkingen, de authenticatie en de invoer. Het contract bevat open antwoordvelden waar een gedetailleerd type nog ontbreekt. Een positieve routewaarneming bewijst geen volledige dekking van alle veldcombinaties.
* [Project](packages/contracts/project.schema.json) en [gebeurtenis](packages/contracts/event.schema.json) leggen de versies van de uitgewisselde gegevens vast. [Gereedschappen](packages/contracts/tools.json) geeft het invoerschema per gereedschap.
* Mutaties controleren sessie, rol, project, CSRF en waar vereist een sleutel voor eenmalige verwerking. Een herhaling met een andere opdrachtinhoud wordt niet als dezelfde actie behandeld. Ook voor een reeds opgeslagen antwoord worden de actuele rechten opnieuw gecontroleerd.
* De browser volgt `GET /v1/events` via server-sent events. Na onderbreking kan hij gebeurtenissen hervatten met een cursor en de actuele toestand opnieuw lezen. Een projectlezer ziet uitsluitend het gekoppelde project.
* Controleer de contracten met `go run ./cmd/schema -controleer` na de webbouw. Nieuwe contracten ontstaan met `go run ./cmd/schema`. De tests vergelijken werkelijk browser- en API-verkeer met de beschrijving. Het meetbestand bevat tellingen en routenamen.

Zie ook [beperkingen](KNOWN_LIMITATIONS.md), [de ontwerpbesluiten](docs/adr/README.md) en [de dreigingsanalyse](THREAT_MODEL.md).
