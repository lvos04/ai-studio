// Package runtimecheck houdt losse waarnemingen uit een CLI gescheiden
// van toestemming om een taak uit te voeren.
package runtimecheck

import (
	"errors"
	"regexp"
	"slices"
	"time"
)

const Schema = "lds.runtime/v1"
const MulticaVersion = "0.15.0"

type Provider struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Help string `json:"help"`
}

var Catalog = []Provider{
	{"multica", "Multica", "Gebruik de officiële CLI op een afzonderlijke runtime. Voor een leesproef is een eigen, vooraf ingericht profiel nodig."},
	{"anthropic", "Anthropic", "Installeer de officiële terminaltoepassing. Laat de aanmelding op de eigen runtime en controleer de voorwaarden voor taakgebruik."},
	{"openai", "OpenAI", "Gebruik een afzonderlijke vertrouwde runtime. Controleer ondersteuning voor niet-interactief gebruik en de kosten van het account."},
	{"antigravity", "Antigravity", "Gebruik de ongewijzigde CLI. Controleer extra verbruik bij de aanbieder en deel het account nooit tussen gebruikers."},
	{"opencode", "OpenCode", "Controleer de gekozen achterliggende dienst, licentie, kosten en netwerkgrenzen. Ook een lokale dienst vereist een eigen capaciteitsproef."},
	{"cursor", "Cursor", "De actuele leverancier gebruikt de opdracht cursor-agent voor de gedeelde CLI. Controleer herkomst en versie. Een meting geeft geen accountrechten."},
	{"kiro", "Kiro", "Controleer de officiële CLI, aanmeldmethode, sessieondersteuning en het plan van de aanbieder."},
	{"copilot", "GitHub Copilot", "Gebruik een eigen runtime en controleer toegang tot repositories en limieten van het abonnement."},
}

type Snapshot struct {
	Agents int  `json:"agents"`
	Issues int  `json:"issues"`
	More   bool `json:"more"`
	Lab    bool `json:"lab"`
}
type Report struct {
	Schema   string    `json:"schema"`
	Provider string    `json:"provider"`
	Version  string    `json:"version"`
	Platform string    `json:"platform"`
	Digest   string    `json:"digest"`
	Observed time.Time `json:"observed"`
	Hints    []string  `json:"hints"`
	Snapshot *Snapshot `json:"snapshot,omitempty"`
}
type Record struct {
	Report   Report    `json:"report"`
	Received time.Time `json:"received"`
}

var Hints = []string{"headless", "json", "resume", "mcp", "image", "login", "overview"}
var hash = regexp.MustCompile("^[0-9a-f]{64}$")
var version = regexp.MustCompile("^[0-9]{1,5}[.][0-9]{1,5}[.][0-9]{1,7}$")
var ErrReport = errors.New("ongeldig, onvolledig of verlopen CLI-rapport")

func Known(id string) bool {
	return slices.ContainsFunc(Catalog, func(p Provider) bool { return p.ID == id })
}
func (r Report) Validate(now time.Time) error {
	if r.Schema != Schema || !Known(r.Provider) || !hash.MatchString(r.Digest) || !version.MatchString(r.Version) || !slices.Contains([]string{"linux/amd64", "linux/arm64", "darwin/arm64", "darwin/amd64", "windows/amd64"}, r.Platform) {
		return ErrReport
	}
	if r.Observed.After(now.Add(time.Minute)) || r.Observed.Before(now.Add(-24*time.Hour)) || r.Hints == nil || len(r.Hints) > len(Hints) {
		return ErrReport
	}
	for i, h := range r.Hints {
		if !slices.Contains(Hints, h) || slices.Contains(r.Hints[:i], h) || (h == "overview" && r.Provider != "multica") {
			return ErrReport
		}
	}
	if v := r.Snapshot; v != nil {
		if r.Provider != "multica" || r.Version != MulticaVersion || !slices.Contains(r.Hints, "overview") || v.Agents < 0 || v.Agents > 5000 || v.Issues < 0 || v.Issues > 25 {
			return ErrReport
		}
	}
	return nil
}
