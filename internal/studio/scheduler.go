package studio

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

func (m *change) mark(j *Job, state, msg string) {
	j.State = state
	j.Reason = msg
	j.Updated = m.now
	m.emit(j.Project, j.ID, "job."+strings.ToLower(state), msg)
}
func (m *change) revokeJob(j *Job) {
	m.releaseLease(j)
	delete(m.OperationKeys, j.ID)
	j.ToolUntil = time.Time{}
}

func (m *change) cancel(j *Job, msg string) {
	// Ook voltooide voorgangers kunnen nog een kort lees- of herhaalrecht hebben.
	m.revokeJob(j)
	if j.Terminal() {
		return
	}
	m.mark(j, "CANCELED", msg)
	for _, other := range m.Jobs {
		if other.Parent == j.ID {
			m.cancel(other, msg)
		}
	}
}
func (m *change) CancelGoal(id, msg string) (Result, error) {
	g := m.Goals[id]
	if g == nil {
		return nil, missing
	}
	if g.State == "SUCCEEDED" {
		return nil, conflict("Een uitgegeven versie kan niet worden geannuleerd")
	}
	for _, j := range m.Jobs {
		if j.Goal == id {
			m.cancel(j, msg)
		}
	}
	if ap := m.Approvals[g.Approval]; ap != nil {
		ap.Status = "REVOKED"
		delete(m.Nonces, ap.ID)
	}
	g.State = "CANCELED"
	g.Reason = msg
	m.emit(g.Project, g.ID, "goal.canceled", msg)
	return Result{"id": id, "state": g.State}, nil
}
func (m *change) block(j *Job, msg string) { m.stopPath(j, "BLOCKED", msg) }
func (m *change) stopPath(j *Job, state, msg string) {
	if j.Terminal() {
		return
	}
	m.releaseLease(j)
	m.mark(j, state, msg)
	g := m.Goals[j.Goal]
	g.State = state
	g.Reason = msg
	for _, other := range m.Jobs {
		if other.Goal == g.ID && other.ID != j.ID && !other.Terminal() {
			m.cancel(other, "Afhankelijkheid gestopt")
		}
	}
}
func (m *change) retry(j *Job, msg string, delay time.Duration) {
	if j.Attempts >= 3 {
		m.stopPath(j, "FAILED", "Pogingen verbruikt. "+msg)
		return
	}
	m.releaseLease(j)
	j.ReadyAt = m.now.Add(delay)
	m.mark(j, "QUEUED", msg)
}
func (m *change) succeed(j *Job, msg string) {
	m.releaseLease(j)
	m.mark(j, "SUCCEEDED", msg)
	g := m.Goals[j.Goal]
	if j.Parent != "" {
		parent := m.Jobs[j.Parent]
		if parent == nil || parent.State != "WAITING_CHILD" {
			return
		}
		for _, other := range m.Jobs {
			if other.Parent == parent.ID && other.State != "SUCCEEDED" {
				return
			}
		}
		m.mark(parent, "QUEUED", "Alle deelresultaten ontvangen")
		parent.ReadyAt = m.now
	} else if j.Kind == "review" {
		m.approveRequest(g)
	}
}
func (m *change) reconcile() bool {
	changed := false
	for _, n := range m.Nodes {
		if n.State == "REVOKED" {
			continue
		}
		if !n.Expires.After(m.now) {
			m.revoke(n)
			changed = true
			continue
		}
		if (n.State == "READY" || n.State == "VERIFYING") && m.now.Sub(n.LastSeen) > offlineTTL {
			n.State = "OFFLINE"
			m.emit(n.Project, n.ID, "worker.offline", "Heartbeat ontbreekt")
			for _, r := range m.Runners {
				if r.Node == n.ID && (r.State == "READY" || r.State == "VERIFYING") {
					r.State = "OFFLINE"
				}
			}
			changed = true
		}
	}
	if m.reconcileTerminals() {
		changed = true
	}
	if m.reconcileDialogs() {
		changed = true
	}
	for _, j := range m.Jobs {
		if j.Terminal() {
			continue
		}
		g := m.Goals[j.Goal]
		switch {
		case !g.Deadline.After(m.now):
			m.block(j, "Looptijd verstreken")
			changed = true
		case j.Live() && !j.Until.After(m.now):
			m.retry(j, "Lease verlopen. Taak hervat vanaf het laatste checkpoint.", 0)
			changed = true
		case j.State == "WAITING_QUOTA" && !j.ReadyAt.After(m.now):
			m.mark(j, "QUEUED", "Wachttijd verstreken")
			g.State = "QUEUED"
			g.Reason = ""
			changed = true
		}
	}
	for _, r := range m.Runners {
		if r.Native && !r.Cleaned && (r.State == "REVOKED" || !r.ProbeUntil.After(m.now)) {
			if r.State != "REVOKED" {
				r.State = "FAILED"
				r.Probe = "BLOCKED"
				r.Reason = "Proef verlopen. Controleer de worker en trek de registratie in."
			}
			if m.cleanProbe(r) == nil {
				changed = true
			}
		}
	}
	for _, g := range m.Goals {
		if g.State == "WAITING_REVIEW" && !g.Deadline.After(m.now) {
			g.State = "BLOCKED"
			g.Reason = "Termijn voor de functionele beoordeling verstreken"
			m.emit(g.Project, g.ID, "review.expired", g.Reason)
			changed = true
		}
	}
	for _, ap := range m.Approvals {
		if (ap.Status == "PENDING" || ap.Status == "APPROVED") && !ap.Expires.After(m.now) {
			ap.Status = "EXPIRED"
			delete(m.Nonces, ap.ID)
			if ap.Stage == nil {
				g := m.Goals[ap.Goal]
				g.State = "BLOCKED"
				g.Reason = "Goedkeuring verlopen"
			}
			m.emit(ap.Project, ap.ID, "approval.expired", "Goedkeuring verlopen")
			changed = true
		}
	}
	return changed
}
func (m *change) lease(l contract.Lease, node string) (*Job, error) {
	j := m.Jobs[l.Job]
	if m.Stopped || j == nil || !j.Live() || j.Worker != node || !j.Until.After(m.now) || j.Fence != l.Fence || !same(m.Grants[j.ID], scopeHash("lease", l.Grant)) || !m.Goals[j.Goal].Deadline.After(m.now) {
		return nil, denied
	}
	return j, nil
}
func (m *change) available(n *Node, j *Job) bool {
	if (j.Program == nil) != (n.Program == nil) || j.Program != nil && (*j.Program != *n.Program || n.Project != j.Project || m.service.Programs[j.Program.ID] != *j.Program) {
		return false
	}
	if j.Role != n.Role || n.Project != "" && j.Project != n.Project || j.State != "QUEUED" || j.ReadyAt.After(m.now) {
		return false
	}
	g := m.Goals[j.Goal]
	p := m.Projects[j.Project]
	if g == nil || j.Kind == "review" && g.BrowserContract != "" && n.Browser != g.BrowserContract {
		return false
	}
	if p == nil || p.Git != "SYNCED" && p.Git != "LOCAL" || g.State != "RUNNING" && g.State != "QUEUED" {
		return false
	}
	for _, dep := range j.Depends {
		if d := m.Jobs[dep]; d == nil || d.State != "SUCCEEDED" {
			return false
		}
	}
	return true
}
func (m *change) runner(project, node string) *Runner {
	var chosen *Runner
	for _, r := range m.Runners {
		if r.Node == node && r.Project == project && r.State == "READY" && r.Job == "" && (!r.Ephemeral || r.Used == 0) && (chosen == nil || r.Created.Before(chosen.Created)) {
			chosen = r
		}
	}
	return chosen
}
func (m *change) Claim(key string) (Result, error) {
	n, e := m.node(key)
	if e != nil {
		return nil, e
	}
	changed := m.reconcile()
	empty := func() (Result, error) {
		if changed {
			return Result{}, nil
		}
		return Result{}, unchanged
	}
	if n.State != "READY" || m.Stopped || !m.dispatch(n.Role, n.Program != nil) {
		return empty()
	}
	active, heavy := 0, 0
	perProject := map[string]int{}
	var candidates []*Job
	for _, j := range m.Jobs {
		if j.Live() {
			if j.Worker == n.ID {
				return empty()
			}
			if j.Role == "ci" {
				heavy++
			} else {
				active++
			}
			perProject[j.Project]++
		}
		if m.available(n, j) {
			candidates = append(candidates, j)
		}
	}
	for _, d := range m.Dialogs {
		if d.State != "QUEUED" {
			if d.Worker == n.ID {
				return empty()
			}
			active++
			perProject[d.Project]++
		}
	}
	for _, t := range m.Terminals {
		if t.State == "LEASED" || t.State == "RUNNING" {
			heavy++
			if t.Worker == n.ID {
				return empty()
			}
		}
	}
	if n.Role == "ci" && heavy >= 1 || n.Role != "ci" && (active >= 4 || active >= 3 && n.Role != "audit") {
		return empty()
	}
	if n.Role == "ci" {
		for _, t := range m.Terminals {
			if t.Worker == n.ID && t.State == "QUEUED" {
				return m.claimTerminal(t, n)
			}
		}
	}
	if n.Program != nil {
		for _, d := range m.Dialogs {
			if d.Worker == n.ID && d.State == "QUEUED" {
				return m.claimDialog(d, n)
			}
		}
	}
	score := func(j *Job) int { return j.Priority + int(m.now.Sub(j.Created)/time.Minute) - perProject[j.Project]*5 }
	slices.SortFunc(candidates, func(a, b *Job) int {
		if v := cmp.Compare(score(b), score(a)); v != 0 {
			return v
		}
		if v := a.Created.Compare(b.Created); v != 0 {
			return v
		}
		return cmp.Compare(a.ID, b.ID)
	})
	for _, j := range candidates {
		p := m.Projects[j.Project]
		g := m.Goals[j.Goal]
		if j.Terminal() {
			continue
		}
		if p.SHA != g.SHA {
			m.block(j, "Andere taakversie aangetroffen. Kies de actuele bron.")
			changed = true
			continue
		}
		if g.Used >= g.MaxRequests || j.Attempts >= 3 {
			m.block(j, "Taakbudget opgebruikt")
			changed = true
			continue
		}
		if n.Role == "ci" {
			r := m.runner(j.Project, n.ID)
			if r == nil {
				continue
			}
			j.Runner = r.ID
			r.Job = j.ID
			r.Used++
			r.State = "BUSY"
		}
		f, err := m.service.Git.Files(m.ctx, j.Project, g.SHA)
		if err != nil {
			return nil, err
		}
		if f.Digest() != p.Digest {
			return nil, conflict("Broncontrole mislukt")
		}
		j.Worker = n.ID
		j.Fence++
		j.Attempts++
		j.Until = m.now.Add(leaseTTL)
		j.SHA = g.SHA
		g.Used++
		g.State = "RUNNING"
		g.Reason = ""
		granted := artifact.Random()
		m.Grants[j.ID] = scopeHash("lease", granted)
		if j.Program == nil {
			m.OperationKeys[j.ID] = scopeHash("tools", granted)
		}
		j.ToolUntil = j.Until
		m.mark(j, "LEASED", "Taak tijdelijk toegewezen")
		claim := contract.Claim{Schema: contract.Schema, Project: p.ID, Name: p.Name, Goal: g.ID, Task: j.Label, Kind: j.Kind, Recipe: g.Recipe, SHA: g.SHA, Files: f, Lease: contract.Lease{Job: j.ID, Fence: j.Fence, Grant: granted, Until: j.Until}}
		for _, child := range m.Jobs {
			if child.Parent == j.ID && child.State == "SUCCEEDED" && child.SHA == j.SHA && child.Evidence != "" {
				claim.Feedback = append(claim.Feedback, contract.Feedback{Job: child.ID, SHA: child.SHA, Evidence: child.Evidence, Summary: child.Reason})
			}
		}
		slices.SortFunc(claim.Feedback, func(a, b contract.Feedback) int { return cmp.Compare(a.Job, b.Job) })
		claim.Delegate = j.Kind == "analyse" && g.Advice && len(claim.Feedback) == 0
		if n.Role == "maker" || j.Kind == "advies" {
			claim.Prompt = g.Prompt
			if j.Kind == "advies" {
				claim.Prompt = j.Label
			}
		}
		if (j.Kind == "bouw" || j.Kind == "verificatie" || j.Kind == "review") && g.BuildImage {
			claim.BuildImage = true
			claim.Image = g.Image
		}
		if j.Kind == "implementatie" || (j.Kind == "review" && g.BrowserContract != "") {
			claim.Fields = slices.Clone(g.Fields)
		}
		if j.Kind == "review" && g.BrowserContract != "" {
			claim.Browser = g.BrowserContract
			claim.Prompt = g.Prompt
			claim.Design = g.Design
		}
		if j.Kind == "verificatie" || j.Kind == "review" {
			claim.Digest = g.Digest
			claim.Artifact, err = m.blob(p.ID, g.Artifact)
			if err != nil {
				return nil, err
			}
		}
		if j.Program != nil {
			claim.Program = j.Program
			claim.Files = nil
			claim.Prompt = g.Prompt
			claim.Requirements = g.Requirements
			if j.Kind == "tegenlezen" {
				if g.Design == nil {
					return nil, denied
				}
				claim.Design = g.Design
				claim.DesignHash = artifact.Hash(artifact.JSON(g.Design))
			}
		} else if j.Kind == "implementatie" && g.Duo != nil {
			if _, err = m.localProof(g); err != nil {
				return nil, err
			}
			claim.Design = g.Design
		}
		err = m.chargeLocal(j)
		return Result{"claim": claim}, err
	}
	return empty()
}
func (m *change) Finish(key string, r contract.Result) (Result, error) {
	n, e := m.node(key)
	if e != nil {
		return nil, e
	}
	if t := m.Terminals[r.Job]; t != nil {
		return m.finishTerminal(t, r, n)
	}
	if r.Readback != nil {
		return nil, denied
	}
	if d := m.Dialogs[r.Job]; d != nil {
		return m.finishDialog(d, r, n)
	}
	if r.Reply != nil {
		return nil, denied
	}
	j, e := m.lease(r.Lease, n.ID)
	if e != nil {
		return nil, e
	}
	g := m.Goals[j.Goal]
	if r.Browser != nil && (j.Kind != "review" || g.BrowserContract == "" || n.Browser != g.BrowserContract || r.Fault != "" && r.Fault != "TEST_FAILED") {
		return nil, denied
	}
	found := false
	for _, c := range r.Checks {
		if c.Name == "playwright" {
			if found || j.Kind != "review" || g.BrowserContract == "" || n.Browser != g.BrowserContract ||
				r.Browser == nil && (r.Fault != "TEST_FAILED" || c.Status != "BLOCKED") {
				return nil, denied
			}
			found = true
		}
	}
	if r.Fault != "" {
		j.LastFault = r.Fault
	}
	switch r.Fault {
	case "":
		if j.State != "RUNNING" {
			return nil, conflict("Eerst heartbeat vereist")
		}
		if e = m.processSuccess(j, g, r); e != nil {
			return nil, e
		}
	case "RATE_LIMITED", "QUOTA_EXHAUSTED":
		m.releaseLease(j)
		delay := r.RetryAfter
		if delay < 0 || r.Fault == "QUOTA_EXHAUSTED" && delay == 0 {
			m.block(j, "Geen betrouwbaar herstelmoment voor het quotum. Controleer de limiet.")
			break
		}
		if delay == 0 {
			delay = 60 * j.Attempts
		}
		if delay > 86400 || !m.now.Add(time.Duration(delay)*time.Second).Before(g.Deadline) {
			m.block(j, "Wachttijd valt buiten het toegestane venster")
			break
		}
		j.ReadyAt = m.now.Add(time.Duration(delay) * time.Second)
		message := "Tijdelijke limiet gemeld. Geen automatische betaalde uitwijkroute."
		if r.Fault == "QUOTA_EXHAUSTED" {
			message = "Quotum opgebruikt. Wacht op het opgegeven herstelmoment."
		}
		m.mark(j, "WAITING_QUOTA", message)
		g.State = "WAITING_QUOTA"
		g.Reason = j.Reason
	case "AUTH_REQUIRED":
		m.block(j, "Nieuwe native aanmelding vereist")
	case "NETWORK":
		m.retry(j, "Verbinding onderbroken", time.Duration(j.Attempts)*5*time.Second)
	case "COST_UNVERIFIED":
		m.block(j, "Kosten niet bevestigd. Betaald gebruik is uitgeschakeld.")
	case "POLICY_BLOCKED":
		m.block(j, "De uitvoering valt buiten de toegestane bevoegdheden.")
	case "TEST_FAILED":
		msg := "Test mislukt"
		if artifact.SafeText(r.Summary, 300) {
			msg = r.Summary
		}
		if len(r.Checks) <= 12 {
			for _, ch := range r.Checks {
				if artifact.SafeText(ch.Name, 60) && artifact.SafeText(ch.Detail, 250) && slices.Contains([]string{"PASS", "FAIL", "SKIP", "BLOCKED"}, ch.Status) {
					j.Checks = append(j.Checks, ch)
				}
			}
		}
		proof := Result{"commit": j.SHA, "checks": j.Checks, "message": msg, "worker": n.ID, "recorded_at": m.now}
		if r.Browser != nil {
			if err := m.captureBrowser(j, g, r, false); err != nil {
				return nil, err
			}
			proof["browser"] = g.Browser
		}
		j.Evidence = m.put(j.Project, j.ID, j.SHA, "failure.json", artifact.JSON(proof))
		m.stopPath(j, "FAILED", msg)
	default:
		return nil, invalid("Onbekende foutcategorie")
	}
	return Result{"id": j.ID, "state": j.State}, nil
}

type Delegate struct {
	contract.Lease
	Task     string `json:"task"`
	Commit   string `json:"commit"`
	Budget   int    `json:"budget"`
	Provider string `json:"provider"`
}

func (m *change) Delegate(key string, in Delegate) (Result, error) {
	n, e := m.node(key)
	if e != nil {
		return nil, e
	}
	parent, e := m.lease(in.Lease, n.ID)
	if e != nil {
		return nil, e
	}
	return m.delegateAs(n, parent, in)
}
func (m *change) delegateAs(n *Node, parent *Job, in Delegate) (Result, error) {
	if parent.Program != nil || n.Program != nil || parent.State != "RUNNING" || n.Role == "ci" || in.Budget != 0 || in.Provider != "lokaal" || in.Commit != parent.SHA || parent.Depth >= 3 || !artifact.SafeText(in.Task, 200) {
		return nil, denied
	}
	g := m.Goals[parent.Goal]
	fingerprint := scopeHash(g.ID, g.SHA, strings.ToLower(strings.Join(strings.Fields(in.Task), " ")))
	count, total := 0, 0
	for _, j := range m.Jobs {
		if j.Goal != g.ID {
			continue
		}
		total++
		if j.Parent == parent.ID {
			count++
		}
		if j.Fingerprint == fingerprint {
			return nil, conflict("Dubbele of cyclische delegatie")
		}
	}
	if count >= 8 || total >= 32 || g.MaxRequests-g.Used < 2 {
		return nil, conflict("Delegatiebudget bereikt")
	}
	j := &Job{ID: artifact.ID(), Goal: g.ID, Project: g.Project, Parent: parent.ID, Depth: parent.Depth + 1, Kind: "advies", Role: "audit", Label: in.Task, State: "QUEUED", Created: m.now, Updated: m.now, ReadyAt: m.now, Priority: 12, Fingerprint: fingerprint}
	m.Jobs[j.ID] = j
	m.releaseLease(parent)
	m.mark(parent, "WAITING_CHILD", "Wacht op de gedelegeerde taak")
	m.emit(j.Project, j.ID, "job.delegated", "Deeltaak ingepland met dezelfde projectspecifieke rechten")
	return Result{"job_id": j.ID}, nil
}
