# Eigen bouw van Forgejo Runner voor de geïsoleerde proef

De variant **13.3.0-lds.1** komt van [Forgejo Runner v13.3.0](https://code.forgejo.org/forgejo/runner/src/tag/v13.3.0). De uitvoering is beperkt tot de afgeschermde eenmalige zelftest van Studio. De programmabinary komt uit een eigen bronbouw.

| Wat | Herkomst of controlewaarde |
|---|---|
| Upstream | `code.forgejo.org/forgejo/runner/v13@v13.3.0`, Git `141cae9de4e13c32c489d99b94bdffa38ca0a431` |
| Go-module | `h1:gBRYwHamdUPBl2c0+Qb7vRgJciwB509j1ATWW+et698=` |
| Eigen modulelijst | [runner.mod](runner.mod) en [12 aanvullende controlesommen](runner.sum) naast de 199 uit de oorspronkelijke bron |
| Volledige bouwinstructie | [runner-bouw.py](../../scripts/runner-bouw.py) met Go 1.26.12 op Linux x86-64 |
| Uitvoer | SHA-256 `6c0811d438454fa1bad41a4e354fd564a28e7764dba37f4a67ea820f99d6d14f` |
| Licentie | [Upstream GPL](https://code.forgejo.org/forgejo/runner/src/tag/v13.3.0/LICENSE) en de eigen licenties van de onderdelen |

## Wijzigingen

De eigen bouw van 13 december 2026 wijzigt de versievermelding en de modulelijst. De bronbestanden van de runner blijven ongewijzigd. De aanpassing van de compressiebibliotheek volgt het [beveiligingsadvies van de beheerder](https://github.com/klauspost/compress/security/advisories/GHSA-fpmh-frq8-7rj8). De overige wijzigingen volgen uit de nieuwe versie van het netwerkpakket en de bijbehorende modulevereisten.

| Module | Voorheen | Eigen bouw |
|---|---|---|
| github.com/klauspost/compress | 1.18.7 | 1.20.2 |
| golang.org/x/net | 0.62.0 | 0.65.0 |
| golang.org/x/sync | 0.24.0 | 0.25.0 |
| golang.org/x/sys | 0.49.0 | 0.51.0 |
| golang.org/x/term | 0.47.0 | 0.49.0 |
| golang.org/x/text | 0.43.0 | 0.45.0 |

## Herhalen

Kies een lege eigen ketenmap buiten de projectmap en laad `source scripts/omgeving.sh`. Voer `python3 scripts/haal-gereedschap.py go forgejo-runner` uit. Het bouwprogramma haalt de broncode en de vastgelegde onderdelen op via de openbare Go-moduleproxy en controleert ze via de Go-verificatiedienst en de lokale controlesommen. De volledige modulebron staat na het bouwen in de eigen modulecache. Het resultaat wordt pas na de eindcontrole als `$KETEN/bin/forgejo-runner` geïnstalleerd.

De bron en de bouwinstructies voor deze variant horen bij elkaar. De uitgave is voor eigen lokale proeven. Controleer vóór verspreiding de voorwaarden voor de volledige bijbehorende broncode en alle onderdelen van de container. De [omgevingstest](../../TESTEN.md) gebruikt de ingebouwde registratieproef en verifieert het opruimen van de tijdelijke identiteit.
