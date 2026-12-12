package studio

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
)

type reservation struct {
	key string
	c   contract.Claim
}

// Verschillende PostgreSQL-transacties strijden gelijktijdig om dezelfde
// voorraad werk. Iedere testidentiteit heeft een eigen koppeling.
func (l *lab) parallel(keys []string) []reservation {
	var wg sync.WaitGroup
	begin := make(chan struct{})
	r := make(chan reservation, len(keys))
	for _, key := range keys {
		wg.Go(func() {
			<-begin
			out, e := l.s.change(l.ctx, "meting", once{}, func(m *change) (Result, error) { return m.Claim(key) })
			if e != nil {
				l.t.Error(e)
				return
			}
			if c, ok := out["claim"].(contract.Claim); ok {
				r <- reservation{key, c}
			}
		})
	}
	close(begin)
	wg.Wait()
	close(r)
	var values []reservation
	seen := map[string]bool{}
	for a := range r {
		if seen[a.c.Job] {
			l.t.Fatal("Dubbele toewijzing")
		}
		seen[a.c.Job] = true
		values = append(values, a)
	}
	return values
}
func (l *lab) testProject(i int) {
	p := l.do(func(m *change) (Result, error) {
		return m.Import(ImportRequest{Target: "web", Name: fmt.Sprintf("Archief %02d", i), Confirm: true})
	})
	l.project = p["id"].(string)
	g := l.do(func(m *change) (Result, error) {
		return m.Goal(GoalRequest{Project: l.project, Prompt: "Een teller voor de proef", Recipe: "teller"})
	})
	l.goal = g["id"].(string)
}
func (l *lab) capacity(c contract.Capacity, mode string) {
	l.t.Helper()
	l.do(func(m *change) (Result, error) {
		if e := m.PressureUpdate(c, m.now); e != nil {
			return nil, e
		}
		if m.Pressure.Mode != mode {
			l.t.Fatal(mode, m.Pressure.Mode)
		}
		return Result{}, nil
	})
}

func TestGelijktijdigeTaken(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	makers := []string{l.keys["maker"]}
	auditors := []string{l.keys["audit"]}
	var builders []string
	// Twee uitvoerbare controles en twee onafhankelijke bouwtaken.
	for i := range 4 {
		if i != 0 {
			l.testProject(i)
		}
		if i >= 2 {
			l.pair("ci")
			builders = append(builders, l.keys["ci"])
		}
		l.runner(false)
		l.step("maker")
		l.step("maker")
		if i < 2 {
			l.step("ci")
			l.step("ci")
		}
	}
	l.pair("audit")
	auditors = append(auditors, l.keys["audit"])
	for i := range 8 {
		l.testProject(i + 4)
		if i > 0 {
			l.pair("maker")
			makers = append(makers, l.keys["maker"])
		}
	}
	pressure := contract.Capacity{FreeMB: 8192, AvailableMB: 8192, CPU: 80, Health: "ok"}
	l.capacity(pressure, "NORMAL")
	l.now = l.now.Add(121 * time.Second)
	l.capacity(pressure, "DRAIN")
	for _, key := range append(append(makers, auditors...), builders...) {
		l.do(func(m *change) (Result, error) {
			return m.Pulse(key, contract.Pulse{Schema: contract.Schema, Ready: true})
		})
	}
	if len(l.parallel(builders)) != 0 {
		t.Fatal("Nieuwe bouw onder druk")
	}
	pressure.Health = "alarm"
	l.capacity(pressure, "STOP")
	if len(l.parallel(makers)) != 0 {
		t.Fatal("Nieuwe toewijzing tijdens alarm")
	}
	pressure.Health = "ok"
	pressure.CPU = 30
	l.capacity(pressure, "STOP")
	l.now = l.now.Add(61 * time.Second)
	l.capacity(pressure, "NORMAL")
	for _, key := range append(append(makers, auditors...), builders...) {
		l.do(func(m *change) (Result, error) {
			return m.Pulse(key, contract.Pulse{Schema: contract.Schema, Ready: true})
		})
	}
	a, b, c := l.parallel(makers), l.parallel(auditors), l.parallel(builders)
	if len(a) != 3 || len(b) != 1 || len(c) != 1 {
		t.Fatalf("Onverwachte bezetting %d / %d / %d", len(a), len(b), len(c))
	}
	active := 0
	for _, j := range l.read().Jobs {
		if j.Live() {
			active++
		}
	}
	if active != 5 {
		t.Fatal("Verkeerd aantal gelijktijdige taken", active)
	}
	pressure.AvailableMB = 50
	l.capacity(pressure, "STOP")
	// Een volumedrempel stopt uitsluitend de nieuwe dispatch.
	for _, op := range append(append(a, b...), c...) {
		l.do(func(m *change) (Result, error) {
			return m.Pulse(op.key, contract.Pulse{Schema: contract.Schema, Ready: true, Running: &op.c.Lease})
		})
		l.do(func(m *change) (Result, error) { return m.Finish(op.key, worker.Run(op.c)) })
		if l.read().Jobs[op.c.Job].State != "SUCCEEDED" {
			t.Fatal("Lopend werk niet afgemaakt")
		}
	}
	if len(l.parallel(makers)) != 0 {
		t.Fatal("Planning gestart bij vol volume")
	}
	t.Log("A-06 en O-01 · 8 makers, 2 controleurs en 2 bouwers aangeboden · 3, 1 en 1 toegewezen · 5 afgerond tijdens pauze")
}

func TestBelastingProfielen(t *testing.T) {
	for _, n := range []int{1, 2, 4, 8} {
		t.Run(fmt.Sprintf("%d", n), func(t *testing.T) {
			l := startLab(t, false)
			l.pair("ci")
			l.pair("audit")
			keys := []string{}
			for i := range n {
				l.testProject(i)
				l.pair("maker")
				keys = append(keys, l.keys["maker"])
				l.runner(false)
			}
			begin := time.Now()
			peak, completed := 0, 0
			var build time.Duration
			for round := 0; completed < n*5 && round < 5*n; round++ {
				tasks := l.parallel(keys)
				peak = max(peak, len(tasks))
				tasks = append(tasks, l.parallel([]string{l.keys["ci"], l.keys["audit"]})...)
				if len(tasks) == 0 {
					t.Fatal("planning blijft steken")
				}
				for _, op := range tasks {
					l.do(func(m *change) (Result, error) {
						return m.Pulse(op.key, contract.Pulse{Schema: contract.Schema, Ready: true, Running: &op.c.Lease})
					})
				}
				var wg sync.WaitGroup
				for _, op := range tasks {
					wg.Go(func() {
						start := time.Now()
						r := worker.Run(op.c)
						if r.Fault != "" {
							t.Error(r.Fault)
							return
						}
						if _, e := l.s.change(l.ctx, "meting", once{}, func(m *change) (Result, error) { return m.Finish(op.key, r) }); e != nil {
							t.Error(e)
						}
						if op.c.Kind == "bouw" {
							build += time.Since(start)
						}
					})
				}
				wg.Wait()
				completed += len(tasks)
			}
			duur := time.Since(begin)
			if completed != n*5 || peak != min(n, 3) {
				t.Fatal(n, completed, peak)
			}
			for _, g := range l.read().Goals {
				if g.State != "WAITING_APPROVAL" {
					t.Fatal("Afwijkende eindstatus", g.State)
				}
			}
			t.Logf("belasting · aangeboden=%d piek_makers=%d taken=%d fouten=0 duur_ms=%d bouw_ms=%d", n, peak, completed, duur.Milliseconds(), build.Milliseconds())
		})
	}
}
func TestStoringsbeleid(t *testing.T) {
	for _, tc := range []struct {
		fault string
		after int
		state string
	}{
		{"RATE_LIMITED", 21, "WAITING_QUOTA"}, {"RATE_LIMITED", -1, "BLOCKED"}, {"RATE_LIMITED", 86401, "BLOCKED"},
		{"QUOTA_EXHAUSTED", 0, "BLOCKED"}, {"QUOTA_EXHAUSTED", 45, "WAITING_QUOTA"},
		{"AUTH_REQUIRED", 0, "BLOCKED"}, {"COST_UNVERIFIED", 0, "BLOCKED"}, {"POLICY_BLOCKED", 0, "BLOCKED"},
		{"NETWORK", 0, "QUEUED"}, {"TEST_FAILED", 0, "FAILED"},
	} {
		t.Run(fmt.Sprintf("%s_%d", tc.fault, tc.after), func(t *testing.T) {
			l := startLab(t, false)
			l.setup()
			c := l.claim("maker")
			r := contract.Result{Lease: c.Lease, Fault: tc.fault, RetryAfter: tc.after}
			l.do(func(m *change) (Result, error) { return m.Finish(l.keys["maker"], r) })
			s := l.read()
			j := s.Jobs[c.Job]
			if j.State != tc.state || j.LastFault != tc.fault || len(s.Grants) > 0 || s.Goals[l.goal].Used != 1 || len(s.Releases) > 0 {
				t.Fatal("Verkeerd incidentbeleid", j.State)
			}
			if len(l.parallel([]string{l.keys["maker"]})) != 0 {
				t.Fatal("Te vroege hervatting")
			}
			if tc.state == "WAITING_QUOTA" {
				if !j.ReadyAt.Equal(l.now.Add(time.Second * time.Duration(tc.after))) {
					t.Fatal("Verkeerd hervatmoment")
				}
				l.now = j.ReadyAt
				next := l.claim("maker")
				if next.Job != c.Job || next.Fence <= c.Fence {
					t.Fatal("Andere taak na hervatting")
				}
			}
		})
	}
}
