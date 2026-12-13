package studio

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/broker"
	"studio.local/lds/internal/contract"
)

// Een hulpmiddel krijgt nooit de werkersleutel. Na delegatie kan de oude
// toewijzing alleen haar resultaat lezen of exact hetzelfde antwoord ophalen.
// Bij een nieuwe toewijzing veranderen zowel het volgnummer als de bevoegdheid.
func (s *State) toolSession(call broker.Call, grant string, now time.Time) (*Job, error) {
	j := s.Jobs[call.Job]
	if s.Stopped || j == nil || j.State == "CANCELED" || j.State == "PAUSED" || j.Fence != call.Fence || !same(s.OperationKeys[call.Job], scopeHash("tools", grant)) || !j.ToolUntil.After(now) {
		return nil, denied
	}
	n, g := s.Nodes[j.Worker], s.Goals[j.Goal]
	if n == nil || n.State != "READY" || !n.Expires.After(now) || n.Project != "" && n.Project != j.Project || g == nil || g.State == "CANCELED" || !g.Deadline.After(now) || g.Project != j.Project {
		return nil, denied
	}
	return j, nil
}

func (s *State) visibleJob(j *Job, id string) (*Job, error) {
	target := s.Jobs[id]
	if target == nil || target.Goal != j.Goal || target.Project != j.Project {
		return nil, denied
	}
	if target.ID == j.ID || target.Parent == j.ID {
		return target, nil
	}
	if j.Parent == "" && j.SHA == s.Goals[j.Goal].SHA && (target.Kind == "bouw" || target.Kind == "review") {
		return target, nil
	}
	return nil, denied
}
func (a *API) readTool(ctx context.Context, c broker.Call, grant string, args Result, principal string) (Result, error) {
	seconds, _ := args["timeout"].(int)
	end := time.Now().Add(time.Duration(seconds) * time.Second)
	id := args["job_id"].(string)
	for {
		state, _, e := a.read(ctx)
		if e != nil {
			return nil, e
		}
		j, e := state.toolSession(c, grant, a.Now())
		if e != nil {
			return nil, e
		}
		target, e := state.visibleJob(j, id)
		if e != nil {
			return nil, e
		}
		if target.Terminal() || !time.Now().Before(end) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(min(time.Until(end), 250*time.Millisecond)):
		}
	}
	// Autorisatie, enkelvoudige auditregistratie en het laatste beeld horen bij elkaar.
	return a.change(ctx, principal, once{}, func(m *change) (Result, error) {
		j, e := m.toolSession(c, grant, m.now)
		if e != nil {
			return nil, e
		}
		t, e := m.visibleJob(j, id)
		if e != nil {
			return nil, e
		}
		m.emit(j.Project, j.ID, "tool."+c.Name, "Status gelezen voor taak "+id)
		result := Result{"job_id": id, "state": t.State, "commit": t.SHA, "attempt": t.Attempts, "progress": t.Reason, "terminal": t.Terminal()}
		if t.Evidence != "" {
			result["evidence"] = t.Evidence
		}
		if t.Kind == "bouw" && t.State == "SUCCEEDED" {
			result["digest"] = m.Goals[j.Goal].Digest
		}
		return result, nil
	})
}

func (a *API) tools(r *http.Request, peer string, b []byte) (Result, error) {
	key := bearer(r)
	if len(key) != 43 || r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" {
		return nil, denied
	}
	if !a.rate("tools:"+peer, 240) {
		return nil, &Fault{429, "Te veel hulpmiddelaanvragen"}
	}
	var c broker.Call
	if e := strict(b, &c); e != nil {
		return nil, e
	}
	if len(c.Job) != 24 || c.Fence < 1 {
		return nil, denied
	}
	if !a.rate("task:"+scopeHash("activity", key), 48) {
		return nil, &Fault{429, "Te veel opdrachten in deze taak"}
	}
	args, ok := broker.Validate(c.Name, c.Arguments)
	if !ok {
		return nil, invalid("Onbekend hulpmiddel of ongeldige invoer")
	}
	principal := "taak-" + c.Job + "-" + strconv.FormatInt(c.Fence, 10)
	if broker.ReadOnly(c.Name) {
		return a.readTool(r.Context(), c, key, args, principal)
	}
	op := once{r.Header.Get("Idempotency-Key"), scopeHash(c.Name, string(artifact.JSON(args)))}
	if op.Key == "" {
		return nil, invalid("Herhaalsleutel vereist")
	}
	return a.scopedChange(r.Context(), principal, op, func(m *change) error {
		_, e := m.toolSession(c, key, m.now)
		return e
	}, func(m *change) (Result, error) {
		l := contract.Lease{Job: c.Job, Fence: c.Fence, Grant: key}
		j, e := m.lease(l, m.Jobs[c.Job].Worker)
		if e != nil || j.State != "RUNNING" {
			return nil, denied
		}
		return m.executeTool(c.Name, args, l, j)
	})
}
func (m *change) executeTool(name string, args Result, l contract.Lease, j *Job) (Result, error) {
	g := m.Goals[j.Goal]
	if len(g.Plan) != len(plan) || j.SHA != g.SHA {
		return nil, denied
	}
	switch name {
	case "request_agent":
		return m.delegateAs(m.Nodes[j.Worker], j, Delegate{Lease: l, Commit: args["commit"].(string), Task: args["task"].(string), Provider: args["provider"].(string), Budget: args["budget"].(int)})
	case "send_message":
		other, e := m.visibleJob(j, args["job_id"].(string))
		if e != nil {
			return nil, denied
		}
		msg := args["message"].(string)
		if ref, ok := args["evidence"].(string); ok {
			if other.Evidence != ref {
				return nil, denied
			}
			msg += " · bewijs " + ref
		}
		event := m.emit(j.Project, other.ID, "message."+args["type"].(string), msg)
		return Result{"event_id": event}, nil
	case "request_build", "request_review":
		if args["commit"] != g.SHA || j.Parent != "" || m.Jobs[g.Plan[1]].State != "SUCCEEDED" {
			return nil, denied
		}
		key, id := "review_id", g.Plan[4]
		if name == "request_build" {
			if args["project"] != g.Project || m.Projects[g.Project].Target != "web" {
				return nil, denied
			}
			key, id = "build_id", g.Plan[2]
		}
		m.emit(j.Project, j.ID, "tool."+name, "Geplande taak bevestigd voor dezelfde commit")
		return Result{key: id, "job_id": id, "state": m.Jobs[id].State}, nil
	case "request_approval":
		seconds := args["expiry"].(int)
		if j.Kind != "review" || j.ID != g.Plan[4] || g.Digest == "" || args["target"] != g.SHA || g.Intent != nil || seconds < 1 {
			return nil, denied
		}
		g.Intent = &Intent{ID: artifact.ID(), Text: args["impact"].(string), Until: m.now.Add(time.Duration(seconds) * time.Second)}
		m.emit(g.Project, j.ID, "approval.intent", "Besluit aangevraagd. Beoordeling nog vereist.")
		return Result{"approval_id": g.Intent.ID, "state": "WAITING_REVIEW"}, nil
	case "submit_result":
		if j.Kind != "advies" || j.Parent == "" || args["job_id"] != j.ID || args["commit"] != j.SHA {
			return nil, denied
		}
		summary := args["summary"].(string)
		if issue, ok := args["open_issues"].(string); ok {
			summary += " · open punt " + issue
		}
		// Alleen de broncontext wordt technisch bevestigd. De tekst van een
		// adviseur kan nooit een vereiste test of goedkeuring invullen.
		r := contract.Result{Lease: l, Summary: summary, Checks: []contract.Check{{Name: "context", Status: "PASS", Detail: "Advies gekoppeld aan de toegewezen bronversie"}}}
		if e := m.processSuccess(j, g, r); e != nil {
			return nil, e
		}
		return Result{"result_id": j.Evidence, "job_id": j.ID, "state": j.State}, nil
	case "cancel_job":
		t, e := m.visibleJob(j, args["job_id"].(string))
		if e != nil || t.Terminal() || (t.ID != j.ID && t.Parent != j.ID) {
			return nil, denied
		}
		out, e := m.CancelGoal(j.Goal, "Afgebroken door de toegewezen werker. "+args["reason"].(string))
		if e == nil {
			out["job_id"] = t.ID
		}
		return out, e
	}
	return nil, denied
}
