package studio

import (
	"studio.local/lds/internal/runtimecheck"
)

// Een geïmporteerd rapport is een momentopname van de eigenaar. Zelfs een
// vervalst positief rapport kan de planning of een kostenlimiet niet wijzigen.
func (m *change) rememberCheck(r runtimecheck.Report) (Result, error) {
	if e := r.Validate(m.now); e != nil {
		return nil, invalid(e.Error())
	}
	if old, ok := m.RuntimeChecks[r.Provider]; ok && !r.Observed.After(old.Report.Observed) {
		return nil, conflict("Deze meting is al opgeslagen of er is een nieuwere")
	}
	m.RuntimeChecks[r.Provider] = runtimecheck.Record{Report: r, Received: m.now}
	m.emit("", r.Provider, "runtime.observed", "Diagnose opgeslagen voor "+r.Provider+" "+r.Version+". Uitvoering blijft geblokkeerd.")
	return Result{"provider": r.Provider, "state": "POLICY_BLOCKED"}, nil
}
func (m *change) removeCheck(id, confirm, digest string) (Result, error) {
	selected, ok := m.RuntimeChecks[id]
	if !ok {
		return nil, missing
	}
	if id != confirm || !same(digest, selected.Report.Digest) {
		return nil, denied
	}
	delete(m.RuntimeChecks, id)
	m.emit("", id, "runtime.removed", "Lokale diagnose verwijderd voor "+id)
	return Result{"provider": id}, nil
}
