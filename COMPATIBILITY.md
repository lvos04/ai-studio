# Compatibiliteit

Deze lijst beschrijft de onderzochte omgeving van 12 en 13 december 2026. Beschikbaarheid buiten dit profiel moet opnieuw worden vastgesteld. De bewijsbestanden bij de uitgave bevatten de definitieve meetmomenten en commit.

| Laag | Onderzocht | Grens |
|---|---|---|
| Ontwikkelomgeving | Linux x86-64, Go 1.26.12, Git 2.53.0, Node.js 22.22.1, npm 9.2.0, Python 3.14.4 | Geen installatieproef op een andere CPU-architectuur |
| Interface | React 19.3.1, TypeScript 6.0.3, esbuild 0.28.2, PDF-lezer 6.5.438 | Lokale lettertypen, geen externe webscripts |
| Automatische browser | Playwright 1.66.0 met Chromium 160.0.8195.19, Firefox 162.0 en WebKit 27.2 | Desktop, tablet en smal scherm in emulatie. De volledige functiecollectie is voor Chromium. |
| Lokale databases | PostgreSQL 16.15 in het proceslab en 18.7 in de container | Twee aparte testclusters. Geen overgang van een fysieke PostgreSQL 16-cluster naar 18. |
| Containeromgeving | Docker Engine 29.1.3, Linux cgroup v2, PostgreSQL 18.7 uit bron op Alpine 3.25.0 | Eigen netwerken en tijdelijke volumes op één machine |
| Linux-worker | Voorganger 0.1.0 en opvolger 0.1.1 met programmameting | Overstap per project op een gepauzeerde, herbruikbare reservering. Het protocol blijft `lds.worker/v1`. |
| Git en runner | [Forgejo 15.0.13+lds.1](release/forgejo/README.md) en Forgejo Runner 13.3.0-lds.1 | Ingebouwde privérepositories en een native proefworkflow op een afgezonderde worker |
| Custom App | TrueNAS SCALE 25.10.8, ix-app 1.4.11, sjabloonbibliotheek 2.3.22 | Afzonderlijke formulierproef en installatie via de eigen middleware van een tijdelijke VM met een lokale catalogus en register |
| Worker-VM | QEMU 10.2.1, Linux-generieke kernel 7.0.0-48, één CPU via softwarevirtualisatie en 512 MiB | Schijfloos, geen netwerkkaart. Eén virtuele poort naar de testdienst. |
| Offlineproef van de ZIP | Linux x86-64, QEMU 10.2.1, Linux 7.0.0-48 en KVM met twee CPU’s en 2.816 MiB | Twee starts, één virtuele werkschijf, geen netwerkkaart. Het kleine testsysteem gebruikt de programmabestanden van het lokale Linux-profiel, inclusief PostgreSQL 16 en Node.js. |
| Herstel-VM | QEMU 10.2.1, Linux 7.0.0-48 en KVM met één CPU en 3.072 MiB | Nieuwe gast per poging. Geen netwerkkaart, hostopslag of gedeeld gegevensvolume. Terugval op softwarevirtualisatie voor deze proef is niet gemeten. |
| Opstartvoorbeeld | QEMU 10.2.1, OVMF 2025.11, eigen UEFI-proefimage | Alleen het virtuele testdoel, geen ingreep aan een fysiek apparaat |
| Android | SDK-platform 35, build-tools 36.0.0, Java 21, emulator 37.2.13, systeembeeld API 35 x86-64 | Afzonderlijke netwerknaamruimte en virtuele versnelling. Geen fysieke telefoon of publicatiedienst. |
| Windows | PE32+ voor x86-64, MSI met wixl, installatie en bediening via Wine 10 en Xvfb op Linux | Geen native Windows-VM of codecertificaat |
| Tekstproef | Afzonderlijke programmaversies volgens [PROVIDERS.md](PROVIDERS.md), lokale rekenkern build b12977 | Aparte geïsoleerde processen met dezelfde lokale gegevensbron. Geen account of betaalde aanvraag. |
| Contracten | OpenAPI 3.1, JSON Schema 2020-12 en gereedschapsprotocol 2025-11-25 | Beperkte set van negen taakfuncties, geen algemene beheer-API voor de host |
| Inventaris | Syft 1.57.2, CycloneDX 1.6 en 1.7, Gitleaks 8.30.1 | Schema- en inhoudscontroles binnen de onderzochte bron en images |

## Opslagversies

De migratieprocedure controleert de eerder toegepaste bestandsnamen en SHA-256. De proef begint bij de lokale voorganger `c3f27d6` met drie migraties. De volgorde in [migrations](migrations) is leidend. De test bewaart instellingen, Git en een ingeplande taak tijdens de migratie. Na een tweede start wordt een nieuwe schrijfactie gecontroleerd. De oudere versie mag het nieuwere schema niet gebruiken. Een koude kopie is nodig voor terugkeer.

## Als een versie verandert

Controleer eerst de bron en licentie van het gewijzigde onderdeel. Bouw in een nieuwe ketenmap. Vergelijk de contracten, voer de gerichte integratieproef uit en herhaal de volledige gebruikersroute die daarvan afhankelijk is. Een afwijkend referentiebeeld vereist visuele beoordeling. Vervang nooit de opgeslagen referentie om uitsluitend een foutmelding te laten verdwijnen.
