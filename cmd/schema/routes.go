package main

import (
	"studio.local/lds/internal/attest"
	"studio.local/lds/internal/broker"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/runtimecheck"
	"studio.local/lds/internal/studio"
)

type route struct {
	path, summary, access string
	body                  any
	required              string
}
type empty struct{}
type confirm struct{ Confirm string }
type factor struct{ Challenge, OTP string }
type account struct{ Login, Password, Project, Role string }
type emergency struct {
	Stop    bool
	Confirm string
}
type action struct{ Action, Confirm string }
type removal struct{ Confirm, Digest string }

var routes = []route{
	{"healthz", "Controleer de verbinding met de database", "open", nil, ""},
	{"readyz", "Controleer database, Git en opslag", "open", nil, ""},
	{"lifecycle/v1/status", "Lees de openbare appstatus", "open", nil, ""},
	{"connector/v1/discover", "Lees de mogelijkheden van Studio", "hub", nil, ""},
	{"connector/v1/health", "Lees de gezondheid van kerndiensten", "hub", nil, ""},
	{"connector/v1/hub-link", "Lees de koppelstatus", "hub", nil, ""},
	{"connector/v1/hub-link/unlink", "Beëindig het Hub-vertrouwen", "hub", empty{}, ""},
	{"integrations/key", "Kopieer, roteer of trek de Studio-sleutel in", "owner", studio.KeyRequest{}, "action"},
	{"integrations/status", "Test een Studio-sleutel met uitsluitend leesrecht", "key", nil, ""},
	{"integrations", "Lees lokale koppelingen", "owner", nil, ""},
	{"integrations", "Wijzig of controleer een koppeling", "owner", studio.IntegrationRequest{}, "action"},
	{"local-ai", "Stel een tijdelijke lokale tekstvraag", "owner", studio.LocalQuestion{}, "project commit text"},
	{"session", "Lees de huidige aanmelding of startstatus", "open", nil, ""},
	{"bootstrap", "Maak de eerste eigenaar aan met een eenmalige startcode", "open", studio.Login{}, "login password code"},
	{"login", "Meld een lokaal account aan", "open", studio.Login{}, "login password"},
	{"logout", "Trek de huidige sessie in", "session", empty{}, ""},
	{"mfa/start", "Start inschrijving van een tweede factor", "session", empty{}, ""},
	{"mfa/confirm", "Bevestig de tweede factor met de huidige tijdcode", "session", factor{}, "challenge otp"},
	{"accounts", "Toon lokale rollen en projecttoegang", "owner", nil, ""},
	{"accounts", "Voeg een lezer of beoordelaar aan precies één project toe", "owner", account{}, "login password project role"},
	{"accounts/{id}/revoke", "Trek de projecttoegang en sessies in", "owner", confirm{}, ""},
	{"health", "Lees versie, synchronisatie en optionele capaciteitsmeting", "owner", nil, ""},
	{"usage", "Lees de lokale telling per project en rol", "owner", nil, ""},
	{"state", "Lees de actuele werkruimte binnen de eigen rechten", "session", nil, ""},
	{"events", "Lees gebeurtenissen of volg de stroom met een cursor", "session", nil, ""},
	{"capacity", "Simuleer een capaciteitsmeting in het wegwerplab", "owner-lab", contract.Capacity{}, "cpu free_mb disk_mb health"},
	{"emergency", "Stop nieuwe toewijzingen of hervat de planning", "owner", emergency{}, "stop confirm"},
	{"imports/{id}/check", "Controleer de ingestelde bron en lees de huidige hoofdversie", "owner", nil, ""},
	{"imports/{id}/revoke", "Blokkeer verdere toegang tot deze bron in Studio", "owner", confirm{}, "confirm"},
	{"projects/import", "Maak een project of neem een begrensde bronkopie over", "owner", studio.ImportRequest{}, "name target confirm"},
	{"projects/{id}/source", "Lees de bestanden van een bekende commit", "project", nil, ""},
	{"projects/{id}/export", "Download de gecontroleerde bron als ZIP", "project", nil, ""},
	{"projects/{id}/summary", "Download het afdrukbare projectrapport met plan en gecontroleerde bewijsverwijzingen", "project", nil, ""},
	{"projects/{id}/report", "Download het projectrapport met recente gebeurtenissen", "project", nil, ""},
	{"projects/{id}/brief", "Download de overdracht bij de huidige commit", "project", nil, ""},
	{"projects/{id}/messages", "Lees een pagina projectberichten", "project", nil, ""},
	{"projects/{id}/messages", "Stel een vraag bij de actuele commit of bewaar een notitie", "owner", studio.Question{}, "commit role text"},
	{"projects/{id}/cancel-message", "Stop de geselecteerde lokale projectvraag en trek de machtiging in", "owner", studio.CancelDialog{}, "question commit"},
	{"projects/{id}/compare", "Vergelijk een onbewaard concept met basis en actuele versie zonder te schrijven", "owner", studio.CompareRequest{}, "commit current path content"},
	{"projects/{id}/versions", "Bewaar een nieuw of gewijzigd bestand in een eigen Git-versie", "owner", studio.EditRequest{}, "commit path content"},
	{"projects/{id}/retry", "Hervat de synchronisatie met Forgejo", "owner", empty{}, ""},
	{"projects/{id}/repository", "Controleer branches en bescherming in Forgejo", "project", nil, ""},
	{"projects/{id}/staging", "Open de goedgekeurde lokale testomgeving", "project", nil, ""},
	{"issues", "Plan een projectmelding in Forgejo", "owner", studio.TicketRequest{}, "project commit title body"},
	{"issues/{id}/action", "Sluit of heropen een melding", "owner", studio.TicketAction{}, "action confirm"},
	{"goals/proposal", "Bekijk het plan en de bronbinding zonder taken aan te maken", "owner", studio.GoalRequest{}, "project goal"},
	{"goals", "Plan een opdracht, bouw, verificatie en beoordeling", "owner", studio.GoalRequest{}, "project goal"},
	{"builds", "Bouw de vastgelegde bron zonder tekstgeneratie", "owner", studio.GoalRequest{}, "project"},
	{"goals/{id}/cancel", "Stop het doel met alle afhankelijke taken", "owner", empty{}, ""},
	{"goals/{id}/requirements", "Koppel eisen, commit en functionele beoordelingen", "project", nil, ""},
	{"goals/{id}/preview", "Open een afgeschermde voorvertoning", "project", nil, ""},
	{"jobs/{id}", "Lees een taak zonder de tijdelijke bevoegdheden", "project", nil, ""},
	{"jobs/{id}/terminal", "Lees de afgeschermde leessessie van de verificatietaak", "owner", nil, ""},
	{"jobs/{id}/terminal", "Open of sluit de leesmodus of geef de toegewezen worker een leesopdracht", "owner", studio.TerminalRequest{}, "action commit"},
	{"jobs/{id}/pause", "Trek de huidige taaktoewijzing in en laat de opvolgers wachten", "owner", studio.JobControl{}, "goal commit fence updated state"},
	{"jobs/{id}/resume", "Hervat een taak binnen dezelfde looptijd en pogingengrens", "owner", studio.JobControl{}, "goal commit fence updated state"},
	{"jobs/{id}/cancel", "Stop het bijbehorende doel en alle deeltaken", "owner", empty{}, ""},
	{"jobs/delegate", "Vraag met een actieve toewijzing een begrensd bronadvies", "worker", studio.Delegate{}, "job_id fence grant task commit provider"},
	{"tools/call", "Gebruik het beperkte taakgereedschap met een tijdelijk recht", "grant", broker.Call{}, "job_id fence name arguments"},
	{"workers/{id}/package", "Download het Linux-pakket zonder code voor een open uitnodiging", "owner", nil, ""},
	{"workers/invite", "Maak een eenmalige koppelcode voor de gekozen rol", "owner", studio.InviteRequest{}, "name role"},
	{"workers/pair", "Wissel de eenmalige koppelcode in voor een workeridentiteit", "pair", contract.Pair{}, "code role schema version"},
	{"workers/pulse", "Bevestig bereikbaarheid en verleng desgewenst een toewijzing", "worker", contract.Pulse{}, "ready schema"},
	{"workers/claim", "Vraag één passende taak aan", "worker", empty{}, ""},
	{"workers/result", "Lever het resultaat of een fout bij de actuele toewijzing in", "worker", contract.Result{}, "job_id fence grant"},
	{"workers/probe", "Start of volg de eenmalige registratieproef", "ci", empty{}, ""},
	{"workers/{id}/replace-local", "Vervang een ingetrokken lokale worker in de bewaarde werkplaats", "owner", confirm{}, "confirm"},
	{"workers/{id}/revoke", "Trek de worker en gekoppelde runners in", "owner", confirm{}, "confirm"},
	{"runners/provision", "Reserveer projectcapaciteit op een gekoppelde bouwwerker", "owner", studio.RunnerRequest{}, "project node profile name cpu memory confirm"},
	{"runners/{id}/upgrade", "Zet een gepauzeerde runner over op de gecontroleerde nieuwe worker", "owner", studio.UpgradeWorker{}, "from to confirm worker_sha256"},
	{"runners/{id}/action", "Pauzeer, hervat, hercontroleer of verwijder capaciteit", "owner", action{}, "action"},
	{"runtime-checks", "Bewaar een gemeten programmaoverzicht zonder aanmeldgegevens", "owner", runtimecheck.Report{}, "schema provider version platform digest observed hints"},
	{"runtime-checks/{id}/remove", "Verwijder een diagnose voor een aanbieder", "owner", removal{}, "confirm digest"},
	{"reviews", "Leg een onafhankelijk oordeel over een eis en getoetste versie vast", "reviewer", studio.ReviewRequest{}, "goal commit digest requirement verdict procedure observation"},
	{"approvals/{id}/decision", "Beslis over de exact vastgelegde handeling", "owner", studio.Decision{}, "approve arguments_hash reason"},
	{"releases", "Maak een proefuitgave met een eenmalig besluit", "owner", studio.PublishRequest{}, "approval_id arguments_hash"},
	{"releases/{id}/signature", "Verifieer een los ondertekend bewijs", "owner", attest.Document{}, "schema key_id purpose sha256 signature"},
	{"releases/{id}/retry", "Probeer de uitgifte in Forgejo opnieuw", "owner", empty{}, ""},
	{"releases/{id}/image", "Download het controleerbare OCI-archief", "project", nil, ""},
	{"releases/{id}/image-sbom", "Download de softwarelijst van het webimage", "project", nil, ""},
	{"releases/{id}/image-profile", "Download het gecontroleerde profiel voor de Custom App-wizard", "project", nil, ""},
	{"releases/{id}/image-manual", "Download de instructie van deze versie", "project", nil, ""},
	{"deployments/request", "Vraag een apart besluit over de lokale testomgeving", "owner", studio.StagePlan{}, "action target release_id digest current"},
	{"deployments", "Voer het bevestigde besluit over de testomgeving uit", "owner", studio.DeployRequest{}, "approval_id arguments_hash target confirm"},
	{"artifacts/{id}/download", "Haal een bewijsstuk of pakket van een toegestaan project op", "project", nil, ""},
	{"examples/{id}/download", "Haal een ingebouwd en vooraf gecontroleerd proefbestand op", "owner", nil, ""},
}
