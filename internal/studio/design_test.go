package studio

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
	"testing"
)

func designLab(t *testing.T) *lab {
	l := startLab(t, false)
	l.setup()
	l.do(func(m *change) (Result, error) { return m.CancelGoal(l.goal, "Nieuwe opdracht voorbereiden") })
	l.runner(false)
	a := contract.Program{ID: "opencode", Version: "2.4.2", Digest: artifact.Hash([]byte("eerste")), Engine: artifact.Hash([]byte("rekenkern")), Data: artifact.Hash([]byte("proef"))}
	b := a
	b.Digest = artifact.Hash([]byte("tweede"))
	b.ID = "openai"
	b.Version = "0.177.3"
	path := filepath.Join(t.TempDir(), "inventaris")
	if os.WriteFile(path, artifact.JSON([]contract.Program{a, a}), 0600) != nil || l.s.ConfigureLocal(l.ctx, path) == nil {
		t.Fatal("Gelijke programma’s")
	}
	if os.WriteFile(path, artifact.JSON([]contract.Program{a, b}), 0600) != nil || l.s.ConfigureLocal(l.ctx, path) != nil {
		t.Fatal("Profielen niet geladen")
	}
	for i, p := range []contract.Program{a, b} {
		role := "maker"
		if i > 0 {
			role = "audit"
		}
		invite := InviteRequest{Program: p.ID, Name: "Lokale proef", Role: role}
		l.refuse(func(m *change) (Result, error) { return m.Invite(invite) })
		invite.Project = l.project
		request := l.do(func(m *change) (Result, error) { return m.Invite(invite) })
		input := contract.Pair{Schema: contract.Schema, Version: contract.Version, Code: request["code"].(string), Role: role}
		l.refuse(func(m *change) (Result, error) { return m.Pair(input) })
		corrupt := p
		corrupt.Digest = artifact.Hash(nil)
		input.Program = &corrupt
		l.refuse(func(m *change) (Result, error) { return m.Pair(input) })
		input.Program = &p
		linked := l.do(func(m *change) (Result, error) { return m.Pair(input) })
		l.keys[p.ID] = linked["token"].(string)
		l.pulse(p.ID, nil)
	}
	v := GoalRequest{Project: l.project, Prompt: "Een teller voor het park", Recipe: "teller", Duo: &Duo{Designer: a.ID, Editor: b.ID}, MaxRequests: 7}
	l.refuse(func(m *change) (Result, error) { return m.Goal(v) })
	v.RequireReview = true
	v.MaxRequests = 6
	l.refuse(func(m *change) (Result, error) { return m.Goal(v) })
	v.MaxRequests = 7
	g := l.do(func(m *change) (Result, error) { return m.Goal(v) })
	l.goal = g["id"].(string)
	return l
}
func (l *lab) textDraft() contract.Claim {
	t := l.t
	if len(l.parallel([]string{l.keys["openai"], l.keys["maker"], l.keys["audit"]})) > 0 {
		t.Fatal("Volgorde of rolcontrole ontbreekt")
	}
	c := l.claim("opencode")
	if c.Program == nil || c.Program.ID != "opencode" || len(c.Files) > 0 || c.Artifact != nil || c.Kind != "ontwerp" || len(c.Requirements) != 1 {
		t.Fatal("Overmatige of onjuiste context")
	}
	if l.read().OperationKeys[c.Job] != "" {
		t.Fatal("Programma kreeg extra gereedschap")
	}
	l.refuse(func(m *change) (Result, error) {
		return m.Delegate(l.keys["opencode"], Delegate{Lease: c.Lease, Task: "Geen delegatie", Commit: c.SHA, Provider: "lokaal"})
	})
	out := contract.Result{Lease: c.Lease, Local: &contract.LocalResult{Program: *c.Program, Duration: 41, Design: &contract.Design{Title: "<b>Invoer</b>", Intro: "Vul je rondjes in om te tellen.", Accent: "blauw"}}}
	apply := func(m *change) (Result, error) { return m.Finish(l.keys["opencode"], out) }
	l.refuse(apply)
	out.Local.Design.Title = "Park & pad"
	out.Files = artifact.Files{"nieuw": "ongewenst"}
	l.refuse(apply)
	out.Files = nil
	l.do(apply)
	l.refuse(apply)
	d := l.claim("openai")
	if d.Program.ID != "openai" || d.Kind != "tegenlezen" || d.DesignHash != artifact.Hash(artifact.JSON(out.Local.Design)) || *d.Design != *out.Local.Design || d.SHA != c.SHA || len(d.Files) > 0 {
		t.Fatal("Controle niet gebonden aan ontwerp")
	}
	return d
}
func TestLokaleRedactie(t *testing.T) {
	l := designLab(t)
	c := l.textDraft()
	res := contract.Result{Lease: c.Lease, Local: &contract.LocalResult{Program: *c.Program, Duration: 20, Editing: &contract.Editing{Accepted: true, Observation: "De titel past bij het doel.", DraftHash: artifact.Hash(nil)}}}
	apply := func(m *change) (Result, error) { return m.Finish(l.keys["openai"], res) }
	l.refuse(apply)
	res.Local.Editing.DraftHash = c.DesignHash
	l.do(apply)
	l.refuse(func(m *change) (Result, error) {
		g := m.Goals[l.goal]
		g.Editing.Observation = "Andere inhoud"
		_, err := m.localProof(g)
		return nil, err
	})
	l.refuse(func(m *change) (Result, error) {
		g := m.Goals[l.goal]
		m.Jobs[g.Extra[0]].Evidence = m.Jobs[g.Extra[1]].Evidence
		_, err := m.localProof(g)
		return nil, err
	})
	a := l.claim("maker")
	if len(a.Feedback) != 2 {
		t.Fatal("Onvolledige terugkoppeling")
	}
	l.finish("maker", a)
	b := l.claim("maker")
	if b.Design == nil {
		t.Fatal("Ontwerp ontbreekt")
	}
	forged := worker.Run(b)
	if !strings.Contains(forged.Files["index.html"], "Park &amp; pad") || !strings.Contains(forged.Files["index.html"], "#1d51a0") {
		t.Fatal("Ontwerp niet toegepast")
	}
	forged.Files["index.html"] += "<div>Andere inhoud</div>"
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["maker"], forged) })
	l.finish("maker", b)
	l.step("ci")
	l.step("ci")
	l.step("audit")
	usage, e := l.s.Usage(l.ctx, Actor{Role: "owner"})
	if e != nil || usage.Assignments != 7 || usage.Jobs != 7 || len(usage.Entries) != 6 || usage.AllowedPaidCents != 0 {
		t.Fatal("Onjuiste toewijzingen", usage, e)
	}
	profielen := map[string]bool{}
	for _, row := range usage.Entries {
		if row.Program == "" {
			continue
		}
		profiel := l.s.Programs[row.Program]
		if row.ProgramVersion != profiel.Version || row.ProgramDigest != profiel.Digest || row.Jobs != 1 || row.Assignments != 1 {
			t.Fatal("Vermengd profieltotaal", row)
		}
		profielen[row.Program] = true
	}
	if len(profielen) != 2 {
		t.Fatal("Profiel ontbreekt")
	}
	g := l.read().Goals[l.goal]
	if g.State != "WAITING_REVIEW" || g.Used != 7 || g.Approval != "" {
		t.Fatal("Functieproef ontbreekt", g.State)
	}
	l.do(func(m *change) (Result, error) {
		proof, e := m.localProof(g)
		if e != nil || len(proof) != 2 || !bytes.Contains(artifact.JSON(proof), []byte("opencode")) {
			t.Fatal("Uitgiftebewijs", e)
		}
		return nil, nil
	})
}
func TestAfwijzenEnIntrekkenLokaleRedactie(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		l := designLab(t)
		c := l.textDraft()
		before := l.read().Projects[l.project].SHA
		refusal := contract.Result{Lease: c.Lease, Local: &contract.LocalResult{Program: *c.Program, Duration: 52, Editing: &contract.Editing{Accepted: false, Observation: "Past niet bij de eis.", DraftHash: c.DesignHash}}}
		apply := func(m *change) (Result, error) { return m.Finish(l.keys["openai"], refusal) }
		if revoke {
			if e := l.s.ConfigureLocal(l.ctx, ""); e != nil {
				t.Fatal(e)
			}
			l.refuse(apply)
		} else {
			l.do(apply)
		}
		s := l.read()
		if s.Projects[l.project].SHA != before || s.Goals[l.goal].Artifact != "" || len(s.Releases) > 0 || (!revoke && s.Goals[l.goal].State != "FAILED") || (revoke && s.Goals[l.goal].State != "BLOCKED") {
			t.Fatal("Onjuiste verwerking van afwijzing", s.Goals[l.goal].State)
		}
	}
}
