# Grenzen van de lokale uitgave

**Besluit voor 0.1.0**

Experimenteel en uitsluitend voor afzonderlijke testomgevingen met fictieve gegevens. Een groen subprocess of een geslaagde deelmeting is onvoldoende voor productiegebruik. De [acceptatiematrix](REQUIREMENTS.md) vermeldt voor elk van de 38 criteria het bereik. Het bewijs bij de uitgave vermeldt de daadwerkelijk gebruikte omgevingen.

## Wat je met deze bron kunt bouwen

* Een nieuw webproject heeft een takenlijst, teller, informatiepagina of configureerbare lijst met formulier. De [sjablonen](templates/web/README.md) gebruiken hetzelfde gecontroleerde webprofiel. De ingevulde regels hebben geen serveropslag. Bewaren en terugzetten gaat met een expliciete tekstkopie. Voor geïmporteerde statische webbron is er een ongewijzigde bouw met een afgeschermde preview. De broneditor kan tekst wijzigen. De receptkeuze bepaalt de functionaliteit. Een opdracht van meer dan één zin levert geen volledig nieuw willekeurig softwareproduct op.
* De taakgrafiek bevat analyse, uitvoering, twee afzonderlijke bouwcontroles en audit. De optionele advies- en tekststappen breiden deze grafiek uit. Ze hebben geen vrije shell, onbeperkte internettoegang, stil mandaat voor beheer of recht om zichzelf goed te keuren.
* De interactieve terminal kent vijf ingebouwde leesopdrachten voor een reeds geverifieerde webversie. Er is geen algemene commandoregel, externe beheerverbinding of schrijfrecht. De VM-proef is een apart, expliciet gekozen testprofiel. In de gewone lokale gebruiksversie draait de worker als apart proces.
* Het optionele projectgesprek met een programma is beperkt tot korte tekst. De status wordt live getoond. Alleen het gecontroleerde eindantwoord verschijnt. Een eerdere beurt gaat uitsluitend op verzoek mee. Er is geen permanente programmasessie, vrije interactieve hostterminal of garantie voor feitelijke juistheid.
* In de standaardbouw wordt broncontrole uitgevoerd met vaste regels. Een tweede projectrol kan een eigen waarneming per eis vastleggen. De browserproef gebruikt daarvoor een afzonderlijke testsessie. Een onafhankelijk mens heeft deze uitgave niet afgetekend.
* De Studio bewaart een eigen Git-repository en synchroniseert naar een afzonderlijke private Forgejo. Een uitgave wijst naar de getoetste taakversie. De beschermde hoofdtak blijft intact. Er is geen pullrequest aangemaakt. Bij import wordt alleen de vastgelegde versie uitgelezen. Zelfstandig terugschrijven naar een andere server is uitgeschakeld.
* De doelplatformen naast web hebben eigen afgebakende experimenten. Een vooraf gemeten EXE of APK in het platformoverzicht is een voorbeeld. Een willekeurige gebruikersopdracht voor een ander doelplatform wordt met een concrete reden geblokkeerd.
* Bekende versiemeldingen per pakket en de nog open herstelacties staan in `MELDINGEN.md` bij de uitgave. De scanner vergelijkt versiegegevens. Aanwezigheid van een melding bewijst geen misbruik. Een lege lijst garandeert evenmin dat een onderdeel veilig is.
* De tijdelijke proef maakt bij elke start een nieuwe installatie. Met `bash Probeer.sh --bewaren` blijft de eigen testwerkplaats in dezelfde map met dezelfde lokale poorten en privésleutels staan. Deze optie ondersteunt geen verhuizing of gelijktijdige tweede instantie. Het containerprofiel heeft een eigen gegevensvolume. Projecten en bewijs zijn begrensd. Er is geen werkende clusteropstelling, automatische schaalvergroting of ononderbroken beschikbaarheid bij uitval.

* De optionele Linux-webapp is een statische dienst voor amd64. Ze heeft zelf geen toegangsbeheer, TLS of blijvende gegevensopslag. Het getoonde register is alleen in de proef bereikbaar. De formulierproef gebruikt gesimuleerde middleware. Daarnaast liepen de wissel en de terugkeer via Docker en via de interface van een tijdelijke TrueNAS-VM. Die VM had een eigen mirror, cataloguskopie en register. De test gebruikte geen externe gebruikers of apparaten.

## Aansluitingen en beheer

De geverifieerde programmarapporten controleren versies, bestandsidentiteiten en hulpteksten. De optionele tekstproef gebruikt twee CLI's en dezelfde lokale rekenkern. Login bij echte diensten, een echte taak via een abonnement en het actuele tegoed zijn niet aangetoond. Het proefbudget is nul. Multica is via een leesadapter met een lokale simulator getest. Een externe dienst of betaalde codegenerator wordt niet meegeleverd.

De eerste Linux-worker moet op een afgescheiden systeem worden gekoppeld. De reservering en de geregistreerde proefworkflow gaan uit van zo'n worker. De eenmalige Forgejo-proef accepteert alleen het ingebouwde testrecept. Een door gebruikers aangeleverde workflow wordt nooit rechtstreeks op de beheerhost uitgevoerd. De browser beheert geen hypervisor of hostnetwerk. De werkelijke scheiding van gast en beheernetwerk moet buiten Studio worden ingesteld en gecontroleerd.

Het opzetten van een beheerderssessie, projectrechten, tweede factor en noodstop gebeurt in Studio. Vertrouwen in een eigen ondertekenaar, bronkoppelingen, een extern gezondheidssignaal en eigen TLS-materiaal vereisen vooraf ingerichte en afgeschermde beheerbestanden. Plaats geen toegangscodes in de webeditor, een Git-archief of gewone omgevingsvariabele. Een openbare sleutel in de bewijsset bewijst op zichzelf geen externe identiteit.

## niet_gecontroleerd

* Gebruik op de eigen NAS, bestaande gegevenspools, toegangsregels buiten het lab, productiebelasting en bereikbaarheid van een extern register. Het ixVolume in de VM had geen aangepaste ACL. De wizard waarschuwde over `no-new-privileges`. Bij de procescontrole was `NoNewPrivs` actief voor het hoofdproces en de drie diensten. Extra consoleprocessen en losse gezondheidscontroles zijn buiten deze meting gebleven.
* Een onafhankelijke tweede fysieke herstelmachine, fysieke stroomuitval in elke schrijfhandeling, netwerkscheiding van een echt LAN en externe monitoring van productie. De opslagproeven gebruiken eigen tijdelijke volumes.
* Het MSI-pakket is geïnstalleerd, gebruikt en verwijderd in Wine met een afzonderlijk scherm en zonder extern netwerk. De EXE dient voor een proef met verzonnen bestanden. De installatie is per gebruiker ingesteld en plaatst één programma in de lokale profielmap. Het pakket heeft geen Windows-codecertificaat. Gebruik het alleen in een eigen wegwerpomgeving.
* Native Windows-installatie en vensterbediening, Windows-codecertificaat, winkels, een Apple-bouwmachine, echte telefoon en tv-box. UEFI, Android en de worker-VM zijn uitsluitend lokaal gevirtualiseerd. De opstartproef voor tv is een klein testdoel. Fysieke HDMI-, geluid-, afstandsbediening- en stand-byproeven ontbreken.
* Echte provideraccounts, abonnementsvoorwaarden van een gebruiker, kosten buiten de proef, onbemande algemene agents en een publicatie naar een externe Git-server. Er is geen externe CI-uitkomst.
* Toegankelijkheid met fysieke hulpapparatuur, handmatige beoordeling door verschillende gebruikers en formele WCAG-conformiteit. De geautomatiseerde schermcontroles bestrijken een selectie van de interface.
* Externe beveiligingsaudit, formele risicoacceptatie en rechten voor verdere distributie van zelfstandige software van derden. Gebruik de dependencylijst en de bronverwijzingen bij eigen beoordeling.

De installatie is niet bestemd voor productiegegevens. Verwijder eigen wegwerpinstallaties na de proef. Bewaar alleen bewust geëxporteerde, gecontroleerde bestanden.
