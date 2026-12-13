package studio

import (
	"slices"
	"strings"
	"testing"

	"studio.local/lds/internal/artifact"
)

func TestSjabloonEnPlanbinding(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	l.runner(false)
	l.do(func(m *change) (Result, error) { return m.CancelGoal(l.goal, "Nieuwe proef") })
	voorbeeld := ImportRequest{Name: "Magazijn", Target: "web", Starter: "voorraad-v1", Confirm: true}
	voor := l.planState()
	for _, pas := range []func(*ImportRequest){
		func(i *ImportRequest) { i.Target = "linux" },
		func(i *ImportRequest) { i.Starter = "niet-bestaan" },
		func(i *ImportRequest) { i.Files = artifact.Files{"index.html": "onverwacht"} },
		func(i *ImportRequest) { i.Archive = []byte("archief") },
		func(i *ImportRequest) { i.SourceID = "repository" },
		func(i *ImportRequest) { i.Confirm = false },
	} {
		i := voorbeeld
		pas(&i)
		l.refuse(func(m *change) (Result, error) { return m.Import(i) })
	}
	if voor != l.planState() {
		t.Fatal("Ongeldige combinatie had een bijwerking")
	}
	id := l.do(func(m *change) (Result, error) { return m.Import(voorbeeld) })["id"].(string)
	gemaakt := l.read().Projects[id]
	if gemaakt.Starter == nil || gemaakt.Starter.ID != voorbeeld.Starter || !slices.Contains(gemaakt.Files, "sjabloon.json") {
		t.Fatal("Ingebouwd voorbeeld ontbreekt")
	}
	f, err := l.s.Git.Files(l.ctx, id, gemaakt.SHA)
	if err != nil || strings.TrimSpace(f["sjabloon.json"]) != string(artifact.JSON(gemaakt.Starter)) || !strings.Contains(f["README.md"], gemaakt.Starter.Name) {
		t.Fatal("Bron heeft andere instellingen")
	}
	p := l.read().Projects[l.project]
	in := GoalRequest{Project: p.ID, Prompt: "/doel Een lijst", Base: p.SHA, Fields: slices.Clone(gemaakt.Starter.Fields), Recipe: "register"}
	voor = l.planState()
	proef := l.do(func(m *change) (Result, error) { return m.planGoal(in, true) })
	in.PlanSHA = proef["sha256"].(string)
	for _, pas := range []func(*GoalRequest){
		func(i *GoalRequest) { i.Fields = nil },
		func(i *GoalRequest) { i.Fields[1].Label = "Levering" },
		func(i *GoalRequest) { i.Fields[1].Kind = "bedrag" },
		func(i *GoalRequest) { i.Fields[2], i.Fields[1] = i.Fields[1], i.Fields[2] },
		func(i *GoalRequest) { i.PlanSHA = ""; i.Fields[1].Label = "naam<script>" },
		func(i *GoalRequest) { i.PlanSHA = ""; i.Recipe = "teller" },
	} {
		ander := in
		ander.Fields = slices.Clone(in.Fields)
		pas(&ander)
		l.refuse(func(m *change) (Result, error) { return m.Goal(ander) })
	}
	if voor != l.planState() {
		t.Fatal("De proef schreef blijvende gegevens")
	}
	l.goal = l.do(func(m *change) (Result, error) { return m.Goal(in) })["id"].(string)
	for _, rol := range []string{"maker", "maker", "ci", "ci", "audit"} {
		l.step(rol)
	}
	g := l.read().Goals[l.goal]
	if g.State != "WAITING_APPROVAL" || !slices.Equal(g.Fields, in.Fields) {
		t.Fatal("Andere velddefinitie", g.State)
	}
	ap := l.read().Approvals[g.Approval]
	beslis := func(m *change) (Result, error) {
		return m.Decision(ap.ID, Decision{Approve: true, Hash: ap.Hash, Reason: "Overeenkomst gecontroleerd"})
	}
	l.refuse(func(m *change) (Result, error) { m.Goals[l.goal].Fields[0].Label = "Ander"; return beslis(m) })
	l.refuse(func(m *change) (Result, error) {
		m.Goals[l.goal].Fields[0].Label = "Ander"
		_, e := m.checkedPlan(m.Goals[l.goal])
		return nil, e
	})
	l.do(beslis)
	l.do(func(m *change) (Result, error) { return m.Publish(PublishRequest{Approval: ap.ID, Hash: ap.Hash}) })
	if l.read().Goals[l.goal].State != "SUCCEEDED" {
		t.Fatal("Geen uitgave")
	}
}
