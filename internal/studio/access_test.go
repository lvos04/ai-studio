package studio

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

func TestHerhalingNaIntrekking(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	p := l.claim("maker")
	web := httptest.NewTLSServer(l.s.Handler(nil, ""))
	defer web.Close()
	key := artifact.ID()
	data := artifact.JSON(Delegate{Lease: p.Lease, Task: "Controleer de bron", Commit: p.SHA, Provider: "lokaal"})
	submit := func(code int) []byte {
		t.Helper()
		req, _ := http.NewRequest("POST", web.URL+"/v1/jobs/delegate", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+l.keys["maker"])
		req.Header.Set("Idempotency-Key", key)
		resp, e := web.Client().Do(req)
		if e != nil {
			t.Fatal("TLS-aanvraag mislukt")
		}
		defer resp.Body.Close()
		if resp.StatusCode != code {
			t.Fatalf("status %d in plaats van %d", resp.StatusCode, code)
		}
		b, _ := io.ReadAll(resp.Body)
		return b
	}
	initial := submit(200)
	if !bytes.Equal(initial, submit(200)) || len(l.read().Jobs) != 6 {
		t.Fatal("geen unieke herhaling")
	}
	l.do(func(m *change) (Result, error) { m.revoke(m.Nodes[l.ids["maker"]]); return nil, nil })
	if bytes.Contains(submit(403), []byte("job_id")) {
		t.Fatal("oud antwoord toegankelijk")
	}
	if len(l.read().Jobs) != 6 {
		t.Fatal("dubbele delegatie")
	}
}

func TestWeigeringZonderInvoer(t *testing.T) {
	l := startLab(t, false)
	web := httptest.NewTLSServer(l.s.Handler(nil, ""))
	defer web.Close()
	body := Login{Login: "privegebruiker", Password: artifact.Random(), Code: artifact.Random()}
	b := browser{t: t, client: web.Client(), base: web.URL}
	b.request("login", body, 401)
	b.request("workers/pair", contract.Pair{Role: "maker", Code: body.Code}, 403)
	events, e := l.s.Events(l.ctx, Actor{Role: "owner"}, 0, "", false)
	if e != nil || len(events) != 2 {
		t.Fatal("weigeringen ontbreken", e)
	}
	for _, ev := range events {
		if ev.Type != "access.denied" || ev.Project != "" {
			t.Fatal("onjuiste reikwijdte")
		}
		for _, input := range []string{body.Password, body.Code, body.Login} {
			if strings.Contains(string(artifact.JSON(ev)), input) {
				t.Fatal("invoer in logboek")
			}
		}
	}
	if _, e := l.s.DB.Exec(l.ctx, "UPDATE events SET type='anders'"); e == nil {
		t.Fatal("logboek gewijzigd")
	}
	if _, e := l.s.DB.Exec(l.ctx, "DELETE FROM events"); e == nil {
		t.Fatal("logboek verwijderd")
	}
}

func TestIngetrokkenSessieTijdensOpdracht(t *testing.T) {
	l := startLab(t, false)
	if e := l.s.Bootstrap(l.ctx); e != nil {
		t.Fatal(e)
	}
	code, e := ReadFile(l.s.Data + "/startcode")
	if e != nil {
		t.Fatal(e)
	}
	login := Login{Login: "beheer", Password: artifact.Random(), Code: code}
	if e := l.s.createFirst(l.ctx, login); e != nil {
		t.Fatal(e)
	}
	raw, e := l.s.signin(l.ctx, login)
	if e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("GET", "https://studio.test/v1/session", nil)
	req.AddCookie(&http.Cookie{Name: cookieName, Value: raw})
	user, e := l.s.auth(req)
	if e != nil {
		t.Fatal(e)
	}
	op := once{artifact.ID(), "proef"}
	run := func() (Result, error) {
		return l.s.scopedChange(l.ctx, user.ID, op, user.current, func(m *change) (Result, error) {
			return Result{"toegang": true}, nil
		})
	}
	if _, e = run(); e != nil {
		t.Fatal(e)
	}
	if _, e = l.s.DB.Exec(l.ctx, "DELETE FROM sessions WHERE digest=$1", user.Digest); e != nil {
		t.Fatal(e)
	}
	if _, e = run(); e != loginRequired {
		t.Fatal("oud antwoord na afmelding")
	}
}
