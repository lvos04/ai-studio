package runtimecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
)

func TestRapport(t *testing.T) {
	now := time.Now()
	base := Report{Schema: Schema, Provider: "opencode", Digest: artifact.Hash(nil), Version: "1.2.3", Platform: "linux/amd64", Hints: []string{"json"}, Observed: now}
	if e := base.Validate(now); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Report){
		func(v *Report) { v.Provider = "vreemd" },
		func(v *Report) { v.Version = "versie met vrije tekst" },
		func(v *Report) { v.Snapshot = &Snapshot{Agents: 1} },
		func(v *Report) { v.Digest = "x" },
		func(v *Report) { v.Hints = []string{"json", "json"} },
		func(v *Report) { v.Hints = []string{"onbekend"} },
		func(v *Report) { v.Observed = now.Add(90 * time.Second) },
		func(v *Report) { v.Observed = now.Add(-25 * time.Hour) },
	} {
		r := base
		change(&r)
		if r.Validate(now) == nil {
			t.Error("ongeldige waarneming aanvaard")
		}
	}
	var b limited
	if _, e := b.Write(make([]byte, 512<<10+1)); e == nil {
		t.Error("onbegrensde uitvoer")
	}
	for _, p := range []Probe{{"opencode", t.TempDir()}, {"multica", "onbekend"}, {"onbekend", os.Args[0]}} {
		if _, e := p.Inspect(t.Context()); e == nil {
			t.Error("geen absoluut regulier bestand")
		}
	}
}
func TestMulticaCLI(t *testing.T) {
	if os.Getenv("LDS_TEST_MULTICA") != "1" || os.Getenv("HOME") != "/werk" {
		t.Skip("afzonderlijke containerproef zonder netwerk")
	}
	p := Probe{"multica", "/werk/programma"}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	r, e := p.Inspect(ctx)
	if e != nil || r.Version != MulticaVersion {
		t.Fatal("versie niet bevestigd")
	}
	// Wegwerpwaarden. De officiële CLI gebruikt uitsluitend de lokale simulator.
	access, workspace := artifact.Random(), artifact.ID()
	var reads atomic.Int32
	var denied atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Method != "GET" || q.URL.Query().Get("workspace_id") != workspace || q.Header.Get("Authorization") != "Bearer "+access {
			t.Error("leesopdracht of reikwijdte wijkt af")
			w.WriteHeader(403)
			return
		}
		if denied.Load() {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.URL.Path {
		case "/api/agents":
			fmt.Fprint(w, `[{"id":"lab-a","name":"Een interne testnaam"},{"id":"lab-b"}]`)
		case "/api/issues":
			if q.URL.Query().Get("limit") != "25" {
				t.Error("onbegrensd venster")
			}
			fmt.Fprint(w, `{"total":1,"issues":[{"id":"taak-a","title":"Interne proef","status":"backlog"}]}`)
		default:
			t.Error("onverwacht pad")
			w.WriteHeader(404)
			return
		}
		reads.Add(1)
	}))
	defer srv.Close()
	env := []string{"MULTICA_TOKEN=" + access, "MULTICA_WORKSPACE_ID=" + workspace, "MULTICA_SERVER_URL=" + srv.URL}
	home := t.TempDir()
	if os.Chmod(home, 0700) != nil {
		t.Fatal("profielrechten")
	}
	v, e := p.overview(ctx, r, home, env)
	if e != nil || v.Snapshot == nil || v.Snapshot.Agents != 2 || !v.Snapshot.Lab || v.Snapshot.Issues != 1 || v.Snapshot.More || reads.Load() != 2 {
		t.Fatal("ongeldige leesproef", e, reads.Load())
	}
	b, _ := json.Marshal(v)
	for _, secret := range []string{access, workspace, srv.URL, "lab-a", "Interne proef", "testnaam"} {
		if strings.Contains(string(b), secret) {
			t.Fatal("ongewenst detail in rapport")
		}
	}
	denied.Store(true)
	if _, e := p.overview(ctx, r, home, env); e == nil {
		t.Fatal("ingetrokken toegang geaccepteerd")
	}
	fmt.Println("LDS-LAB", string(b))
	t.Log("Officiële CLI met lokaal nagemaakte server. Twee agentvermeldingen, één melding en intrekking gecontroleerd.")
}
