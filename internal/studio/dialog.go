package studio

import (
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

// Dialog is alleen de planning. Vraag en antwoord blijven in het
// projectarchief, buiten de algemene status en de gebeurtenisstroom.
type Dialog struct {
	ID      string           `json:"id"`
	Project string           `json:"project"`
	SHA     string           `json:"commit"`
	Worker  string           `json:"worker"`
	Program contract.Program `json:"program"`
	State   string           `json:"state"`
	Expires time.Time        `json:"expires"`
	Until   time.Time        `json:"until"`
}

type CancelDialog struct {
	ID  string `json:"question"`
	SHA string `json:"commit"`
}

type dialogProof struct {
	Material string           `json:"data_sha256,omitempty"`
	Schema   string           `json:"schema"`
	ID       string           `json:"evidence"`
	Project  string           `json:"project"`
	Question string           `json:"question"`
	TextHash string           `json:"question_sha256"`
	Previous string           `json:"previous,omitempty"`
	SHA      string           `json:"commit"`
	Worker   string           `json:"worker"`
	Program  contract.Program `json:"program"`
	Status   string           `json:"status"`
	Text     string           `json:"reply"`
	At       time.Time        `json:"at"`
	Duration int64            `json:"duration_ms,omitempty"`
}

const dialogSchema = "lds.antwoord/v1"
const dialogTTL = 10 * time.Minute

// De unieke sleutel (project,job,kind) staat per vraag één antwoord toe.
const dialogRows = `SELECT m.sequence,m.content,COALESCE(o.id,''),COALESCE(o.sha,''),COALESCE(o.digest,''),o.content
 FROM project_messages AS m LEFT JOIN objects AS o
 ON o.project=m.project AND o.job=m.id AND o.kind='antwoord.json'`

func scanDialog(r interface{ Scan(...any) error }) (int64, Answer, error) {
	var seq int64
	var x Answer
	var id, sha, digest string
	var raw []byte
	if e := r.Scan(&seq, &x, &id, &sha, &digest, &raw); e != nil {
		return 0, x, e
	}
	if id == "" {
		return seq, x, nil
	}
	var a dialogProof
	if x.Role != "programma" || x.Program == nil || digest != artifact.Hash(raw) || sha != x.SHA ||
		json.Unmarshal(raw, &a) != nil || a.Schema != dialogSchema || a.ID != id || a.Question != x.ID || a.Project != x.Project ||
		a.TextHash != artifact.Hash([]byte(x.Text)) || a.Previous != x.Previous || a.SHA != x.SHA || a.Worker != x.Worker || a.Program != *x.Program ||
		(a.Material != "" || a.Program.Dialog != "") && a.Material != a.Program.DialogDigest() ||
		(a.Status != "SUCCEEDED" && a.Status != "CANCELED" && a.Status != "FAILED" && a.Status != "EXPIRED") {
		return 0, x, conflict("Antwoord en projectvraag komen niet overeen.")
	}
	x.Reply = a.Text
	x.Evidence = []string{id}
	x.Duration = a.Duration
	x.Status = a.Status
	x.ProofHash = digest
	return seq, x, nil
}

func (m *change) readDialog(d *Dialog, id string) (Answer, error) {
	_, x, e := scanDialog(m.tx.QueryRow(m.ctx, dialogRows+` WHERE m.project=$1 AND m.id=$2`, d.Project, id))
	if e != nil || x.ID != id || x.Project != d.Project || x.SHA != d.SHA || x.Role != "programma" || x.Program == nil || *x.Program != d.Program || x.Worker != d.Worker {
		return Answer{}, denied
	}
	return x, nil
}

func (m *change) previousDialog(d *Dialog, id string) (*contract.DialogContext, error) {
	if id == "" {
		return nil, nil
	}
	x, e := m.readDialog(d, id)
	if e != nil || x.Status != "SUCCEEDED" {
		return nil, denied
	}
	return &contract.DialogContext{Question: x.Text, Reply: x.Reply}, nil
}

func (m *change) dialogReady(d *Dialog, n *Node) bool {
	p := m.Projects[d.Project]
	return !m.Stopped && p != nil && p.Source == "nieuw" && p.Target == "web" && p.SHA == d.SHA &&
		n != nil && n.ID == d.Worker && n.Project == p.ID && n.Program != nil && *n.Program == d.Program && d.Program.Valid() &&
		m.service.Programs[d.Program.ID] == d.Program && (n.Role == "maker" || n.Role == "audit") &&
		n.State == "READY" && n.Expires.After(m.now) && m.now.Sub(n.LastSeen) <= offlineTTL && d.Expires.After(m.now)
}

func (m *change) queueDialog(p *Project, x *Answer, in Question) error {
	if len(in.Image) != 0 || !artifact.SafeText(in.Text, 500) || len(in.Previous) > 24 {
		return invalid("Stel een korte tekstvraag van maximaal 500 bytes, zonder bijlage.")
	}
	m.reconcileDialogs()
	n := m.Nodes[in.Worker]
	if n == nil || n.Program == nil {
		return denied
	}
	d := &Dialog{ID: x.ID, Project: p.ID, SHA: p.SHA, Worker: n.ID, Program: *n.Program, State: "QUEUED", Expires: m.now.Add(dialogTTL)}
	if !m.dialogReady(d, n) {
		return denied
	}
	if _, e := m.previousDialog(d, in.Previous); e != nil {
		return e
	}
	for _, q := range m.Dialogs {
		if q.Project == p.ID {
			return conflict("Wacht op de lopende vraag of stop het antwoord.")
		}
	}
	if len(m.Dialogs) >= 3 {
		return conflict("Er staan al drie vragen open. Probeer het later opnieuw.")
	}
	x.Program = &d.Program
	x.Worker = n.ID
	x.Previous = in.Previous
	x.Status = d.State
	x.Reply = "Wacht op het lokale programma."
	m.Dialogs[d.ID] = d
	return nil
}

func (m *change) claimDialog(d *Dialog, n *Node) (Result, error) {
	if d.State != "QUEUED" || !m.dialogReady(d, n) {
		return nil, denied
	}
	x, e := m.readDialog(d, d.ID)
	if e != nil || x.Status != "QUEUED" {
		return nil, denied
	}
	previous, e := m.previousDialog(d, x.Previous)
	if e != nil {
		return nil, e
	}
	d.State = "LEASED"
	d.Until = m.dialogUntil(d)
	raw := artifact.Random()
	m.Grants[d.ID] = scopeHash("dialog", raw)
	// Deze eenmalige teksttaak krijgt geen bron of doelrechten, maar telt
	// net als een bouwtaak mee in het plaatselijke gebruiksregister.
	if err := m.chargeLocal(&Job{ID: d.ID, Project: d.Project, Worker: d.Worker, Role: n.Role, Program: &d.Program, Attempts: 1, Fence: 1, Kind: "gesprek"}); err != nil {
		return nil, err
	}
	m.emit(d.Project, d.ID, "message.leased", "Lokale projectvraag toegewezen.")
	c := contract.Claim{Schema: contract.Schema, Project: d.Project, Name: m.Projects[d.Project].Name, Kind: "gesprek", Task: "Beantwoord de projectvraag", Prompt: x.Text, SHA: d.SHA, Program: &d.Program, Previous: previous,
		Lease: contract.Lease{Job: d.ID, Fence: 1, Grant: raw, Until: d.Until}}
	return Result{"claim": c}, nil
}

func (m *change) dialogUntil(d *Dialog) time.Time {
	t := m.now.Add(leaseTTL)
	if t.After(d.Expires) {
		return d.Expires
	}
	return t
}

func (m *change) validDialog(d *Dialog, l contract.Lease, n *Node) bool {
	return m.dialogReady(d, n) && d.ID == l.Job && (d.State == "LEASED" || d.State == "RUNNING") && d.Until.After(m.now) && l.Fence == 1 && same(m.Grants[d.ID], scopeHash("dialog", l.Grant))
}

func (m *change) pulseDialog(d *Dialog, l contract.Lease, n *Node) (Result, error) {
	if !m.validDialog(d, l, n) {
		return nil, denied
	}
	if d.State != "RUNNING" {
		d.State = "RUNNING"
		m.emit(d.Project, d.ID, "message.running", "Het lokale programma beantwoordt een vraag.")
	}
	d.Until = m.dialogUntil(d)
	return Result{"state": d.State, "until": d.Until}, nil
}

func (m *change) finishDialog(d *Dialog, r contract.Result, n *Node) (Result, error) {
	if !m.validDialog(d, r.Lease, n) || d.State != "RUNNING" || r.Browser != nil || r.Local != nil || r.Image != nil || r.Files != nil || r.Artifact != nil || r.Digest != "" || r.Checks != nil || r.RetryAfter != 0 {
		return nil, denied
	}
	a := r.Reply
	if r.Fault == "TEST_FAILED" && a == nil {
		m.closeDialog(d, "FAILED", nil)
	} else {
		if r.Fault != "" || a == nil || a.Program != d.Program || a.Question != d.ID || a.SHA != d.SHA || a.Duration < 1 || a.Duration > dialogTTL.Milliseconds() ||
			!artifact.SafeText(a.Text, 520) || strings.ContainsAny(a.Text, "<>") || strings.IndexFunc(a.Text, unicode.IsControl) >= 0 || utf8.RuneCountInString(strings.TrimSpace(a.Text)) < 8 || utf8.RuneCountInString(a.Text) > 180 {
			return nil, denied
		}
		m.closeDialog(d, "SUCCEEDED", a)
	}
	return Result{"state": d.State}, m.err
}

func (m *change) closeDialog(d *Dialog, status string, reply *contract.MessageReply) {
	if m.err != nil {
		return
	}
	x, e := m.readDialog(d, d.ID)
	if e != nil {
		m.err = e
		return
	}
	a := dialogProof{Material: d.Program.DialogDigest(), Schema: dialogSchema, Project: d.Project, Question: d.ID, TextHash: artifact.Hash([]byte(x.Text)), Previous: x.Previous, SHA: d.SHA, Worker: d.Worker, Program: d.Program, Status: status, At: m.now}
	switch status {
	case "SUCCEEDED":
		a.Text = reply.Text
		a.Duration = reply.Duration
	case "CANCELED":
		a.Text = "De vraag is gestopt. Een later antwoord wordt geweigerd."
	case "EXPIRED":
		a.Text = "De tijd, bronversie of verbinding is gewijzigd. Stel je vraag opnieuw."
	default:
		a.Text = "Het programma gaf geen bruikbaar antwoord. Stel een kortere vraag of probeer het later opnieuw."
	}
	m.putLinked(d.Project, d.ID, d.SHA, "antwoord.json", func(id string) []byte { a.ID = id; return artifact.JSON(a) })
	d.State = status
	delete(m.Dialogs, d.ID)
	delete(m.Grants, d.ID)
	m.emit(d.Project, d.ID, "message.answered", "Lokale projectvraag afgesloten.")
}

func (m *change) cancelDialog(project string, in CancelDialog) (Result, error) {
	d := m.Dialogs[in.ID]
	if d == nil || d.Project != project || d.SHA != in.SHA {
		return nil, denied
	}
	m.closeDialog(d, "CANCELED", nil)
	return Result{"id": d.ID, "state": d.State}, m.err
}

func (m *change) reconcileDialogs() bool {
	changed := false
	for _, d := range m.Dialogs {
		if !m.dialogReady(d, m.Nodes[d.Worker]) || (d.State != "QUEUED" && !d.Until.After(m.now)) {
			m.closeDialog(d, "EXPIRED", nil)
			changed = true
		}
	}
	return changed
}
