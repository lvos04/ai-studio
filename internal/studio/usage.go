package studio

import (
	"context"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

// Een gebruiksmeting valt in dezelfde transactie als de exclusieve toewijzing.
// Een hervatting is een nieuwe toewijzing, geen tweede unieke taak.
func (m *change) chargeLocal(j *Job) error {
	var program, version, digest *string
	if p := j.Program; p != nil {
		program, version, digest = &p.ID, &p.Version, &p.Digest
	}
	_, err := m.tx.Exec(m.ctx, `INSERT INTO usage_events
 (id,project,job,provider,source,confidence,requests,cost_cents,observed_at,worker,role,attempt,fence,task_kind,goal,version,program,program_version,program_sha256)
 VALUES ($1,$2,$3,'lokaal','planner','observed',1,0,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		artifact.ID(), j.Project, j.ID, m.now, j.Worker, j.Role, j.Attempts, j.Fence, j.Kind, j.Goal, contract.Version, program, version, digest)
	return err
}

type Usage struct {
	Provider         string     `json:"provider"`
	Source           string     `json:"source"`
	Confidence       string     `json:"confidence"`
	CostCents        int64      `json:"cost_cents"`
	AllowedPaidCents int64      `json:"allowed_paid_cents"`
	ExternalQuota    string     `json:"external_quota"`
	Assignments      int64      `json:"assignments"`
	Jobs             int64      `json:"jobs"`
	Entries          []UsageRow `json:"entries"`
}
type UsageRow struct {
	Program        string    `json:"program,omitempty"`
	ProgramVersion string    `json:"program_version,omitempty"`
	ProgramDigest  string    `json:"program_sha256,omitempty"`
	Project        string    `json:"project"`
	Role           string    `json:"role"`
	Jobs           int64     `json:"jobs"`
	Assignments    int64     `json:"assignments"`
	Last           time.Time `json:"last"`
}

func (s *Service) Usage(ctx context.Context, u Actor) (Usage, error) {
	var out = Usage{Provider: "lokaal", Source: "planner", Confidence: "observed", ExternalQuota: "UNKNOWN_QUOTA", Entries: []UsageRow{}}
	if !u.Owner() {
		return Usage{}, denied
	}
	// Reken de unieke taken per project uit, ook wanneer een taak zowel
	// voor als na de migratie een toewijzing heeft gehad.
	rows, e := s.DB.Query(ctx, `SELECT project,coalesce(role,'onbekend'),count(distinct job),sum(requests),max(observed_at),sum(cost_cents),
 GROUPING(role),coalesce(program,''),coalesce(program_version,''),coalesce(program_sha256,'') FROM usage_events WHERE provider='lokaal' AND confidence='observed' AND source='planner'
 GROUP BY GROUPING SETS ((project,role,program,program_version,program_sha256),(project)) ORDER BY project, GROUPING(role), role, program, program_version, program_sha256`)
	if e != nil {
		return Usage{}, e
	}
	defer rows.Close()
	for rows.Next() {
		var r UsageRow
		var cost int64
		var group int
		if e = rows.Scan(&r.Project, &r.Role, &r.Jobs, &r.Assignments, &r.Last, &cost, &group, &r.Program, &r.ProgramVersion, &r.ProgramDigest); e != nil {
			return Usage{}, e
		}
		r.Last = r.Last.UTC()
		if group == 1 {
			out.Jobs += r.Jobs
			out.Assignments += r.Assignments
			out.CostCents += cost
			r.Role = "totaal"
		}
		out.Entries = append(out.Entries, r)
	}
	return out, rows.Err()
}
