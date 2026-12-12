package studio

import (
	"testing"
	"time"

	"studio.local/lds/internal/capacity"
)

func TestToewijzingenBijOntbrekendeMeting(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	a := l.claim("maker")
	l.s.Guard = capacity.New(l.s.Data, "")
	if l.s.pressure(l.read().Pressure, l.now).Mode != capacity.Stop {
		t.Fatal("Waarschuwing ontbreekt")
	}
	// Een reeds gestarte taak mag worden afgerond, zonder een nieuwe te starten.
	l.finish("maker", a)
	if got := l.parallel([]string{l.keys["maker"], l.keys["ci"], l.keys["audit"]}); len(got) != 0 {
		t.Fatal("Taak zonder capaciteit")
	}
	l.s.Guard = nil
	l.now = l.now.Add(time.Second)
	l.step("maker")
	l.do(func(m *change) (Result, error) {
		m.Pressure.Mode = capacity.Slow
		if m.dispatch("ci", false) || m.dispatch("maker", true) || !m.dispatch("audit", false) {
			t.Fatal("Verkeerde selectie bij drukte")
		}
		return Result{}, nil
	})
}
