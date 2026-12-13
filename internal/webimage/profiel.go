package webimage

import (
	"fmt"
	"strings"

	"studio.local/lds/internal/contract"
)

// Profile hoort alleen bij het controleerbare, vaste webrecept. De demonstratie
// gebruikt een niet-bestaande domeinnaam die alleen in een testgast is ingericht.
func Profile(c contract.Image, sha string) contract.InstallProfile {
	name, tag, _ := strings.Cut(c.Name, ":")
	return contract.InstallProfile{
		Schema: "lds.custom-app/v1", System: "TrueNAS SCALE 25.10.8", Catalog: "ix-app 1.4.11",
		Commit: sha, Digest: c.Digest, Archive: c.Archive, Name: name, Repository: "register.invalid:5443/ontwikkeling/" + name,
		Tag: tag + "@" + c.Digest, Platform: "linux/amd64", User: 16324, Group: 16324, Protocol: "tcp",
		HostPort: 18080, Port: 8080, Timezone: "Europe/Amsterdam", Restart: "unless-stopped", Health: "/healthz",
		CPUs: 1, Memory: 128, Storage: "none", Published: false,
	}
}

func Instructions(c contract.Image, sha string) []byte {
	p := Profile(c, sha)
	return []byte(fmt.Sprintf(`# Installatiekaart voor een eigen webapp

**Afzonderlijke lokale proef** · %s · %s · %s

Houd deze kaart bij het ontvangen uitgiftebewijs en de softwarelijst. Open in Studio **Uitgaven → Linux-image → Archief controleren**. Kies je TAR-bestand. De browser berekent de controlewaarde lokaal. Vergelijk ook de manifestdigest met de vertrouwde, goedgekeurde versie.

* Git-versie %s
* Lokale naam %s
* SHA-256 van het TAR-bestand %s
* OCI-manifest %s
* SHA-256 van de configuratie %s
* SHA-256 van de softwarelijst %s

## Voorbereiden

Deze kaart verstuurt of installeert niets. De repository hieronder is een voorbeeld uit het afgeschermde testregister. Gebruik alleen een door de eigenaar ingerichte, bereikbare testregistry met geverifieerd certificaat. Een beheerder van het lab moet de tag eerst beschikbaar maken en bevestigen dat de teruggelezen digest exact overeenkomt. Stop bij verschil. Geef geen productiegegevens of apparatentoegang.

Controleer of de hostpoort vrij is en uitsluitend bereikbaar is vanuit het afgeschermde lab. De webapp heeft zelf geen aanmelding of HTTPS. Gebruik een vertrouwde TLS-ingang voor toegang buiten de lokale proef. Zonder afzonderlijke netwerkafscherming niet installeren.

## Velden in Install Custom App

| Veld | Waarde voor de afzonderlijke proef |
|---|---|
| Application Name | %s |
| Repository | %s |
| Tag | %s |
| Pull Policy | Alleen ophalen als de versie ontbreekt |
| Timezone | %s |
| Restart Policy | Unless Stopped |
| Custom User | Aan met User ID %d en Group ID %d |
| Add Ports | Published, Host Port %d, Container Port %d, TCP |
| Enable Resource Limits | Aan met CPUs %d en Memory (in MB) %d |
| Environment Variables, Storage, Portals, Devices, GPU, extra capabilities | Leeg of uit |
| Host Network, Privileged, TTY, Stdin, Disable Builtin Healthcheck | Uit |
| Entrypoint en Command | Leeg laten |

De installatiewizard kan een eigen aanvullende groep toekennen. De vaste dienst gebruikt geen schijven of hostpaden. Controleer na de start de status en het HTTP-pad %s. Open daarna de webapp en probeer de hoofdfunctie op computer en telefoon.

## Bijwerken, terugkeren en verwijderen

1. Bewaar vóór de wissel de vorige gecontroleerde kaart, het archief, de softwarelijst en de digest. Exporteer eventuele gegevens uit de browser. De webdienst heeft geen serveropslag of database om te migreren.
2. Vergelijk naam, poorten en rechten. Vraag expliciet toestemming voor de gekozen versie en een korte onderbreking. De duur hangt van het lab af. Vervang alleen de tag met digest en herhaal beide controles.
3. Bij een afwijking zet je de oude tag met digest terug en herhaal je de controles. Verwijder bij het beëindigen van de proef alleen de eigen testinstallatie. Controleer dat de poort niet meer naar de testdienst verwijst. Bewaar de uitgave apart.

In een los Docker-lab kan een beheerder het gecontroleerde archief met docker image load importeren. Gebruik de opgegeven gebruiker en groep, alleen-lezen opslag, geen extra mogelijkheden, hostapparaten of volumes. De aparte Docker-proef gebruikt ook een strengere grens van een halve CPU. Het getoetste wizardsjabloon vereist ten minste één CPU.

De formulierproef gebruikt gesimuleerde middleware. Een containerproef bewijst geen installatie door TrueNAS.
`, p.System, p.Catalog, p.Platform, sha, c.Name, c.Archive, c.Digest, c.Config, c.SBOM, p.Name, p.Repository, p.Tag, p.Timezone, p.User, p.Group, p.HostPort, p.Port, p.CPUs, p.Memory, p.Health))
}
