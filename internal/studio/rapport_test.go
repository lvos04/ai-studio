package studio

import (
	"strings"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
)

func TestVerslagOntsnaptTekstEnBeperktProject(t *testing.T) {
	s := fresh()
	p := &Project{ID: "winkel", Name: "Brood & boter"}
	s.Projects[p.ID] = p
	s.Goals["bestelling"] = &Goal{ID: "bestelling", Project: p.ID, Prompt: "<b>Tekst</b>", Requirements: []string{"<em>Geen opmaak</em>"}}
	s.Goals["andere"] = &Goal{ID: "andere", Project: "vervoer", Prompt: "Ophaaldatum"}
	s.Jobs["bezorging"] = &Job{Project: "vervoer", Goal: "andere", Evidence: "levering"}
	v, refs := s.verslagBasis(p, 7, time.Unix(1, 0))
	raw, err := v.render()
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)
	for _, want := range []string{"Brood &amp; boter", "&lt;b&gt;Tekst&lt;/b&gt;", "&lt;em&gt;Geen opmaak&lt;/em&gt;", "Geen afzonderlijk oordeel", "Revisie 7", "default-src 'none'"} {
		if !strings.Contains(html, want) {
			t.Fatalf("ontbreekt %q", want)
		}
	}
	if len(refs) > 0 || strings.Contains(html, "Ophaaldatum") || strings.Contains(html, "<b>Tekst") || strings.Contains(html, "<script") {
		t.Fatal("ongewenste projectinhoud")
	}
}

func TestVerslagBewijsbinding(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	l.runner(false)
	for _, role := range []string{"maker", "maker", "ci", "ci", "audit"} {
		l.step(role)
	}
	rel := l.publishGoal()
	l.stage(rel, "install")
	s := l.read()
	p := s.Projects[l.project]
	g := s.Goals[l.goal]
	maak := func() ([]byte, error) { return l.s.projectReport(l.ctx, s, p, 123) }
	before := l.planState()
	raw, err := maak()
	if err != nil {
		t.Fatal(err)
	}
	if l.planState() != before {
		t.Fatal("verslag heeft de toestand gewijzigd")
	}
	for _, v := range []string{g.Base, g.SHA, "Geplaatst", g.Proposal.SHA256, rel.Version, rel.EvidenceDigest, rel.Digest, "Uitvoeringsplan", "5 van 5 taken"} {
		if !strings.Contains(string(raw), v) {
			t.Fatalf("ontbreekt %q", v)
		}
	}
	fout := func() {
		t.Helper()
		if data, err := maak(); err == nil || len(data) > 0 {
			t.Fatal("onjuiste koppeling in rapport geaccepteerd")
		}
	}
	g.Prompt = "Ander plan"
	fout()
	g.Prompt = l.read().Goals[l.goal].Prompt
	controle := s.Jobs[g.Plan[4]]
	origineel := controle.Evidence
	controle.Evidence = artifact.ID()
	fout()
	controle.Evidence = origineel
	controle.SHA = g.Base
	fout()
	controle.SHA = g.SHA
	s.Releases[rel.ID].EvidenceDigest = artifact.Hash([]byte("andere uitgave"))
	fout()
}
