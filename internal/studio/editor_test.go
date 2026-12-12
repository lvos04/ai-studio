package studio

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
)

func TestTweeBronbewerkingen(t *testing.T) {
	l := startLab(t, true)
	req := ImportRequest{Name: "Deelnemers", Target: "web", Confirm: true, Files: artifact.Files{"index.html": "Eerste"}}
	l.project = l.do(func(m *change) (Result, error) { return m.Import(req) })["id"].(string)
	l.pump()
	p := l.read().Projects[l.project]
	save := func(v EditRequest) func(*change) (Result, error) {
		return func(m *change) (Result, error) { return m.Edit(p.ID, v) }
	}
	test := "Tweede"
	for _, path := range []string{"lds.project.json", ".forgejo/workflows/new.yml", "../pagina", "map/.env", "index.html"} {
		l.refuse(save(EditRequest{Base: p.SHA, Path: path, Content: &test, Create: true}))
	}
	l.refuse(save(EditRequest{Base: p.SHA, Path: "lds.project.json", Content: &test}))
	hint := "password=" + artifact.Random()
	l.refuse(save(EditRequest{Base: p.SHA, Path: "index.html", Content: &hint}))
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, body := range []string{"Van links", "Van rechts"} {
		wg.Go(func() {
			_, err := l.s.change(l.ctx, "beheer", once{}, save(EditRequest{Base: p.SHA, Path: "index.html", Content: &body}))
			results <- err
		})
	}
	wg.Wait()
	close(results)
	ok, conflicts := 0, 0
	for err := range results {
		var fault *Fault
		if err == nil {
			ok++
		} else if errors.As(err, &fault) && fault.Code == 409 {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if ok != 1 || conflicts != 1 {
		t.Fatal("twee gelijktijdige wijzigingen hebben de basis gedeeld")
	}
	l.pump()
	newest := l.read().Projects[p.ID]
	if len(newest.Versions) != 2 || newest.SHA == p.SHA || newest.Branch == "main" {
		t.Fatal("onjuiste bronhistorie")
	}
	if sha, e := l.s.Forge.Tip(l.ctx, p.ID, "main"); e != nil || sha != p.SHA {
		t.Fatal("hoofdbranch gewijzigd")
	}
	for i, v := range newest.Versions {
		sha, d, e := newest.source(v.Commit)
		if e != nil {
			t.Fatal(e)
		}
		f, e := l.s.Git.Files(l.ctx, p.ID, sha)
		if e != nil || f.Digest() != d || (i == 0 && f["index.html"] != "Eerste") || (i == 1 && !slices.Contains([]string{"Van links", "Van rechts"}, f["index.html"])) {
			t.Fatal("bron verdwenen")
		}
	}
	if _, _, e := newest.source(strings.Repeat("a", 40)); e != missing {
		t.Fatal("vreemde commit zichtbaar")
	}
	l.do(save(EditRequest{Base: newest.SHA, Path: "docs/inleiding.md", Content: &test, Create: true}))
	l.pump()
	if len(l.read().Projects[p.ID].Versions) != 3 {
		t.Fatal("nieuw bestand ontbreekt")
	}
}

func TestReviewVindtDefectNaBouw(t *testing.T) {
	l := startLab(t, false)
	body := `<title>Proef</title><h1>Kaart</h1><a href="#afwezig">Naar adres</a>`
	l.project = l.do(func(m *change) (Result, error) {
		return m.Import(ImportRequest{Name: "Locaties", Target: "web", Confirm: true, Files: artifact.Files{"index.html": body}})
	})["id"].(string)
	for _, role := range []string{"maker", "ci", "audit"} {
		l.pair(role)
	}
	l.runner(false)
	l.goal = l.do(func(m *change) (Result, error) {
		return m.Goal(GoalRequest{Project: l.project, Prompt: "Controleer de contactpagina", Recipe: "bestaand"})
	})["id"].(string)
	for _, role := range []string{"maker", "maker", "ci", "ci"} {
		l.step(role)
	}
	c := l.claim("audit")
	r := worker.Run(c)
	if r.Fault != "TEST_FAILED" || !strings.Contains(r.Summary, "ontbrekend element") {
		t.Fatal("defect niet gevonden")
	}
	fake := r
	fake.Fault = ""
	fake.Summary = "Akkoord"
	fake.Checks = slices.Clone(r.Checks)
	fake.Checks[len(fake.Checks)-1] = contract.Check{Name: "review", Status: "PASS", Detail: "Onterecht positief"}
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["audit"], fake) })
	l.do(func(m *change) (Result, error) { return m.Finish(l.keys["audit"], r) })
	s := l.read()
	if s.Goals[l.goal].State != "FAILED" || len(s.Approvals) > 0 || s.Jobs[c.Job].Evidence == "" {
		t.Fatal("onjuiste uitgifte of ontbrekend bewijs")
	}
}

func TestConceptVergelijken(t *testing.T) {
	l := startLab(t, false)
	l.project = l.do(func(m *change) (Result, error) {
		return m.Import(ImportRequest{Target: "web", Name: "Proefmap", Confirm: true, Files: artifact.Files{"proef.md": "Eerste\nTweede\nDerde\nVierde\n", "index.html": "<p>Voorbeeld</p>"}})
	})["id"].(string)
	start := l.read().Projects[l.project]
	save := func(base, content string) func(*change) (Result, error) {
		return func(m *change) (Result, error) {
			return m.Edit(start.ID, EditRequest{Path: "proef.md", Base: base, Content: &content})
		}
	}
	l.do(save(start.SHA, "Vervangen\nTweede\nDerde\nVierde\n"))
	p := l.read().Projects[start.ID]
	text := "Mijn regel\nTweede\nDerde\nVierde\n"
	req := CompareRequest{EditRequest: EditRequest{Base: start.SHA, Path: "proef.md", Content: &text}, Current: p.SHA}
	compare := func(m *change) (Result, error) { return m.Compare(start.ID, req) }
	botst := l.do(compare)
	if botst["conflicts"] != 1 || botst["commit"] != p.SHA || !strings.Contains(botst["merged"].(string), "Mijn regel") || !strings.Contains(botst["merged"].(string), "Vervangen") {
		t.Fatal("Beide kanten van het conflict ontbreken")
	}
	l.refuse(save(p.SHA, botst["merged"].(string)))
	invalid := req
	invalid.Current = start.SHA
	l.refuse(func(m *change) (Result, error) { return m.Compare(start.ID, invalid) })
	invalid = req
	invalid.Path = "../bestand"
	l.refuse(func(m *change) (Result, error) { return m.Compare(start.ID, invalid) })
	invalid = req
	invalid.Base = strings.Repeat("3", 40)
	l.refuse(func(m *change) (Result, error) { return m.Compare(start.ID, invalid) })
	text = "Eerste\nTweede\nDerde\nMijn regel\n"
	samen := l.do(compare)
	if samen["conflicts"] != 0 || samen["merged"] != "Vervangen\nTweede\nDerde\nMijn regel\n" {
		t.Fatal("Combinatie niet exact")
	}
	if na := l.read().Projects[start.ID]; na.SHA != p.SHA || len(na.Versions) != 2 {
		t.Fatal("Vergelijken schreef wijzigingen")
	}
	l.do(save(p.SHA, samen["merged"].(string)))
	l.refuse(compare)
	if na := l.read().Projects[start.ID]; len(na.Versions) != 3 || na.Versions[2].Base != p.SHA {
		t.Fatal("Bewaren deed geen versiecontrole")
	}
}
