package studio

import "time"

// JobControl bindt een ingreep aan de zichtbare bron en toewijzing.
// Een vertraagde klik kan zo geen volgende poging van dezelfde taak stoppen.
type JobControl struct {
	Goal    string    `json:"goal"`
	Commit  string    `json:"commit"`
	Fence   *int64    `json:"fence"`
	Updated time.Time `json:"updated"`
	State   string    `json:"state"`
}

func (m *change) ControlJob(id string, resume bool, in JobControl) (Result, error) {
	j := m.Jobs[id]
	if j == nil {
		return nil, missing
	}
	g := m.Goals[j.Goal]
	if m.Stopped || g == nil || g.Project != j.Project ||
		!g.Deadline.After(m.now) || !(g.State == "QUEUED" || g.State == "RUNNING") {
		return nil, conflict("Deze opdracht kan nu niet worden aangepast")
	}
	if in.Fence == nil || *in.Fence != j.Fence || !in.Updated.Equal(j.Updated) ||
		in.State != j.State || in.Goal != j.Goal || in.Commit != g.SHA {
		return nil, conflict("De taak is intussen gewijzigd. Lees de huidige toewijzing en probeer opnieuw.")
	}
	if resume {
		if j.State != "PAUSED" {
			return nil, conflict("Deze taak staat niet op pauze")
		}
		if j.Attempts >= 3 || g.Used >= g.MaxRequests {
			return nil, conflict("Geen poging meer beschikbaar. Stop de opdracht en maak een nieuw plan.")
		}
		if p := m.Projects[j.Project]; p == nil || p.SHA != g.SHA {
			return nil, conflict("De bron is gewijzigd. Start opnieuw op de actuele versie.")
		}
		// De bestaande wachttijd en verbruikte pogingen blijven behouden.
		m.mark(j, "QUEUED", "Taak hervat door beheerder. De voorwaarden voor een nieuwe toewijzing blijven gelden.")
	} else {
		if j.State != "QUEUED" && !j.Live() {
			return nil, conflict("Alleen een wachtende of actieve taak kan worden gepauzeerd")
		}
		m.releaseLease(j)
		delete(m.OperationKeys, j.ID)
		j.ToolUntil = time.Time{}
		m.mark(j, "PAUSED", "Gepauzeerd door beheerder. De uitvoertermijn loopt door en opvolgers wachten op deze taak.")
	}
	return Result{"id": j.ID, "state": j.State}, nil
}
