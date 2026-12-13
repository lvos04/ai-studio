package studio

import (
	"crypto/subtle"
	"regexp"
	"slices"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

const leaseTTL = 30 * time.Second
const offlineTTL = 45 * time.Second

type InviteRequest struct {
	Program string `json:"program"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Project string `json:"project"`
}

func (m *change) Invite(in InviteRequest) (Result, error) {
	if m.Stopped || !slices.Contains([]string{"maker", "ci", "audit"}, in.Role) {
		return nil, denied
	}
	if !artifact.SafeText(in.Name, 60) || in.Project != "" && m.Projects[in.Project] == nil {
		return nil, invalid("Ongeldige worker of onbekend project")
	}
	if len(m.Nodes) >= 150 {
		return nil, conflict("Workerlimiet bereikt")
	}
	n := &Node{ID: artifact.ID(), Name: in.Name, Role: in.Role, Project: in.Project, State: "PAIRING", Expires: m.now.Add(10 * time.Minute)}
	if in.Program != "" {
		p, ok := m.service.Programs[in.Program]
		if !ok || !p.Valid() || n.Role == "ci" || n.Project == "" || m.Projects[n.Project].Target != "web" || m.Projects[n.Project].Source != "nieuw" {
			return nil, denied
		}
		n.Program = &p
	}
	code := artifact.Random()
	m.Nodes[n.ID] = n
	m.Keys[n.ID] = scopeHash("pair", code)
	m.emit(n.Project, n.ID, "worker.invited", "Eenmalige koppeling aangevraagd voor "+n.Role)
	return Result{"id": n.ID, "code": code, "expires": n.Expires}, nil
}
func same(a, b string) bool {
	return len(a) > 0 && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

var workerDigest = regexp.MustCompile("^[0-9a-f]{64}$")

func (m *change) Pair(in contract.Pair) (Result, error) {
	if in.Browser != "" && (in.Role != "audit" || in.Program != nil || in.Version != contract.WorkerVersion || in.Browser != contract.BrowserContract() || !same(m.service.WorkerKit.Info()["worker_sha256"], in.Binary)) {
		return nil, denied
	}
	compatible := in.Version == contract.PreviousWorker && in.Binary == "" || in.Version == contract.WorkerVersion && workerDigest.MatchString(in.Binary)
	if m.Stopped || in.Schema != contract.Schema || !compatible || in.Native != "" && (in.Role != "ci" || in.Native != contract.RunnerVersion || m.service.Forge == nil) {
		return nil, denied
	}
	for _, n := range m.Nodes {
		if in.Invitation != "" && n.ID != in.Invitation || n.State != "PAIRING" || n.Role != in.Role || !n.Expires.After(m.now) || !same(m.Keys[n.ID], scopeHash("pair", in.Code)) {
			continue
		}
		if (n.Program == nil) != (in.Program == nil) || n.Program != nil && (*in.Program != *n.Program || m.service.Programs[n.Program.ID] != *n.Program) {
			return nil, denied
		}
		token := artifact.Random()
		n.State = "VERIFYING"
		n.LastSeen = m.now
		n.Expires = m.now.Add(24 * time.Hour)
		n.Version = in.Version
		n.Browser = in.Browser
		n.Binary = in.Binary
		n.Native = in.Native
		m.Keys[n.ID] = scopeHash("worker", token)
		m.actor = n.ID
		m.emit(n.Project, n.ID, "worker.paired", "Eenmalige code verbruikt")
		return Result{"id": n.ID, "token": token}, nil
	}
	return nil, denied
}
func (m *change) node(key string) (*Node, error) {
	if len(key) < 32 || m.Stopped {
		return nil, denied
	}
	digest := scopeHash("worker", key)
	for _, n := range m.Nodes {
		if same(m.Keys[n.ID], digest) && n.Expires.After(m.now) && !slices.Contains([]string{"PAIRING", "REVOKED"}, n.State) {
			if n.Program != nil && m.service.Programs[n.Program.ID] != *n.Program {
				return nil, denied
			}
			m.actor = n.ID
			return n, nil
		}
	}
	return nil, denied
}
func (m *change) revoke(n *Node) {
	if n.State == "REVOKED" {
		return
	}
	delete(m.Keys, n.ID)
	n.State = "REVOKED"
	for _, t := range m.Terminals {
		if t.Worker == n.ID {
			m.closeTerminal(t)
		}
	}
	for _, d := range m.Dialogs {
		if d.Worker == n.ID {
			m.closeDialog(d, "CANCELED", nil)
		}
	}
	for _, j := range m.Jobs {
		if j.Worker == n.ID {
			delete(m.OperationKeys, j.ID)
			j.ToolUntil = time.Time{}
		}
		if j.Worker == n.ID && j.Live() {
			m.retry(j, "Worker ingetrokken", 0)
		}
	}
	for _, r := range m.Runners {
		if r.Node == n.ID && r.State != "REVOKED" {
			r.State = "REVOKED"
			r.Reason = "Worker ingetrokken"
			r.Job = ""
		}
	}
	m.emit(n.Project, n.ID, "worker.revoked", "Bevoegdheden ingetrokken")
}
func (m *change) Pulse(key string, p contract.Pulse) (Result, error) {
	n, e := m.node(key)
	if e != nil {
		return nil, e
	}
	if p.Schema != contract.Schema || !p.Ready {
		return nil, denied
	}
	if n.State != "READY" {
		n.State = "READY"
		m.emit(n.Project, n.ID, "worker.ready", "Zelftest en heartbeat ontvangen")
	}
	n.LastSeen = m.now
	for _, r := range m.Runners {
		if r.Node == n.ID && (r.State == "VERIFYING" || r.State == "OFFLINE") && r.Job == "" {
			r.State = "READY"
			r.Reason = ""
			m.emit(r.Project, r.ID, "runner.ready", "Bouwcapaciteit beschikbaar")
		}
	}
	if p.Running != nil {
		if t := m.Terminals[p.Running.Job]; t != nil {
			return m.pulseTerminal(t, *p.Running, n)
		}
		if d := m.Dialogs[p.Running.Job]; d != nil {
			return m.pulseDialog(d, *p.Running, n)
		}
		j, e := m.lease(*p.Running, n.ID)
		if e != nil {
			return nil, e
		}
		j.State = "RUNNING"
		j.Until = m.now.Add(leaseTTL)
		j.ToolUntil = j.Until
		return Result{"state": j.State, "until": j.Until}, nil
	}
	return Result{"state": n.State}, nil
}

type RunnerRequest struct {
	Native    bool   `json:"native"`
	Name      string `json:"name"`
	Project   string `json:"project"`
	Node      string `json:"node"`
	Profile   string `json:"profile"`
	CPU       int    `json:"cpu"`
	Memory    int    `json:"memory"`
	Ephemeral bool   `json:"ephemeral"`
	Confirm   bool   `json:"confirm"`
}

func (m *change) Provision(in RunnerRequest) (Result, error) {
	n := m.Nodes[in.Node]
	p := m.Projects[in.Project]
	if n == nil || p == nil {
		return nil, missing
	}
	if m.Stopped || n.Role != "ci" || n.Project != "" && n.Project != in.Project || !in.Confirm {
		return nil, denied
	}
	if p.Target != "web" || in.Profile != "linux-docker-amd64" {
		return nil, conflict("Voor dit profiel ontbreekt getoetste bouwcapaciteit")
	}
	if n.State != "READY" || m.now.Sub(n.LastSeen) > offlineTTL {
		return nil, conflict("Worker niet bereikbaar. Controleer de heartbeat.")
	}
	if !artifact.SafeText(in.Name, 60) || in.CPU < 1 || in.CPU > 4 || in.Memory < 512 || in.Memory > 8192 {
		return nil, invalid("Kies 1–4 cores en 512–8192 MiB")
	}
	if len(m.Runners) > 500 {
		return nil, conflict("Runnerlimiet bereikt")
	}
	for _, r := range m.Runners {
		if r.Project == p.ID && r.Name == in.Name && r.State != "REVOKED" {
			return nil, conflict("Er is al een actieve runner met deze naam")
		}
	}
	r := &Runner{ID: artifact.ID(), Name: in.Name, Node: n.ID, Project: p.ID, Profile: in.Profile, State: "VERIFYING", Ephemeral: in.Ephemeral, CPU: in.CPU, Memory: in.Memory, Created: m.now}
	if in.Native {
		if n.Native != contract.RunnerVersion || m.service.Forge == nil || p.Git != "SYNCED" {
			return nil, conflict("Gekoppelde Forgejo-proefworker en bevestigde repository nodig")
		}
		for _, old := range m.Runners {
			if old.Node == n.ID && old.Native && !old.Cleaned {
				return nil, conflict("Rond de bestaande proef eerst af")
			}
		}
		r.Native = true
		r.State = "REGISTERING"
		r.Probe = "PENDING"
		r.ProbeUntil = m.now.Add(95 * time.Second)
		r.Reason = "Wachten op de afgeschermde Forgejo-proef"
	}
	m.Runners[r.ID] = r
	m.emit(p.ID, r.ID, "runner.provisioned", "Projectrunner wacht op bevestiging door de worker")
	return Result{"id": r.ID, "state": r.State}, nil
}
func (m *change) RunnerAction(id, action, confirm string) (Result, error) {
	r := m.Runners[id]
	if r == nil {
		return nil, missing
	}
	if r.State == "REVOKED" {
		return nil, denied
	}
	if r.Native && r.Probe != "SYNCED" && action != "revoke" {
		return nil, denied
	}
	switch action {
	case "drain", "pause":
		r.State = "PAUSED"
		if r.Job != "" {
			r.State = "DRAINING"
		}
	case "resume", "restart", "update":
		if r.Job != "" || m.Stopped {
			return nil, conflict("Wacht eerst tot de actieve taak stopt")
		}
		n := m.Nodes[r.Node]
		if n == nil || n.State == "REVOKED" {
			return nil, denied
		}
		if action == "update" {
			return nil, conflict("Laat de runner leeglopen en bevestig de opvolger via Worker bijwerken")
		}
		r.State = "VERIFYING"
	case "revoke":
		if confirm != r.Name {
			return nil, denied
		}
		if r.Job != "" {
			return nil, conflict("Laat de runner eerst leeglopen")
		}
		r.State = "REVOKED"
		r.Reason = "Registratie ingetrokken"
	default:
		return nil, invalid("Onbekende runneractie")
	}
	for _, t := range m.Terminals {
		if t.Runner == r.ID {
			m.closeTerminal(t)
		}
	}
	m.emit(r.Project, r.ID, "runner."+action, "Runnerstatus "+r.State)
	return Result{"id": r.ID, "state": r.State}, nil
}
func (m *change) releaseLease(j *Job) {
	delete(m.Grants, j.ID)
	j.Until = time.Time{}
	if r := m.Runners[j.Runner]; r != nil && r.Job == j.ID {
		r.Job = ""
		switch {
		case r.Ephemeral:
			r.State = "REVOKED"
			r.Reason = "Eenmalige identiteit verbruikt"
		case r.State == "DRAINING":
			r.State = "PAUSED"
		case r.State != "REVOKED":
			r.State = "READY"
		}
		m.emit(r.Project, r.ID, "runner.released", "Werkruimte vrijgegeven. Status "+r.State)
	}
}
func (m *change) Emergency(stop bool) (Result, error) {
	if stop {
		if m.service != nil {
			p := &m.service.platform
			p.mu.Lock()
			if p.active != nil {
				p.active()
			}
			p.mu.Unlock()
		}
		m.Stopped = true
		for _, j := range m.Jobs {
			if !j.Terminal() {
				m.cancel(j, "Noodstop")
			}
		}
		for _, g := range m.Goals {
			if !slices.Contains([]string{"SUCCEEDED", "FAILED", "BLOCKED", "CANCELED"}, g.State) {
				g.State = "CANCELED"
				g.Reason = "Noodstop"
			}
		}
		for _, n := range m.Nodes {
			m.revoke(n)
		}
		for _, ap := range m.Approvals {
			if ap.Status == "PENDING" || ap.Status == "APPROVED" {
				ap.Status = "REVOKED"
				delete(m.Nonces, ap.ID)
			}
		}
		m.emit("", "studio", "studio.stopped", "Dispatch gestopt en workerbevoegdheden ingetrokken")
	} else {
		m.Stopped = false
		m.emit("", "studio", "studio.resumed", "Planning hervat. Koppel workers opnieuw.")
	}
	return Result{"stopped": m.Stopped}, nil
}
