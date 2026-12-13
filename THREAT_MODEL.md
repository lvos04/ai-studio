# Dreigingsmodel

## Afbakening en belangen

De eigenaar wil broncode, eigen sessies, rechten van derden, beslissingen, bouwresultaten en herstelbaarheid beschermen. De fysieke machine, de hypervisor en de installatiebeheerder vormen een vertrouwde basis voor dit lab. Een beheerder van de onderliggende infrastructuur kan werkgeheugen en opslag benaderen. De toepassing is geen bescherming tegen die beheerder.

Een project, bijlage, tekstvoorstel, workerantwoord en externe Git-melding zijn onbetrouwbare invoer. Bevoegdheid hoort bij een actuele gebruiker, worker of tijdelijke taak. De inhoud van een plan, een toolantwoord en de naam van een runner kunnen geen extra recht opleveren.

## Grenzen en tegenproeven

| Mogelijke fout | Maatregel | Plaatselijke tegenproef | Resterend risico |
|---|---|---|---|
| Een ander project uitlezen | Projectgebonden sessie en rechtencontrole per download | `TestWebrechten`, F21–F24 | Een geautoriseerde lezer kan zelf kopieën maken |
| Hergebruik na intrekking | Actuele sessie binnen de schrijftransactie, ingetrokken taakrecht en volgnummer per poging | `TestHerhalingNaIntrekking`, `TestIngetrokkenSessieTijdensOpdracht`, F104 | Al gedownloade inhoud blijft bij de ontvanger |
| Verkeerde of verlopen uitnodiging | Eenmalige code, rol, uitnodigingsnummer, versie en vervaldatum | `TestUitnodigingEnKoppelcodeBlijvenBijElkaar`, F105–F106 | Diefstal van de nog bruikbare code vraagt directe intrekking |
| Vervanging van een verkeerde vaste worker | Eigenaarsessie, ingetrokken status, naam, vaste rol, eenmalige code, lokaal proces en herhaalsleutel | `TestWerkplaatsNaVerloop`, F200–F201 | Na een stroomstoring rond de bestandswisseling kan handmatig herstel van een proefomgeving nodig zijn |
| Onveilige invoer uit ZIP of repository | Begrensde tekstbestanden, padcontrole, objectcontrole en geen uitvoering van meegeleverde instructies | `internal/artifact`, F44–F47 en F73–F74 | Handmatig openen van een export valt buiten de Studio |
| Een maker levert een ander pakket | Herberekening van het recept, herbouw, hashvergelijking en aparte regelcontrole | `TestInvoerVanAndereMakerGeweigerd` en `TestReviewVindtDefectNaBouw` | Gedeelde fouten in het vaste recept blijven mogelijk |
| Conflicterende edits of Git-meldingen | Exacte basisversie, tijdelijke index, ondertekende melding en controle van de werkelijke Git-ref | `TestConceptVergelijken`, `TestDubbeleEnAfwijkendeBerichten`, F84–F85 | Een beheerder moet een echte afwijking onderzoeken |
| Een goedkeuring wordt herhaald of verwisseld | Eenmalige waarde, doel, inhoud, tijd en hercontrole bij uitvoering | `TestBesluitVerloopt`, `TestVerlopenStagingLaatUitgaveIntact`, F36–F43 | De eigenaar moet de bedoelde versie werkelijk lezen |
| Een taak probeert andere systemen te bereiken | Gescheiden netwerken, werkpaden en procesrollen, geen beheersocket | `tests/integratie/afscherming.py` en F109–F110 | Een extern netwerk of hypervisor is niet beoordeeld |
| Onbedoelde kosten of onbegrensde delegatie | Geldbudget nul, dieptelimiet, taakbudget, wachttijd en weigering bij ontbrekende rechten | `TestDelegatielimiet`, `TestStoringsbeleid` en F103 | Wijzigingen in externe abonnementen zijn onbekend |
| Een crash tussen schrijven en publiceren | Transacties, herhaalbare uitgaande acties, uitgiftecontrole en teruglezen | `TestToewijzingEnCrash`, F99–F100 en de upgradeproef | Een storing tijdens elke mogelijke systeemaanroep is niet nagebootst |
| Uitputting van middelen | Beperkte paralleliteit, maatlimieten, actieve capaciteitscontrole en noodstop | `TestBelastingProfielen` en `signaal` | De container ziet de totale productiebelasting niet zelfstandig |
| Een beschadigde of misplaatste kopie | Geauthenticeerde versleuteling in blokken, lege bestemming en controle van Git en uitgaven | `internal/vault` en `herstel` | Een verloren sleutel, ontbrekende externe configuratie of fout in het bronvolume kan herstel onmogelijk maken |
| Een opdracht wijzigt Studio zelf | Geen algemene hostopdracht en geen route voor zelfupdate | `TestEigenOnderhoudGeweigerd` | De installatiebeheerder kan via een andere beheerweg nog altijd software vervangen |

## Bekende versies en open risico’s

De stap `meldingen` gebruikt een apart opgehaalde Trivy-databank en de vastgelegde scanner. De scan leest de productiecode-inventaris en de drie eigen proefimages. Voor de images vergelijkt de uitgave zowel de lokale image-ID als de controlesommen van de geëxporteerde objecten. De volledige pakketlijst en de afzonderlijke versiemeldingen blijven bij het bewijs. Het aantal vermeldingen per pakket kan groter zijn dan het aantal unieke adviezen.

Bij de ontwikkeling bleek dat het eerdere basisimage een verouderd hulpprogramma voor identiteitswisselingen en een onnodige XML-afhankelijkheid bevatte. De beheercontainer gebruikt nu de reeds benodigde `setpriv` en een uit [gecontroleerde bron](https://www.postgresql.org/ftp/source/v18.7/) gebouwde PostgreSQL met de bestaande C-locale en UTF-8. De onderdelen zijn zichtbaar in de softwarelijst. Extra databasefunctionaliteit zoals XML, JIT en ICU is in deze bouw niet beschikbaar. De eenmalige [proefrunner](release/runner/README.md) heeft een eigen gecontroleerde bronbouw. De vorige beheercontainer is uitsluitend een invoer voor de migratieproef.

De installatie van het lokale PostgreSQL-pakket controleert een tijdelijke handtekening van de afgescheiden bouwstap. De bijbehorende sleutel staat alleen op een geheugenbestandssysteem gedurende die stap. De bronpin en digest van de basis blijven de controle op herkomst. De imagebouw controleert dat de oude groep met nummer 999 leeg is en geen programmabestanden bezit, geeft deze groep een vrij nummer en behoudt nummer 999 voor oude databasevolumes. De drie diensten starten zonder effectieve Linux-bevoegdheden.

De opvolging staat in `MELDINGEN.md` van de betreffende uitgave. Het ontbreken van een herstelversie in de databank is geen risicoacceptatie. De beheerder van het testlab volgt de onderhoudsversie van Alpine en Forgejo, herhaalt de scan en bouwt opnieuw bij een relevante reparatie. De releasebeoordelaar beslist afzonderlijk over bredere inzet. Tot die beoordeling zijn uitsluitend afgeschermde lokale tests met fictieve gegevens voorzien.

Een inventariscontrole bepaalt niet of code bereikbaar is, of een bepaalde configuratie gevaar loopt, of een niet-herkende afhankelijkheid veilig is. Voor dit project zijn geen aanvallen of testen tegen externe systemen uitgevoerd. De scanner leest lokale pakketgegevens. De updateopdracht haalt uitsluitend de openbare adviesdatabank op.

## Oordeel vóór uitrol

De meetstap `afscherming` start drie lokale luisteraars op twee geïsoleerde segmenten. Alleen binnen het eigen segment moeten de antwoorden overeenkomen. Een aparte gast met dezelfde kernel, netwerkkeuze en gebruikersidentiteit als bij `werkvm` controleert eerst een verbinding met de lokale lus. Daarna moeten beide vooraf gekozen testbestemmingen de kernelmelding `ENETUNREACH` opleveren. De controledienst leest beide antwoorden opnieuw na de proef. In de grensproef is ook het virtuele kanaal naar de beheerdienst afwezig. Bij de bouwproef gaat alleen het afgebakende TLS-verkeer van de worker over dat kanaal. De resultaten staan in `grenzen.json` en `meting.json`.

Deze editie is bedoeld voor lokale beproeving. De open risico’s voor productie omvatten de herkomst en rotatie van externe sleutels, isolatie van een echte worker-VM en het beheersegment, rechten van een register, een infrastructuurstoring, accountvoorwaarden en software van derden. De gebruiksproeven vergelijken geen formeel gecertificeerde omgevingen. Er is geen onafhankelijke acceptatie van restbevindingen namens de eigenaar.

De beheerder van het testlab controleert profielen en bewaart de referentiebeelden en dagboeken afgeschermd. Een releasebeoordelaar controleert de bewijsverwijzingen en de open tests. De eigenaar beslist pas over verandering van de gebruiksgrens na herbeoordeling van deze aannames. Bij onverklaarde afwijkingen geldt de [incidentprocedure](SECURITY.md).
