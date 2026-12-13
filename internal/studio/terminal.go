package studio

import (
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

// Alleen de huidige eigenaarssessie ziet de regels. De publieke projectstatus,
// projectexport en gebeurtenissen bevatten geen terminalregels of sessiesleutel.
type TerminalRequest struct {
	Action  string `json:"action"`
	SHA     string `json:"commit"`
	ID      string `json:"id,omitempty"`
	Confirm string `json:"confirm,omitempty"`
	Line    string `json:"line,omitempty"`
}

type TerminalView struct {
	State   string              `json:"state"`
	ID      string              `json:"id,omitempty"`
	Job     string              `json:"job,omitempty"`
	SHA     string              `json:"commit,omitempty"`
	Worker  string              `json:"worker,omitempty"`
	Runner  string              `json:"runner,omitempty"`
	Expires time.Time           `json:"expires"`
	Pending string              `json:"pending,omitempty"`
	Answers []contract.Readback `json:"answers,omitempty"`
}
type terminal struct {
	TerminalView
	Project string
	Session string
	Owner   string
	Fence   int64
	Until   time.Time
}

const terminalTTL = 5 * time.Minute
const terminalLimit = 12

func (s *State) terminalView(job string, u session, now time.Time) TerminalView {
	for _, t := range s.Terminals {
		if u.Owner() && t.Job == job && t.Owner == u.ID && same(t.Session, u.Digest) && t.Expires.After(now) && !s.Stopped {
			return t.TerminalView
		}
	}
	return TerminalView{State: "CLOSED"}
}

func (m *change) canRead(t *terminal) bool {
	j, p, n, r := m.Jobs[t.Job], m.Projects[t.Project], m.Nodes[t.Worker], m.Runners[t.Runner]
	if j == nil || p == nil || n == nil || r == nil || !t.Expires.After(m.now) || m.Stopped || !m.dispatch("ci", false) {
		return false
	}
	g := m.Goals[j.Goal]
	if !m.previewAllowed(g) || g.Plan[3] != j.ID || j.Kind != "verificatie" || j.Project != p.ID || j.SHA != t.SHA || p.SHA != t.SHA || g.SHA != t.SHA || g.Project != p.ID || p.Target != "web" {
		return false
	}
	if n.ID != j.Worker || n.Role != "ci" || n.Program != nil || n.State != "READY" || n.Project != "" && n.Project != p.ID || !n.Expires.After(m.now) || m.now.Sub(n.LastSeen) > offlineTTL ||
		n.Version != contract.WorkerVersion || !same(m.service.WorkerKit.Info()["worker_sha256"], n.Binary) {
		return false
	}
	if r.Ephemeral || j.Runner != r.ID || r.Project != p.ID || r.Node != n.ID {
		return false
	}
	if t.State == "LEASED" || t.State == "RUNNING" {
		if r.Job != t.ID || r.State != "BUSY" || !t.Until.After(m.now) {
			return false
		}
	} else if r.State != "READY" || r.Job != "" {
		return false
	}
	var aanwezig bool
	if err := m.tx.QueryRow(m.ctx, `SELECT EXISTS(SELECT 1 FROM sessions s JOIN accounts a ON a.id=s.account
   WHERE s.digest=$1 AND a.id=$2 AND a.role='owner' AND NOT a.revoked AND s.expires_at>now())`, t.Session, t.Owner).Scan(&aanwezig); err != nil {
		m.err = err
		return false
	}
	return aanwezig
}

func (m *change) closeTerminal(t *terminal) {
	m.releaseLease(&Job{ID: t.ID, Runner: t.Runner})
	delete(m.Terminals, t.ID)
	m.emit(t.Project, t.Job, "terminal.closed", "Interactieve leesmodus en tijdelijke rechten beëindigd.")
}

func (m *change) reconcileTerminals() bool {
	changed := false
	for _, t := range m.Terminals {
		if !m.canRead(t) || t.State == "QUEUED" && !t.Until.After(m.now) {
			m.closeTerminal(t)
			changed = true
		}
	}
	return changed
}

func (m *change) terminalAction(job string, u session, in TerminalRequest) (Result, error) {
	if !u.Owner() || u.ID != m.actor || u.Digest == "" {
		return nil, denied
	}
	j := m.Jobs[job]
	if j == nil {
		return nil, missing
	}
	p := m.Projects[j.Project]
	if p == nil || in.SHA == "" || in.SHA != j.SHA {
		return nil, denied
	}
	if in.Action == "open" {
		if in.ID != "" || in.Line != "" || in.Confirm != p.Name {
			return nil, denied
		}
		m.reconcileTerminals()
		t := &terminal{TerminalView: TerminalView{ID: artifact.ID(), State: "OPEN", Job: j.ID, SHA: j.SHA, Worker: j.Worker, Runner: j.Runner, Expires: m.now.Add(terminalTTL)}, Project: j.Project, Session: u.Digest, Owner: u.ID}
		if !m.canRead(t) {
			return nil, conflict("Deze versie heeft geen beschikbare, herbruikbare verificatieworker. Controleer de runner en de bronversie.")
		}
		for _, other := range m.Terminals {
			if other.Project == t.Project || other.Worker == t.Worker {
				return nil, conflict("Deze werkruimte of worker heeft al een leessessie. Sluit die eerst.")
			}
		}
		if len(m.Terminals) >= 3 {
			return nil, conflict("Er zijn al drie leessessies geopend.")
		}
		m.Terminals[t.ID] = t
		m.emit(t.Project, t.Job, "terminal.opened", "Tijdelijke leesmodus bevestigd voor de gecontroleerde versie.")
		return Result{"id": t.ID, "state": t.State}, nil
	}
	t := m.Terminals[in.ID]
	if t == nil || !same(t.Session, u.Digest) || t.Owner != u.ID || t.Job != j.ID || t.Project != p.ID || t.SHA != in.SHA || in.Confirm != "" {
		return nil, denied
	}
	switch in.Action {
	case "close":
		if in.Line != "" {
			return nil, denied
		}
		m.closeTerminal(t)
		return Result{"id": t.ID, "state": "CLOSED"}, nil
	case "run":
		if !m.canRead(t) || t.State != "OPEN" || t.Fence >= terminalLimit {
			return nil, denied
		}
		lezen := contract.Reading{SourceJob: t.Job, Command: in.Line}
		if !lezen.Allowed(p.Files) {
			return nil, invalid("Gebruik een leesopdracht uit de lijst met een bestand van deze versie.")
		}
		t.Fence++
		t.Pending = in.Line
		t.State = "QUEUED"
		t.Until = m.now.Add(leaseTTL)
		m.emit(t.Project, t.Job, "terminal.queued", "Leesopdracht klaargezet voor de verificatieworker.")
		return Result{"id": t.ID, "state": t.State}, nil
	default:
		return nil, invalid("Kies openen, lezen of sluiten.")
	}
}
func (m *change) readFiles(t *terminal) (artifact.Files, error) {
	f, e := m.service.Git.Files(m.ctx, t.Project, t.SHA)
	if e != nil {
		return nil, e
	}
	if f.Digest() != m.Projects[t.Project].Digest || f.Validate() != nil || f.CheckManifest() != nil {
		return nil, denied
	}
	return f, nil
}

func (m *change) claimTerminal(t *terminal, n *Node) (Result, error) {
	if t.State != "QUEUED" || n.ID != t.Worker || !t.Until.After(m.now) || !m.canRead(t) {
		return nil, denied
	}
	j := m.Jobs[t.Job]
	g := m.Goals[j.Goal]
	f, e := m.readFiles(t)
	if e != nil {
		return nil, e
	}
	lezen := contract.Reading{SourceJob: t.Job, Command: t.Pending}
	if !lezen.Allowed(f.Names()) {
		return nil, denied
	}
	raw := artifact.Random()
	t.State = "LEASED"
	t.Until = m.now.Add(leaseTTL)
	if t.Until.After(t.Expires) {
		t.Until = t.Expires
	}
	m.Grants[t.ID] = scopeHash("terminal", raw)
	r := m.Runners[t.Runner]
	r.Used++
	r.State = "BUSY"
	r.Job = t.ID
	if e = m.chargeLocal(&Job{ID: t.ID, Project: t.Project, Goal: g.ID, Worker: n.ID, Role: "ci", Kind: "inspectie", Fence: t.Fence, Attempts: 1}); e != nil {
		return nil, e
	}
	m.emit(t.Project, t.Job, "terminal.leased", "De verificatieworker heeft de leesopdracht opgehaald.")
	c := contract.Claim{Schema: contract.Schema, Project: t.Project, Goal: g.ID, Task: "Lees de geverifieerde versie", Kind: "inspectie", SHA: t.SHA, Files: f, Digest: g.Digest, Reading: &lezen,
		Lease: contract.Lease{Job: t.ID, Grant: raw, Fence: t.Fence, Until: t.Until}}
	return Result{"claim": c}, nil
}

func (m *change) validTerminal(t *terminal, l contract.Lease, n *Node) bool {
	return (t.State == "LEASED" || t.State == "RUNNING") && n.ID == t.Worker && t.ID == l.Job && t.Fence == l.Fence && l.Until.Equal(t.Until) && same(m.Grants[t.ID], scopeHash("terminal", l.Grant)) && m.canRead(t)
}
func (m *change) pulseTerminal(t *terminal, l contract.Lease, n *Node) (Result, error) {
	if !m.validTerminal(t, l, n) {
		return nil, denied
	}
	t.State = "RUNNING"
	return Result{"state": t.State, "until": t.Until}, nil
}
func (m *change) finishTerminal(t *terminal, r contract.Result, n *Node) (Result, error) {
	if !m.validTerminal(t, r.Lease, n) || t.State != "RUNNING" || r.Reply != nil || r.Browser != nil || r.Image != nil || r.Local != nil || r.Files != nil || r.Artifact != nil || r.Checks != nil || r.Digest != "" || r.RetryAfter != 0 {
		return nil, denied
	}
	if r.Fault == "TEST_FAILED" && r.Readback == nil {
		m.closeTerminal(t)
		return Result{"state": "FAILED"}, nil
	}
	if r.Fault != "" || r.Readback == nil {
		return nil, denied
	}
	f, e := m.readFiles(t)
	if e != nil {
		return nil, e
	}
	lezen := contract.Reading{SourceJob: t.Job, Command: t.Pending}
	verwacht, ok := lezen.Expected(f, t.SHA, m.Goals[m.Jobs[t.Job].Goal].Digest)
	if !ok || verwacht != *r.Readback {
		return nil, denied
	}
	m.releaseLease(&Job{ID: t.ID, Runner: t.Runner})
	t.Pending = ""
	t.Until = time.Time{}
	t.State = "OPEN"
	t.Answers = append(t.Answers, verwacht)
	m.emit(t.Project, t.Job, "terminal.checked", "Uitvoer gecontroleerd tegen dezelfde bronversie en het uitgiftepakket.")
	return Result{"state": "SUCCEEDED"}, nil
}
