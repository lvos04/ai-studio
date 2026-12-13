package studio

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"slices"
	"testing"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
)

func (l *lab) browserTask() contract.Claim {
	l.t.Helper()
	l.setup()
	l.runner(false)
	l.do(func(m *change) (Result, error) { return m.CancelGoal(l.goal, "Eerst de browserproef instellen") })
	req := GoalRequest{Project: l.project, Prompt: "Maak een teller voor lokaal gebruik", Recipe: "teller", Browser: true}
	makeGoal := func(m *change) (Result, error) { return m.Goal(req) }
	l.refuse(makeGoal)
	l.do(func(m *change) (Result, error) {
		m.Nodes[l.ids["audit"]].Browser = contract.BrowserContract()
		return Result{}, nil
	})
	l.refuse(func(m *change) (Result, error) {
		m.Nodes[l.ids["audit"]].Project = artifact.ID()
		return makeGoal(m)
	})
	l.refuse(func(m *change) (Result, error) {
		m.Nodes[l.ids["audit"]].LastSeen = m.now.Add(-offlineTTL * 2)
		return makeGoal(m)
	})
	l.goal = l.do(makeGoal)["id"].(string)
	for _, role := range []string{"maker", "maker", "ci", "ci"} {
		c := l.claim(role)
		if c.Browser != "" {
			l.t.Fatal("browseropdracht naar verkeerde rol")
		}
		l.finish(role, c)
	}
	s := l.read()
	n := s.Nodes[l.ids["audit"]]
	n.Browser = ""
	if (&change{State: s, now: l.now}).available(n, s.Jobs[s.Goals[l.goal].Plan[4]]) {
		l.t.Fatal("controleworker zonder browser zou de opdracht kunnen claimen")
	}
	c := l.claim("audit")
	if c.Browser != contract.BrowserContract() || c.SHA == "" || c.Digest == "" || c.Prompt != req.Prompt {
		l.t.Fatal("onvolledige browseropdracht")
	}
	return c
}

// Synthetische pixels voor de afwijzingspaden in de opslag. De aparte
// browserworkerproef maakt de werkelijke beelden met de vaste browser.
func proofFixture(t *testing.T, c contract.Claim) contract.Result {
	t.Helper()
	r := worker.Run(c)
	b := &contract.BrowserProof{Commit: c.SHA, Digest: c.Digest, Recipe: c.Recipe, Contract: c.Browser,
		Version: contract.ChromiumVersion, Playwright: contract.CoreVersion}
	for _, size := range [][2]int{{1280, 800}, {390, 844}} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, size[0], size[1]))); err != nil {
			t.Fatal(err)
		}
		b.Screens = append(b.Screens, contract.BrowserScreen{Width: size[0], Height: size[1], Checks: contract.BrowserSteps(c.Recipe),
			PNG: append(buf.Bytes(), []byte("onbedoelde-bijlage")...)})
	}
	check, ok := b.Summary()
	if !ok || r.Fault != "" {
		t.Fatal("basisbewijs")
	}
	r.Checks = append(r.Checks, check)
	r.Browser = b
	return r
}

func TestBrowserbewijs(t *testing.T) {
	l := startLab(t, false)
	c := l.browserTask()
	original := proofFixture(t, c)
	finish := func(r contract.Result) func(*change) (Result, error) {
		return func(m *change) (Result, error) { return m.Finish(l.keys["audit"], r) }
	}
	l.refuse(finish(worker.Run(c)))
	for _, edit := range []func(*contract.Result){
		func(r *contract.Result) { r.Browser = nil },
		func(r *contract.Result) { r.Browser.Commit = artifact.ID() },
		func(r *contract.Result) { r.Browser.Digest = artifact.Hash(nil) },
		func(r *contract.Result) { r.Browser.Contract = artifact.Hash(nil) },
		func(r *contract.Result) { r.Browser.Playwright = "0" },
		func(r *contract.Result) { r.Browser.Screens = r.Browser.Screens[:1] },
		func(r *contract.Result) { r.Browser.Screens[0].Checks[2] = "overgeslagen" },
		func(r *contract.Result) { r.Browser.Screens[0].Errors = 1 },
		func(r *contract.Result) { r.Browser.Screens[1].PNG = r.Browser.Screens[0].PNG },
		func(r *contract.Result) { r.Browser.Screens[1].PNG = nil },
		func(r *contract.Result) { r.Browser.Screens[1].ID = artifact.ID() },
		func(r *contract.Result) { r.Browser.Screens[1].Digest = artifact.Hash(nil) },
		func(r *contract.Result) { r.Checks = append(r.Checks, r.Checks[len(r.Checks)-1]) },
		func(r *contract.Result) { r.Checks = r.Checks[:len(r.Checks)-1] },
		func(r *contract.Result) { r.Fault = "TEST_FAILED" },
	} {
		var r contract.Result
		if e := json.Unmarshal(artifact.JSON(original), &r); e != nil {
			t.Fatal(e)
		}
		edit(&r)
		l.refuse(finish(r))
	}
	var count int
	if err := l.s.DB.QueryRow(l.ctx, "SELECT count(*) FROM objects WHERE job=$1", c.Job).Scan(&count); err != nil || count != 0 {
		t.Fatal("gedeeltelijk bewijs na weigering", count, err)
	}
	l.do(finish(original))
	l.refuse(finish(original))
	s := l.read()
	g := s.Goals[l.goal]
	if !g.hasBrowserProof() || !s.previewAllowed(g) || g.Browser.Screens[0].PNG != nil {
		t.Fatal("voorvertoning en bewijs ontbreken")
	}
	for i, shot := range g.Browser.Screens {
		if shot.Digest == artifact.Hash(original.Browser.Screens[i].PNG) {
			t.Fatal("bijlage was niet verwijderd")
		}
	}
	l.refuse(func(m *change) (Result, error) {
		v := m.Goals[l.goal]
		slices.Reverse(v.Browser.Screens)
		return nil, m.checkedBrowser(v)
	})
	l.refuse(func(m *change) (Result, error) {
		v := m.Goals[l.goal]
		v.Browser.Screens[0].Digest = artifact.Hash(nil)
		return nil, m.checkedBrowser(v)
	})
	if _, err := l.s.projectReport(l.ctx, s, s.Projects[l.project], 1); err != nil {
		t.Fatal(err)
	}
	g.Browser.Screens[0].Digest = artifact.Hash(nil)
	if _, err := l.s.projectReport(l.ctx, s, s.Projects[l.project], 1); err == nil {
		t.Fatal("rapport aanvaardt gewijzigd bewijs")
	}
	r := l.publishGoal()
	l.do(func(m *change) (Result, error) {
		raw, err := m.blob(l.project, r.Evidence)
		if err != nil || !m.Goals[l.goal].browserReportMatches(raw) {
			t.Fatal("uitgave mist de browserproef", err)
		}
		return Result{}, nil
	})
}

func TestBrowserafwijking(t *testing.T) {
	l := startLab(t, false)
	c := l.browserTask()
	r := proofFixture(t, c)
	r.Browser.Screens[1].Checks = r.Browser.Screens[1].Checks[:2]
	r.Browser.Screens[1].Failed = "verhogen"
	check, ok := r.Browser.Summary()
	if !ok || check.Status != "FAIL" {
		t.Fatal("uitslag")
	}
	r.Checks[len(r.Checks)-1] = check
	finish := func(m *change) (Result, error) { return m.Finish(l.keys["audit"], r) }
	l.refuse(finish)
	r.Fault, r.Summary = "TEST_FAILED", check.Detail
	l.do(finish)
	s := l.read()
	g := s.Goals[l.goal]
	if g.State != "FAILED" || g.Approval != "" || g.hasBrowserProof() || s.previewAllowed(g) || !g.browserProofMatches(false) {
		t.Fatal("afwijking leidde niet tot een onderbroken opdracht", g.State)
	}
	html, err := l.s.projectReport(l.ctx, s, s.Projects[l.project], 1)
	if err != nil || !bytes.Contains(html, []byte("Afwijking bij verhogen")) {
		t.Fatal("afwijking ontbreekt in rapport", err)
	}
}
