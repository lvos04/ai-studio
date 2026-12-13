package studio

import (
	"encoding/json"
	"slices"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

// De verwijzing past ook in het statusoverzicht. Het volledige plan is een
// onveranderlijk projectobject, met dezelfde toegangscontrole als het testbewijs.
type PlanRef struct {
	ID        string `json:"id"`
	SHA256    string `json:"sha256"`
	Previewed bool   `json:"previewed"`
}

type PlannedStep struct {
	Kind    string            `json:"kind"`
	Label   string            `json:"label"`
	Role    string            `json:"role"`
	Needs   []string          `json:"needs"`
	Program *contract.Program `json:"program,omitempty"`
}

type Proposal struct {
	Fields          []contract.Field   `json:"fields,omitempty"`
	BrowserContract string             `json:"browser_contract,omitempty"`
	Schema          string             `json:"schema"`
	Project         string             `json:"project"`
	Name            string             `json:"name"`
	Target          string             `json:"target"`
	Manifest        *artifact.Manifest `json:"manifest,omitempty"`
	Profile         string             `json:"profile"`
	Source          string             `json:"source"`
	Base            string             `json:"commit"`
	Goal            string             `json:"goal"`
	Requirements    []string           `json:"requirements"`
	Recipe          string             `json:"recipe"`
	Minutes         int                `json:"minutes"`
	MaxRequests     int                `json:"max_requests"`
	Budget          int                `json:"budget"`
	BuildImage      bool               `json:"build_image"`
	Advice          bool               `json:"advice"`
	RequireReview   bool               `json:"require_review"`
	Risk            string             `json:"risk"`
	Blocked         string             `json:"blocked,omitempty"`
	Steps           []PlannedStep      `json:"steps"`
	Tests           []string           `json:"tests"`
	Assumptions     []string           `json:"assumptions"`
	Outputs         []string           `json:"outputs"`
	Excluded        []string           `json:"excluded"`
}

// Gebruik dezelfde geplande afhankelijkheden, programma's en taakrollen als de
// scheduler. Vers gegenereerde ID's en kloktijd maken geen deel uit van de hash.
func (m *change) proposal(p *Project, g *Goal) Proposal {
	target, _ := contract.LookupTarget(p.Target)
	doc := Proposal{
		Schema: "lds.plan/v1", Project: p.ID, Name: p.Name, Target: p.Target, Profile: target.Profile, Source: p.Source, Base: g.Base,
		Goal: g.Prompt, Requirements: g.Requirements, Recipe: g.Recipe, Fields: slices.Clone(g.Fields), Minutes: int(g.Deadline.Sub(g.Created) / time.Minute),
		MaxRequests: g.MaxRequests, BuildImage: g.BuildImage, Advice: g.Advice, RequireReview: g.RequireReview,
		Steps: []PlannedStep{}, Outputs: []string{}, Tests: []string{}, Assumptions: []string{},
		Excluded: []string{"Externe accounts en betaalde aanvragen", "Publicatie, installatie en wijzigingen aan de host"},
	}
	if p.Target != "web" {
		doc.Risk = "Niet uitvoerbaar"
		doc.Blocked = target.Reason
		doc.Assumptions = []string{"Deze opdracht legt de blokkade vast en plant geen taken in."}
		doc.Tests = slices.Clone(target.Required)
		return doc
	}
	manifest := artifact.Recipe()
	doc.Manifest = &manifest
	doc.Risk = "Standaard"
	doc.Assumptions = []string{"Voor de uitvoering zijn een maker, een controleur en een projectrunner nodig."}
	if g.Recipe == "register" {
		doc.Assumptions = append(doc.Assumptions, "De gekozen velden bepalen de invoer, zoekfunctie en totalen van de lijst. Alle regels blijven in dit venster totdat je een kopie als tekst maakt.")
		doc.Excluded = append(doc.Excluded, "Automatische opslag van de ingevulde lijst en delen tussen gebruikers")
	} else if g.Recipe == "bestaand" {
		doc.Assumptions = append(doc.Assumptions, "De bouw gebruikt de vastgelegde statische bron. Projectscripts worden niet uitgevoerd.")
	} else {
		doc.Assumptions = append(doc.Assumptions, "Het gekozen webrecept bepaalt de functies. De opdracht levert de beschrijving.")
		doc.Excluded = append(doc.Excluded, "Nieuwe functies buiten het gekozen recept")
	}
	if g.Advice {
		doc.Assumptions = append(doc.Assumptions, "Tijdens de analyse vraagt de maker apart bronadvies. De analyse wacht op het resultaat.")
	}
	if g.Duo != nil {
		doc.Assumptions = append(doc.Assumptions, "Twee lokale programma’s ontwerpen en beoordelen de tekst en accentkleur.")
	}
	for _, ids := range [][]string{g.Extra, g.Plan} {
		for _, id := range ids {
			j := m.Jobs[id]
			step := PlannedStep{Kind: j.Kind, Label: j.Label, Role: j.Role, Needs: []string{}, Program: j.Program}
			for _, dep := range j.Depends {
				step.Needs = append(step.Needs, m.Jobs[dep].Kind)
			}
			doc.Steps = append(doc.Steps, step)
		}
	}
	doc.Tests = []string{"Controleer bron, paden en projectmanifest", "Bouw opnieuw en vergelijk de SHA-256 van het webpakket", "Laat een aparte controlerol de bron en het pakket toetsen"}
	doc.Outputs = []string{"Taakversie in Git", "Webpakket en voorvertoning", "Na goedkeuring een uitgave met softwarelijst en bewijs"}
	if g.BuildImage {
		doc.Tests = append(doc.Tests, "Herbouw de OCI-lagen en vergelijk het manifest")
		doc.Outputs = append(doc.Outputs, "Linux-image voor amd64 met eigen softwarelijst")
		doc.Excluded = append(doc.Excluded, "Starten van het image op een doelmachine")
	}
	if g.BrowserContract != "" {
		doc.BrowserContract = g.BrowserContract
		doc.Tests = append(doc.Tests, "Bedien het webpakket met Playwright op 1280 × 800 en 390 × 844 pixels")
		doc.Outputs = append(doc.Outputs, "Browserbewijs met twee schermafbeeldingen en hun SHA-256")
	} else {
		doc.Excluded = append(doc.Excluded, "Automatische bediening op een browserworker")
	}
	if g.RequireReview {
		doc.Risk = "Extra controle"
		doc.Tests = append(doc.Tests, "Laat een andere projectgebruiker per eis de proef, waarneming en uitkomst vastleggen")
	} else {
		doc.Excluded = append(doc.Excluded, "Onafhankelijke functieproef per eis")
	}
	doc.Tests = append(doc.Tests, "Controleer de voorvertoning en neem een afzonderlijk uitgiftebesluit")
	return doc
}

// Alleen plannen uit de eerdere opslagversie missen de verwijzing. Daarmee
// blijven bestaande aanvragen na een upgrade beoordeelbaar.
func (m *change) checkedPlan(g *Goal) (*Proposal, error) {
	ref := g.Proposal
	if ref == nil {
		return nil, nil
	}
	b, e := m.blob(g.Project, ref.ID)
	var doc Proposal
	if e != nil || artifact.Hash(b) != ref.SHA256 || json.Unmarshal(b, &doc) != nil ||
		doc.Schema != "lds.plan/v1" || doc.Project != g.Project || doc.Base != g.Base || doc.Goal != g.Prompt ||
		!slices.Equal(doc.Requirements, g.Requirements) || doc.MaxRequests != g.MaxRequests ||
		doc.Minutes != int(g.Deadline.Sub(g.Created)/time.Minute) || doc.Budget != 0 || doc.Blocked != "" ||
		doc.Target != m.Projects[g.Project].Target || doc.Recipe != g.Recipe || !slices.Equal(doc.Fields, g.Fields) || doc.BuildImage != g.BuildImage ||
		doc.RequireReview != g.RequireReview || doc.Advice != g.Advice || doc.BrowserContract != g.BrowserContract {
		return nil, conflict("Het bewaarde uitvoeringsplan hoort niet bij deze opdracht")
	}
	return &doc, nil
}
