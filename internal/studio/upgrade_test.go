package studio

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/workerkit"
)

func TestWisselBouwversie(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	runner := l.runner(false)
	old := l.ids["ci"]
	key := l.keys["ci"]
	origin := httptest.NewTLSServer(nil)
	defer origin.Close()
	kit, err := workerkit.New(origin.URL, origin.Certificate().Raw, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	l.s.WorkerKit = kit
	digest := kit.Info()["worker_sha256"]
	invite := l.do(func(m *change) (Result, error) {
		return m.Invite(InviteRequest{Role: "ci", Project: l.project, Name: "Opvolger"})
	})
	pair := contract.Pair{Role: "ci", Invitation: invite["id"].(string), Code: invite["code"].(string), Schema: contract.Schema, Version: contract.WorkerVersion}
	apply := func(m *change) (Result, error) { return m.Pair(pair) }
	l.refuse(apply)
	pair.Binary = "verkeerd"
	l.refuse(apply)
	pair.Binary = digest
	pair.Version = contract.PreviousWorker
	l.refuse(apply)
	pair.Version = contract.WorkerVersion
	token := l.do(apply)["token"].(string)
	in := UpgradeWorker{From: old, To: pair.Invitation, Digest: digest, Confirm: l.read().Runners[runner].Name}
	switchWorker := func(m *change) (Result, error) { return m.UpgradeWorker(runner, in) }
	l.refuse(switchWorker)
	l.do(func(m *change) (Result, error) { return m.RunnerAction(runner, "drain", "") })
	l.refuse(switchWorker)
	pulse := func(m *change) (Result, error) {
		return m.Pulse(token, contract.Pulse{Ready: true, Schema: contract.Schema})
	}
	l.do(pulse)
	for _, mutate := range []func(*change){
		func(m *change) { m.Nodes[in.To].Role = "maker" },
		func(m *change) { m.Nodes[in.To].Project = "" },
		func(m *change) { m.Nodes[in.To].LastSeen = m.now.Add(-time.Minute) },
		func(m *change) { m.Nodes[in.To].Expires = m.now },
		func(m *change) { m.Nodes[in.To].Binary = strings.Repeat("a", 64) },
		func(m *change) { m.Nodes[in.From].Version = contract.WorkerVersion },
		func(m *change) { m.Runners[runner].Ephemeral = true },
		func(m *change) { m.Runners[runner].Native = true },
		func(m *change) { m.Runners[runner].Job = "bezet" },
		func(m *change) { m.Stopped = true },
		func(m *change) { m.Runners["andere"] = &Runner{ID: "andere", State: "READY", Node: old} },
		func(m *change) { m.Runners["andere"] = &Runner{ID: "andere", State: "PAUSED", Node: in.To} },
		func(m *change) { m.Jobs["anders"] = &Job{Worker: old, State: "RUNNING"} },
	} {
		l.refuse(func(m *change) (Result, error) { mutate(m); return switchWorker(m) })
	}
	for _, mutate := range []func(*UpgradeWorker){
		func(v *UpgradeWorker) { v.Confirm = "onjuiste naam" },
		func(v *UpgradeWorker) { v.To = old },
		func(v *UpgradeWorker) { v.From = v.To },
		func(v *UpgradeWorker) { v.Digest = strings.Repeat("f", 64) },
	} {
		v := in
		mutate(&v)
		l.refuse(func(m *change) (Result, error) { return m.UpgradeWorker(runner, v) })
	}
	l.s.WorkerKit = nil
	l.refuse(switchWorker)
	l.s.WorkerKit = kit
	l.pulse("ci", nil)
	if l.do(switchWorker)["state"] != "VERIFYING" {
		t.Fatal("Nieuwe heartbeat niet afgewacht")
	}
	l.refuse(switchWorker)
	l.refuse(func(m *change) (Result, error) {
		return m.Pulse(key, contract.Pulse{Ready: true, Schema: contract.Schema})
	})
	l.do(pulse)
	after := l.read()
	r := after.Runners[runner]
	if r.Node != in.To || r.State != "READY" || after.Nodes[old].State != "REVOKED" || after.Keys[old] != "" {
		t.Fatal("Onvolledige intrekking of vervanging")
	}
	l.keys["ci"] = token
	l.ids["ci"] = in.To
	for _, role := range []string{"maker", "maker", "ci", "ci", "audit"} {
		l.step(role)
	}
	if l.read().Runners[runner].Used != 2 {
		t.Fatal("Geen twee bouwcontroles op de projectworker")
	}
}
