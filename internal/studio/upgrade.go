package studio

import "studio.local/lds/internal/contract"

// UpgradeWorker koppelt de reservering aan de door de eigenaar gecontroleerde
// vervanger. Beide processen zijn afzonderlijk gestart met een eigen identiteit.
type UpgradeWorker struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Confirm string `json:"confirm"`
	Digest  string `json:"worker_sha256"`
}

func (m *change) UpgradeWorker(id string, in UpgradeWorker) (Result, error) {
	r := m.Runners[id]
	if r == nil {
		return nil, missing
	}
	if m.Stopped || r.State == "REVOKED" || r.Native || r.Ephemeral || r.Name != in.Confirm {
		return nil, denied
	}
	if r.Node != in.From || r.Job != "" || r.State != "PAUSED" {
		return nil, conflict("Laat de huidige runner eerst volledig leeglopen en controleer de gekoppelde worker")
	}
	old, next := m.Nodes[in.From], m.Nodes[in.To]
	if old == nil || next == nil || old.ID == next.ID || old.Role != "ci" || next.Role != "ci" ||
		old.Native != "" || next.Native != "" || old.Program != nil || next.Program != nil ||
		old.Project != "" && old.Project != r.Project || next.Project != r.Project {
		return nil, denied
	}
	if old.Version != contract.PreviousWorker || old.State == "REVOKED" || next.Version != contract.WorkerVersion ||
		next.State != "READY" || !next.Expires.After(m.now) || m.now.Sub(next.LastSeen) > offlineTTL ||
		!workerDigest.MatchString(in.Digest) || !same(next.Binary, in.Digest) ||
		!same(m.service.WorkerKit.Info()["worker_sha256"], in.Digest) {
		return nil, conflict("Controleer versie, pakketvingerafdruk en bereikbaarheid van de nieuwe projectworker")
	}
	// Neem geen andere projecten of werk in uitvoering mee in de intrekking.
	for _, other := range m.Runners {
		if other.ID != r.ID && other.State != "REVOKED" && (other.Node == old.ID || other.Node == next.ID) {
			return nil, conflict("Voor de wissel zijn twee eigen workers zonder andere actieve reserveringen nodig")
		}
	}
	for _, job := range m.Jobs {
		if job.Live() && (job.Worker == old.ID || job.Worker == next.ID) {
			return nil, conflict("Wacht eerst op afronding van het lopende werk")
		}
	}
	r.Node = next.ID
	r.State = "VERIFYING"
	r.Reason = "Nieuwe worker gekoppeld. Wachten op een verse zelftest."
	m.revoke(old)
	m.emit(r.Project, r.ID, "runner.upgraded", "Worker "+old.Version+" vervangen door "+next.Version+" · SHA-256 "+in.Digest)
	return Result{"id": r.ID, "state": r.State}, nil
}
