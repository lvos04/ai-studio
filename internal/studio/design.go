package studio

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

// Alleen de beheerder van de installatie kan de lijst met toegestane
// programma's vervangen. Een via de browser geplaatst meetrapport volstaat niet.
func (s *Service) ConfigureLocal(ctx context.Context, path string) error {
	var list []contract.Program
	if path != "" {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 || info.Mode().Perm()&0022 != 0 {
			return invalid("Onveilig bestand met lokale profielen")
		}
		raw, err := os.ReadFile(path)
		if err != nil || strict(raw, &list) != nil || len(list) != 2 || !list[0].Valid() || !list[1].Valid() || list[0].ID == list[1].ID || list[0].Digest == list[1].Digest {
			return invalid("Onbekende of onvolledige lokale profielen")
		}
	}
	s.Programs = map[string]contract.Program{}
	for _, p := range list {
		s.Programs[p.ID] = p
	}
	_, e := s.change(ctx, "profielcontrole", once{}, func(m *change) (Result, error) {
		changed := false
		for _, n := range m.Nodes {
			if n.Program != nil && n.State != "REVOKED" && s.Programs[n.Program.ID] != *n.Program {
				m.revoke(n)
				changed = true
			}
		}
		for _, j := range m.Jobs {
			if j.Program != nil && !j.Terminal() && s.Programs[j.Program.ID] != *j.Program {
				m.block(j, "De toegestane lokale programma’s zijn gewijzigd. Controleer en koppel opnieuw.")
				changed = true
			}
		}
		if !changed {
			return nil, unchanged
		}
		return Result{}, nil
	})
	return e
}

type Duo struct {
	Designer string `json:"designer"`
	Editor   string `json:"editor"`
}

func (m *change) planDuo(g *Goal, choice *Duo) error {
	if choice == nil {
		return nil
	}
	if g.Recipe == "bestaand" || g.MaxRequests < 7 || g.Advice || !g.RequireReview || choice.Designer == choice.Editor {
		return invalid("Kies twee verschillende programma’s, minimaal zeven toewijzingen en een eigen functieproef")
	}
	g.Duo = choice
	var previous string
	for i, name := range []string{choice.Designer, choice.Editor} {
		program, ok := m.service.Programs[name]
		if !ok || !program.Valid() {
			return denied
		}
		kind, role, label := "ontwerp", "maker", "Tekst en kleur ontwerpen"
		if i == 1 {
			kind, role, label = "tegenlezen", "audit", "Ontwerp tegenlezen"
		}
		ready := false
		for _, n := range m.Nodes {
			if n.Project == g.Project && n.Role == role && n.Program != nil && *n.Program == program && n.State == "READY" && m.now.Sub(n.LastSeen) <= offlineTTL && m.now.Before(n.Expires) {
				ready = true
			}
		}
		if !ready {
			return conflict("De gekozen lokale programma’s vereisen twee bereikbare projectworkers met verschillende rollen.")
		}
		j := &Job{ID: artifact.ID(), Project: g.Project, Goal: g.ID, Parent: g.Plan[0], Depth: 1, Kind: kind, Role: role, Label: label, Program: &program, Priority: 11, Created: m.now, Updated: m.now, ReadyAt: m.now, State: "QUEUED"}
		if previous != "" {
			j.Depends = []string{previous}
		}
		m.Jobs[j.ID] = j
		g.Extra = append(g.Extra, j.ID)
		previous = j.ID
	}
	m.Jobs[g.Plan[0]].Depends = []string{previous}
	m.emit(g.Project, g.ID, "goal.local", "Twee lokale programma’s gekozen. Alleen de opdracht en eisen worden als invoer gebruikt.")
	return nil
}
func (m *change) processLocal(j *Job, g *Goal, r contract.Result) error {
	x := r.Local
	if j.Program == nil || g.Duo == nil || x == nil || x.Program != *j.Program || m.service.Programs[x.Program.ID] != x.Program || !x.Program.Valid() ||
		x.Duration <= 0 || x.Duration > 600000 || len(r.Files) > 0 || len(r.Artifact) > 0 || len(r.Checks) > 0 || r.Digest != "" || r.Image != nil || r.Summary != "" || len(g.Extra) != 2 || g.Base != g.SHA || m.Projects[j.Project].SHA != j.SHA {
		return denied
	}
	n := m.Nodes[j.Worker]
	if n == nil || n.Program == nil || *n.Program != x.Program || n.Project != j.Project || n.Role != j.Role {
		return denied
	}
	success := true
	detail := "Titel, inleiding en accentkleur ontvangen en gevalideerd"
	switch j.Kind {
	case "ontwerp":
		if g.Extra[0] != j.ID || x.Program.ID != g.Duo.Designer || x.Design == nil || !x.Design.Valid() || g.Design != nil || x.Editing != nil {
			return denied
		}
		g.Design = x.Design
	case "tegenlezen":
		first := m.Jobs[g.Extra[0]]
		check := x.Editing
		if g.Extra[1] != j.ID || x.Program.ID != g.Duo.Editor || check == nil || x.Design != nil || first == nil || first.State != "SUCCEEDED" || first.Worker == j.Worker || g.Design == nil || check.DraftHash != artifact.Hash(artifact.JSON(g.Design)) || !artifact.SafeText(check.Observation, 400) || strings.ContainsAny(check.Observation, "\r\n\t<>") {
			return denied
		}
		g.Editing = check
		success = check.Accepted
		detail = check.Observation
	default:
		return denied
	}
	status := "PASS"
	if !success {
		status = "FAIL"
	}
	j.Checks = []contract.Check{{Name: j.Kind, Status: status, Detail: detail}}
	doc := Result{"schema": "lds.local/v1", "worker": n.ID, "goal": g.ID, "job": j.ID, "attempt": j.Attempts, "project": j.Project, "commit": j.SHA, "kind": j.Kind, "result": x, "checks": j.Checks, "recorded_at": m.now.UTC(), "network": "loopback", "billing": "offline"}
	j.Evidence = m.put(j.Project, j.ID, j.SHA, "lokaal.json", artifact.JSON(doc))
	if !success {
		m.stopPath(j, "FAILED", "De tegenlezer wees het ontwerp af. "+detail)
		return nil
	}
	m.succeed(j, detail)
	return nil
}
func (m *change) localProof(g *Goal) ([]Result, error) {
	if g.Duo == nil {
		return nil, nil
	}
	if g.Design == nil || !g.Design.Valid() || g.Editing == nil || !g.Editing.Accepted || g.Editing.DraftHash != artifact.Hash(artifact.JSON(g.Design)) || !g.RequireReview || len(g.Extra) != 2 {
		return nil, denied
	}
	proof := []Result{}
	for i, id := range g.Extra {
		j := m.Jobs[id]
		if j == nil || j.Program == nil || j.State != "SUCCEEDED" || j.SHA != g.Base || j.Project != g.Project || j.Goal != g.ID || j.Evidence == "" {
			return nil, denied
		}
		raw, e := m.blob(j.Project, j.Evidence)
		if e != nil {
			return nil, e
		}
		var doc struct {
			Schema  string               `json:"schema"`
			Worker  string               `json:"worker"`
			Goal    string               `json:"goal"`
			Job     string               `json:"job"`
			Project string               `json:"project"`
			Commit  string               `json:"commit"`
			Kind    string               `json:"kind"`
			Attempt int                  `json:"attempt"`
			Result  contract.LocalResult `json:"result"`
		}
		if json.Unmarshal(raw, &doc) != nil || doc.Schema != "lds.local/v1" || doc.Worker != j.Worker || doc.Goal != g.ID || doc.Job != id || doc.Project != g.Project || doc.Commit != g.Base || doc.Kind != j.Kind || doc.Attempt != j.Attempts || doc.Result.Program != *j.Program {
			return nil, denied
		}
		if i == 0 && (j.Kind != "ontwerp" || doc.Result.Design == nil || *doc.Result.Design != *g.Design || j.Program.ID != g.Duo.Designer) || i == 1 && (j.Kind != "tegenlezen" || doc.Result.Editing == nil || *doc.Result.Editing != *g.Editing || j.Program.ID != g.Duo.Editor || j.Worker == m.Jobs[g.Extra[0]].Worker) {
			return nil, denied
		}
		proof = append(proof, Result{"job_id": id, "commit": j.SHA, "program": j.Program, "kind": j.Kind, "worker": j.Worker, "evidence": j.Evidence, "hash": artifact.Hash(raw)})
	}
	return proof, nil
}
