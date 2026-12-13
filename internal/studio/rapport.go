package studio

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"slices"
	"strings"
	"time"
)

// Alleen de toegestane projectgegevens gaan naar de sjabloon. Beperk de
// inhoud tot het plan, de proef en de uitkomsten. Geen sessie, gebruikerslijst,
// bijlagen, bestanden of projectgesprekken in het leesbare verslag.
type projectVerslag struct {
	Project                             *Project
	Revision                            int64
	Generated                           time.Time
	Runs                                []*opdrachtVerslag
	Releases                            []*Release
	Staging                             *Deployment
	Hash                                map[string]string
	Done, Tasks, Reviewed, Requirements int
	Stopped                             bool
}

type opdrachtVerslag struct {
	*Goal
	ProposalDoc *Proposal
	Tasks       []*Job
	Findings    []eisVerslag
	Decision    *Approval
	Done        int
}

type eisVerslag struct {
	ID, Text string
	Review   *Finding
}

type bewijsRef struct {
	owner, commit, kind, expected string
}

func (s *State) verslagBasis(p *Project, revision int64, now time.Time) (*projectVerslag, map[string]bewijsRef) {
	scoped := s.View(Actor{Project: p.ID})
	v := &projectVerslag{Project: p, Revision: revision, Generated: now, Hash: make(map[string]string), Stopped: scoped.Stopped, Staging: scoped.Deployments[p.Staging]}
	refs := make(map[string]bewijsRef)
	tasks := map[string][]*Job{}
	for _, j := range scoped.Jobs {
		tasks[j.Goal] = append(tasks[j.Goal], j)
	}
	for _, g := range scoped.Goals {
		r := &opdrachtVerslag{Goal: g, Tasks: tasks[g.ID], Decision: scoped.Approvals[g.Approval]}
		if ref := g.Proposal; ref != nil {
			refs[ref.ID] = bewijsRef{g.ID, g.Base, "plan.json", ref.SHA256}
		}
		if g.Browser != nil && len(g.Plan) == len(plan) && len(g.Browser.Screens) == len(browserNames) {
			for i, shot := range g.Browser.Screens {
				refs[shot.ID] = bewijsRef{g.Plan[4], g.SHA, browserNames[i], shot.Digest}
			}
		}
		for i, text := range g.Requirements {
			id := fmt.Sprintf("E%d", i+1)
			row := eisVerslag{ID: id, Text: text}
			if f, ok := g.Reviews[id]; ok {
				row.Review = &f
				refs[f.Evidence] = bewijsRef{f.ID, g.SHA, "review.json", ""}
				v.Reviewed++
			}
			r.Findings = append(r.Findings, row)
		}
		v.Requirements += len(r.Findings)
		order := make(map[string]int)
		for i, id := range slices.Concat(g.Extra, g.Plan) {
			order[id] = i + 1
		}
		slices.SortFunc(r.Tasks, func(a, b *Job) int {
			// De vaste volgorde gaat voor de maaktijd. Een advies volgt op de taak die erom vroeg.
			pos := func(j *Job) int {
				if i := order[j.ID]; i > 0 {
					return i * 2
				}
				return order[j.Parent]*2 + 1
			}
			return cmp.Or(cmp.Compare(pos(a), pos(b)), a.Created.Compare(b.Created), strings.Compare(a.ID, b.ID))
		})
		for _, j := range r.Tasks {
			if j.Evidence != "" {
				refs[j.Evidence] = bewijsRef{j.ID, j.SHA, "", ""}
			}
			if j.State == "SUCCEEDED" {
				r.Done++
			}
		}
		v.Done += r.Done
		v.Tasks += len(r.Tasks)
		v.Runs = append(v.Runs, r)
	}
	for _, r := range scoped.Releases {
		refs[r.SBOM] = bewijsRef{r.ID, r.SHA, "sbom.json", ""}
		refs[r.Evidence] = bewijsRef{r.ID, r.SHA, "release.json", r.EvidenceDigest}
		if r.Signature != "" {
			refs[r.Signature] = bewijsRef{r.ID, r.SHA, "signature.json", ""}
		}
		v.Releases = append(v.Releases, r)
	}
	slices.SortFunc(v.Runs, func(a, b *opdrachtVerslag) int {
		return cmp.Or(b.Created.Compare(a.Created), strings.Compare(a.ID, b.ID))
	})
	slices.SortFunc(v.Releases, func(a, b *Release) int { return cmp.Or(b.Created.Compare(a.Created), strings.Compare(a.ID, b.ID)) })
	return v, refs
}

func (s *Service) projectReport(ctx context.Context, state *State, p *Project, revision int64) ([]byte, error) {
	v, refs := state.verslagBasis(p, revision, s.Now())
	ids := make([]string, 0, len(refs))
	for id := range refs {
		ids = append(ids, id)
	}
	// De objecten zijn onveranderlijk. Vraag alleen de verwijzingen van deze
	// revisie op en controleer de hash ook bij de productie van dit verslag.
	rows, err := s.DB.Query(ctx, `SELECT id,job,sha,kind,digest,
 digest=encode(sha256(content),'hex'), CASE WHEN kind IN ('plan.json','review.json','checks.json','failure.json') THEN content END
 FROM objects WHERE project=$1 AND id=ANY($2::text[])`, p.ID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	docs := map[string][]byte{}
	for rows.Next() {
		var id, job, sha, kind, hash string
		var ok bool
		var doc []byte
		if err := rows.Scan(&id, &job, &sha, &kind, &hash, &ok, &doc); err != nil {
			return nil, err
		}
		ref, known := refs[id]
		if !ok || !known || ref.owner != job || ref.commit != sha || ref.kind != "" && ref.kind != kind || ref.expected != "" && ref.expected != hash || ref.kind == "" && !slices.Contains([]string{"checks.json", "failure.json", "lokaal.json"}, kind) {
			return nil, conflict("Een bewijsstuk hoort niet bij de verwachte taak of versie")
		}
		v.Hash[id] = hash
		if doc != nil {
			docs[id] = doc
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(v.Hash) != len(refs) {
		return nil, conflict("Niet alle bewijsstukken zijn beschikbaar")
	}
	for _, run := range v.Runs {
		g := run.Goal
		if ref := g.Proposal; ref != nil {
			var plan Proposal
			if json.Unmarshal(docs[ref.ID], &plan) != nil || plan.Schema != "lds.plan/v1" || plan.Project != p.ID || plan.Base != g.Base || plan.Goal != g.Prompt || plan.BrowserContract != g.BrowserContract || !slices.Equal(plan.Requirements, g.Requirements) {
				return nil, conflict("Het opgeslagen plan wijkt af van de opdracht")
			}
			run.ProposalDoc = &plan
		}
		if g.Browser != nil {
			if len(g.Plan) != len(plan) || state.Jobs[g.Plan[4]] == nil {
				return nil, conflict("De controle bij de browserproef ontbreekt")
			}
			j := state.Jobs[g.Plan[4]]
			if !g.browserProofMatches(j.State == "SUCCEEDED") || !g.browserReportMatches(docs[j.Evidence]) {
				return nil, conflict("De browserproef hoort niet bij het getoonde taakbewijs")
			}
		}
		for i, row := range run.Findings {
			if f := row.Review; f != nil && (len(g.Plan) != len(plan) || state.Jobs[g.Plan[4]] == nil || !state.matchesReview(g, i, *f, docs[f.Evidence])) {
				return nil, conflict("De functionele proef hoort niet bij de getoonde eis")
			}
		}
	}
	return v.render()
}

//go:embed rapport.html
var rapportHTML string

var vertaling = map[string]string{
	"QUEUED": "In wachtrij", "LEASED": "Toegewezen", "RUNNING": "Bezig", "WAITING_APPROVAL": "Akkoord nodig", "WAITING_REVIEW": "Functieproef nodig", "WAITING_CHILD": "Wacht op deeltaak", "WAITING_QUOTA": "Wacht op quotum", "PAUSED": "Gepauzeerd",
	"FAILED": "Mislukt", "CANCELED": "Gestopt", "SUCCEEDED": "Voltooid", "BLOCKED": "Geblokkeerd", "DIVERGED": "Afwijkende Git-versie", "SYNCED": "Gesynchroniseerd", "LOCAL": "Lokaal", "APPROVED": "Akkoord", "ACCEPTED": "Aanvaard", "REJECTED": "Afgewezen", "PENDING": "In afwachting", "DENIED": "Geweigerd", "EXPIRED": "Verlopen", "USED": "Gebruikt", "REVOKED": "Ingetrokken",
	"PASS": "Voldoet", "FAIL": "Voldoet niet", "SKIP": "Overgeslagen", "maker": "Maker", "ci": "Bouw", "audit": "Controle", "register": "Formulier en lijst", "tekst": "Tekst", "aantal": "Aantal", "keuze": "Ja of nee", "bedrag": "Bedrag in euro", "datum": "Datum", "teller": "Teller", "pagina": "Informatiepagina", "bestaand": "Bestaande bron", "taken": "Takenlijst", "install": "Geplaatst", "rollback": "Teruggezet", "remove": "Verwijderd",
}
var verslagSjabloon = template.Must(template.New("project").Funcs(template.FuncMap{
	"naam": func(s string) string {
		if t := vertaling[s]; t != "" {
			return t
		}
		return s
	},
	"tijd":  func(t time.Time) string { return t.UTC().Format("02-01-2006 15:04 UTC") },
	"lijst": func(s []string) string { return strings.Join(s, ", ") },
}).Parse(rapportHTML))

func (v *projectVerslag) render() ([]byte, error) {
	var buf bytes.Buffer
	if err := verslagSjabloon.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
