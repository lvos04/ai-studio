# Git-dienst voor de lokale werkplaats

De lokale uitgave bevat **Forgejo 15.0.13+lds.1** voor Linux x86-64. De ZIP en het beheerimage gebruiken hetzelfde bestand. Studio controleert de inhoud bij de bouw en vóór de installatie. Het is een eigen bouw op basis van [Forgejo 15.0.13](https://forgejo.org/releases/15.x/).

## Originele bron en wijzigingen

Het [bronarchief](https://codeberg.org/forgejo/forgejo/releases/download/v15.0.13/forgejo-src-15.0.13.tar.gz) bevat de Go-bron, leveranciersmap en al gegenereerde webbestanden. De SHA-256 is `1bc3ab087f26103c64441b44a4366e47bb56ea912db3eaaa17f36f239f472150`. Op 13 december 2026 zijn de [afzonderlijke handtekening](https://codeberg.org/forgejo/forgejo/releases/download/v15.0.13/forgejo-src-15.0.13.tar.gz.asc) en de [gepubliceerde sleutelvingerafdruk](https://forgejo.org/download/) gecontroleerd. De bouwer accepteert alleen dezelfde bytes.

[Het volledige recept](../../scripts/forgejobouw.py) vervangt drie modules in de tijdelijke leveranciersmap en past de bijbehorende modulelijsten aan. De publieke modulearchieven zijn ook via de Go-controlesomdienst opgehaald. Het recept controleert hun eigen SHA-256 en de versies in het uitvoerbare bestand. De Go-bron van Forgejo zelf blijft gelijk.

| Onderdeel | Oorspronkelijk | In deze bouw |
|---|---|---|
| Go | 1.26.11 | 1.26.12 |
| [chi](https://github.com/go-chi/chi/tree/v5.4.0) | 5.3.2 | 5.4.0 |
| [net](https://pkg.go.dev/golang.org/x/net@v0.64.0) | 0.62.0 | 0.64.0 |
| [crypto](https://pkg.go.dev/golang.org/x/crypto@v0.60.0) | 0.59.0 | 0.60.0 |

De versieaanduiding vermeldt de eigen variant. De werkplaats gebruikt PostgreSQL. Daarom bouwt het recept zonder cgo en zonder de optionele SQLite-ondersteuning. De ingebedde webbestanden en tijdzonegegevens blijven beschikbaar.

## Zelf controleren

Werk in de hoofdmap van de Git-kloon. De eerste bouw vereist een verbinding met de genoemde openbare bronnen. De feitelijke compilatie gebruikt uitsluitend de lokale leveranciersmap.

```bash
source scripts/omgeving.sh
python3 scripts/haal-gereedschap.py go
python3 scripts/forgejobouw.py --opnieuw
sha256sum "$KETEN/bin/forgejo"
go version -m "$KETEN/bin/forgejo"
```

De verwachte SHA-256 is `b9efc90f33687a005662d47e6fc025525ce06b218633b6a03d67e28487e8696c`. Het pakket bevat geen gebruikersprofiel. De oude migratieproef gebruikt expliciet de oorspronkelijke distributie in een eigen container. De gegevens van die proef zijn tijdelijk.

De [licentie van het project](https://codeberg.org/forgejo/forgejo/src/tag/v15.0.13/LICENSE), de licenties van de gebruikte onderdelen en hun auteursvermeldingen staan bij de oorspronkelijke bronnen. De kleine set wijzigingen, alle bronlocaties en de instructies voor deze variant staan bij deze uitgave. Controleer de voorwaarden vóór eventuele verdere verspreiding.
