package studio

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/runtimecheck"
)

type Fault struct {
	Code    int
	Message string
}

func (f *Fault) Error() string { return f.Message }
func invalid(s string) error   { return &Fault{http.StatusBadRequest, s} }
func conflict(s string) error  { return &Fault{http.StatusConflict, s} }

var denied = &Fault{http.StatusForbidden, "Onvoldoende rechten of verlopen bevoegdheid"}
var missing = &Fault{http.StatusNotFound, "Onderdeel niet gevonden"}
var loginRequired = &Fault{http.StatusUnauthorized, "Meld je opnieuw aan"}
var unchanged = errors.New("geen wijzigingen")

type Actor struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Project string `json:"project"`
}

func (a Actor) Owner() bool        { return a.Role == "owner" }
func (a Actor) Can(id string) bool { return a.Owner() || id != "" && a.Project == id }

type Project struct {
	Starter      *contract.Starter `json:"starter,omitempty"`
	LastPush     time.Time         `json:"last_push"`
	OriginID     string            `json:"origin_id,omitempty"`
	OriginCommit string            `json:"origin_commit,omitempty"`
	Staging      string            `json:"staging,omitempty"`
	Versions     []SourceVersion   `json:"versions,omitempty"`
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Target       string            `json:"target"`
	Source       string            `json:"source"`
	Base         string            `json:"base"`
	SHA          string            `json:"sha"`
	Branch       string            `json:"branch"`
	Git          string            `json:"git"`
	Digest       string            `json:"digest"`
	Created      time.Time         `json:"created"`
	Updated      time.Time         `json:"updated"`
	Files        []string          `json:"files"`
}
type Intent struct {
	ID    string    `json:"id"`
	Text  string    `json:"text"`
	Until time.Time `json:"until"`
}
type Goal struct {
	Fields          []contract.Field       `json:"fields,omitempty"`
	BrowserContract string                 `json:"browser_contract,omitempty"`
	Browser         *contract.BrowserProof `json:"browser,omitempty"`
	Proposal        *PlanRef               `json:"proposal,omitempty"`
	Duo             *Duo                   `json:"duo,omitempty"`
	Design          *contract.Design       `json:"design,omitempty"`
	Editing         *contract.Editing      `json:"editing,omitempty"`
	Extra           []string               `json:"extra,omitempty"`
	BuildImage      bool                   `json:"build_image,omitempty"`
	Image           *contract.Image        `json:"image,omitempty"`
	Runtime         string                 `json:"runtime_object,omitempty"`
	Advice          bool                   `json:"advice"`
	Intent          *Intent                `json:"intent,omitempty"`
	RequireReview   bool                   `json:"require_review"`
	Author          string                 `json:"author"`
	Reviews         map[string]Finding     `json:"reviews,omitempty"`
	ID              string                 `json:"id"`
	Project         string                 `json:"project"`
	Prompt          string                 `json:"prompt"`
	Recipe          string                 `json:"recipe"`
	Requirements    []string               `json:"requirements"`
	Plan            []string               `json:"plan"`
	State           string                 `json:"state"`
	Reason          string                 `json:"reason,omitempty"`
	Base            string                 `json:"base"`
	SHA             string                 `json:"sha"`
	Created         time.Time              `json:"created"`
	Deadline        time.Time              `json:"deadline"`
	MaxRequests     int                    `json:"max_requests"`
	Used            int                    `json:"used"`
	Artifact        string                 `json:"artifact,omitempty"`
	Digest          string                 `json:"digest,omitempty"`
	Approval        string                 `json:"approval,omitempty"`
}
type Job struct {
	Program     *contract.Program `json:"program,omitempty"`
	LastFault   string            `json:"last_fault,omitempty"`
	ToolUntil   time.Time         `json:"tool_until"`
	ID          string            `json:"id"`
	Goal        string            `json:"goal"`
	Project     string            `json:"project"`
	Parent      string            `json:"parent,omitempty"`
	Depth       int               `json:"depth"`
	Kind        string            `json:"kind"`
	Label       string            `json:"label"`
	Role        string            `json:"role"`
	State       string            `json:"state"`
	Reason      string            `json:"reason"`
	Depends     []string          `json:"depends"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	Attempts    int               `json:"attempts"`
	Priority    int               `json:"priority"`
	Worker      string            `json:"worker,omitempty"`
	Runner      string            `json:"runner,omitempty"`
	Fence       int64             `json:"fence"`
	Until       time.Time         `json:"until"`
	ReadyAt     time.Time         `json:"ready_at"`
	Created     time.Time         `json:"created"`
	Updated     time.Time         `json:"updated"`
	Checks      []contract.Check  `json:"checks"`
	Evidence    string            `json:"evidence,omitempty"`
	SHA         string            `json:"sha,omitempty"`
}

func (j *Job) Terminal() bool {
	return slices.Contains([]string{"SUCCEEDED", "FAILED", "CANCELED", "BLOCKED"}, j.State)
}
func (j *Job) Live() bool { return j.State == "RUNNING" || j.State == "LEASED" }

type Node struct {
	Browser  string            `json:"browser_contract,omitempty"`
	Binary   string            `json:"worker_sha256,omitempty"`
	Program  *contract.Program `json:"program,omitempty"`
	Native   string            `json:"native,omitempty"`
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Role     string            `json:"role"`
	Project  string            `json:"project,omitempty"`
	State    string            `json:"state"`
	LastSeen time.Time         `json:"last_seen"`
	Version  string            `json:"version,omitempty"`
	Expires  time.Time         `json:"expires"`
}
type Runner struct {
	Native      bool      `json:"native"`
	Probe       string    `json:"probe,omitempty"`
	ProbeCommit string    `json:"probe_commit,omitempty"`
	ProbeRun    int64     `json:"probe_run,omitempty"`
	ProbeUntil  time.Time `json:"probe_until"`
	Cleaned     bool      `json:"cleaned"`
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Project     string    `json:"project"`
	Node        string    `json:"node"`
	Profile     string    `json:"profile"`
	State       string    `json:"state"`
	Ephemeral   bool      `json:"ephemeral"`
	Used        int       `json:"used"`
	CPU         int       `json:"cpu"`
	Memory      int       `json:"memory"`
	Job         string    `json:"job,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	Created     time.Time `json:"created"`
	ForgeID     int64     `json:"forge_id,omitempty"`
}
type Approval struct {
	Stage      *StagePlan `json:"stage,omitempty"`
	ID         string     `json:"id"`
	Project    string     `json:"project"`
	Goal       string     `json:"goal"`
	Operation  string     `json:"operation"`
	Target     string     `json:"target"`
	Impact     string     `json:"impact"`
	Hash       string     `json:"arguments_hash"`
	Actor      string     `json:"actor"`
	ApprovedBy string     `json:"approved_by,omitempty"`
	Status     string     `json:"status"`
	Reason     string     `json:"reason,omitempty"`
	Expires    time.Time  `json:"expires"`
}
type Release struct {
	Install        *contract.InstallProfile `json:"install_profile,omitempty"`
	Image          *contract.Image          `json:"image,omitempty"`
	Runtime        string                   `json:"runtime_object,omitempty"`
	Signature      string                   `json:"signature,omitempty"`
	EvidenceDigest string                   `json:"evidence_digest"`
	ForgeStatus    string                   `json:"forge_status"`
	ForgeID        int64                    `json:"forge_id,omitempty"`
	ID             string                   `json:"id"`
	Project        string                   `json:"project"`
	Goal           string                   `json:"goal"`
	Version        string                   `json:"version"`
	SHA            string                   `json:"sha"`
	Digest         string                   `json:"digest"`
	Artifact       string                   `json:"artifact"`
	SBOM           string                   `json:"sbom"`
	Evidence       string                   `json:"evidence"`
	Approval       string                   `json:"approval"`
	Created        time.Time                `json:"created"`
}
type Pressure struct {
	Mode      string            `json:"mode"`
	Reason    string            `json:"reason"`
	HighSince time.Time         `json:"high_since"`
	CoolSince time.Time         `json:"cool_since"`
	Last      time.Time         `json:"last"`
	Metrics   contract.Capacity `json:"metrics"`
}
type Public struct {
	Dialogs     map[string]*Dialog     `json:"dialogs"`
	Tickets     map[string]*Ticket     `json:"tickets"`
	SigningKey  string                 `json:"signing_key,omitempty"`
	Deployments map[string]*Deployment `json:"deployments"`
	Projects    map[string]*Project    `json:"projects"`
	Goals       map[string]*Goal       `json:"goals"`
	Jobs        map[string]*Job        `json:"jobs"`
	Nodes       map[string]*Node       `json:"nodes"`
	Runners     map[string]*Runner     `json:"runners"`
	Approvals   map[string]*Approval   `json:"approvals"`
	Releases    map[string]*Release    `json:"releases"`
	Stopped     bool                   `json:"stopped"`
	Pressure    Pressure               `json:"pressure"`
}
type State struct {
	Public
	Terminals       map[string]*terminal
	RuntimeChecks   map[string]runtimecheck.Record
	DisabledImports map[string]bool
	Grants          map[string]string
	Keys            map[string]string
	Nonces          map[string]string
	OperationKeys   map[string]string
}

func fresh() *State {
	return &State{Terminals: map[string]*terminal{}, RuntimeChecks: map[string]runtimecheck.Record{}, DisabledImports: map[string]bool{}, Public: Public{Dialogs: map[string]*Dialog{}, Tickets: map[string]*Ticket{}, Deployments: map[string]*Deployment{}, Projects: map[string]*Project{}, Goals: map[string]*Goal{}, Jobs: map[string]*Job{}, Nodes: map[string]*Node{}, Runners: map[string]*Runner{}, Approvals: map[string]*Approval{}, Releases: map[string]*Release{}, Pressure: Pressure{Mode: "NORMAL"}}, Grants: map[string]string{}, Keys: map[string]string{}, Nonces: map[string]string{}, OperationKeys: map[string]string{}}
}
func (s *State) View(a Actor) Public {
	if a.Owner() {
		return s.Public
	}
	v := fresh().Public
	v.Stopped = s.Stopped
	v.SigningKey = s.SigningKey
	for _, d := range s.Dialogs {
		if a.Can(d.Project) {
			v.Dialogs[d.ID] = d
		}
	}
	if p := s.Projects[a.Project]; p != nil {
		v.Projects[p.ID] = p
	}
	for _, g := range s.Goals {
		if a.Can(g.Project) {
			v.Goals[g.ID] = g
		}
	}
	for _, j := range s.Jobs {
		if a.Can(j.Project) {
			v.Jobs[j.ID] = j
		}
	}
	for _, t := range s.Tickets {
		if a.Can(t.Project) {
			v.Tickets[t.ID] = t
		}
	}
	for _, d := range s.Deployments {
		if a.Can(d.Project) {
			v.Deployments[d.ID] = d
		}
	}
	for _, r := range s.Releases {
		if a.Can(r.Project) {
			v.Releases[r.ID] = r
		}
	}
	for _, ap := range s.Approvals {
		if a.Can(ap.Project) {
			v.Approvals[ap.ID] = ap
		}
	}
	return v
}
func (s *State) PressureUpdate(c contract.Capacity, now time.Time) error {
	if c.CPU < 0 || c.CPU > 100 || c.FreeMB < 0 || c.AvailableMB < 0 || !slices.Contains([]string{"ok", "alarm"}, c.Health) {
		return invalid("Onbekende capaciteitsmeting")
	}
	p := &s.Pressure
	p.Last = now
	p.Metrics = c
	if c.Health == "alarm" || c.CPU > 90 || c.FreeMB < 1024 || c.AvailableMB < 1024 {
		p.Mode = "STOP"
		p.Reason = "Gezondheidsalarm of onvoldoende vrije capaciteit"
		p.CoolSince = time.Time{}
		return nil
	}
	if c.CPU > 75 || c.FreeMB < 4096 || c.AvailableMB < 4096 {
		if p.HighSince.IsZero() {
			p.HighSince = now
		}
		p.CoolSince = time.Time{}
		if p.Mode != "STOP" && (now.Sub(p.HighSince) >= 2*time.Minute || c.FreeMB < 4096 || c.AvailableMB < 4096) {
			p.Mode = "DRAIN"
			p.Reason = "Zware builds uitgesteld"
		}
		return nil
	}
	p.HighSince = time.Time{}
	if c.CPU < 65 && c.FreeMB >= 5120 && c.AvailableMB >= 5120 {
		if p.CoolSince.IsZero() {
			p.CoolSince = now
		}
		if now.Sub(p.CoolSince) >= time.Minute {
			p.Mode = "NORMAL"
			p.Reason = ""
		}
	} else {
		p.CoolSince = time.Time{}
	}
	return nil
}

func scopeHash(parts ...string) string { return artifact.Hash(artifact.JSON(parts)) }
