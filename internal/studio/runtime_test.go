package studio

import (
	"bytes"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/runtimecheck"
)

func TestDiagnoseGeeftGeenTaakrecht(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	r := runtimecheck.Report{Schema: runtimecheck.Schema, Provider: "opencode", Observed: l.now, Version: "1.2.3", Platform: "linux/amd64", Digest: artifact.Hash(nil), Hints: []string{"json", "image"}}
	store := func(m *change) (Result, error) { return m.rememberCheck(r) }
	if l.do(store)["state"] != "POLICY_BLOCKED" {
		t.Fatal("diagnose wijzigt beleid")
	}
	l.refuse(store)
	l.refuse(func(m *change) (Result, error) {
		return m.Goal(GoalRequest{Project: l.project, Provider: r.Provider, Prompt: "Geen bevoegdheid"})
	})
	if bytes.Contains(artifact.JSON(l.read().View(Actor{Project: l.project, Role: "reader"})), []byte(r.Digest)) {
		t.Fatal("rapport buiten het beheer zichtbaar")
	}
	r.Observed = l.now.Add(time.Second)
	r.Digest = artifact.Hash([]byte("tweede"))
	l.do(store)
	l.refuse(func(m *change) (Result, error) { return m.removeCheck(r.Provider, r.Provider, artifact.Hash(nil)) })
	l.refuse(func(m *change) (Result, error) { return m.removeCheck(r.Provider, "ander", r.Digest) })
	l.do(func(m *change) (Result, error) { return m.removeCheck(r.Provider, r.Provider, r.Digest) })
	if len(l.read().RuntimeChecks) != 0 {
		t.Fatal("verwijderde diagnose bewaard")
	}
}
