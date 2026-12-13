package studio

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
	"studio.local/lds/internal/workerkit"
)

type terminalLab struct {
	*lab
	owner, other, viewer *browser
	job, route, sha      string
}

func terminalSetup(t *testing.T) *terminalLab {
	t.Helper()
	l := startLab(t, false)
	l.throughReview()
	if e := l.s.Bootstrap(l.ctx); e != nil {
		t.Fatal(e)
	}
	code, e := ReadFile(filepath.Join(l.s.Data, "startcode"))
	if e != nil {
		t.Fatal(e)
	}
	web := httptest.NewTLSServer(l.s.Handler(nil, ""))
	t.Cleanup(web.Close)
	l.s.WorkerKit, e = workerkit.New(web.URL, web.Certificate().Raw, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	client := func() *browser {
		jar, _ := cookiejar.New(nil)
		return &browser{t: t, client: &http.Client{Transport: web.Client().Transport, Jar: jar}, base: web.URL}
	}
	owner, other, viewer := client(), client(), client()
	login := Login{Login: "beheer", Password: artifact.Random(), Code: code}
	owner.request("bootstrap", login, 200)
	owner.session()
	login.Code = ""
	other.request("login", login, 200)
	other.session()
	pass := artifact.Random()
	owner.request("accounts", Result{"login": "lezer", "password": pass, "role": "viewer", "project": l.project}, 200)
	viewer.request("login", Login{Login: "lezer", Password: pass}, 200)
	viewer.session()
	g := l.read().Goals[l.goal]
	route := "jobs/" + g.Plan[3] + "/terminal"
	open := TerminalRequest{Action: "open", SHA: g.SHA, Confirm: "Proef"}
	// Het standaardtestlab simuleert nog een worker van de voorgaande versie.
	owner.request(route, open, 409)
	l.do(func(m *change) (Result, error) {
		n := m.Nodes[l.ids["ci"]]
		n.Binary = l.s.WorkerKit.Info()["worker_sha256"]
		n.Version = contract.WorkerVersion
		return nil, nil
	})
	return &terminalLab{l, owner, other, viewer, g.Plan[3], route, g.SHA}
}

func (x *terminalLab) open() string {
	x.t.Helper()
	return x.owner.request(x.route, TerminalRequest{Action: "open", SHA: x.sha, Confirm: "Proef"}, 200)["id"].(string)
}

func (x *terminalLab) queue(id, line string) {
	x.t.Helper()
	r := x.owner.request(x.route, TerminalRequest{Action: "run", ID: id, SHA: x.sha, Line: line}, 200)
	if r["state"] != "QUEUED" {
		x.t.Fatal("geen wachtende leesopdracht")
	}
}

func TestTerminalVersieEnSessie(t *testing.T) {
	x := terminalSetup(t)
	open := TerminalRequest{Action: "open", SHA: x.sha, Confirm: "Proef"}
	x.viewer.request(x.route, nil, 403)
	x.viewer.request(x.route, open, 403)
	x.owner.request("jobs/"+x.read().Goals[x.goal].Plan[4]+"/terminal", open, 409)
	x.owner.request(x.route, TerminalRequest{Action: "open", SHA: x.sha, Confirm: "Ander project"}, 403)
	x.owner.request(x.route, TerminalRequest{Action: "open", SHA: strings.Repeat("0", 40), Confirm: "Proef"}, 403)
	id := x.open()
	x.other.request(x.route, open, 409)
	if r := x.other.request(x.route, nil, 200); r["state"] != "CLOSED" || r["id"] != nil {
		t.Fatal("sessie zichtbaar voor andere aanmelding")
	}
	run := func(line string) TerminalRequest {
		return TerminalRequest{Action: "run", ID: id, SHA: x.sha, Line: line}
	}
	x.other.request(x.route, run("ls"), 403)
	for _, line := range []string{"", "schrijf", "ls en iets anders", "wc -c ander.txt", "sha256sum ../elders", "ls\nls", "wc -c /boek"} {
		x.owner.request(x.route, run(line), 400)
	}
	for k, line := range []string{"ls", "wc -c index.html", "sha256sum index.html", "git rev-parse HEAD", "herbouw"} {
		x.queue(id, line)
		x.owner.request(x.route, run(line), 403)
		c := x.claim("ci")
		if c.Kind != "inspectie" || c.Fence != int64(k+1) || c.Job != id || c.Reading.SourceJob != x.job || c.SHA != x.sha || c.Prompt != "" || c.Delegate || len(c.Artifact) != 0 {
			t.Fatal("onjuiste toewijzing")
		}
		if r := x.do(func(m *change) (Result, error) { return m.Claim(x.keys["ci"]) }); r["claim"] != nil {
			t.Fatal("dubbele toewijzing")
		}
		v := worker.Run(c)
		if v.Readback == nil || v.Readback.Command != line {
			t.Fatal("uitvoer ontbreekt")
		}
		if line == "herbouw" && v.Readback.Output != x.read().Goals[x.goal].Digest+"  web.zip" {
			t.Fatal("afwijkende herbouw")
		}
		if line == "wc -c index.html" && !strings.HasSuffix(v.Readback.Output, "  index.html") {
			t.Fatal("verkeerde bestandsgrootte")
		}
		x.refuse(func(m *change) (Result, error) { return m.Finish(x.keys["audit"], v) })
		v.Readback.Output += "."
		x.refuse(func(m *change) (Result, error) { return m.Finish(x.keys["ci"], v) })
		x.finish("ci", c)
		if r := x.owner.request(x.route, nil, 200); r["state"] != "OPEN" || len(r["answers"].([]any)) != k+1 {
			t.Fatal("geverifieerd antwoord ontbreekt")
		}
	}
	state := x.owner.request("state", nil, 200)
	var zichtbaar bool
	if err := x.s.DB.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE payload::text LIKE '%sha256sum index.html%')`).Scan(&zichtbaar); err != nil {
		t.Fatal(err)
	}
	if zichtbaar || strings.Contains(string(artifact.JSON(state)), "sha256sum index.html") {
		t.Fatal("leesopdracht in algemene uitvoer")
	}
	x.queue(id, "ls")
	c := x.claim("ci")
	x.owner.request(x.route, TerminalRequest{Action: "close", ID: id, SHA: x.sha}, 200)
	x.refuse(func(m *change) (Result, error) { return m.Finish(x.keys["ci"], worker.Run(c)) })
	x.owner.request(x.route, run("ls"), 403)
	s := x.read()
	if len(s.Terminals) != 0 || s.Grants[id] != "" || s.Runners[s.Jobs[x.job].Runner].State != "READY" {
		t.Fatal("resterend leesrecht")
	}
}

func TestTerminalGrenzen(t *testing.T) {
	x := terminalSetup(t)
	id := x.open()
	for range terminalLimit {
		x.queue(id, "ls")
		x.step("ci")
	}
	x.owner.request(x.route, TerminalRequest{Action: "run", ID: id, SHA: x.sha, Line: "ls"}, 403)
	x.now = x.now.Add(terminalTTL)
	x.pulse("ci", nil)
	x.do(func(m *change) (Result, error) { m.reconcileTerminals(); return nil, nil })
	if len(x.read().Terminals) != 0 {
		t.Fatal("verlopen sessie behouden")
	}
	id = x.open()
	x.queue(id, "ls")
	c := x.claim("ci")
	x.owner.request("logout", Result{}, 200)
	x.refuse(func(m *change) (Result, error) { return m.Finish(x.keys["ci"], worker.Run(c)) })
	if len(x.read().Terminals) != 0 {
		t.Fatal("sessie bij afmelden behouden")
	}
}

func TestTerminalIntrekking(t *testing.T) {
	x := terminalSetup(t)
	for _, geval := range []string{"gewijzigde bron", "latere poging", "uitvoer met bijlage", "onjuist pakket"} {
		t.Run(geval, func(t *testing.T) {
			id := x.open()
			x.queue(id, "herbouw")
			c := x.claim("ci")
			x.refuse(func(m *change) (Result, error) {
				v := worker.Run(c)
				switch geval {
				case "gewijzigde bron":
					m.Projects[x.project].SHA = artifact.ID()
				case "latere poging":
					v.Fence++
				case "uitvoer met bijlage":
					v.Artifact = []byte("proef")
				case "onjuist pakket":
					v.Readback.Output = strings.Repeat("a", 64) + "  web.zip"
				}
				return m.Finish(x.keys["ci"], v)
			})
			x.owner.request(x.route, TerminalRequest{Action: "close", ID: id, SHA: x.sha}, 200)
		})
	}
	id := x.open()
	x.queue(id, "ls")
	c := x.claim("ci")
	x.do(func(m *change) (Result, error) { m.revoke(m.Nodes[x.ids["ci"]]); return nil, nil })
	x.refuse(func(m *change) (Result, error) { return m.Finish(x.keys["ci"], worker.Run(c)) })
	if len(x.read().Terminals) != 0 || x.read().Grants[id] != "" {
		t.Fatal("leessessie niet ingetrokken")
	}
}
