package studio

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/forge"
	"studio.local/lds/internal/worker"
)

type lab struct {
	t       *testing.T
	s       *Service
	now     time.Time
	keys    map[string]string
	ids     map[string]string
	project string
	goal    string
	ctx     context.Context
}

func startLab(t *testing.T, useForge bool) *lab {
	t.Helper()
	if os.Getenv("LDS_LAB") != "1" || !strings.HasPrefix(os.Getenv("LDS_FORGE_URL"), "http://localhost:") {
		t.Skip("start via lab.py")
	}
	dsn, e := ReadFile(os.Getenv("LDS_DB_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	var f *forge.Client
	if useForge {
		f, e = forge.New(os.Getenv("LDS_FORGE_URL"), "werkplaats", os.Getenv("LDS_FORGE_TOKEN_FILE"))
		if e != nil {
			t.Fatal(e)
		}
	}
	if !strings.HasPrefix(dsn, "postgres://studio:") || !strings.Contains(dsn, "@localhost:") {
		t.Fatal("geen lokaal lab")
	}
	conn, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	schema := "proef_" + artifact.ID()
	if _, e = conn.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	conn.Close(ctx)
	s, e := Open(ctx, dsn+"&search_path="+schema, t.TempDir(), f, true)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.DB.Close)
	l := &lab{t: t, s: s, now: time.Now().UTC(), keys: map[string]string{}, ids: map[string]string{}, ctx: ctx}
	s.Now = func() time.Time { return l.now }
	return l
}
func (l *lab) do(fn func(*change) (Result, error)) Result {
	l.t.Helper()
	r, e := l.s.change(l.ctx, "beheer", once{}, fn)
	if e != nil {
		l.t.Fatal(e)
	}
	return r
}
func (l *lab) refuse(fn func(*change) (Result, error)) {
	l.t.Helper()
	if _, e := l.s.change(l.ctx, "beheer", once{}, fn); e == nil {
		l.t.Fatal("onjuiste bevoegdheid aanvaard")
	}
}
func (l *lab) read() *State {
	l.t.Helper()
	s, _, e := l.s.read(l.ctx)
	if e != nil {
		l.t.Fatal(e)
	}
	return s
}
func (l *lab) pair(role string) {
	r := l.do(func(m *change) (Result, error) { return m.Invite(InviteRequest{Name: "Lab " + role, Role: role}) })
	req := contract.Pair{Code: r["code"].(string), Role: role, Schema: contract.Schema, Version: contract.Version}
	msg := l.do(func(m *change) (Result, error) { return m.Pair(req) })
	l.refuse(func(m *change) (Result, error) { return m.Pair(req) })
	l.keys[role] = msg["token"].(string)
	l.ids[role] = msg["id"].(string)
	l.pulse(role, nil)
}
func (l *lab) pulse(role string, lease *contract.Lease) {
	l.t.Helper()
	l.do(func(m *change) (Result, error) {
		return m.Pulse(l.keys[role], contract.Pulse{Ready: true, Schema: contract.Schema, Running: lease})
	})
}
func (l *lab) runner(ephemeral bool) string {
	r := l.do(func(m *change) (Result, error) {
		return m.Provision(RunnerRequest{Name: "Linux " + artifact.ID()[:5], Project: l.project, Node: l.ids["ci"], Profile: "linux-docker-amd64", CPU: 2, Memory: 2048, Ephemeral: ephemeral, Confirm: true})
	})
	l.pulse("ci", nil)
	return r["id"].(string)
}
func (l *lab) setup() {
	r := l.do(func(m *change) (Result, error) {
		return m.Import(ImportRequest{Name: "Proef", Target: "web", Confirm: true})
	})
	l.project = r["id"].(string)
	l.pump()
	for _, role := range []string{"ci", "maker", "audit"} {
		l.pair(role)
	}
	fun := func(m *change) (Result, error) {
		return m.Goal(GoalRequest{Project: l.project, Prompt: "/doel Een takenlijst", Recipe: "taken"})
	}
	op := once{Key: artifact.ID(), InputHash: "proef"}
	r, e := l.s.change(l.ctx, "beheer", op, fun)
	if e != nil {
		l.t.Fatal(e)
	}
	l.goal = r["id"].(string)
	r, e = l.s.change(l.ctx, "beheer", op, fun)
	if e != nil || r["id"] != l.goal {
		l.t.Fatal("idempotentie", e)
	}
	op.InputHash = "anders"
	if _, e = l.s.change(l.ctx, "beheer", op, fun); e == nil {
		l.t.Fatal("andere invoer met dezelfde sleutel")
	}
}
func (l *lab) pump() {
	if l.s.Forge == nil {
		return
	}
	done, e := l.s.Pump(l.ctx)
	if e != nil || !done {
		l.t.Fatal("geen externe actie", e)
	}
	if l.read().Projects[l.project].Git != "SYNCED" {
		l.t.Fatal("referentie niet bevestigd")
	}
}
func (l *lab) claim(role string) contract.Claim {
	l.t.Helper()
	r := l.do(func(m *change) (Result, error) { return m.Claim(l.keys[role]) })
	c, ok := r["claim"].(contract.Claim)
	if !ok {
		l.t.Fatal("geen toewijzing voor "+role, l.read().Goals[l.goal].State)
	}
	l.pulse(role, &c.Lease)
	return c
}
func (l *lab) finish(role string, c contract.Claim) {
	l.t.Helper()
	result := worker.Run(c)
	if result.Fault != "" {
		l.t.Fatal(result.Summary)
	}
	fn := func(m *change) (Result, error) { return m.Finish(l.keys[role], result) }
	l.do(fn)
	l.refuse(fn)
	if c.Kind == "implementatie" {
		l.pump()
	}
}
func (l *lab) step(role string) { l.t.Helper(); l.finish(role, l.claim(role)) }
func (l *lab) throughReview() {
	l.setup()
	l.runner(false)
	for _, role := range []string{"maker", "maker", "ci", "ci", "audit"} {
		l.step(role)
	}
}
func TestVolledigeKeten(t *testing.T) {
	l := startLab(t, true)
	l.throughReview()
	s := l.read()
	g := s.Goals[l.goal]
	ap := s.Approvals[g.Approval]
	if ap == nil || g.State != "WAITING_APPROVAL" || g.SHA == g.Base || g.Digest == "" {
		t.Fatal("bewijs ontbreekt", g.State)
	}
	publish := func(m *change) (Result, error) { return m.Publish(PublishRequest{Approval: ap.ID, Hash: ap.Hash}) }
	l.refuse(publish)
	l.refuse(func(m *change) (Result, error) {
		return m.Decision(ap.ID, Decision{Approve: true, Hash: artifact.ID(), Reason: "onjuiste invoer"})
	})
	decision := func(m *change) (Result, error) {
		return m.Decision(ap.ID, Decision{Approve: true, Hash: ap.Hash, Reason: "Lokale controle"})
	}
	l.do(decision)
	l.refuse(decision)
	l.refuse(func(m *change) (Result, error) { m.Goals[g.ID].Digest = artifact.ID(); return publish(m) })
	r := l.do(publish)
	l.refuse(publish)
	l.pump()
	ext := l.read().Releases[r["id"].(string)]
	if ext.ForgeStatus != "SYNCED" || ext.ForgeID < 1 {
		t.Fatal("uitgifte ontbreekt in Forgejo", ext.ForgeStatus)
	}
	if len(l.read().Releases) != 1 || r["digest"] != g.Digest {
		t.Fatal("onjuiste uitgave")
	}
	if _, err := l.s.DB.Exec(l.ctx, "UPDATE objects SET kind='wijziging' WHERE id=$1", g.Artifact); err == nil {
		t.Fatal("bewijs beschrijfbaar")
	}
	if _, err := l.s.DB.Exec(l.ctx, "DELETE FROM events"); err == nil {
		t.Fatal("audit wisbaar")
	}
	if e := l.s.Migrate(l.ctx); e != nil {
		t.Fatal(e)
	}
	view := s.View(Actor{Role: "viewer", Project: "ander"})
	if len(view.Projects)+len(view.Goals)+len(view.Jobs)+len(view.Approvals)+len(view.Nodes) > 0 {
		t.Fatal("projectgrens")
	}
	events, e := l.s.Events(l.ctx, Actor{Role: "owner"}, 0, l.project, false)
	if e != nil || len(events) < 12 {
		t.Fatal("gebeurtenissen", e)
	}
	replay, e := l.s.Events(l.ctx, Actor{Role: "owner"}, events[5].Sequence, l.project, false)
	if e != nil || replay[0].ID != events[6].ID {
		t.Fatal("cursor", e)
	}
	b, _ := json.Marshal(events)
	for _, v := range l.keys {
		if strings.Contains(string(b), v) {
			t.Fatal("geheim in log")
		}
	}
}
func TestToewijzingEnCrash(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	runner := l.runner(true)
	l.step("maker")
	l.step("maker")
	ch := make(chan contract.Claim, 5)
	wg := sync.WaitGroup{}
	for range 5 {
		wg.Go(func() {
			r, e := l.s.change(l.ctx, "test", once{}, func(m *change) (Result, error) { return m.Claim(l.keys["ci"]) })
			if e != nil {
				t.Error(e)
			}
			if c, ok := r["claim"].(contract.Claim); ok {
				ch <- c
			}
		})
	}
	wg.Wait()
	close(ch)
	if len(ch) != 1 {
		t.Fatalf("%d gelijktijdige claims", len(ch))
	}
	c := <-ch
	l.pulse("ci", &c.Lease)
	l.now = l.now.Add(leaseTTL + time.Second)
	l.do(func(m *change) (Result, error) { m.reconcile(); return nil, nil })
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["ci"], worker.Run(c)) })
	if r := l.read().Runners[runner]; r.State != "REVOKED" || r.Used != 1 {
		t.Fatal("eenmalige runner hergebruikt")
	}
	l.runner(false)
	next := l.claim("ci")
	if next.Job != c.Job || next.Fence <= c.Fence || next.SHA != c.SHA {
		t.Fatal("onjuist checkpoint")
	}
	l.finish("ci", next)
	l.step("ci")
	l.step("audit")
	ap := l.read().Approvals[l.read().Goals[l.goal].Approval]
	l.now = l.now.Add(31 * time.Minute)
	l.refuse(func(m *change) (Result, error) {
		return m.Decision(ap.ID, Decision{Approve: true, Hash: ap.Hash, Reason: "te laat"})
	})
}
func TestBudgetLimietEnNoodstop(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	l.refuse(func(m *change) (Result, error) {
		return m.Goal(GoalRequest{Project: l.project, Prompt: "niet toegestaan", Budget: 1})
	})
	l.refuse(func(m *change) (Result, error) {
		return m.Goal(GoalRequest{Project: l.project, Prompt: "niet toegestaan", Provider: "betaald"})
	})
	c := l.claim("maker")
	l.do(func(m *change) (Result, error) {
		return m.Finish(l.keys["maker"], contract.Result{Lease: c.Lease, Fault: "RATE_LIMITED", RetryAfter: 21})
	})
	if l.read().Goals[l.goal].State != "WAITING_QUOTA" {
		t.Fatal("geen quotapauze")
	}
	if l.do(func(m *change) (Result, error) { return m.Claim(l.keys["maker"]) })["claim"] != nil {
		t.Fatal("te vroeg hervat")
	}
	l.now = l.now.Add(22 * time.Second)
	again := l.claim("maker")
	l.do(func(m *change) (Result, error) { return m.Emergency(true) })
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["maker"], worker.Run(again)) })
	l.do(func(m *change) (Result, error) { return m.Emergency(false) })
	l.refuse(func(m *change) (Result, error) { return m.Claim(l.keys["ci"]) })
	s := l.read()
	if len(s.Grants)+len(s.Keys) != 0 || s.Goals[l.goal].State != "CANCELED" {
		t.Fatal("noodstop onvolledig")
	}
}
func TestDelegatielimiet(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	c := l.claim("maker")
	for i := range 3 {
		role := "audit"
		if i == 0 {
			role = "maker"
		}
		d := Delegate{Lease: c.Lease, Commit: c.SHA, Task: "Bekijk " + string(rune('A'+i)), Provider: "lokaal"}
		l.do(func(m *change) (Result, error) { return m.Delegate(l.keys[role], d) })
		l.refuse(func(m *change) (Result, error) { return m.Delegate(l.keys[role], d) })
		c = l.claim("audit")
	}
	l.refuse(func(m *change) (Result, error) {
		return m.Delegate(l.keys["audit"], Delegate{Lease: c.Lease, Commit: c.SHA, Task: "Te diep", Provider: "lokaal"})
	})
	l.finish("audit", c)
	l.step("audit")
	l.step("audit")
	l.step("maker")
}
func TestCapaciteit(t *testing.T) {
	s := fresh()
	now := time.Now()
	meter := func(cpu, seconds int, want string) {
		t.Helper()
		if e := s.PressureUpdate(contract.Capacity{CPU: cpu, FreeMB: 8192, AvailableMB: 8192, Health: "ok"}, now.Add(time.Second*time.Duration(seconds))); e != nil || s.Pressure.Mode != want {
			t.Fatal(s.Pressure, e)
		}
	}
	meter(80, 0, "NORMAL")
	meter(80, 119, "NORMAL")
	meter(80, 120, "DRAIN")
	meter(91, 124, "STOP")
	meter(40, 127, "STOP")
	meter(40, 187, "NORMAL")
}

func TestInvoerVanAndereMakerGeweigerd(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	l.step("maker")
	taak := l.claim("maker")
	veranderd := worker.Run(taak)
	veranderd.Files["index.html"] += "<p>Onverwachte wijziging</p>"
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["maker"], veranderd) })
	if l.read().Projects[l.project].SHA != taak.SHA {
		t.Fatal("ongeautoriseerde wijziging bewaard")
	}
	l.finish("maker", taak)
}

func TestBesluitVerloopt(t *testing.T) {
	l := startLab(t, false)
	l.throughReview()
	s := l.read()
	ap := s.Approvals[s.Goals[l.goal].Approval]
	l.do(func(m *change) (Result, error) {
		return m.Decision(ap.ID, Decision{Approve: true, Hash: ap.Hash, Reason: "Lokale proef"})
	})
	l.now = ap.Expires
	l.refuse(func(m *change) (Result, error) { return m.Publish(PublishRequest{Approval: ap.ID, Hash: ap.Hash}) })
	l.do(func(m *change) (Result, error) { m.reconcile(); return nil, nil })
	s = l.read()
	if s.Approvals[ap.ID].Status != "EXPIRED" || s.Goals[l.goal].State != "BLOCKED" || len(s.Nonces) != 0 || len(s.Releases) != 0 {
		t.Fatal("toestemming overleeft vervaltijd")
	}
}

func TestGeenOnbevoegdeRegistratie(t *testing.T) {
	l := startLab(t, true)
	l.setup()
	for _, role := range []string{"maker", "audit", "ci"} {
		l.refuse(func(m *change) (Result, error) { return m.PullProbe(l.keys[role]) })
	}
	l.refuse(func(m *change) (Result, error) {
		return m.Provision(RunnerRequest{Name: "Onbevoegde proef", Node: l.ids["ci"], Project: l.project, Profile: "linux-docker-amd64", CPU: 1, Memory: 768, Native: true, Confirm: true})
	})
	invite := l.do(func(m *change) (Result, error) {
		return m.Invite(InviteRequest{Role: "ci", Project: l.project, Name: "Eén toets"})
	})
	pair := contract.Pair{Code: invite["code"].(string), Role: "ci", Schema: contract.Schema, Version: contract.Version, Native: "onbekend"}
	l.refuse(func(m *change) (Result, error) { return m.Pair(pair) })
	pair.Native = contract.RunnerVersion
	res := l.do(func(m *change) (Result, error) { return m.Pair(pair) })
	secret := res["token"].(string)
	l.do(func(m *change) (Result, error) {
		return m.Pulse(secret, contract.Pulse{Ready: true, Schema: contract.Schema})
	})
	fn := func(m *change) (Result, error) {
		return m.Provision(RunnerRequest{Name: "Eén toets", Node: res["id"].(string), Project: l.project, Profile: "linux-docker-amd64", CPU: 1, Memory: 768, Native: true, Confirm: true})
	}
	result := l.do(fn)
	l.refuse(fn)
	id := result["id"].(string)
	l.refuse(func(m *change) (Result, error) { return m.RunnerAction(id, "resume", "") })
	first := l.do(func(m *change) (Result, error) { return m.PullProbe(secret) })
	reg := first["probe"].(contract.Probe)
	if reg.Token == "" || reg.ID != id {
		t.Fatal("registratie ontbreekt")
	}
	second := l.do(func(m *change) (Result, error) { return m.PullProbe(secret) })
	if second["probe"] != nil {
		t.Fatal("registratiegeheim herhaald")
	}
	s := l.read()
	if strings.Contains(string(artifact.JSON(s)), reg.Token) || strings.Contains(string(artifact.JSON(s)), secret) {
		t.Fatal("geheim bewaard")
	}
	l.do(func(m *change) (Result, error) { return m.Emergency(true) })
	l.refuse(func(m *change) (Result, error) { return m.PullProbe(secret) })
	l.do(func(m *change) (Result, error) { m.reconcile(); return nil, nil })
	r := l.read().Runners[id]
	if r.State != "REVOKED" || !r.Cleaned {
		t.Fatal("registratie van ingetrokken worker bleef bestaan")
	}
}

func TestOpdrachtcommando(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	g := l.read().Goals[l.goal]
	if g.Prompt != "Een takenlijst" || len(g.Requirements) != 1 || g.Requirements[0] != g.Prompt {
		t.Fatal("De standaard eis moet de opdrachttekst gebruiken")
	}
	for _, rejected := range []string{"/goal", "   /doel  ", "/goal\n\t", "\n/doel\u00a0", "/goal " + strings.Repeat("x", 1800)} {
		l.refuse(func(m *change) (Result, error) { return m.Goal(GoalRequest{Project: l.project, Prompt: rejected}) })
	}
	for raw, expected := range map[string]string{
		"/goal \n  Een teller  ":       "Een teller",
		"/doel\u00a0Een teller":        "Een teller",
		"/doelgroep":                   "/doelgroep",
		"/goal/pagina":                 "/goal/pagina",
		"Lees /doel in de uitleg":      "Lees /doel in de uitleg",
		"/doel /goal is een voorbeeld": "/goal is een voorbeeld",
	} {
		result := l.do(func(m *change) (Result, error) {
			return m.Goal(GoalRequest{Project: l.project, Prompt: raw, Requirements: []string{"/doel blijft hier letterlijk"}})
		})
		got := l.read().Goals[result["id"].(string)]
		if got.Prompt != expected || got.Requirements[0] != "/doel blijft hier letterlijk" || expected == "Een teller" && got.Recipe != "teller" {
			t.Fatalf("Onverwachte tekst voor %q", raw)
		}
	}
}
