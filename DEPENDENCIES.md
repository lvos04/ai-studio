# Bronafhankelijkheden en herkomst

De [versie- en licentielijst](release/onderdelen.md) omvat de 20 externe Go-modules uit de geselecteerde modulegraaf en 54 npm-pakketten uit de lockfile. De [machinaal leesbare lijst](release/onderdelen.lock.json) legt ook de integriteitswaarde per pakket vast. De [softwarelijst van de bron](release/bron.cdx.json) gebruikt CycloneDX 1.6. Een vermelding in de broninventaris betekent niet dat het pakket in elke uitvoerbare versie zit.

* `go.mod` en `go.sum` leggen de directe en gebruikte transitieve afhankelijkheden vast. Het inventarisprogramma leest daarnaast de volledige modulegraaf met een tijdelijke kopie van het modulebestand. Het markeert de modules die `go list -deps ./cmd/...` terugvindt apart.
* `package.json` en `package-lock.json` leggen de webversies vast. De installatie gebruikt `npm ci --ignore-scripts`. Optionele binaire pakketten voor andere platformen zijn opgenomen. Daarvoor is bij het samenstellen de pakketmetadata inclusief integriteit vergeleken met de lockfile.
* De licentieaanduidingen zijn inventarisgegevens. De tekst bij het exacte onderdeel is leidend. Het pictogrammenpakket bevat zowel ISC- als MIT-vermeldingen. De lokaal gebruikte lettertypen vallen onder OFL-1.1. De PDF-lezer vermeldt Apache-2.0. Licenties en kennisgevingen van plaatselijk geïnstalleerde componenten kunnen ongewijzigd worden gekopieerd met `python3 scripts/afhankelijkheden.py --teksten "$KETEN/licenties"`.
* Studio kent geen automatisch toegekende distributielicentie voor de eigen code. De lokale oplevering geeft geen verklaring over merkrechten, accountvoorwaarden of de geschiktheid voor een publieke herverdeling.

## Externe programma’s en images

| Onderdeel | Versie en vindplaats | Licentiebron of grens |
|---|---|---|
| Go | 1.26.12, [distributie](https://go.dev/dl/) | [Go-licentie](https://go.dev/LICENSE), lokale tekst bij de installatie |
| Forgejo | [eigen bouw 15.0.13+lds.1](release/forgejo/README.md), [vrijgaven](https://forgejo.org/releases/15.x/) | [GPL versie 3](https://codeberg.org/forgejo/forgejo/src/tag/v15.0.13/LICENSE), zie ook de herkomst van de daarin opgenomen componenten |
| Forgejo Runner | 13.3.0-lds.1, [eigen bouw](release/runner/README.md) op [bron bij het label](https://code.forgejo.org/forgejo/runner/src/tag/v13.3.0) | [GPL versie 3](https://code.forgejo.org/forgejo/runner/src/tag/v13.3.0/LICENSE), alleen proefworker |
| PostgreSQL | [18.7 uit bron](https://www.postgresql.org/ftp/source/v18.7/) in de beheercontainer, 16.15 in het proceslab | [PostgreSQL License](https://www.postgresql.org/about/licence/) |
| Alpine 3.25.0 met Git, curl, setpriv en tini | Vast basisimage in [Dockerfile](packaging/truenas/Dockerfile) | Pakketten en licenties in de [distributie-index](https://pkgs.alpinelinux.org/packages?branch=v3.25). De softwarelijst hoort bij het gebouwde image. |
| BusyBox | 1.37.0, [proefimage](packaging/truenas/Proef.Dockerfile) | [Licentie-informatie van het project](https://busybox.net/license.html) |
| Optionele browser bij de ZIP | Playwright-kern 1.66.0 en [Chrome Headless Shell](https://playwright.dev/docs/browsers#chromium-headless-shell) 160.0.8195.19 | Afzonderlijke programma’s, beide archieven buiten de distributie. De [aanlevering](scripts/browserpakket.py) controleert SHA-256 en de worker verifieert de [volledige bestandslijst](internal/contract/browser.go). |
| Multica | 0.15.0, afzonderlijk getest | [Aanvullende voorwaarden](https://github.com/multica-ai/multica/blob/v0.15.0/LICENSE), niet opgenomen |
| Trivy | 0.77.0, [uitgave](https://github.com/aquasecurity/trivy/releases/tag/v0.77.0) | [Apache-2.0](https://github.com/aquasecurity/trivy/blob/v0.77.0/LICENSE), losse databank met tijdstip en controlewaarde in de meetgegevens |
| Syft | 1.57.2, [bron en licentie](https://github.com/anchore/syft/tree/v1.57.2) | Apart testgereedschap voor de inventaris |
| QEMU, firmware en Linux-kernel | [Ubuntu-pakketversies en SHA-256](templates/os/ubuntu.lock.json) | Afzonderlijke proefgereedschappen, zie de licentiebestanden van de betreffende pakketten |
| TrueNAS-formulier | [Bronnen en vastgelegde hashes](tests/integratie/formulier.lock.json) | Uitsluitend plaatselijk gebruikt voor formuliercontrole. De distributie, interfacebestanden en catalogus zijn geen onderdeel van de broncode. |
| Android SDK, emulator, Java en aanbiedersprogramma’s | [Geteste versies](COMPATIBILITY.md) | Vooraf apart te installeren op basis van eigen gebruiksrechten. Geen gebruikersprofielen, beeldbestanden of uitvoerbare programma’s van de aanbieders in de ZIP. |

De SHA-256-pinnen en downloadlocaties van de gebruikte losse bouwprogramma’s staan in [haal-gereedschap.py](scripts/haal-gereedschap.py), [forgejobouw.py](scripts/forgejobouw.py) en [runner-bouw.py](scripts/runner-bouw.py). Alleen de migratieproef gebruikt de ongewijzigde Git-dienst uit [de voorganger](scripts/bouw-voorganger.py). De beheerlaag gebruikt een minimaal initprofiel. De normale worker heeft een lege basis en één statisch gekoppeld Go-programma. Het aparte proefimage bevat BusyBox en de native runner. De basisimages zijn aan hun digest gebonden. De tijdens de beheerbouw opgehaalde Alpine-pakketten gebruiken het actuele pakketarchief. Een latere bouw kan daardoor een andere digest opleveren.

## Verifiëren

Voer na de webbouw `python3 scripts/afhankelijkheden.py` uit. Alleen `--bijwerken` herschrijft de drie opgeslagen lijsten. Controleer een wijziging in lockfiles, licentie of hash handmatig. `scripts/software.py` controleert de bron en de drie Syft-inventarissen met vastgelegde [CycloneDX-schema’s](https://cyclonedx.org/docs/1.6/json/). De image-inventarissen gebruiken versie 1.7. Vermeldingen kunnen ook bestanden en systeemelementen zijn. Ontbrekende licentiegegevens in een scannerresultaat zijn geen toestemming voor herverdeling.

Voor de precieze geïnstalleerde pakketten en de herhaalopdrachten zie [de testhandleiding](TESTEN.md) en de uitgave-inventaris. Controleer bij eventuele verdere distributie afzonderlijk de bron-, kennisgevings- en licentieverplichtingen van alle opgenomen onderdelen.
