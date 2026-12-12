package studio

import (
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
)

func reviewLab(t *testing.T) *lab {
	l := startLab(t, false)
	l.setup()
	l.runner(false)
	l.do(func(m *change) (Result, error) { return m.CancelGoal(l.goal, "Nieuwe proef") })
	l.goal = l.do(func(m *change) (Result, error) {
		return m.Goal(GoalRequest{Project: l.project, Prompt: "Een teller", Recipe: "teller", Requirements: []string{"Een stap omhoog", "Op nul zetten"}, RequireReview: true})
	})["id"].(string)
	for _, role := range []string{"maker", "maker", "ci", "ci", "audit"} {
		l.step(role)
	}
	return l
}

func TestAparteFunctioneleBeoordeling(t *testing.T) {
	l := reviewLab(t)
	g := l.read().Goals[l.goal]
	if g.State != "WAITING_REVIEW" || g.Approval != "" {
		t.Fatal("overgeslagen beoordeling")
	}
	a := Actor{ID: artifact.ID(), Role: "reviewer", Project: l.project}
	input := ReviewRequest{Goal: g.ID, Commit: g.SHA, Digest: g.Digest, Requirement: "E1", Verdict: "ACCEPTED", Procedure: "Druk op Verhoog", Observation: "De teller staat op één"}
	fn := func(m *change) (Result, error) { return m.Review(a, input) }
	for _, v := range []Actor{{ID: "beheer", Role: "reviewer", Project: l.project}, {ID: artifact.ID(), Role: "viewer", Project: l.project}, {ID: artifact.ID(), Role: "reviewer", Project: artifact.ID()}, {ID: artifact.ID(), Role: "owner"}} {
		l.refuse(func(m *change) (Result, error) { return m.Review(v, input) })
	}
	for _, field := range []*string{&input.Commit, &input.Digest, &input.Requirement, &input.Verdict, &input.Procedure, &input.Observation} {
		initial := *field
		*field = ""
		l.refuse(fn)
		*field = initial
	}
	l.do(fn)
	l.refuse(fn)
	s := l.read()
	rows := s.Trace(s.Goals[l.goal])
	if len(rows) != 2 || rows[0]["functional"] != "ACCEPTED" || rows[1]["functional"] != "NOT_CHECKED" || len(s.Approvals) > 0 {
		t.Fatal("uitslagen zijn vermengd")
	}
	input.Requirement = "E2"
	input.Procedure = "Druk op Herstel"
	input.Observation = "De teller staat op nul"
	l.do(fn)
	s = l.read()
	g = s.Goals[g.ID]
	ap := s.Approvals[g.Approval]
	if ap == nil || g.State != "WAITING_APPROVAL" || !g.reviewed() {
		t.Fatal("akkoordaanvraag ontbreekt")
	}
	decide := func(m *change) (Result, error) {
		return m.Decision(ap.ID, Decision{Approve: true, Hash: ap.Hash, Reason: "Beide controles ontvangen"})
	}
	l.refuse(func(m *change) (Result, error) { m.Goals[g.ID].Requirements[0] = "Anders"; return decide(m) })
	l.do(decide)
	l.do(func(m *change) (Result, error) {
		f := g.Reviews["E1"]
		raw, err := m.blob(g.Project, f.Evidence)
		if err != nil || artifact.Hash(raw) != artifact.Hash(m.reviewDocument(g, 0, f)) || !m.matchesReview(g, 0, f, raw) {
			t.Fatal("eigen bewijsverwijzing ontbreekt")
		}
		ander := f
		ander.Evidence = ""
		if !m.matchesReview(g, 0, f, m.reviewDocument(g, 0, ander)) {
			t.Fatal("historisch oordeel niet meer leesbaar")
		}
		ander.Observation = "Andere waarneming"
		if m.matchesReview(g, 0, f, m.reviewDocument(g, 0, ander)) || m.matchesReview(g, 1, f, raw) {
			t.Fatal("verkeerde waarneming of eis geaccepteerd")
		}
		return nil, nil
	})
	l.refuse(func(m *change) (Result, error) {
		bereikt := m.Goals[g.ID].Reviews["E1"]
		bereikt.Evidence = g.Reviews["E2"].Evidence
		m.Goals[g.ID].Reviews["E1"] = bereikt
		return m.Publish(PublishRequest{Approval: ap.ID, Hash: ap.Hash})
	})
	l.do(func(m *change) (Result, error) { return m.Publish(PublishRequest{Approval: ap.ID, Hash: ap.Hash}) })
	if len(l.read().Releases) != 1 {
		t.Fatal("ontbrekende uitgave")
	}
}

func TestAfwijzenEnVerlopenFunctioneleBeoordeling(t *testing.T) {
	for _, expire := range []bool{false, true} {
		l := reviewLab(t)
		g := l.read().Goals[l.goal]
		a := Actor{ID: artifact.ID(), Role: "reviewer", Project: l.project}
		input := ReviewRequest{Goal: g.ID, Commit: g.SHA, Digest: g.Digest, Requirement: "E1", Verdict: "REJECTED", Procedure: "Controleer de teller", Observation: "Andere eenheid vereist"}
		fn := func(m *change) (Result, error) { return m.Review(a, input) }
		if expire {
			l.now = g.Deadline.Add(time.Second)
			l.refuse(fn)
			l.do(func(m *change) (Result, error) { m.reconcile(); return nil, nil })
		} else {
			l.do(fn)
		}
		l.refuse(fn)
		state := l.read()
		if state.Goals[l.goal].State != "BLOCKED" || len(state.Approvals) > 0 {
			t.Fatal("geen blokkade")
		}
	}
}
