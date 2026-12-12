package studio

import (
	"fmt"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/worker"
)

// Staging is één projectgebonden HTTP-weergave in de werkplaats. Er is geen
// hostdoel, schijftoegang van het project of externe implementatie-API.
type StagePlan struct {
	Action  string `json:"action"`
	Target  string `json:"target"`
	Release string `json:"release_id"`
	Digest  string `json:"digest"`
	Current string `json:"current"`
}

type Deployment struct {
	ID           string    `json:"id"`
	Project      string    `json:"project"`
	Action       string    `json:"action"`
	Release      string    `json:"release_id"`
	PriorRelease string    `json:"prior_release"`
	Previous     string    `json:"previous"`
	Approval     string    `json:"approval_id"`
	Digest       string    `json:"digest"`
	Evidence     string    `json:"evidence"`
	Created      time.Time `json:"created"`
}

type DeployRequest struct {
	PublishRequest
	Target  string `json:"target"`
	Confirm string `json:"confirm"`
}

func (m *change) preflight(in StagePlan) (*Project, *Release, error) {
	r := m.Releases[in.Release]
	if m.Stopped || in.Target != "staging" || r == nil || r.Digest != in.Digest {
		return nil, nil, denied
	}
	p, g := m.Projects[r.Project], m.Goals[r.Goal]
	if p == nil || p.Target != "web" || g == nil || g.State != "SUCCEEDED" || g.Project != p.ID || g.SHA != r.SHA || r.Artifact != g.Artifact || r.Digest != g.Digest || !g.reviewed() {
		return nil, nil, denied
	}
	if p.Staging != in.Current {
		return nil, nil, conflict("De testomgeving is al gewijzigd. Maak een nieuw voorstel.")
	}
	var active, before string
	if p.Staging != "" {
		prev := m.Deployments[p.Staging]
		if prev == nil || prev.Project != p.ID {
			return nil, nil, denied
		}
		active, before = prev.Release, prev.PriorRelease
	}
	switch in.Action {
	case "install":
		if active == r.ID || before == r.ID {
			return nil, nil, conflict("Kies een nieuwe versie of zet de vorige versie terug")
		}
	case "rollback":
		if before != r.ID || active == r.ID {
			return nil, nil, denied
		}
	case "remove":
		if active != r.ID {
			return nil, nil, denied
		}
		return p, r, nil
	default:
		return nil, nil, denied
	}
	if !m.signatureValid(r) {
		return nil, nil, conflict("Een geldige ondertekening van het uitgiftebewijs is vereist")
	}
	if r.ForgeStatus != "LOCAL" && r.ForgeStatus != "SYNCED" {
		return nil, nil, conflict("De privékopie is nog niet bevestigd")
	}
	b, err := m.blob(p.ID, r.Artifact)
	if err != nil || artifact.Hash(b) != r.Digest {
		return nil, nil, conflict("De pakketcontrole is mislukt")
	}
	for _, id := range []string{r.SBOM, r.Evidence} {
		if _, e := m.blob(p.ID, id); e != nil {
			return nil, nil, conflict("Uitgiftebewijs ontbreekt")
		}
	}
	files, e := artifact.Unpack(b)
	if e != nil {
		return nil, nil, denied
	}
	if _, e = worker.Inspect(files); e != nil || worker.Audit(files).Status != "PASS" {
		return nil, nil, conflict("De actuele paginacontrole is mislukt")
	}
	return p, r, nil
}

func (m *change) RequestStage(in StagePlan) (Result, error) {
	p, r, e := m.preflight(in)
	if e != nil {
		return nil, e
	}
	for _, a := range m.Approvals {
		if a.Project == p.ID && a.Stage != nil && (a.Status == "PENDING" || a.Status == "APPROVED") && a.Expires.After(m.now) {
			return nil, conflict("Er staat al een besluit voor deze testomgeving open")
		}
	}
	action := map[string]string{"install": "plaatsen", "rollback": "terugzetten", "remove": "verwijderen"}[in.Action]
	msg := fmt.Sprintf("Proefversie %s %s in de lokale testomgeving. Dit wijzigt alleen de getoonde website. De pakketten blijven bewaard.", r.Version, action)
	ap := &Approval{ID: artifact.ID(), Project: p.ID, Goal: r.Goal, Target: r.SHA, Stage: &in, Operation: "stage." + in.Action, Actor: "uitgiftedienst", Impact: msg, Status: "PENDING", Expires: m.now.Add(15 * time.Minute)}
	m.Nonces[ap.ID] = artifact.Random()
	ap.Hash = m.stageHash(ap, r)
	m.Approvals[ap.ID] = ap
	m.emit(p.ID, ap.ID, "stage.requested", ap.Impact)
	return Result{"id": ap.ID, "arguments_hash": ap.Hash, "state": ap.Status}, nil
}

func (m *change) stageHash(ap *Approval, r *Release) string {
	return scopeHash(ap.Operation, ap.Project, ap.Goal, ap.Target, ap.Impact, r.ID, r.Artifact, r.SHA, r.Digest, r.Evidence, r.SBOM, r.Signature, m.SigningKey, string(artifact.JSON(ap.Stage)), ap.Expires.UTC().Format(time.RFC3339Nano), m.Nonces[ap.ID])
}

func (m *change) validStage(ap *Approval, hash string) bool {
	if m.Stopped || ap == nil || ap.Stage == nil || ap.Hash != hash || m.Nonces[ap.ID] == "" || !ap.Expires.After(m.now) {
		return false
	}
	r := m.Releases[ap.Stage.Release]
	return r != nil && ap.Project == r.Project && ap.Goal == r.Goal && r.SHA == ap.Target && ap.Operation == "stage."+ap.Stage.Action && ap.Hash == m.stageHash(ap, r)
}

func (m *change) decideStage(ap *Approval, in Decision) (Result, error) {
	if !m.validStage(ap, in.Hash) || ap.Status != "PENDING" || ap.Actor == m.actor {
		return nil, denied
	}
	if !artifact.SafeText(in.Reason, 300) {
		return nil, invalid("Geef de reden van de beslissing op")
	}
	if in.Approve {
		if _, _, e := m.preflight(*ap.Stage); e != nil {
			return nil, e
		}
		ap.Status = "APPROVED"
	} else {
		ap.Status = "DENIED"
		delete(m.Nonces, ap.ID)
	}
	ap.Reason = in.Reason
	ap.ApprovedBy = m.actor
	m.emit(ap.Project, ap.ID, "stage.decision", "Besluit "+ap.Status+" vastgelegd")
	return Result{"id": ap.ID, "status": ap.Status}, nil
}

func (m *change) Deploy(in DeployRequest) (Result, error) {
	ap := m.Approvals[in.Approval]
	if in.Target != "staging" || !m.validStage(ap, in.Hash) || ap.Status != "APPROVED" || ap.ApprovedBy != m.actor {
		return nil, denied
	}
	p, r, e := m.preflight(*ap.Stage)
	if e != nil {
		return nil, e
	}
	if in.Confirm != p.Name {
		return nil, denied
	}
	d := &Deployment{ID: artifact.ID(), Project: p.ID, Action: ap.Stage.Action, Release: r.ID, Previous: p.Staging, Approval: ap.ID, Digest: r.Digest, Created: m.now}
	if prev := m.Deployments[d.Previous]; prev != nil {
		d.PriorRelease = prev.Release
	}
	if d.Action == "remove" {
		d.Release = ""
		d.Digest = ""
	}
	d.Evidence = m.put(p.ID, d.ID, r.SHA, "staging.json", artifact.JSON(Result{"schema": "lds.staging/v1", "project": p.ID, "commit": r.SHA, "digest": r.Digest, "deployment": d, "target": "staging", "approval": ap.ID, "approved_by": ap.ApprovedBy, "reason": ap.Reason, "preserves_data": true, "external": false}))
	m.Deployments[d.ID] = d
	p.Staging = d.ID
	ap.Status = "USED"
	delete(m.Nonces, ap.ID)
	m.emit(p.ID, d.ID, "stage."+d.Action, ap.Impact)
	return Result{"id": d.ID, "release_id": d.Release, "evidence": d.Evidence}, nil
}
