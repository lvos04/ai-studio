# Bewaren, herstellen en terugkeren na een update

Voor het [wizardprofiel](CUSTOM_APP.md) gebruikt de kluis onder 568:568 de map `/appdata/lds`, inclusief het afgeschermde databasebestand. Het doel moet een lege dataset zijn. De nieuwe koppelingen in `/appdata/secrets` blijven buiten het archief. Het hulpprogramma weigert een omzetting van het oude profiel naar 568. De opdrachten hieronder gelden alleen voor het oude profiel.

**Kies eerst het juiste scenario.** Een gewone herstart gebruikt hetzelfde gegevensvolume en behoudt de sessies. Een herstel uit de kluis begint met uitgeschakelde planning, ingetrokken sessies en oude workeridentiteiten die niet meer geldig zijn. Een terugkeer naar een oude softwareversie gebruikt de kopie van vóór de migratie.

De onderstaande commando’s gelden alleen voor de lokale Docker-testopstelling. Het wegwerplab van `studio.sh starten` heeft geen blijvend volume. De standaardwizard is beproefd met een gesimuleerde opslagaanvraag. Herstel van een echt ixVolume via de TrueNAS-interface is een open validatie. Verbind dit hulpprogramma nooit met de beheeromgeving van een NAS.

## Wat er wordt bewaard

| Onderdeel | In de koude kopie |
|---|---|
| PostgreSQL | De uitgeschakelde databasecluster met beide databases. Gebruik dezelfde ondersteunde hoofdversie. |
| Git | Lokale bronopslag en het Forgejo-gegevenspad met configuratie, repositories, meldingen en uitgaven |
| Studio | Projecten, bewijzen, artefacten, versleutelde tweede factoren en de installatieconfiguratie in het volume |
| Tijdelijke mappen | `studio/tmp` en `smid/tmp` zijn uitgesloten, evenals ongebruikte startcodes en herstelmarkeringen |
| Externe bestanden | Afzonderlijk bewaren indien van toepassing. Dit omvat beheersleutels, extern beheerde certificaten en de publieke verificatiesleutel. |
| Werkomgevingen en caches | Opnieuw opbouwen. Maak geen kopie van actieve workersessies voor hergebruik. |

`lds-kluis` controleert de structuur en weigert een volume waarop PostgreSQL nog actief kan zijn. Het programma verpakt toegestane bestanden als een gecomprimeerde stroom en versleutelt die met AES-GCM en een afzonderlijke sleutel van 32 bytes. Blokken zijn verbonden met de voorgaande toestand. Herstel controleert volgorde, volledigheid, bestandspaden, bestandstypen, eigenaars en ruimte. De bovengrens is 16 GiB uitgepakte gegevens en 300.000 vermeldingen. Plan vóór die grens een ander getest herstelpad. De kopie bevat ook gevoelige installatiebestanden. Bewaar haar daarom afgeschermd.

## 1. Koude kopie in een lokaal lab

1. Noteer image, digest, databaseschemaversie en hashes van belangrijke uitgaven. Laat de runners leeglopen. Wacht tot de privéspiegel is bijgewerkt. Voer een noodstop uit als het om een incident gaat.
2. Sluit de eigen testinstallatie ordelijk af. Wacht op het einde van PostgreSQL en de andere processen. Verwijder bij een storing nooit handmatig een databasevergrendeling om de test te laten doorgaan.
3. Gebruik een eigen gemarkeerd testvolume. Het label `lds.eigenaar` moet gelijk zijn aan het opgegeven label. Naam en label beginnen met `lds-` en gebruiken de in het testscript gecontroleerde tekens. `LDS_IMAGE` moet de bijbehorende lokale versie van Studio zijn. Het hulpmiddel gebruikt de lokale standaardengine en weigert een ander Docker-doel.
4. Houd sleutel en kopie gescheiden. Voor de volgende commando’s staan `SLEUTEL` en `KOPIE` voor nieuwe absolute bestandspaden in privéopslag onder de eigen ketenmap. `BRON`, `DOEL` en `EIGENAAR` verwijzen naar de eigen proefvolumes en het gemeenschappelijke eigenaarslabel. Geef nooit de inhoud van een sleutel mee via de commandoregel.

```bash
source scripts/omgeving.sh
python3 scripts/labkopie.py nieuw --sleutel "$SLEUTEL"
flock "$LDS_STACK_LOCK" python3 scripts/labkopie.py bewaar \
  --sleutel "$SLEUTEL" --kopie "$KOPIE" --volume "$BRON" --eigenaar "$EIGENAAR"
sha256sum "$KOPIE"
```

Controleer de gemelde hash. Bij een fout blijft een bestaande kopie intact. Een mislukte nieuwe kopie moet worden verworpen. Voorzie een afzonderlijke, geautoriseerde opslagplaats voor een externe versleutelde kopie en bewaar de sleutel via een onafhankelijk kanaal. Er is in deze uitgave geen externe overdracht uitgevoerd.

## 2. Herstellen zonder de bron te wijzigen

1. Start met de exacte eerdere versie en een onafhankelijk, leeg, gemarkeerd volume. Controleer herkomst en SHA-256 van het archief vóór herstel. Een intacte versleutelde kopie helpt niet als de juiste sleutel ontbreekt.
2. Gebruik de handleiding voor de lokale proef. Voer het herstel alleen uit als geen gebruiker van het doelvolume actief is.

```bash
flock "$LDS_STACK_LOCK" python3 scripts/labkopie.py herstel \
  --sleutel "$SLEUTEL" --kopie "$KOPIE" --volume "$DOEL" --eigenaar "$EIGENAAR"
```

3. Koppel het nieuwe volume aan `/data` van een afzonderlijke testinstallatie met de oorspronkelijke TLS-naam. Zet eventueel vereiste externe beheersbestanden terug via hun eigen kanaal. Start de container. Een herstelmarkering zorgt dat de dienst oude sessies intrekt, lopende opdrachten stopt en Git-versies, bewijsobjecten, pakketten, beschikbare OCI-lagen en handtekeningen controleert.
4. Controleer de healthcheck, meld opnieuw aan en controleer de noodstop. Vergelijk de broncommit met de privéspiegel. Controleer het ticket, haal minstens één uitgave, softwarelijst en bewijs op en bereken de SHA-256 opnieuw. Controleer of een oude sessie en een oude worker geen toegang krijgen.
5. Herstel geen verlopen externe accounts door tokens uit een oude werkmap terug te kopiëren. Na beoordeling kan de eigenaar de planning hervatten, nieuwe workers koppelen en een afzonderlijk proefproject bouwen. Bewaar het oorspronkelijke stilgezette volume tot de uitkomst is vastgelegd.

Bij een fout in de laatste stap van het uitpakken kan het doel gedeeltelijk gevuld zijn. Laat het dan uitgeschakeld. Onderzoek de oorzaak en herhaal op een nieuw leeg doel. Gebruik nooit de enige intacte kopie als schrijfbestemming.

## 3. Upgrade en terugkeer

* Maak vóór elke wijziging een koude kopie en leg de versie vast. Test de nieuwe beheerlaag eerst op een afzonderlijke proefopstelling. Controleer schema, referenties, bestaande opdrachten, nieuwe schrijfacties en een tweede herstart.
* Start oudere software nooit verder op een reeds gemigreerde database. De migratieproef laat de oudere dienst het onbekende schema weigeren. Terugkeer gebruikt de eerdere software en een nieuw volume uit de kopie van vóór de wijziging. Wijzigingen van daarna zitten niet in die kopie.
* De lokale regressieproef bouwt de voorganger uit de Git-historie. Zie `scripts/bouw-voorganger.py`. `bash studio.sh testen herstel upgrade` draait de bijbehorende controles met tijdelijke volumes. Het gebruikte tweede volume staat op dezelfde fysieke testmachine.

## Herstel in een lege virtuele machine

De meetstap `herstel` stopt de eigen testinstallatie voordat de kluis wordt aangeroepen. Hij leest het programmabestandssysteem van een afzonderlijke, nooit gestarte container van dezelfde versie. Dit gaat als [initramfs](https://docs.kernel.org/filesystems/ramfs-rootfs-initramfs.html) naar een nieuwe Linux-gast zonder netwerkkaart. Alleen de gast ziet zijn eigen lege gegevensmap. Het herstelprogramma krijgt de sleutel en de versleutelde kopie via een tijdelijk kanaal. Er is geen aan de gast gekoppelde hostmap.

Eerst moet een afzonderlijke gast de ongeldige invoer afwijzen vóór de diensten starten. De positieve proef doorloopt daarna de normale start met beperkte rechten. De test controleert het bestaande TLS-certificaat, weigering van een oude sessie, nieuwe aanmelding, een actieve noodstop, ingetrokken workers, de branch in Forgejo en het opgeslagen meldingsnummer. Van de gedownloade ZIP, het containerarchief en de softwarelijst moet de SHA-256 overeenkomen met de waarde van vóór de kopie. De diensten sluiten af voor de gast uitschakelt.

De bewijsmap van deze stap bevat `herstelvm.json` met de kernelhash, het gastgeheugen, de gemeten duur en de afzonderlijke controlepunten. Die duur omvat uitsluitend het opstarten, terugzetten en toetsen in de VM. De voorbereidingen en het maken van de kopie vallen erbuiten. Beide gasten draaien na elkaar op dezelfde fysieke computer.

## Nog te meten

Kies voor een toekomstige installatie pas na een opslagmeting de quota en bewaartermijnen. Een voorstel uit het bouwplan is dagelijks gegevens veiligstellen, wekelijks een volledige kopie bewaren en ieder kwartaal een herstel oefenen. Het beoogde maximale gegevensverlies van 24 uur en een hersteltijd van vier uur zijn niet aangetoond. Automatische planning, een onafhankelijke externe kopie, een andere fysieke host, een ZFS-herstel en een operationele TrueNAS-upgrade zijn niet beproefd.
