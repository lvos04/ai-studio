package studio

import (
	"encoding/json"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
)

func (l *lab) planState() [5]int64 {
	l.t.Helper()
	var n [5]int64
	err := l.s.DB.QueryRow(l.ctx, `SELECT revision, (SELECT count(*) FROM objects), (SELECT count(*) FROM events), (SELECT count(*) FROM replay), (SELECT count(*) FROM outbox) FROM lds_state WHERE id=1`).Scan(&n[0], &n[1], &n[2], &n[3], &n[4])
	if err != nil {
		l.t.Fatal(err)
	}
	return n
}

func TestVoorstelZonderBijwerking(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	l.runner(false)
	l.do(func(m *change) (Result, error) { return m.CancelGoal(l.goal, "Nieuwe proef") })
	p := l.read().Projects[l.project]
	in := GoalRequest{Project: p.ID, Prompt: "/goal Een teller voor het park", Requirements: []string{"Tel één stap op", "Zet opnieuw op nul"}, Base: p.SHA}
	before := l.planState()
	preview := func(m *change) (Result, error) { return m.planGoal(in, true) }
	first := l.do(preview)
	doc := first["plan"].(Proposal)
	sha := first["sha256"].(string)
	if sha != artifact.Hash(artifact.JSON(doc)) || doc.Goal != "Een teller voor het park" || doc.Recipe != "teller" ||
		doc.Base != p.SHA || doc.Minutes != 60 || doc.MaxRequests != 16 || len(doc.Steps) != 5 || len(doc.Tests) < 4 || doc.Manifest == nil || doc.Blocked != "" {
		t.Fatal("onvolledige afspraak")
	}
	for i, v := range doc.Steps {
		if v.Kind != plan[i].kind || i == 0 && len(v.Needs) != 0 || i != 0 && (len(v.Needs) != 1 || v.Needs[0] != plan[i-1].kind) {
			t.Fatal("verkeerde afhankelijkheid")
		}
	}
	l.now = l.now.Add(time.Second)
	in.Prompt = "/doel Een teller voor het park"
	if l.do(preview)["sha256"] != sha {
		t.Fatal("twee gelijke voorstellen verschillen")
	}
	in.PlanSHA = sha
	l.refuse(preview)
	for _, changeInput := range []func(*GoalRequest){
		func(v *GoalRequest) { v.Prompt = "Anders" },
		func(v *GoalRequest) { v.Recipe = "pagina" },
		func(v *GoalRequest) { v.Requirements = []string{"Veranderd"} },
		func(v *GoalRequest) { v.Advice = true },
		func(v *GoalRequest) { v.RequireReview = true },
		func(v *GoalRequest) { v.Minutes = 1 },
		func(v *GoalRequest) { v.Budget = 1 },
		func(v *GoalRequest) { v.MaxRequests = 8 },
		func(v *GoalRequest) { v.Base = "oude versie" },
		func(v *GoalRequest) { v.PlanSHA = artifact.Hash([]byte("ander plan")) },
	} {
		changed := in
		changeInput(&changed)
		l.refuse(func(m *change) (Result, error) { return m.Goal(changed) })
	}
	if before != l.planState() {
		t.Fatal("een voorstel of afwijzing schreef gegevens")
	}
	l.goal = l.do(func(m *change) (Result, error) { return m.Goal(in) })["id"].(string)
	g := l.read().Goals[l.goal]
	if g.Proposal == nil || g.Proposal.SHA256 != sha || !g.Proposal.Previewed {
		t.Fatal("plan ontbreekt na start")
	}
	for _, role := range []string{"maker", "maker", "ci", "ci", "audit"} {
		l.step(role)
	}
	g = l.read().Goals[l.goal]
	ap := l.read().Approvals[g.Approval]
	l.refuse(func(m *change) (Result, error) {
		m.Goals[l.goal].Proposal.SHA256 = artifact.Hash([]byte("gewijzigd"))
		return m.Decision(ap.ID, Decision{Approve: true, Hash: ap.Hash, Reason: "Proef"})
	})
	l.do(func(m *change) (Result, error) {
		return m.Decision(ap.ID, Decision{Approve: true, Hash: ap.Hash, Reason: "Zelfde plan"})
	})
	publish := func(m *change) (Result, error) { return m.Publish(PublishRequest{Approval: ap.ID, Hash: ap.Hash}) }
	l.refuse(func(m *change) (Result, error) { m.Goals[l.goal].Prompt = "Andere bedoeling"; return publish(m) })
	released := l.do(publish)
	release := l.read().Releases[released["id"].(string)]
	l.do(func(m *change) (Result, error) {
		b, e := m.blob(p.ID, release.Evidence)
		var ev struct {
			Proposal PlanRef `json:"proposal"`
		}
		if e != nil || json.Unmarshal(b, &ev) != nil || ev.Proposal != *g.Proposal {
			t.Fatal("uitgiftebewijs zonder vooraf bekeken plan")
		}
		b, e = m.blob(p.ID, ev.Proposal.ID)
		if e != nil || artifact.Hash(b) != sha {
			t.Fatal("plan wijkt af")
		}
		return nil, unchanged
	})
}

func TestVoorstelZonderBouwpad(t *testing.T) {
	l := startLab(t, false)
	p := l.do(func(m *change) (Result, error) {
		return m.Import(ImportRequest{Name: "Voorbeeld", Target: "windows", Confirm: true})
	})
	req := GoalRequest{Project: p["id"].(string), Prompt: "Controleer de voorbeeldapp"}
	r := l.do(func(m *change) (Result, error) { return m.planGoal(req, true) })
	doc := r["plan"].(Proposal)
	if len(doc.Steps) != 0 || len(doc.Outputs) != 0 || doc.Blocked == "" || doc.Manifest != nil || len(doc.Tests) == 0 {
		t.Fatal("ongefundeerde uitvoerbelofte")
	}
	req.PlanSHA = r["sha256"].(string)
	a := l.do(func(m *change) (Result, error) { return m.Goal(req) })
	state := l.read()
	g := state.Goals[a["id"].(string)]
	if g.Proposal == nil || g.Proposal.SHA256 != req.PlanSHA || g.Reason != doc.Blocked || g.State != "BLOCKED" || len(state.Jobs) > 0 {
		t.Fatal("geblokkeerd plan heeft een taak ingepland")
	}
}
