package studio

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/gitstore"
	"studio.local/lds/internal/webimage"
	"studio.local/lds/internal/worker"
)

type ImportRequest struct {
	Starter  string         `json:"starter,omitempty"`
	SourceID string         `json:"source_id"`
	Commit   string         `json:"commit"`
	Name     string         `json:"name"`
	Target   string         `json:"target"`
	Archive  []byte         `json:"archive"`
	Files    artifact.Files `json:"files"`
	Confirm  bool           `json:"confirm"`
}

func (m *change) Import(in ImportRequest) (Result, error) {
	if m.Stopped {
		return nil, denied
	}
	in.Name = strings.TrimSpace(in.Name)
	if !artifact.SafeText(in.Name, 90) || strings.ContainsAny(in.Name, "\r\n\t") {
		return nil, invalid("Kies een korte projectnaam zonder gevoelige informatie")
	}
	if len(m.Projects) >= 100 {
		return nil, conflict("Projectlimiet van dit lab bereikt")
	}
	if !in.Confirm {
		return nil, invalid("Bevestig het voorgestelde manifest")
	}
	var starter *contract.Starter
	if in.Starter != "" {
		starter = contract.LookupStarter(in.Starter)
		if starter == nil || in.Target != "web" || in.Files != nil || len(in.Archive) > 0 || in.SourceID != "" {
			return nil, invalid("Kies één bekend sjabloon voor een nieuw webproject")
		}
	}
	f := in.Files
	source := "nieuw"
	if len(in.Archive) > 0 {
		if f != nil {
			return nil, invalid("Kies één importbron")
		}
		var e error
		f, e = artifact.Unpack(in.Archive)
		if e != nil {
			return nil, invalid(e.Error())
		}
		source = "zip"
	} else if f != nil {
		source = "bestanden"
		if err := f.Validate(); err != nil {
			return nil, invalid(err.Error())
		}
	}
	if f == nil {
		f = artifact.Files{"README.md": "# " + in.Name + "\n\nLokale ontwikkelversie.\n"}
	}
	if in.Target == "" {
		in.Target = f.Detect()
	}
	t, ok := contract.LookupTarget(in.Target)
	if !ok {
		return nil, invalid("Onbekend platform")
	}
	if t.ID == "web" {
		if _, ok := f["lds.project.json"]; !ok {
			f["lds.project.json"] = string(artifact.JSON(artifact.Recipe())) + "\n"
		}
		if e := f.CheckManifest(); e != nil {
			return nil, invalid(e.Error())
		}
	}
	if e := f.Validate(); e != nil {
		return nil, invalid(e.Error())
	}
	if starter != nil {
		f["sjabloon.json"] = string(artifact.JSON(starter)) + "\n"
		f["README.md"] = fmt.Sprintf("# %s\n\n%s\n\n## Opzet\n\n%s, versie %s. Voor statisch web op het profiel %s.\n\nOpen de werkruimte, pas de velden aan en start de opdracht. Na de bouw open je index.html. Voeg een regel toe, zoek op de eerste veldnaam en controleer de totalen. Wijzig daarna de regel en probeer een gegevenskopie. Gegevens blijven alleen in het venster. Bewaar een kopie voordat je het sluit.\n\nGebruik alleen testgegevens. Er is geen licentie voor verdere verspreiding vastgesteld.\n", in.Name, starter.Goal, starter.Name, starter.Version, starter.Profile)
		if e := f.Validate(); e != nil {
			return nil, invalid(e.Error())
		}
	}
	p := &Project{Starter: starter, ID: artifact.ID(), Name: in.Name, Target: t.ID, Source: source, Created: m.now, Updated: m.now, Branch: "main", Files: f.Names(), Digest: f.Digest()}
	if e := m.service.Git.Init(m.ctx, p.ID); e != nil {
		return nil, e
	}
	sha, e := m.service.Git.Commit(m.ctx, p.ID, "", "main", f, m.now)
	if e != nil {
		return nil, e
	}
	p.SHA = sha
	p.Base = sha
	p.remember("begin", "", "")
	m.Projects[p.ID] = p
	m.emit(p.ID, p.ID, "project.created", "Bron gecontroleerd en lokaal vastgelegd")
	m.sync(p, p.ID)
	return Result{"id": p.ID, "commit": sha, "state": p.Git}, nil
}
func (m *change) sync(p *Project, job string) {
	p.Git = "LOCAL"
	if m.service.Forge != nil {
		p.Git = "PENDING"
		m.enqueue(p.ID, job, p.Branch, p.SHA, "git.sync")
	}
}
func (m *change) RetrySync(id string) (Result, error) {
	p := m.Projects[id]
	if p == nil {
		return nil, missing
	}
	if p.Git != "BLOCKED" || m.service.Forge == nil {
		return nil, conflict("Geen vastgelopen synchronisatie")
	}
	m.sync(p, p.ID)
	return Result{"id": p.ID, "state": p.Git}, nil
}

type GoalRequest struct {
	Fields        []contract.Field `json:"fields,omitempty"`
	Browser       bool             `json:"browser"`
	PlanSHA       string           `json:"plan_sha256,omitempty"`
	Duo           *Duo             `json:"duo,omitempty"`
	BuildImage    bool             `json:"build_image"`
	Advice        bool             `json:"advice"`
	RequireReview bool             `json:"require_review"`
	Project       string           `json:"project"`
	Prompt        string           `json:"goal"`
	Recipe        string           `json:"recipe"`
	Budget        int              `json:"budget"`
	MaxRequests   int              `json:"max_requests"`
	Minutes       int              `json:"minutes"`
	Provider      string           `json:"provider"`
	Base          string           `json:"commit"`
	Requirements  []string         `json:"requirements"`
}
type phase struct {
	kind, label, role string
	needs             []int
}

var plan = []phase{
	{"analyse", "Bron en eisen", "maker", nil},
	{"implementatie", "Taakversie", "maker", []int{0}},
	{"bouw", "Webpakket", "ci", []int{1}},
	{"verificatie", "Tests en herbouw", "ci", []int{2}},
	{"review", "Regelcontrole", "audit", []int{3}},
}

// Een opdracht mag beginnen met één los commandowoord. Paden en tekst in het
// midden van een zin blijven letterlijk bewaard. Er wordt geen shell gestart.
func goalText(s string) string {
	s = strings.TrimSpace(s)
	word := s
	if i := strings.IndexFunc(s, unicode.IsSpace); i >= 0 {
		word = s[:i]
	}
	if word == "/doel" || word == "/goal" {
		return strings.TrimSpace(s[len(word):])
	}
	return s
}

func (m *change) Goal(in GoalRequest) (Result, error) { return m.planGoal(in, false) }

// Een voorstel gebruikt dezelfde controles als de planning. Bij een zuivere
// voorinzage rolt scopedChange de volledige tijdelijke toestand terug.
func (m *change) planGoal(in GoalRequest, preview bool) (Result, error) {
	if preview && in.PlanSHA != "" {
		return nil, invalid("Vraag een vers voorstel aan zonder eerdere planhash")
	}
	p := m.Projects[in.Project]
	if p == nil {
		return nil, missing
	}
	if m.Stopped {
		return nil, conflict("Noodstop actief")
	}
	if in.Budget != 0 || in.Provider != "" && in.Provider != "lokaal" {
		return nil, denied
	}
	if in.Base != "" && p.SHA != in.Base {
		return nil, conflict("De bron is intussen gewijzigd")
	}
	if !artifact.SafeText(in.Prompt, 1800) || len(in.Requirements) > 12 {
		return nil, invalid("Geef een afgebakend doel zonder gevoelige informatie")
	}
	in.Prompt = goalText(in.Prompt)
	if in.Prompt == "" {
		return nil, invalid("Schrijf na /doel of /goal wat je wilt maken")
	}
	if len(in.Requirements) == 0 {
		in.Requirements = []string{in.Prompt}
	}
	for _, r := range in.Requirements {
		if !artifact.SafeText(r, 1800) {
			return nil, invalid("Ongeldige eis")
		}
	}
	if in.MaxRequests == 0 {
		in.MaxRequests = 16
	}
	if in.Minutes == 0 {
		in.Minutes = 60
	}
	if in.Minutes < 1 || in.Minutes > 720 || in.MaxRequests < 5 || in.MaxRequests > 64 {
		return nil, invalid("Kies 1–720 minuten en 5–64 taakpogingen")
	}
	if in.BuildImage && (p.Target != "web" || !webimage.Available()) {
		return nil, invalid("Het OCI-recept vereist een webproject en een ingebouwde webdienst")
	}
	if in.Advice && in.MaxRequests < 7 {
		return nil, invalid("Voor een extra bronadvies zijn minstens zeven taakpogingen nodig")
	}
	if in.Recipe == "" {
		msg := strings.ToLower(in.Prompt)
		switch {
		case p.Source != "nieuw":
			in.Recipe = "bestaand"
		case len(in.Fields) > 0:
			in.Recipe = "register"
		case strings.Contains(msg, "teller"):
			in.Recipe = "teller"
		case strings.Contains(msg, "taken"):
			in.Recipe = "taken"
		default:
			in.Recipe = "pagina"
		}
	}
	if !slices.Contains([]string{"bestaand", "pagina", "taken", "teller", "register"}, in.Recipe) {
		return nil, invalid("Onbekend bouwrecept")
	}
	if err := contract.CheckFields(in.Recipe, in.Fields); err != nil {
		return nil, invalid(err.Error())
	}
	if in.Recipe == "register" && p.Target != "web" {
		return nil, invalid("Formulier en lijst vereist een nieuw webproject")
	}
	if p.Source != "nieuw" && in.Recipe != "bestaand" {
		return nil, invalid("Gebruik voor import een ongewijzigde bron")
	}
	for _, other := range m.Goals {
		if other.Project == p.ID && (other.State == "WAITING_REVIEW" || other.State == "WAITING_APPROVAL") {
			return nil, conflict("Rond de beoordeling eerst af of stop de vorige opdracht")
		}
	}
	if len(m.Goals) >= 500 {
		return nil, conflict("Limiet van deze werkplaats bereikt")
	}
	g := &Goal{Fields: slices.Clone(in.Fields), BuildImage: in.BuildImage, Advice: in.Advice, RequireReview: in.RequireReview, Author: m.actor, ID: artifact.ID(), Project: p.ID, Prompt: in.Prompt, Recipe: in.Recipe, Requirements: in.Requirements, Base: p.SHA, SHA: p.SHA, State: "QUEUED", Created: m.now, Deadline: m.now.Add(time.Duration(in.Minutes) * time.Minute), MaxRequests: in.MaxRequests}
	if in.Browser {
		if p.Target != "web" || p.Source != "nieuw" || contract.BrowserSteps(g.Recipe) == nil {
			return nil, invalid("De browserproef vereist een ingebouwd webrecept")
		}
		g.BrowserContract = contract.BrowserContract()
		if !m.browserAvailable(p.ID, g.BrowserContract) {
			return nil, conflict("Koppel een controleworker met het actuele browserprofiel")
		}
	}
	m.Goals[g.ID] = g
	target, _ := contract.LookupTarget(p.Target)
	if in.Duo != nil && p.Target != "web" {
		return nil, denied
	}
	if p.Target != "web" {
		g.State = "BLOCKED"
		g.Reason = target.Reason
	} else {
		for i, s := range plan {
			j := &Job{ID: artifact.ID(), Goal: g.ID, Project: p.ID, Kind: s.kind, Label: s.label, Role: s.role, State: "QUEUED", Created: m.now, Updated: m.now, ReadyAt: m.now, Priority: 10 - i}
			for _, dep := range s.needs {
				j.Depends = append(j.Depends, g.Plan[dep])
			}
			g.Plan = append(g.Plan, j.ID)
			m.Jobs[j.ID] = j
		}
		if e := m.planDuo(g, in.Duo); e != nil {
			return nil, e
		}
	}
	doc := m.proposal(p, g)
	content := artifact.JSON(doc)
	digest := artifact.Hash(content)
	if preview {
		return Result{"plan": doc, "sha256": digest}, unchanged
	}
	if in.PlanSHA != "" && in.PlanSHA != digest {
		return nil, conflict("Het voorstel is gewijzigd. Bekijk het nieuwe uitvoeringsplan vóór de start.")
	}
	g.Proposal = &PlanRef{ID: m.put(p.ID, g.ID, g.Base, "plan.json", content), SHA256: digest, Previewed: in.PlanSHA != ""}
	if g.State == "BLOCKED" {
		m.emit(p.ID, g.ID, "goal.blocked", g.Reason)
		return Result{"id": g.ID, "state": g.State}, nil
	}
	if g.Duo != nil {
		m.emit(g.Project, g.ID, "goal.local", "Twee lokale programma’s gekozen. Alleen de opdracht en eisen worden als invoer gebruikt.")
	}
	m.emit(p.ID, g.ID, "goal.created", fmt.Sprintf("Plan aangemaakt met %d taken en een menselijke uitgiftecontrole", len(g.Plan)+len(g.Extra)))
	return Result{"id": g.ID, "job_id": g.Plan[0], "state": g.State}, nil
}

// Alleen een bytegelijk resultaat van dit recept mag als beheerde webapp worden
// opgenomen en later als interactieve preview worden geopend.
func (g *Goal) regenerate(p *Project, f artifact.Files) (artifact.Files, error) {
	return worker.Generate(contract.Claim{Fields: g.Fields, Design: g.Design, Name: p.Name, Prompt: g.Prompt, Recipe: g.Recipe, Files: f})
}
func (m *change) implement(j *Job, g *Goal, in contract.Result) error {
	p := m.Projects[g.Project]
	if p.SHA != g.Base {
		return gitstore.ErrConflict
	}
	if e := in.Files.Validate(); e != nil {
		return invalid(e.Error())
	}
	f, e := m.service.Git.Files(m.ctx, p.ID, g.Base)
	if e != nil {
		return e
	}
	// Ook een gecompromitteerde maker mag de voorgeschreven uitvoer niet vervangen.
	expected, err := g.regenerate(p, f)
	if err != nil || !maps.Equal(expected, in.Files) || in.Files["index.html"] == "" || in.Files.CheckManifest() != nil {
		return denied
	}
	ref := fmt.Sprintf("lds/%s/%s/%d", g.ID, j.ID, j.Attempts)
	sha, e := m.service.Git.Commit(m.ctx, p.ID, p.SHA, ref, in.Files, j.Updated)
	if e != nil {
		return e
	}
	if len(p.Versions) == 0 {
		p.remember("begin", "", "")
	}
	p.Branch = ref
	p.SHA = sha
	p.Digest = in.Files.Digest()
	p.Files = in.Files.Names()
	p.Updated = m.now
	p.remember("taak", "", g.Base)
	g.SHA = sha
	j.SHA = sha
	m.sync(p, j.ID)
	return nil
}
func (m *change) validateResult(j *Job, g *Goal, r contract.Result) error {
	if !artifact.SafeText(r.Summary, 480) || len(r.Checks) > 10 {
		return invalid("Ongeldige of gevoelige uitvoer")
	}
	for _, ch := range r.Checks {
		if !artifact.SafeText(ch.Name, 60) || !artifact.SafeText(ch.Detail, 250) || ch.Status != "PASS" {
			return invalid("Testuitvoer ontbreekt of is geen PASS")
		}
	}
	if j.Kind != "implementatie" && len(r.Files) > 0 || j.Kind != "bouw" && len(r.Artifact) > 0 {
		return denied
	}
	imageStep := g.BuildImage && (j.Kind == "bouw" || j.Kind == "verificatie" || j.Kind == "review")
	if imageStep != (r.Image != nil) {
		return denied
	}
	if imageStep {
		if !slices.ContainsFunc(r.Checks, func(c contract.Check) bool { return c.Name == "oci" && c.Status == "PASS" }) {
			return invalid("OCI-bewijs ontbreekt")
		}
		if j.Kind != "bouw" && (g.Image == nil || *g.Image != *r.Image) {
			return invalid("OCI-controle wijkt af")
		}
	}
	switch j.Kind {
	case "analyse":
		if g.Advice {
			found := false
			for _, child := range m.Jobs {
				if child.Parent == j.ID && child.State == "SUCCEEDED" && child.Evidence != "" && child.SHA == j.SHA {
					found = true
				}
			}
			if !found {
				return invalid("Het gevraagde bronadvies ontbreekt")
			}
		}
	case "implementatie":
		return m.implement(j, g, r)
	case "bouw":
		if len(r.Artifact) == 0 || len(r.Artifact) > artifact.MaxInput || artifact.Hash(r.Artifact) != r.Digest {
			return invalid("Ontbrekend pakket of afwijkende digest")
		}
		f, e := m.service.Git.Files(m.ctx, j.Project, g.SHA)
		if e != nil {
			return e
		}
		expected, e := worker.Build(f)
		if e != nil || artifact.Hash(expected) != r.Digest {
			return invalid("Pakket komt niet overeen met de taakcommit")
		}
		if g.BuildImage {
			bundle, e := webimage.Build(g.Project, g.SHA, r.Artifact, g.Recipe != "bestaand")
			if e != nil || bundle.Identity != *r.Image {
				return invalid("OCI-archief komt niet overeen met het recept")
			}
			runtime, e := webimage.Runtime()
			if e != nil {
				return e
			}
			g.Image = &bundle.Identity
			g.Runtime = m.put(j.Project, j.ID, g.SHA, "webdienst.tar.gz", runtime)
		}
		g.Artifact = m.put(j.Project, j.ID, g.SHA, "web.zip", r.Artifact)
		g.Digest = r.Digest
	case "verificatie", "review":
		if g.Digest == "" || g.Digest != r.Digest {
			return denied
		}
		body, e := m.blob(j.Project, g.Artifact)
		if e != nil {
			return e
		}
		f, e := artifact.Unpack(body)
		if e != nil {
			return e
		}
		if _, e = worker.Inspect(f); e != nil {
			return invalid("Onafhankelijke verpakkingscontrole mislukt")
		}
		if j.Kind == "review" {
			if j.Worker == m.Jobs[g.Plan[1]].Worker || j.Worker == m.Jobs[g.Plan[2]].Worker {
				return denied
			}
			if review := worker.Audit(f); review.Status != "PASS" || !slices.Contains(r.Checks, review) {
				return invalid("De onafhankelijke controle is niet bevestigd")
			}
		}
	}
	needed := map[string][]string{"analyse": {"manifest"}, "advies": {"context"}, "bouw": {"pakket"}, "verificatie": {"html", "koppelingen", "herbouw"}, "review": {"html", "koppelingen", "herbouw", "review"}}
	for _, name := range needed[j.Kind] {
		if !slices.ContainsFunc(r.Checks, func(c contract.Check) bool { return c.Name == name && c.Status == "PASS" }) {
			return invalid("Verplicht testbewijs ontbreekt")
		}
	}
	return nil
}
func (m *change) approveRequest(g *Goal) {
	if g.Approval != "" {
		return
	}
	if !g.reviewed() {
		g.State = "WAITING_REVIEW"
		g.Reason = "Een projectbeoordelaar moet de functionele eisen afzonderlijk toetsen."
		m.emit(g.Project, g.ID, "review.requested", g.Reason)
		return
	}
	ap := &Approval{ID: artifact.ID(), Project: g.Project, Goal: g.ID, Operation: "release.candidate", Target: g.SHA, Impact: "Testpakket vrijgeven in de werkplaats en de gekoppelde privé-repository. Geen installatie.", Actor: "planner", Status: "PENDING", Expires: m.now.Add(30 * time.Minute)}
	if g.BuildImage {
		ap.Impact += " Inclusief het getoetste Linux-image met bijbehorende softwarelijst."
	}
	if g.Intent != nil {
		if !g.Intent.Until.After(m.now) {
			g.State = "BLOCKED"
			g.Reason = "De termijn van het aangevraagde besluit is verstreken"
			m.emit(g.Project, g.ID, "approval.expired", g.Reason)
			return
		}
		ap.ID = g.Intent.ID
		ap.Expires = g.Intent.Until
		ap.Impact += " Toelichting van de controleur • " + g.Intent.Text
	}
	m.Nonces[ap.ID] = artifact.Random()
	ap.Hash = m.approvalHash(ap, g)
	m.Approvals[ap.ID] = ap
	g.Approval = ap.ID
	g.State = "WAITING_APPROVAL"
	g.Reason = "Menselijke controle van de proefversie nodig"
	m.emit(g.Project, ap.ID, "approval.created", ap.Impact)
}
func (m *change) approvalHash(ap *Approval, g *Goal) string {
	args := []string{ap.Operation, ap.Project, g.ID, ap.Target, g.SHA, g.Artifact, g.Digest, g.Recipe, artifact.Hash(artifact.JSON(m.Trace(g))), ap.Expires.UTC().Format(time.RFC3339Nano), m.Nonces[ap.ID]}
	if g.Fields != nil {
		args = append(args, "formulier", artifact.Hash(artifact.JSON(g.Fields)))
	}
	if g.Proposal != nil {
		args = append(args, "uitvoeringsplan", artifact.Hash(artifact.JSON(g.Proposal)))
	}
	if g.Duo != nil {
		args = append(args, "lokale-redactie", artifact.Hash(artifact.JSON([]any{g.Duo, g.Extra, g.Design, g.Editing})))
	}
	if g.BrowserContract != "" {
		args = append(args, "browserproef", g.BrowserContract, artifact.Hash(artifact.JSON(g.Browser)))
	}
	if g.BuildImage || g.Image != nil {
		args = append(args, "web-oci", g.Runtime, string(artifact.JSON(g.Image)))
	}
	return scopeHash(args...)
}

type Decision struct {
	Approve bool   `json:"approve"`
	Hash    string `json:"arguments_hash"`
	Reason  string `json:"reason"`
}

func (m *change) Decision(id string, in Decision) (Result, error) {
	ap := m.Approvals[id]
	if ap == nil {
		return nil, missing
	}
	if ap.Stage != nil {
		return m.decideStage(ap, in)
	}
	g := m.Goals[ap.Goal]
	if !m.approvable(ap, g, in.Hash) || ap.Status != "PENDING" || m.actor == ap.Actor {
		return nil, denied
	}
	if !artifact.SafeText(in.Reason, 300) {
		return nil, invalid("Leg een korte reden vast")
	}
	ap.ApprovedBy = m.actor
	ap.Reason = in.Reason
	if in.Approve {
		ap.Status = "APPROVED"
		g.Reason = "Akkoord ontvangen. Maak de proefversie."
	} else {
		ap.Status = "DENIED"
		g.State = "BLOCKED"
		g.Reason = "Uitgifte geweigerd"
		delete(m.Nonces, id)
	}
	m.emit(ap.Project, ap.ID, "approval."+strings.ToLower(ap.Status), ap.Reason)
	return Result{"id": id, "status": ap.Status}, nil
}
func (m *change) approvable(ap *Approval, g *Goal, hash string) bool {
	return !m.Stopped && g != nil && g.reviewed() && g.State == "WAITING_APPROVAL" && ap.Operation == "release.candidate" && g.Approval == ap.ID && m.Nonces[ap.ID] != "" && ap.Hash == hash && ap.Hash == m.approvalHash(ap, g) && ap.Expires.After(m.now) && m.Projects[g.Project].SHA == g.SHA && ap.Target == g.SHA
}

type PublishRequest struct {
	Approval string `json:"approval_id"`
	Hash     string `json:"arguments_hash"`
}

func (m *change) Publish(in PublishRequest) (Result, error) {
	ap := m.Approvals[in.Approval]
	if ap == nil {
		return nil, missing
	}
	g := m.Goals[ap.Goal]
	if !m.approvable(ap, g, in.Hash) || ap.Status != "APPROVED" || ap.ApprovedBy != m.actor {
		return nil, denied
	}
	p := m.Projects[g.Project]
	if len(g.Plan) != len(plan) || p.Target != "web" || g.Artifact == "" || p.Git != "SYNCED" && p.Git != "LOCAL" {
		return nil, denied
	}
	tip, e := m.service.Git.Tip(m.ctx, p.ID, p.Branch)
	if e != nil || tip != g.SHA {
		return nil, conflict("De lokale branch wijkt af")
	}
	if m.service.Forge != nil {
		remote, e := m.service.Forge.Overview(m.ctx, p.ID, p.Branch)
		if e != nil || remote.Tip != tip || remote.Main != p.Base || !remote.Protected {
			return nil, conflict("Forgejo bevestigt de getoetste commit niet")
		}
	}
	var proof []Result
	for i, jid := range g.Plan {
		j := m.Jobs[jid]
		if j == nil || j.Kind != plan[i].kind || j.State != "SUCCEEDED" || j.Evidence == "" || i > 0 && j.SHA != g.SHA {
			return nil, denied
		}
		body, e := m.blob(p.ID, j.Evidence)
		if e != nil {
			return nil, e
		}
		proof = append(proof, Result{"job_id": j.ID, "phase": j.Kind, "commit": j.SHA, "worker": j.Worker, "evidence": j.Evidence, "hash": artifact.Hash(body), "checks": j.Checks})
	}
	body, e := m.blob(p.ID, g.Artifact)
	if e != nil || artifact.Hash(body) != g.Digest {
		return nil, conflict("Onjuiste uitgiftedigest")
	}
	f, e := artifact.Unpack(body)
	if e != nil {
		return nil, e
	}
	seq := 1
	for _, r := range m.Releases {
		if r.Project == p.ID {
			seq++
		}
	}
	r := &Release{ID: artifact.ID(), Project: p.ID, Goal: g.ID, Version: fmt.Sprintf("0.1.0-lab.%d", seq), SHA: g.SHA, Digest: g.Digest, Artifact: g.Artifact, Created: m.now, Approval: ap.ID}
	sbom := f.SBOM(p.Name, g.SHA)
	r.SBOM = m.put(p.ID, r.ID, r.SHA, "sbom.json", sbom)
	unknown := []string{"native platformen", "productie"}
	if !g.RequireReview {
		unknown = append(unknown, "afzonderlijke menselijke functieproef")
	}
	vingerafdrukken := map[string]string{}
	for i := range g.Requirements {
		v, ok := g.Reviews[fmt.Sprintf("E%d", i+1)]
		if !ok {
			continue
		}
		raw, err := m.blob(p.ID, v.Evidence)
		if err != nil || !m.matchesReview(g, i, v, raw) {
			return nil, conflict("Functioneel bewijs ontbreekt of wijkt af")
		}
		vingerafdrukken[v.Requirement] = artifact.Hash(raw)
	}
	evidence := Result{"review_hashes": vingerafdrukken, "sbom_sha256": artifact.Hash(sbom), "traceability": m.Trace(g), "schema": "lds.release/v1", "status": "EXPERIMENTAL", "project": p.ID, "goal": g.ID, "requirements": g.Requirements, "commit": g.SHA, "digest": r.Digest, "created": m.now, "version": r.Version, "approval": ap.ID, "approved_by": ap.ApprovedBy, "sbom": r.SBOM, "recipe": artifact.Recipe(), "jobs": proof, "checksums": f.Checksums(), "niet_gecontroleerd": unknown}
	if g.Proposal != nil {
		if _, e := m.checkedPlan(g); e != nil {
			return nil, e
		}
		evidence["proposal"] = g.Proposal
		if g.Fields != nil {
			evidence["fields"] = g.Fields
		}
	}
	if g.BrowserContract != "" {
		if e := m.checkedBrowser(g); e != nil {
			return nil, e
		}
		evidence["browser"] = g.Browser
	} else {
		unknown = append(unknown, "automatische browserproef op de controleworker")
		evidence["niet_gecontroleerd"] = unknown
	}
	if g.Duo != nil {
		dossier, e := m.localProof(g)
		if e != nil {
			return nil, e
		}
		evidence["local_programs"] = dossier
		evidence["design"] = g.Design
		evidence["editing"] = g.Editing
	}
	if g.BuildImage {
		if g.Image == nil || g.Runtime == "" {
			return nil, denied
		}
		layer, err := m.blob(p.ID, g.Runtime)
		if err != nil {
			return nil, err
		}
		if _, err = webimage.Restore(p.ID, g.SHA, body, layer, *g.Image); err != nil {
			return nil, conflict("OCI-bewijs komt niet overeen met de bewaarde laag")
		}
		r.Image = g.Image
		r.Runtime = g.Runtime
		profile := webimage.Profile(*r.Image, r.SHA)
		r.Install = &profile
		evidence["install_profile_sha256"] = artifact.Hash(artifact.JSON(profile))
		evidence["image"] = r.Image
		evidence["niet_gecontroleerd"] = append(unknown, "start van deze specifieke imageversie op het doelplatform")
	}
	manifest := artifact.JSON(evidence)
	r.EvidenceDigest = artifact.Hash(manifest)
	r.Evidence = m.put(p.ID, r.ID, r.SHA, "release.json", manifest)
	r.ForgeStatus = "LOCAL"
	m.Releases[r.ID] = r
	if m.service.Forge != nil {
		r.ForgeStatus = "PENDING"
		m.enqueue(p.ID, r.ID, r.Version, r.SHA, "release.sync")
	}
	ap.Status = "USED"
	delete(m.Nonces, ap.ID)
	g.State = "SUCCEEDED"
	g.Reason = "Lokale proefversie vrijgegeven"
	m.emit(p.ID, r.ID, "release.created", "Proefversie "+r.Version+" beschikbaar")
	return Result{"id": r.ID, "version": r.Version, "digest": r.Digest}, nil
}
func (m *change) processSuccess(j *Job, g *Goal, r contract.Result) error {
	if j.Program != nil {
		return m.processLocal(j, g, r)
	}
	if r.Local != nil {
		return denied
	}
	if e := m.validateResult(j, g, r); e != nil {
		if errors.Is(e, gitstore.ErrConflict) {
			m.block(j, "De bron is gewijzigd. Beide versies zijn bewaard.")
			return nil
		}
		return e
	}
	if j.Kind == "review" && g.BrowserContract != "" {
		if err := m.captureBrowser(j, g, r, true); err != nil {
			return err
		}
	}
	j.Checks = r.Checks
	proof := Result{"schema": "lds.evidence/v1", "worker": j.Worker, "version": m.Nodes[j.Worker].Version, "goal": j.Goal, "project": j.Project, "job": j.ID, "kind": j.Kind, "commit": j.SHA, "digest": g.Digest, "checks": r.Checks, "attempt": j.Attempts, "recorded_at": m.now}
	if g.Browser != nil && j.Kind == "review" {
		proof["browser"] = g.Browser
	}
	if r.Image != nil {
		proof["image"] = r.Image
	}
	j.Evidence = m.put(j.Project, j.ID, j.SHA, "checks.json", artifact.JSON(proof))
	if j.Kind == "implementatie" && m.Projects[j.Project].Git == "PENDING" {
		m.releaseLease(j)
		j.State = "VERIFYING"
		j.Reason = "Wachten op Git-bevestiging"
		j.Updated = m.now
		m.emit(j.Project, j.ID, "job.verifying", j.Reason)
	} else {
		m.succeed(j, r.Summary)
	}
	return nil
}
