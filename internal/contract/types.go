// Package contract bevat de versiegebonden berichten voor de uitgaande workerverbinding.
package contract

import (
	"studio.local/lds/internal/artifact"
	"time"
)

const Version = "0.1.0"

// WorkerVersion is onafhankelijk van de beheerlaag. De vorige worker gebruikt hetzelfde draadprotocol.
const WorkerVersion = "0.1.1"
const PreviousWorker = "0.1.0"
const Schema = "lds.worker/v1"

type Target struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Profile  string   `json:"profile"`
	State    string   `json:"state"`
	Reason   string   `json:"reason"`
	Required []string `json:"required"`
}

var Targets = []Target{
	{"web", "Webapp", "linux-docker-amd64", "EXPERIMENTAL", "Statische HTML, CSS en JavaScript. Alleen het vastgelegde webrecept.", []string{"html", "koppelingen", "herbouw", "review"}},
	{"windows", "Windows", "windows-x64", "BLOCKED", "Een gelicentieerde, interactieve Windows-test-VM ontbreekt.", []string{"installatie", "start", "ui", "upgrade", "verwijderen"}},
	{"truenas", "TrueNAS-app", "truenas-lab", "BLOCKED", "De installatieproef in een VM levert geen algemene bouwwerker voor TrueNAS-projecten.", []string{"wizard", "upgrade", "herstel", "verwijderen"}},
	{"os", "House TV OS", "linux-os", "EXTERNAL_REQUIRED", "Volledige besturingssysteemtest en aparte beeld- en geluidsmetingen vereist.", []string{"uefi", "rollback", "cec", "hdr", "av1", "stand-by"}},
	{"android", "Android", "android", "BLOCKED", "Voor eigen projecten is een afzonderlijke Android-bouwwerker met emulator vereist.", []string{"apk", "emulator"}},
	{"macos", "iOS en macOS", "external-macos", "EXTERNAL_REQUIRED", "Externe Apple-hardware met Xcode en ondertekening vereist.", []string{"xcode", "simulator", "apparaat"}},
	{"linux", "Linux en API", "linux-heavy", "BLOCKED", "Uitvoerbare projectcode vereist een geïsoleerde bouw-VM.", []string{"unit", "integratie", "pakket"}},
	{"node", "Node-project", "linux-docker-amd64", "BLOCKED", "Afhankelijkheden en bouwscripts zijn nog niet goedgekeurd.", []string{"lockfile", "test", "build"}},
	{"render", "Renderwerk", "render", "EXTERNAL_REQUIRED", "Aparte renderworker met quotum vereist.", []string{"render", "beeldcontrole"}},
	{"firmware", "Firmware", "testbridge", "EXTERNAL_REQUIRED", "Fysieke validatie met toestemming vereist.", []string{"hardware", "herstel"}},
	{"bron", "Bronarchief", "geen", "BLOCKED", "Kies een getoetst manifest voor deze bron.", []string{"manifest"}},
}

func LookupTarget(id string) (Target, bool) {
	for _, t := range Targets {
		if t.ID == id {
			return t, true
		}
	}
	return Target{}, false
}

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

const RunnerVersion = "13.3.0-lds.1"
const RunnerDigest = "6c0811d438454fa1bad41a4e354fd564a28e7764dba37f4a67ea820f99d6d14f"

type Probe struct {
	ID    string    `json:"id"`
	UUID  string    `json:"uuid"`
	Token string    `json:"token"`
	Until time.Time `json:"until"`
}

type Pair struct {
	Browser    string   `json:"browser_contract,omitempty"`
	Binary     string   `json:"worker_sha256,omitempty"`
	Invitation string   `json:"invitation,omitempty"`
	Program    *Program `json:"program,omitempty"`
	Native     string   `json:"native,omitempty"`
	Code       string   `json:"code"`
	Role       string   `json:"role"`
	Schema     string   `json:"schema"`
	Version    string   `json:"version"`
}
type Credential struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}
type Feedback struct {
	Job      string `json:"job_id"`
	SHA      string `json:"commit"`
	Evidence string `json:"evidence"`
	Summary  string `json:"summary"`
}
type Image struct {
	Name    string `json:"name"`
	Digest  string `json:"digest"`
	Archive string `json:"archive_sha256"`
	Config  string `json:"config_sha256"`
	Runtime string `json:"runtime_sha256"`
	SBOM    string `json:"sbom_sha256"`
	Script  string `json:"script,omitempty"`
	Version string `json:"template"`
}

// DialogContext bevat uitsluitend de ene beurt die de eigenaar zelf kiest.
type DialogContext struct {
	Question string `json:"question"`
	Reply    string `json:"reply"`
}

type MessageReply struct {
	Program  Program `json:"program"`
	Duration int64   `json:"duration_ms"`
	Question string  `json:"question"`
	SHA      string  `json:"commit"`
	Text     string  `json:"text"`
}

type Claim struct {
	Fields       []Field        `json:"fields,omitempty"`
	Reading      *Reading       `json:"reading,omitempty"`
	Previous     *DialogContext `json:"previous,omitempty"`
	Browser      string         `json:"browser_contract,omitempty"`
	Program      *Program       `json:"program,omitempty"`
	Design       *Design        `json:"design,omitempty"`
	Requirements []string       `json:"requirements,omitempty"`
	DesignHash   string         `json:"design_sha256,omitempty"`
	BuildImage   bool           `json:"build_image,omitempty"`
	Image        *Image         `json:"image,omitempty"`
	Delegate     bool           `json:"delegate,omitempty"`
	Feedback     []Feedback     `json:"feedback,omitempty"`
	Schema       string         `json:"schema"`
	Project      string         `json:"project"`
	Name         string         `json:"name"`
	Goal         string         `json:"goal"`
	Task         string         `json:"task"`
	Kind         string         `json:"kind"`
	Recipe       string         `json:"recipe"`
	Prompt       string         `json:"prompt"`
	SHA          string         `json:"commit"`
	Files        artifact.Files `json:"files"`
	Artifact     []byte         `json:"artifact,omitempty"`
	Digest       string         `json:"digest,omitempty"`
	Lease
}
type Lease struct {
	Job   string    `json:"job_id"`
	Fence int64     `json:"fence"`
	Grant string    `json:"grant"`
	Until time.Time `json:"until"`
}
type Result struct {
	Readback *Readback     `json:"readback,omitempty"`
	Reply    *MessageReply `json:"reply,omitempty"`
	Browser  *BrowserProof `json:"browser,omitempty"`
	Local    *LocalResult  `json:"local,omitempty"`
	Image    *Image        `json:"image,omitempty"`
	Lease
	Files      artifact.Files `json:"files,omitempty"`
	Artifact   []byte         `json:"artifact,omitempty"`
	Digest     string         `json:"digest,omitempty"`
	Checks     []Check        `json:"checks,omitempty"`
	Summary    string         `json:"summary"`
	Fault      string         `json:"fault,omitempty"`
	RetryAfter int            `json:"retry_after,omitempty"`
}
type Pulse struct {
	Schema  string `json:"schema"`
	Ready   bool   `json:"ready"`
	Running *Lease `json:"running,omitempty"`
}
type Capacity struct {
	CPU         int    `json:"cpu"`
	FreeMB      int    `json:"free_mb"`
	AvailableMB int    `json:"disk_mb"`
	Health      string `json:"health"`
}
