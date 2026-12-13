package studio

import (
	"bytes"
	"encoding/json"
	"image/png"
	"slices"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contextual"
	"studio.local/lds/internal/contract"
)

var browserNames = [...]string{"browser-breed.png", "browser-smal.png"}

func (m *change) browserAvailable(project, hash string) bool {
	for _, n := range m.Nodes {
		if n.Role == "audit" && n.Program == nil && n.Browser == hash &&
			(n.Project == "" || n.Project == project) && n.State == "READY" &&
			n.Expires.After(m.now) && m.now.Sub(n.LastSeen) <= offlineTTL {
			return true
		}
	}
	return false
}

// De worker mag geen verwijzing naar bestaand bewijs meesturen. Bind beide
// opnieuw gecodeerde beelden en de meetreeks aan dezelfde taak en pakketbytes.
func (m *change) captureBrowser(j *Job, g *Goal, r contract.Result, success bool) error {
	b := r.Browser
	check, ok := b.Summary()
	n := m.Nodes[j.Worker]
	if !ok || g.Browser != nil || n == nil || n.Browser != g.BrowserContract ||
		j.Kind != "review" || j.Goal != g.ID || j.Project != g.Project || j.SHA != g.SHA ||
		b.Contract != g.BrowserContract || b.Commit != g.SHA || b.Digest != g.Digest || b.Recipe != g.Recipe ||
		(check.Status == "PASS") != success || !slices.Contains(r.Checks, check) {
		return invalid("De browserproef ontbreekt of hoort niet bij deze opdracht en uitslag")
	}
	proof := *b
	proof.Screens = slices.Clone(b.Screens)
	for i := range proof.Screens {
		shot := &proof.Screens[i]
		if shot.ID != "" || shot.Digest != "" || len(shot.PNG) > 1<<20 {
			return denied
		}
		config, err := png.DecodeConfig(bytes.NewReader(shot.PNG))
		if err != nil || config.Width != shot.Width || config.Height != shot.Height {
			return invalid("De afmetingen van de schermafbeelding wijken af")
		}
		clean, err := contextual.Picture(shot.PNG)
		if err != nil {
			return invalid("De schermafbeelding is onleesbaar")
		}
		shot.ID = m.put(g.Project, j.ID, g.SHA, browserNames[i], clean)
		shot.Digest = artifact.Hash(clean)
		shot.PNG = nil
		shot.Checks = slices.Clone(shot.Checks)
	}
	g.Browser = &proof
	return m.err
}

func (g *Goal) browserProofMatches(success bool) bool {
	b := g.Browser
	check, ok := b.Summary()
	if !ok || (check.Status == "PASS") != success || b.Contract != g.BrowserContract ||
		b.Commit != g.SHA || b.Digest != g.Digest || b.Recipe != g.Recipe || b.Screens[0].ID == b.Screens[1].ID {
		return false
	}
	for _, shot := range b.Screens {
		if shot.ID == "" || len(shot.Digest) != 64 || len(shot.PNG) != 0 {
			return false
		}
	}
	return true
}

func (g *Goal) hasBrowserProof() bool { return g.browserProofMatches(true) }

func (g *Goal) browserReportMatches(raw []byte) bool {
	var doc struct {
		Browser *contract.BrowserProof `json:"browser"`
	}
	return json.Unmarshal(raw, &doc) == nil && doc.Browser != nil &&
		bytes.Equal(artifact.JSON(doc.Browser), artifact.JSON(g.Browser))
}

// Toestemming voor de uitgave omvat ook de schermafbeeldingen. Vergelijk bij
// publicatie opnieuw met de onveranderlijke taakuitvoer in de objectopslag.
func (m *change) checkedBrowser(g *Goal) error {
	if len(g.Plan) != len(plan) || !g.hasBrowserProof() {
		return denied
	}
	j := m.Jobs[g.Plan[4]]
	if j == nil || j.Kind != "review" || j.Goal != g.ID || j.State != "SUCCEEDED" {
		return denied
	}
	raw, err := m.blob(g.Project, j.Evidence)
	if err != nil || !g.browserReportMatches(raw) {
		return conflict("De browserproef wijkt af van het bewaarde taakbewijs")
	}
	for _, shot := range g.Browser.Screens {
		raw, err := m.blob(g.Project, shot.ID)
		if err != nil || artifact.Hash(raw) != shot.Digest {
			return conflict("Een schermafbeelding ontbreekt of is gewijzigd")
		}
	}
	return nil
}
