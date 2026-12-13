package studio

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

func TestLokaleProjectvraag(t *testing.T) {
	l := designLab(t)
	s := l.read()
	p := s.Projects[l.project]
	koppelingen := map[string]string{}
	for _, n := range s.Nodes {
		if n.Program != nil {
			koppelingen[n.Program.ID] = n.ID
		}
	}
	eerste, tweede := koppelingen["opencode"], koppelingen["openai"]
	if eerste == "" || tweede == "" {
		t.Fatal("Projectprogramma ontbreekt")
	}
	q := Question{SHA: p.SHA, Worker: eerste, Role: "programma", Text: "Bedenk twee namen voor een buurtmarkt"}
	ask := func(v Question) func(*change) (Result, error) {
		return func(m *change) (Result, error) { return m.Question(p.ID, v) }
	}
	answer := func(id string) Answer {
		t.Helper()
		v, e := l.s.messages(l.ctx, Actor{Project: p.ID, Role: "viewer"}, p.ID, "")
		if e != nil {
			t.Fatal(e)
		}
		for _, x := range v["items"].([]Answer) {
			if x.ID == id {
				return x
			}
		}
		t.Fatal("Projectvraag ontbreekt")
		return Answer{}
	}
	for _, aanpassen := range []func(*Question){
		func(v *Question) { v.SHA = "ouder" },
		func(v *Question) { v.Role = "notitie" },
		func(v *Question) { v.Worker = l.ids["ci"] },
		func(v *Question) { v.Worker = "" }, func(v *Question) { v.Worker = "onbekend" },
		func(v *Question) { v.Image = []byte("beeld") },
		func(v *Question) { v.Text = strings.Repeat("a", 501) },
		func(v *Question) { v.Previous = artifact.ID() },
	} {
		fout := q
		aanpassen(&fout)
		l.refuse(ask(fout))
	}
	id := l.do(ask(q))["id"].(string)
	l.refuse(ask(q))
	s = l.read()
	if len(s.View(Actor{Project: "ander", Role: "viewer"}).Dialogs) != 0 ||
		len(s.View(Actor{Project: p.ID, Role: "viewer"}).Dialogs) != 1 ||
		bytes.Contains(artifact.JSON(s.Public), []byte(q.Text)) || answer(id).Status != "QUEUED" {
		t.Fatal("Inhoud of status buiten de juiste context")
	}
	if got := l.do(func(m *change) (Result, error) { return m.Claim(l.keys["openai"]) }); got["claim"] != nil {
		t.Fatal("Andere rol kreeg een vraag")
	}
	c := l.do(func(m *change) (Result, error) { return m.Claim(l.keys["opencode"]) })["claim"].(contract.Claim)
	if c.Job != id || c.Kind != "gesprek" || c.Program == nil || c.Program.ID != "opencode" || c.Prompt != q.Text || c.Goal != "" || c.Project != p.ID || c.Name != p.Name || c.SHA != p.SHA ||
		c.Files != nil || c.Artifact != nil || c.Requirements != nil || c.Previous != nil || c.Design != nil || c.Feedback != nil || c.Delegate || l.read().OperationKeys[c.Job] != "" {
		t.Fatal("Verkeerd bereik van de projectvraag")
	}
	r := contract.Result{Lease: c.Lease, Reply: &contract.MessageReply{Program: *c.Program, SHA: p.SHA, Question: id, Text: "De Buurtkraam en De Straatmarkt", Duration: 20}}
	stuur := func(role string, v contract.Result) func(*change) (Result, error) {
		return func(m *change) (Result, error) { return m.Finish(l.keys[role], v) }
	}
	l.refuse(stuur("opencode", r))
	l.refuse(func(m *change) (Result, error) {
		return m.Pulse(l.keys["openai"], contract.Pulse{Schema: contract.Schema, Ready: true, Running: &c.Lease})
	})
	l.pulse("opencode", &c.Lease)
	if got := l.do(func(m *change) (Result, error) { return m.Claim(l.keys["opencode"]) }); got["claim"] != nil {
		t.Fatal("Dezelfde worker krijgt meer taken")
	}
	l.refuse(stuur("openai", r))
	for _, f := range []func(*contract.Result){
		func(v *contract.Result) { v.Grant = artifact.Random() },
		func(v *contract.Result) { v.Fence++ },
		func(v *contract.Result) { v.Reply.SHA = "andere" },
		func(v *contract.Result) { v.Reply.Text = "<b>tekst</b>" },
		func(v *contract.Result) { v.Reply.Text = "leeg" },
		func(v *contract.Result) { v.Reply.Text = strings.Repeat("x", 181) },
		func(v *contract.Result) { v.Reply.Program.Data = artifact.Hash(nil) },
		func(v *contract.Result) { v.Reply.Question = artifact.ID() },
		func(v *contract.Result) { v.Reply.Duration = 0 },
		func(v *contract.Result) { v.Fault = "TEST_FAILED" },
		func(v *contract.Result) { v.Files = artifact.Files{} },
		func(v *contract.Result) { v.Reply = nil },
	} {
		fout := r
		a := *r.Reply
		fout.Reply = &a
		f(&fout)
		l.refuse(stuur("opencode", fout))
	}
	l.now = l.now.Add(22 * time.Second)
	l.pulse("opencode", &c.Lease)
	l.now = l.now.Add(12 * time.Second)
	l.do(stuur("opencode", r))
	l.refuse(stuur("opencode", r))
	verbruik, err := l.s.Usage(l.ctx, Actor{Role: "owner"})
	if err != nil || verbruik.Assignments != 1 || verbruik.Jobs != 1 || verbruik.CostCents != 0 {
		t.Fatal("Eenmalige teksttaak ontbreekt in het gebruiksregister")
	}
	eersteAntwoord := answer(id)
	s = l.read()
	if eersteAntwoord.Status != "SUCCEEDED" || len(eersteAntwoord.Evidence) != 1 || eersteAntwoord.Reply != r.Reply.Text || eersteAntwoord.Duration != 20 || len(eersteAntwoord.ProofHash) != 64 || s.Grants[id] != "" || len(s.Dialogs) != 0 || s.Projects[p.ID].SHA != p.SHA || s.Goals[l.goal].Used != 0 {
		t.Fatal("Antwoordbewijs of vrijgave van capaciteit ontbreekt")
	}
	q.Previous = id
	q.Text = "Hoe kondig ik de markt aan?"
	ander := q
	ander.Worker = tweede
	l.refuse(ask(ander))
	tweedeID := l.do(ask(q))["id"].(string)
	c = l.claim("opencode")
	if c.Previous == nil || c.Previous.Reply != eersteAntwoord.Reply || c.Previous.Question != eersteAntwoord.Text || c.Prompt != q.Text || c.Job != tweedeID {
		t.Fatal("Verkeerde eerdere beurt")
	}
	stop := func(project, sha string) func(*change) (Result, error) {
		return func(m *change) (Result, error) { return m.cancelDialog(project, CancelDialog{ID: c.Job, SHA: sha}) }
	}
	l.refuse(stop(p.ID, "gewijzigd"))
	l.refuse(stop("ander", p.SHA))
	l.do(stop(p.ID, p.SHA))
	l.refuse(stop(p.ID, p.SHA))
	r.Lease = c.Lease
	r.Reply.Question = c.Job
	l.refuse(stuur("opencode", r))
	if a := answer(c.Job); a.Status != "CANCELED" || a.Previous != id || l.read().Grants[c.Job] != "" {
		t.Fatal("Gestopte vraag blijft actief")
	}
	q.Previous = c.Job
	l.refuse(ask(q))
	q.Previous = ""
	l.do(ask(q))
	c = l.claim("opencode")
	l.do(stuur("opencode", contract.Result{Lease: c.Lease, Fault: "TEST_FAILED", Summary: "Gevoelige fouttekst niet doorgeven"}))
	if a := answer(c.Job); a.Status != "FAILED" || strings.Contains(a.Reply, "Gevoelige") {
		t.Fatal("Ongeldige reactie doorgegeven")
	}
	l.do(ask(q))
	c = l.claim("opencode")
	l.now = l.now.Add(leaseTTL + time.Second)
	r.Lease = c.Lease
	r.Reply.Question = c.Job
	l.refuse(stuur("opencode", r))
	l.do(func(m *change) (Result, error) { m.reconcile(); return Result{}, nil })
	if a := answer(c.Job); a.Status != "EXPIRED" {
		t.Fatal("Verlopen vraag blijft actief")
	}
	l.pulse("opencode", nil)
	l.do(ask(q))
	c = l.claim("opencode")
	l.do(func(m *change) (Result, error) { return m.Emergency(true) })
	if a := answer(c.Job); a.Status != "CANCELED" || len(l.read().Dialogs) != 0 {
		t.Fatal("Noodstop liet een vraag open")
	}
}

func TestProjectvraagBronEnVervaltijd(t *testing.T) {
	l := designLab(t)
	p := l.read().Projects[l.project]
	n := ""
	for _, node := range l.read().Nodes {
		if node.Program != nil && node.Program.ID == "openai" {
			n = node.ID
		}
	}
	vraag := func(m *change) (Result, error) {
		return m.Question(l.project, Question{Role: "programma", Worker: n, SHA: p.SHA, Text: "Geef een titel voor het park."})
	}
	l.do(vraag)
	l.refuse(func(m *change) (Result, error) {
		m.Projects[l.project].SHA = artifact.ID()
		for _, d := range m.Dialogs {
			return m.claimDialog(d, m.Nodes[n])
		}
		return Result{}, nil
	})
	l.now = l.now.Add(dialogTTL + time.Second)
	l.pulse("openai", nil)
	if v := l.do(func(m *change) (Result, error) { return m.Claim(l.keys["openai"]) }); v["claim"] != nil || len(l.read().Dialogs) > 0 {
		t.Fatal("Verlopen vraag alsnog aangeboden")
	}
	l.do(vraag)
	c := l.claim("openai")
	if c.Program.ID != "openai" {
		t.Fatal("Verkeerde programmaversie")
	}
	l.do(func(m *change) (Result, error) {
		m.revoke(m.Nodes[n])
		return Result{}, nil
	})
	if len(l.read().Dialogs) != 0 || l.read().Grants[c.Job] != "" {
		t.Fatal("Machtiging bleef geldig na intrekken")
	}
}
