package studio

import (
	"testing"
	"time"

	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
)

func zicht(s *State, id string) JobControl {
	j := s.Jobs[id]
	return JobControl{Goal: j.Goal, Commit: s.Goals[j.Goal].SHA, Fence: &j.Fence, State: j.State, Updated: j.Updated}
}

func TestTaakpauzeEnNieuweToewijzing(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	runner := l.runner(false)
	l.step("maker")
	l.step("maker")
	oud := l.claim("ci")
	id := oud.Job
	ingreep := zicht(l.read(), id)
	fout := ingreep
	fout.Commit = "onbekend"
	l.refuse(func(m *change) (Result, error) { return m.ControlJob(id, false, fout) })
	pauze := func(m *change) (Result, error) { return m.ControlJob(id, false, ingreep) }
	l.do(pauze)
	l.refuse(pauze)
	s := l.read()
	if s.Jobs[id].State != "PAUSED" || s.Grants[id] != "" || s.OperationKeys[id] != "" || !s.Jobs[id].ToolUntil.IsZero() || s.Runners[runner].State != "READY" {
		t.Fatal("taakruimte of recht niet vrijgegeven")
	}
	l.refuse(func(m *change) (Result, error) {
		return m.Pulse(l.keys["ci"], contract.Pulse{Ready: true, Schema: contract.Schema, Running: &oud.Lease})
	})
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["ci"], worker.Run(oud)) })
	if l.do(func(m *change) (Result, error) { return m.Claim(l.keys["ci"]) })["claim"] != nil {
		t.Fatal("opvolger te vroeg gestart")
	}
	verder := zicht(s, id)
	l.do(func(m *change) (Result, error) { return m.ControlJob(id, true, verder) })
	nieuw := l.claim("ci")
	if nieuw.Job != oud.Job || nieuw.Fence <= oud.Fence || nieuw.Grant == oud.Grant {
		t.Fatal("oude taakbevoegdheid hergebruikt")
	}
	l.refuse(pauze)
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["ci"], worker.Run(oud)) })
	l.finish("ci", nieuw)
	l.step("ci")
	l.step("audit")
	s = l.read()
	if s.Goals[l.goal].Used != 6 || s.Goals[l.goal].State != "WAITING_APPROVAL" || s.Jobs[id].Attempts != 2 {
		t.Fatal("verbruik of eindtoestand wijkt af")
	}
}
func TestTaakpauzeVerlengtNiets(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	c := l.claim("maker")
	l.do(func(m *change) (Result, error) {
		return m.Finish(l.keys["maker"], contract.Result{Lease: c.Lease, Fault: "RATE_LIMITED", RetryAfter: 10})
	})
	quotum := zicht(l.read(), c.Job)
	l.refuse(func(m *change) (Result, error) { return m.ControlJob(c.Job, false, quotum) })
	l.refuse(func(m *change) (Result, error) { return m.ControlJob(c.Job, true, quotum) })
	l.now = l.now.Add(11 * time.Second)
	l.do(func(m *change) (Result, error) { m.reconcile(); return nil, nil })
	wacht := zicht(l.read(), c.Job)
	l.do(func(m *change) (Result, error) { return m.ControlJob(c.Job, false, wacht) })
	verder := zicht(l.read(), c.Job)
	l.now = l.read().Goals[l.goal].Deadline
	l.refuse(func(m *change) (Result, error) { return m.ControlJob(c.Job, true, verder) })
	l.do(func(m *change) (Result, error) { m.reconcile(); return nil, nil })
	s := l.read()
	if s.Goals[l.goal].State != "BLOCKED" || !s.Jobs[c.Job].Terminal() || s.Goals[l.goal].Used != 1 {
		t.Fatal("deadline gepasseerd of verbruik veranderd")
	}
}
func TestTaakpauzeWachtOpBron(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	s := l.read()
	id := s.Goals[l.goal].Plan[2]
	wacht := zicht(s, id)
	l.do(func(m *change) (Result, error) { return m.ControlJob(id, false, wacht) })
	voor := zicht(l.read(), id)
	l.step("maker")
	l.step("maker")
	l.refuse(func(m *change) (Result, error) { return m.ControlJob(id, true, voor) })
	na := zicht(l.read(), id)
	if na.Commit == voor.Commit {
		t.Fatal("verwacht gewijzigde bron")
	}
	l.do(func(m *change) (Result, error) { return m.ControlJob(id, true, na) })
	l.runner(false)
	l.step("ci")
}
