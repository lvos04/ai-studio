# Acceptatiematrix van Leon Development Studio

Zie [de aanvullende validatie voor MP-B-05](docs/VALIDATIE.md) voor de tien open grenzen. De historische metingen in de tabellen blijven gebonden aan de oorspronkelijke opstelling.

Bron is het aangeleverde bouwplan V1, in het bijzonder de minimale criteria van hoofdstukken 27 en 28. De opdracht staat uitsluitend lokale testinstanties en simulaties toe. De bron wordt overgedragen via een Git-bundel. Er is geen externe Git-publicatie, PR, betaalde aanvraag of bediening van echte apparatuur uitgevoerd.

## Leeswijzer

* **LOKAAL** betekent dat de genoemde functie in de afgebakende proef is uitgevoerd. Het oordeel geldt uitsluitend voor de vermelde opstelling.
* **DEELS** betekent dat een deel is getest en dat een wezenlijk onderdeel openstaat.
* **BLOCKED** betekent dat de gevraagde eindcontrole een ontbrekende of uitgesloten omgeving vereist. Een bijbehorende negatieve proef telt niet als vervanging voor die eindcontrole.

Voor I-01 en B-05 gebruikte de eerdere proef een afzonderlijke TrueNAS-VM. Voor het nieuwe profiel ontbreekt commitgebonden VM-bewijs in `bewijs/truenas`. De onderstaande metingen in de VM gelden voor het eerdere profiel.

De kolom *Meetstap* verwijst naar de opdrachten in `scripts/controle.py`. Per uitgave koppelt het bewijsmanifest die namen aan commit, moment, controleprogramma, commando, exitcode, slotregel en de hash van het log. De functienummers horen bij de uitgevoerde handelingen, niet bij een schatting van de voortgang.

## Kern en uitvoering

| ID | Oordeel | Meetstap | Aangetoond en resterende grens |
|---|---|---|---|
| I-01 | DEELS | wizard, register | F89–F92 en F161–F163. Naast de formulier- en registerproef volgden in een eigen TrueNAS-VM de gewone wizard, het ophalen van het beheerimage, een ixVolume, controle van de procesrechten, portal en activatie. |
| I-02 | LOKAAL | upgrade, herstel, bewaren, zipbrowser, archief | F176–F179, F200–F201, F213–F216 en F224–F225. Herstart van de optionele browserworker en de volledige Linux-gast getest. Vijf starts van de uitgepakte werkplaats met dezelfde uitgave. Bestaande taak, configuratie, Git en sessie bij herstart en migratie. Nieuwe schrijfactie en terugkeer vanuit de oude kopie gecontroleerd. |
| I-03 | LOKAAL | browser, functies, gebruik, pakket, archief, go, herstel | Activering, TLS, rollen, herroeping en afmelden. F01–F02, F226–F227, F21–F26, F107–F108, F120–F121, F166, F198–F199 en F222–F225. Ook de eerste offline start zonder imagearchief en de combinatie met bewaarde browserworker zijn gemeten. |
| G-01 | DEELS | functies, gitstoring, herstel | Privérepository, branchbescherming, melding, tag en drie teruggelezen bestanden. Geen PR conform de opdracht. |
| G-02 | DEELS | invoer, import | F44–F47. Twee private Forgejo-bronnen en intrekking, extern profiel via lokale simulator. Geen echt extern account. |
| R-01 | LOKAAL | herstel, werkvm | UI-reservering, native eenmalige Forgejo-proef en onafhankelijke werkgast. De onderliggende worker wordt vooraf gekoppeld. |
| R-02 | LOKAAL | functies, workerwissel, herstel, go, bewaren | F13, F19–F20, F117–F119 en F200–F201. Drie lokale rollen vervangen onder behoud van eerdere intrekkingen. Leeglopen, overstap van de werkelijke 0.1.0 naar 0.1.1, twee bouwcontroles, intrekken en eenmalig opruimen. Alleen voor een eigen herbruikbare Linux-runner. |
| R-03 | LOKAAL | browser, werkvm | F105–F106, F109–F110, F116 en F180. Vijf leesopdrachten in de afzonderlijke werkgast. Pakket, eenmalige koppeling, verkeerde uitnodiging, herstart en intrekking. |
| A-01 | BLOCKED | koppelingen, cli-browser | Versies en hulp gemeten. Geen native accountlogin. De interface verleent geen accountrechten op grond van een meetrapport. |
| A-02 | BLOCKED | koppelingen | Officieel programma lokaal geïnspecteerd. Geen toegestane accountgestuurde subagentopdracht of bijbehorende wijziging. |
| A-03 | LOKAAL | koppelingen, cli-browser, ontwerp | Van Cursor en OpenCode zijn versie, hulp en programmahash gemeten zonder extern netwerk. OpenCode is ook gebruikt in de lokale tekstproef. |
| A-04 | DEELS | ontwerp, functies, aanroepen, projectvraag | F52–F54, F79–F83 en F170–F175. Twee programma’s gebruiken dezelfde geïsoleerde lokale gegevensbron. Afzonderlijke taakdelegatie met resultaat getest. Geen twee live abonnementen of PR. |
| A-05 | LOKAAL | go, incident, aanroepen, projectvraag | Limiet, quotum, verlopen aanmelding, annuleren en budget nul via foutinjectie. F73–F74 en F103–F104. |
| A-06 | LOKAAL | go, race | Limieten voor diepte, dubbele verzoeken, pogingbudget, gelijktijdige rollen en één bouwplek onder belasting. |
| W-01 | LOKAAL | browser, functies, werkvm, rondleiding | F114, F126–F131 en F169. Gebruikersroute van /goal of /doel via het vooraf bekeken plan naar preview, beoordeling en uitgave. Afwijkende plannen geweigerd. Geldt voor de webrecepten. |
| W-02 | LOKAAL | go, race, incident, upgrade, gitstoring | F73–F74, F99–F100 en F115. Procesuitval na Git en vóór databasecommit. Na herstart dezelfde taakversie, één synchronisatie en één uitgave. Geen fysieke stroomonderbreking. |
| W-03 | LOKAAL | go, functies | F27–F35, F141–F142 en F145. Defect na de eerste bouw gevonden, afwijzing, herstel en afzonderlijke beoordelingsrol. |
| W-04 | LOKAAL | go, functies | F29–F31 en F84–F85. Afzonderlijke Git-indexen, twee tabbladen, conflicten en terughalen van een concept zonder stil overschrijven. |
| W-05 | LOKAAL | functies, ontwerp, browserjob, zipbrowser | F32–F35, F82, F146–F148, F152–F156 en F217–F221. Alleen de gekozen eis gaat mee. Documentwissel, tekstgrens, aantal eisen en afgewezen documenten zijn in de browser getoetst. Procedure, verwachte uitkomst, waarneming, technische controle, commit en eigen bewijshash in een afdrukbaar rapport per beoordeelde eis. |

## Platformen, veiligheid en beheer

| ID | Oordeel | Meetstap | Aangetoond en resterende grens |
|---|---|---|---|
| B-01 | LOKAAL | image, webimage, appwizard, webdienst, software | F59–F62 en F202–F212. Linux-image, twee eigen webapps van één project, onafhankelijke herbouw, SBOM, ongewijzigde lagen, formulier, tijdelijk TLS-register en gebruik van de downloads op twee schermmaten. |
| B-02 | LOKAAL | zipbrowser, browser, functies, chromium, firefox, webkit, toegang, browserworker, browserjob, sjablonen | F138–F140, F143–F144, F149–F160, F187–F197 en F213–F216. De projectwizard, vijf veldtypen, wijzigingen na plancontrole, twee schermbreedtes, geweigerde deelimport en het los geopende webpakket zijn beproefd. Verplichte proef per opdracht bij ingebouwde webrecepten, schermafbeeldingen, foutdetectie en vervanging van de controleworker. Versiekeuze zonder plaatsing, herstel na uitval, visuele afwijking, aanmeldreferentie, toetsenbord en 42 toegankelijkheidscontroles op schermen en toestanden. F14, F17, F86–F88 en F132–F133. |
| B-03 | DEELS | windows, media, vensters, functies | F66–F70 en F134–F137. EXE, installatie en verwijdering in Wine, gebruik, hervatten en downloadcontrole. Installatie en bediening onder native Windows ontbreken. |
| B-04 | LOKAAL | opstartbeeld | Synthetisch UEFI-voorbeeld met grafische uitvoer, browserbediening en terugval van B naar A. Dit is alleen de virtuele doelproef. |
| B-05 | DEELS | wizard, register, herstel, upgrade, webimage, appwizard, webdienst | F89–F92 en F202–F212. Studio en twee webappversies via de TrueNAS-interface in een VM. Installatie, herstart, versiewissels, terugkeer, verwijdering en lege herinstallatie. Drie downloads op vijf momenten vergeleken. Schemawijziging afzonderlijk in Docker getest. |
| B-06 | LOKAAL | android, emulator, functies | F63–F65 en F71. Getekende test-APK’s, bediening, update met gegevensbehoud en verwijderen in API 35. |
| B-07 | BLOCKED | — | Geen fysieke box. CEC, HDR, AV1, stand-by en de werkelijke beeld- en geluidsketen zijn niet gemeten. |
| S-01 | LOKAAL | wizard, herstel, afscherming | Geen privileged modus, beheersocket of gekozen hostpaden. Procesrechten gemeten. Productie-ixVolume niet onderzocht. |
| S-02 | LOKAAL | afscherming, werkvm | F125. De gast kan lokaal verbinden en heeft geen route naar beide bereikbare simulaties. Werkelijk beheer en LAN vallen buiten de proef. |
| S-03 | LOKAAL | afscherming, ondertekening | Synthetische gegevens van andere rollen blijven buiten CI. De tekenproef stuurt alleen het bewijs terug. |
| S-04 | LOKAAL | go, functies, incident | F08–F09 en F73. Importcontrole en ongewenste broninstructie geven geen extra rechten. Geen echte productiesleutels aanwezig. |
| S-05 | LOKAAL | go, functies, ondertekening | Digest, vervaltijd, gewijzigde bron, herhaling, weigering en afzonderlijk besluit voor de testomgeving. |
| S-06 | LOKAAL | browser, werkvm, aanroepen, herstel, functies, projectvraag | F25, F104, F110, F164–F165, F170–F171, F175 en F181–F186. Begrensde werkertoegang, noodstop en herroeping, inclusief de oude leesrechten en de werkelijke gast. |
| S-07 | LOKAAL | go, functies, geheimen, meldingen | Negatieve toegangstests, begrensde foutmeldingen en gescheiden projectdownloads. Patrooncontrole biedt geen bewijs voor iedere denkbare gevoelige waarde. |
| O-01 | DEELS | belasting, signaal, go, race | F167–F168. Zestien projecten, wachttijd, statuslatentie, CPU, geheugen, eigen containerschijf en gesimuleerd extern alarm. De werkelijke productiebelasting blijft onbekend. |
| O-02 | LOKAAL | herstel | F111–F113, F122–F124. Twee lege volumes en een nieuwe Linux-VM met een eigen kernel en lege opslag. Oude sessie en workers ongeldig. Git, ticket en drie downloads gecontroleerd. Zelfde fysieke computer. |
| O-03 | LOKAAL | upgrade | Oud schema, migratie, opnieuw starten, weigering door oude software en terugkeer uit de oorspronkelijke kopie. |
| O-04 | LOKAAL | go, herstel | Eigen onderhoud via de API geweigerd. Drie procesidentiteiten kunnen de actieve programmaversie niet overschrijven. |
| O-05 | LOKAAL | go, ontwerp, aanroepen | Alleen lokale uitvoering bij budget nul. Betaalde modus geweigerd. Externe abonnementsadministratie is niet geraadpleegd. |

## Fasen en besluit

| Fase | Aantoonbaar resultaat | Vrijgavegrens |
|---|---|---|
| 0 · haalbaarheid | Aparte Git-tak, wizardproef, echte CLI’s, native runner, beperkte rechten en VM | Geen productieclaim. Live accounts en installatie op de beoogde infrastructuur blijven open. |
| 1 · kern | Browser, PostgreSQL, Forgejo, versiegebonden bronimport, gesprek en herstel | Eén eigenaar en afgebakende projectrollen |
| 2 · bouw | Gebruiksklaar workerpakket, wizard en vast webimage | Geen willekeurige projectcommando’s |
| 3 · zelfstandige opdrachten | Taakbord, grenzen, MCP, tekstproef en foutinjectie | Geen onbeheerde algemene agent of externe betaalroute |
| 4 · platformproeven | EXE, MSI, APK, emulator, virtueel opstartbeeld en TrueNAS-VM | Native Windows en echte hardware blijven open |
| 5 · uitgave | Uitgiftebewijs, ondertekening, interne plaatsing en herstel | Geen productiedeployment of zelfupdate |
| 6 · uitbreiding | Afzonderlijke profielen met reden bij ontbrekende ondersteuning | Hardwarebridge, Apple-omgeving en openbare distributie blijven buiten de uitgave |

De vijf demonstraties uit het bouwplan zijn terug te vinden bij W-01, B-03, B-04, B-05 en W-02 in combinatie met A-05 en S-04. De formele productiepoort blijft gesloten. Er is geen externe onafhankelijke aftekening van veiligheid, risicoclassificatie of hardwarecompatibiliteit.
