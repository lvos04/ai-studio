package studio

import (
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
)

func (l *lab) publishGoal() *Release {
	l.t.Helper()
	g := l.read().Goals[l.goal]
	ap := l.read().Approvals[g.Approval]
	if ap == nil {
		l.t.Fatal("geen akkoordaanvraag")
	}
	l.do(func(m *change) (Result, error) {
		return m.Decision(ap.ID, Decision{Approve: true, Reason: "Lokale proef", Hash: ap.Hash})
	})
	r := l.do(func(m *change) (Result, error) { return m.Publish(PublishRequest{Approval: ap.ID, Hash: ap.Hash}) })
	l.pump()
	return l.read().Releases[r["id"].(string)]
}

func (l *lab) stageRequest(r *Release, act string) StagePlan {
	return StagePlan{Target: "staging", Action: act, Current: l.read().Projects[l.project].Staging, Release: r.ID, Digest: r.Digest}
}
func (l *lab) stage(r *Release, act string) *Deployment {
	l.t.Helper()
	in := l.stageRequest(r, act)
	request := func(m *change) (Result, error) { return m.RequestStage(in) }
	resp := l.do(request)
	l.refuse(request)
	approval := resp["id"].(string)
	hash := resp["arguments_hash"].(string)
	confirm := l.read().Projects[l.project].Name
	payload := DeployRequest{PublishRequest: PublishRequest{Approval: approval, Hash: hash}, Target: "staging", Confirm: confirm}
	exec := func(m *change) (Result, error) { return m.Deploy(payload) }
	l.refuse(exec)
	decide := func(m *change) (Result, error) {
		return m.Decision(approval, Decision{Approve: true, Reason: "Projectfase testen", Hash: hash})
	}
	l.refuse(func(m *change) (Result, error) { m.Approvals[approval].Stage.Action = "anders"; return decide(m) })
	l.do(decide)
	l.refuse(decide)
	l.refuse(func(m *change) (Result, error) { m.Projects[l.project].Staging = artifact.ID(); return exec(m) })
	l.refuse(func(m *change) (Result, error) { m.actor = "worker"; return exec(m) })
	payload.Confirm = "ander project"
	l.refuse(exec)
	payload.Confirm = confirm
	payload.Target = "production"
	l.refuse(exec)
	payload.Target = "staging"
	id := l.do(exec)["id"].(string)
	l.refuse(exec)
	s := l.read()
	if s.Projects[l.project].Staging != id || s.Deployments[id].Evidence == "" || s.Approvals[approval].Status != "USED" {
		l.t.Fatal("technisch bewijs ontbreekt")
	}
	return s.Deployments[id]
}

func TestStagingEnRollback(t *testing.T) {
	l := startLab(t, false)
	l.throughReview()
	first := l.publishGoal()
	in := l.stageRequest(first, "install")
	request := func(m *change) (Result, error) { return m.RequestStage(in) }
	in.Target = "production"
	l.refuse(request)
	in.Target = "studio"
	l.refuse(request)
	in.Target = "staging"
	in.Digest = artifact.ID()
	l.refuse(request)
	in.Digest = first.Digest
	in.Action = "rollback"
	l.refuse(request)
	initial := l.stage(first, "install")
	l.goal = l.do(func(m *change) (Result, error) {
		return m.Goal(GoalRequest{Project: l.project, Prompt: "Tweede versie", Recipe: "teller"})
	})["id"].(string)
	for _, role := range []string{"maker", "maker", "ci", "ci", "audit"} {
		l.step(role)
	}
	next := l.publishGoal()
	current := l.stage(next, "install")
	if current.PriorRelease != first.ID || current.Previous != initial.ID || current.Digest == initial.Digest {
		t.Fatal("overgang onjuist")
	}
	in = l.stageRequest(first, "install")
	l.refuse(request)
	reset := l.stage(first, "rollback")
	if reset.PriorRelease != next.ID || reset.Digest != first.Digest || reset.Release != first.ID {
		t.Fatal("verkeerde herstelversie")
	}
	clear := l.stage(first, "remove")
	if clear.Release != "" || len(l.read().Releases) != 2 {
		t.Fatal("verwijderen heeft uitgifte veranderd")
	}
	restored := l.stage(first, "rollback")
	if restored.Digest != first.Digest {
		t.Fatal("herstel niet mogelijk na verwijderen")
	}
	if len(l.read().View(Actor{Project: "ander"}).Deployments) > 0 {
		t.Fatal("andere testomgeving zichtbaar")
	}
}
func TestVerlopenStagingLaatUitgaveIntact(t *testing.T) {
	l := startLab(t, false)
	l.throughReview()
	r := l.publishGoal()
	in := l.stageRequest(r, "install")
	request := func(m *change) (Result, error) { return m.RequestStage(in) }
	id := l.do(request)["id"].(string)
	a := l.read().Approvals[id]
	l.do(func(m *change) (Result, error) {
		return m.Decision(id, Decision{Hash: a.Hash, Approve: false, Reason: "Eerst later testen"})
	})
	if l.read().Approvals[id].Status != "DENIED" {
		t.Fatal("weigering niet geregistreerd")
	}
	id = l.do(request)["id"].(string)
	a = l.read().Approvals[id]
	l.now = a.Expires.Add(time.Second)
	l.refuse(func(m *change) (Result, error) {
		return m.Decision(id, Decision{Hash: a.Hash, Approve: true, Reason: "Te laat"})
	})
	l.do(func(m *change) (Result, error) { m.reconcile(); return nil, nil })
	s := l.read()
	if s.Approvals[id].Status != "EXPIRED" || s.Goals[r.Goal].State != "SUCCEEDED" || len(s.Deployments) > 0 {
		t.Fatal("uitgifte gewijzigd na verloop")
	}
}
