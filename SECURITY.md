# Beveiliging en incidenten

Bij de [nieuwe installatie](CUSTOM_APP.md) delen de drie kerndiensten UID en GID 568. Dit beperkt hun onderlinge bestandsisolatie. Koppel alleen een private dataset aan dit profiel. De webinterface gebruikt een eenmalige, certificaatgebonden startcode. [Integraties](docs/INTEGRATIES.md) blijven optioneel en krijgen geen projectrechten.

**Vrijgavegrens** is een persoonlijk, afgeschermd testlab met synthetische gegevens. Er is geen onafhankelijke productiebeoordeling van deze versie. Maak de beheerpoort niet publiek bereikbaar. Verbind de proef niet met eigen productieaccounts, apparaten, opslag of mediabibliotheken.

## Wie mag wat doen

| Identiteit | Toegestaan | Afgeschermd |
|---|---|---|
| Eigenaar | Project, gebruikersbereik, koppelingen, taken, instellingen en besluiten beheren | Geen platformbeheer of zelfupdate van de actieve Studio |
| Projectlezer | De toegewezen bron, voortgang en bijbehorende downloads lezen | Andere projecten, aanmaak, mutaties en beslissingen |
| Projectbeoordelaar | Het eigen project lezen en bij een gevraagde beoordeling procedure, waarneming en oordeel vastleggen | Vrijgeven, workerbeheer en andere projecten |
| Worker | Alleen toegestane taken aanvragen, voortgang bevestigen en resultaten aanleveren | Geen eigenaarsessie, algemeen databasegebruik of tekenrechten |
| Tijdelijk taakrecht | Toegestane gereedschappen gedurende een specifieke toewijzing | Los daarvan geen worker- of gebruikersrecht |
| Ondertekenaar | Een apart gecontroleerd bewijs ondertekenen | De privésleutel blijft buiten Studio, Git en CI |

De aparte regelcontrole is programmatisch. Een functionele beoordeling vraagt een tweede account met projectbereik. Twee accounts in één synthetische test bewijzen de scheiding van rollen, geen organisatorisch onafhankelijke audit.

## Aanmelden en toegang intrekken

* De eerste eigenaar heeft een verse eenmalige startcode nodig. Geldigheid is 30 minuten. Na activatie is het codebestand verwijderd. Er is geen vast standaardwachtwoord. Gebruik een lange unieke wachtzin en een versleutelde opslagplaats.
* Wachtwoorden gebruiken Argon2id met willekeurig zout, drie iteraties en 32 MiB werkgeheugen. Sessies duren maximaal acht uur. Het sessiecookie gebruikt het voorvoegsel `__Host-`, Secure, HttpOnly en SameSite Strict. De server controleert de sessie en actuele rechten ook bij herhaalde handelingen.
* Voor TOTP is `LDS_MASTER_FILE` nodig. Dit bestand bevat precies 32 willekeurige bytes in URL-veilige Base64 zonder opvulling. Beheer dit apart van de gegevenskopie. De tweede factor gebruikt versleuteling met AES-GCM. De aanmeldcontrole weigert hergebruik van dezelfde tijdstap. Test een tweede aanmelding voordat je de inrichting afsluit. Er is geen algemene herstelcode die de eigenaar kan vervangen.
* Trek bij verlies van een projectaccount de toegang in. Bij verlies van een worker trek je de koppeling in en koppel je een nieuwe, schone omgeving. Alleen het wissen van een plaatselijk bestand beëindigt een al uitgegeven recht op de server niet.
* De server accepteert uitsluitend TLS 1.3 voor de openbare interface. Controleer het certificaat zoals in [de installatiehandleiding](INSTALL_TRUENAS.md). Een aansluiting achter een afwijkende hostnaam of andere zichtbare poort wordt geweigerd. Stuur geen aanmeldgegevens via een omleiding.

## Vaste lokale workers

Alleen de bewaarde lokale werkplaats heeft een anonieme verbinding tussen de laboratoriumstarter en Studio. De starter kent drie vaste rollen, gebruikt het bij aanvang gecontroleerde workerprogramma en accepteert geen paden, opdrachten of extra argumenten uit de browser. De verbinding heeft geen publiek adres. De gewone beheerimage en de tijdelijke proef hebben dit kanaal niet.

Alleen de eigenaar kan een ingetrokken eigen rol vervangen. De bevestiging geldt voor de oude naam en identiteit. De nieuwe identiteit is 24 uur geldig. De verwisseling geeft geen toegang tot eerder ingetrokken runners. De code gaat via het anonieme kanaal en de standaardinvoer van het eigen workerproces. De bevestiging wordt in de gebeurtenisgeschiedenis vastgelegd. De herhaaltabel bevat alleen het aanvraagnummer. Een herhaling kan de vervanging niet opnieuw uitvoeren.

De starter verifieert de bij aanvang vastgelegde bestanden en vervangt het werkplaatsmanifest in één naamswijziging. Als de overdracht niet bevestigd is, trekt Studio de nieuwe koppeling in. Start bij een communicatiefout de bewaarde werkplaats opnieuw. Controleer de huidige identiteit voordat je een nieuw verzoek doet. De map biedt geen bescherming tegen de eigen lokale gebruiker of een beheerder van het besturingssysteem.

## Bron, voorbeeld en downloads

Bronbestanden zijn onbetrouwbare invoer. De standaardimport is beperkt tot 128 gewone tekstbestanden, 512 KiB per bestand en 2 MiB uitgepakte inhoud in totaal. De adapter weigert onder andere onveilige paden, koppelingen, versleutelde ZIP-items en bekende patronen van gevoelige gegevens. Het filter bewijst niet dat alle mogelijke geheimen zijn gevonden. Controleer er ook zelf op. Neem alleen de bewust geselecteerde eis uit een document over. Geef een document geen toestemming om werk of kosten te autoriseren.

De preview gebruikt een apart ingeperkt document. Externe verbindingen, insluiten door derden, formulieren en toegang tot de Studio-sessie zijn begrensd. Alleen de bekende ingebouwde recepten krijgen de voor bediening noodzakelijke scripts. Gedownloade inhoud verlaat deze browsergrens. Open een onbekend pakket alleen in een eigen wegwerpomgeving. Controleer SHA-256 en de herkomst van de bijbehorende bewijsbestanden.

## Browserbewijs

De optionele browserworker is onderdeel van de vertrouwde testomgeving. De server controleert rol, project, versie, gemelde programmavingerafdruk, opdrachthash en taaklease. De worker vergelijkt de bestanden van Chromium en Playwright met de vastgelegde inhoud. Dit bewijst de uitvoering op een beheerde worker binnen het lab. Een overgenomen worker kan een meetreeks verzinnen. Er is geen externe hardwareattestatie.

Alleen het opnieuw berekende ingebouwde recept mag in de proef draaien. De browser ontvangt één lokale pagina via onderschepping in een afzonderlijke Bubblewrap-omgeving. De werkomgeving bevat geen aanmeldgegevens, hostnetwerk of projectmap. Verzoeken buiten de ene navigatie tellen als fout. Projecttekst kan zichtbaar zijn op de screenshots. De server controleert de stapvolgorde, afmetingen en pakketbinding, codeert de PNG opnieuw en bewaart de vingerafdruk. Downloads vallen onder dezelfde projectrechten als het andere opdrachtbewijs. De PNG en het rapport kunnen projecttekst bevatten. Deel ze uitsluitend binnen de afgesproken kring.

## Besluiten en uitgaven

Een besluit voor een kandidaat is normaal 30 minuten geldig. Een korter gevraagd venster kan eerder eindigen. De lokale plaatsing, terugzetting of verwijdering vraagt een afzonderlijk besluit van 15 minuten. Een verlopen of al verbruikt besluit, gewijzigde bron, foutieve digest of andere bestemming geeft geen toestemming. Een weigering blijft zichtbaar. Een nieuwe inhoudelijke poging vereist actuele controles.

De optionele Ed25519-ondertekening gebruikt [lds-attest](cmd/attest/main.go) op een afzonderlijke vertrouwde computer. Beveilig de persoonlijke sleutel met het besturingssysteem en een afzonderlijke versleutelde kopie. Neem de publieke sleutel op via `LDS_TRUST_FILE`. Voor de eerste ondertekening zijn de handelingen als volgt.

```bash
umask 077
lds-attest nieuw -privaat persoonlijk -publiek verificatie
lds-attest onderteken -privaat persoonlijk -bestand uitgifte.json -bewijs handtekening.json
lds-attest controleer -publiek verificatie -bestand uitgifte.json -bewijs handtekening.json
```

Gebruik het exacte gedownloade bewijs als `uitgifte.json`. Controleer vóór ondertekening bronversie, bestandshashes en besluiten. Stuur alleen `handtekening.json` terug via de Studio. De gekoppelde openbare sleutel is blijvend herkenbaar. Verwijderen of zomaar vervangen sluit de eerder geconfigureerde installatie af. Plan vervanging via afzonderlijk getest beheer. Deze proef ondertekent het uitgiftebewijs. Hij verleent geen vertrouwen van een publiek besturingssysteem of certificaatwinkel.

## Noodstop en onderzoek

1. Open **Noodstop**. Controleer de gevolgen, bevestig met `Studio` en kies **Alles stoppen**. De planner stopt nieuwe toewijzingen, beëindigt actieve opdrachten en trekt workerrechten in. Een extern proces kan pas na contact de intrekking waarnemen. Onderbreek bij twijfel de testomgeving via het eigen beheer.
2. Controleer de gebeurtenissen per project en haal de exacte commit, opdracht, poging, tijd en bewijsverwijzing op. Bewaar geen onbeperkt netwerkverkeer, cookie-inhoud, codes of getroffen bronbestanden in een openbaar verslag.
3. Trek ook gecompromitteerde bronrechten bij de uitgever in. Blokkeren van een import in Studio trekt het externe recht zelf niet in. Behoud aangetaste gegevens afgeschermd voor onderzoek. Gebruik bij twijfel een nieuwe geïsoleerde omgeving en de [herstelprocedure](BACKUP_RESTORE.md).
4. Los de oorzaak op, herhaal de gerichte negatieve en positieve proeven en controleer de bron opnieuw. **Hervatten** maakt geen oude koppelingen geldig. Koppel schone workers en start alleen verantwoord werk opnieuw.

De negatieve proeven richten zich uitsluitend op eigen code, tijdelijke databases en geïsoleerde testinstanties. Zie [THREAT_MODEL.md](THREAT_MODEL.md) voor de resterende risico’s.
