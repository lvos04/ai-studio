package studio

import (
	"bytes"
	"fmt"
	"time"

	"studio.local/lds/internal/artifact"
)

// De functionele beoordeling is optioneel voor een lokale proefversie. Als
// deze bij aanvang gevraagd is moet een ander account elke eis afzonderlijk
// controleren. De vaste technische checks beantwoorden geen vrije productvraag.
type ReviewRequest struct {
	Goal        string `json:"goal"`
	Commit      string `json:"commit"`
	Digest      string `json:"digest"`
	Requirement string `json:"requirement"`
	Verdict     string `json:"verdict"`
	Procedure   string `json:"procedure"`
	Observation string `json:"observation"`
}

type Finding struct {
	ReviewRequest
	ID       string    `json:"id"`
	Reviewer string    `json:"reviewer"`
	Created  time.Time `json:"created"`
	Evidence string    `json:"evidence"`
}

func (g *Goal) reviewed() bool {
	if !g.RequireReview {
		return true
	}
	for i := range g.Requirements {
		v, ok := g.Reviews[fmt.Sprintf("E%d", i+1)]
		if !ok || v.Verdict != "ACCEPTED" || v.Goal != g.ID || v.Commit != g.SHA || v.Digest != g.Digest || v.Evidence == "" || v.Reviewer == "" || v.Reviewer == g.Author {
			return false
		}
	}
	return len(g.Requirements) > 0 && len(g.Reviews) == len(g.Requirements)
}

func (m *change) Review(a Actor, in ReviewRequest) (Result, error) {
	g := m.Goals[in.Goal]
	if g == nil || !a.Can(g.Project) {
		return nil, missing
	}
	if a.Role != "reviewer" || a.ID == "" || a.ID == g.Author || m.Stopped || !g.RequireReview || g.State != "WAITING_REVIEW" || !g.Deadline.After(m.now) {
		return nil, denied
	}
	if m.Projects[g.Project].SHA != g.SHA || g.SHA != in.Commit || g.Digest != in.Digest || len(g.Plan) != len(plan) {
		return nil, conflict("Deze beoordeling hoort bij een andere versie")
	}
	for _, id := range g.Plan {
		j := m.Jobs[id]
		if j == nil || j.State != "SUCCEEDED" || j.Evidence == "" {
			return nil, denied
		}
	}
	if !artifact.SafeText(in.Procedure, 640) || !artifact.SafeText(in.Observation, 640) || (in.Verdict != "ACCEPTED" && in.Verdict != "REJECTED") {
		return nil, invalid("Geef de uitgevoerde proef, waarneming en het oordeel op")
	}
	index := -1
	for i := range g.Requirements {
		if in.Requirement == fmt.Sprintf("E%d", i+1) {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, invalid("Deze eis bestaat niet binnen de opdracht")
	}
	if _, ok := g.Reviews[in.Requirement]; ok {
		return nil, conflict("Deze eis is al beoordeeld")
	}
	if g.Reviews == nil {
		g.Reviews = map[string]Finding{}
	}
	f := Finding{ReviewRequest: in, ID: artifact.ID(), Reviewer: a.ID, Created: m.now}
	f.Evidence = m.putLinked(g.Project, f.ID, g.SHA, "review.json", func(id string) []byte {
		f.Evidence = id
		return m.reviewDocument(g, index, f)
	})
	g.Reviews[in.Requirement] = f
	m.emit(g.Project, f.ID, "review.recorded", in.Requirement+" · "+in.Verdict)
	if in.Verdict == "REJECTED" {
		g.State = "BLOCKED"
		g.Reason = in.Requirement + " afgewezen. Bekijk het bewijs, herstel de bron en start een nieuwe opdracht."
		m.emit(g.Project, g.ID, "review.rejected", g.Reason)
	} else if g.reviewed() {
		m.approveRequest(g)
	}
	return Result{"id": f.ID, "evidence": f.Evidence, "state": g.State}, nil
}

func (s *State) reviewDocument(g *Goal, index int, f Finding) []byte {
	return artifact.JSON(Result{"schema": "lds.review/v1", "test": f, "expected": g.Requirements[index], "environment": "preview", "technical_evidence": s.Jobs[g.Plan[4]].Evidence})
}

func (s *State) matchesReview(g *Goal, index int, f Finding, raw []byte) bool {
	if f.Evidence == "" || f.Requirement != fmt.Sprintf("E%d", index+1) {
		return false
	}
	if bytes.Equal(raw, s.reviewDocument(g, index, f)) {
		return true
	}
	// Eerder vastgelegde v1-bewijzen bevatten nog geen eigen objectnummer.
	// Accepteer ze alleen wanneer alle overige bytes exact overeenkomen.
	f.Evidence = ""
	return bytes.Equal(raw, s.reviewDocument(g, index, f))
}

func (s *State) Trace(g *Goal) []Result {
	var technical []Result
	for _, id := range g.Plan {
		j := s.Jobs[id]
		if j == nil || j.Evidence == "" || j.SHA != g.SHA || j.Kind != "review" && j.Kind != "verificatie" {
			continue
		}
		technical = append(technical, Result{"job_id": id, "commit": j.SHA, "evidence": j.Evidence, "checks": j.Checks, "state": j.State})
	}
	rows := make([]Result, 0, len(g.Requirements))
	for i, text := range g.Requirements {
		rid := fmt.Sprintf("E%d", i+1)
		row := Result{"id": rid, "reference": g.ID + "/" + rid, "text": text, "owner": g.Author, "goal": g.ID, "commit": g.SHA, "digest": g.Digest, "technical": technical, "functional": "NOT_CHECKED"}
		if f, ok := g.Reviews[rid]; ok {
			row["functional"] = f.Verdict
			row["review"] = f
		}
		rows = append(rows, row)
	}
	return rows
}
