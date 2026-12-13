package contract

import (
	"regexp"
	"slices"
	"strings"
	"studio.local/lds/internal/artifact"
)

// Program is een expliciet toegestaan, uitsluitend lokaal uitvoerprofiel.
// Namen van bestanden, gebruikers, sleutels en aanmeldprofielen gaan niet mee.
type Program struct {
	Dialog  string `json:"dialog_sha256,omitempty"`
	ID      string `json:"id"`
	Version string `json:"version"`
	Digest  string `json:"sha256"`
	Engine  string `json:"engine_sha256"`
	Data    string `json:"data_sha256"`
}

var shaPattern = regexp.MustCompile("^[0-9a-f]{64}$")

func (p Program) Valid() bool {
	return (p.ID == "openai" && p.Version == "0.177.3" || p.ID == "opencode" && p.Version == "2.4.2") && shaPattern.MatchString(p.Digest) && shaPattern.MatchString(p.Engine) && shaPattern.MatchString(p.Data) && (p.Dialog == "" || shaPattern.MatchString(p.Dialog))
}

func (p Program) DialogDigest() string {
	if p.Dialog != "" {
		return p.Dialog
	}
	return p.Data
}

type Design struct {
	Title  string `json:"title"`
	Intro  string `json:"intro"`
	Accent string `json:"accent"`
}

func (d Design) Valid() bool {
	return len(strings.TrimSpace(d.Title)) >= 3 && len(strings.TrimSpace(d.Intro)) >= 10 && artifact.SafeText(d.Title, 120) && artifact.SafeText(d.Intro, 450) &&
		!strings.ContainsAny(d.Title+d.Intro, "<>\n\r\t") && slices.Contains([]string{"blauw", "groen", "paars"}, d.Accent)
}

type Editing struct {
	Accepted    bool   `json:"accepted"`
	Observation string `json:"observation"`
	DraftHash   string `json:"draft_sha256"`
}
type LocalResult struct {
	Program  Program  `json:"program"`
	Design   *Design  `json:"design,omitempty"`
	Editing  *Editing `json:"editing,omitempty"`
	Duration int      `json:"duration_ms"`
}
