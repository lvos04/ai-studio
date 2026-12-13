# Besluitenregister

| Nr. | Besluit | Reden en gevolgen | Controle |
|---|---|---|---|
| 01 | Eén image voor de beheerlaag | Past in het getoetste Custom App-formulier. Zwaardere werkzaamheden blijven op workers. | `wizard`, `herstel` |
| 02 | Identiteiten per rol en project | Een agent krijgt geen algemene uitvoering op de host. Geen automatische VM-wijzigingen. | `afscherming`, `werkvm` |
| 03 | PostgreSQL en een uitgaande wachtrij | Wijzigingen en gebeurtenissen blijven samen bewaard. Externe acties worden apart bevestigd. | `go`, `gitstoring`, `upgrade` |
| 04 | Eigen programma’s van aanbieders op een afzonderlijke runtime | De beheerlaag bewaart geen aanmelding van de aanbieder. Ondersteuning vereist daadwerkelijke beproeving. | `koppelingen` en `ontwerp` |
| 05 | Geen betaalde uitwijkroute | Alleen nul extra kosten is toegestaan. Onbekend extern verbruik blijft onbekend. | `incident`, `aanroepen` |
| 06 | Verzegeld bewijs en afzonderlijk besluit | Een andere versie of bestemming vereist een nieuw besluit. Herstel is een eigen procedure. | `ondertekening`, `herstel` |
| 07 | Onafhankelijke Git-indexen | Tekst wordt alleen opgeslagen op een bekende basis. Samenvoegen is zichtbaar en expliciet. | F27–F31 en F84–F85 |
| 08 | Tijdelijke native registratie | De geïntegreerde Git-dienst ziet alleen een gecontroleerde proefopdracht. Overige webtaken gebruiken het vaste recept. | `herstel` en F51 |
| 09 | Koude herstelkopie | Database en bestanden sluiten op elkaar aan zonder extra beheerrechten voor de webdienst. Stilstand tijdens kopiëren is vereist. | `herstel`, `upgrade` |
| 10 | Bronnen per gecontroleerde revisie | Leesrechten blijven buiten het project. Alleen de gekozen versie gaat over naar een nieuwe privégeschiedenis. | `invoer`, F44–F47 |

De oorspronkelijke afwegingen staan in [de eerste zes besluiten](0001-ontwerp.md). De [upstreamverkenning](0002-bronnen.md) bevat de geraadpleegde interfaces. Aanvullende ontwerpkeuzes staan in [de uitwerking](0003-uitvoering.md).
