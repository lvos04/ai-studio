package studio

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/gitstore"
)

// SourceVersion verwijst naar een immutable Git-object. Alleen commits van dit
// project die de dienst heeft vastgelegd zijn via de bron-API opvraagbaar.
type SourceVersion struct {
	Commit string    `json:"commit"`
	Base   string    `json:"base"`
	Digest string    `json:"digest"`
	Branch string    `json:"branch"`
	Kind   string    `json:"kind"`
	Path   string    `json:"path,omitempty"`
	Time   time.Time `json:"created"`
}

func (p *Project) remember(kind, path, base string) {
	p.Versions = append(p.Versions, SourceVersion{Commit: p.SHA, Base: base, Digest: p.Digest, Branch: p.Branch, Kind: kind, Path: path, Time: p.Updated})
}

func (p *Project) source(commit string) (string, string, error) {
	if commit == "" || p.SHA == commit {
		return p.SHA, p.Digest, nil
	}
	for _, v := range p.Versions {
		if v.Commit == commit {
			return v.Commit, v.Digest, nil
		}
	}
	return "", "", missing
}

type EditRequest struct {
	Base    string  `json:"commit"`
	Path    string  `json:"path"`
	Content *string `json:"content"`
	Create  bool    `json:"create"`
}

func (m *change) Edit(id string, in EditRequest) (Result, error) {
	p := m.Projects[id]
	if p == nil {
		return nil, missing
	}
	if m.Stopped || strings.EqualFold(in.Path, "lds.project.json") || !artifact.SafePath(in.Path) || artifact.Sensitive(in.Path) {
		return nil, denied
	}
	if in.Content == nil {
		return nil, invalid("Bestandsinhoud ontbreekt")
	}
	if gitstore.HasMarkers(*in.Content) {
		return nil, invalid("Los eerst de gemarkeerde verschillen op.")
	}
	if p.SHA != in.Base {
		return nil, conflict("De bron is intussen gewijzigd. Bewaar je tekst en vergelijk beide versies.")
	}
	if p.Git != "LOCAL" && p.Git != "SYNCED" {
		return nil, conflict("Wacht eerst op de Git-bevestiging")
	}
	if len(p.Versions) >= 1000 {
		return nil, conflict("Het maximale aantal bronversies is bereikt")
	}
	for _, g := range m.Goals {
		if g.Project == id && !slices.Contains([]string{"SUCCEEDED", "FAILED", "BLOCKED", "CANCELED"}, g.State) {
			return nil, conflict("Rond de lopende opdracht eerst af of stop deze")
		}
	}
	tip, e := m.service.Git.Tip(m.ctx, id, p.Branch)
	if e != nil || tip != in.Base {
		return nil, conflict("De branch wijkt af. Controleer de huidige bron.")
	}
	f, e := m.service.Git.Files(m.ctx, id, in.Base)
	if e != nil || p.Digest != f.Digest() {
		return nil, conflict("Broncontrole mislukt")
	}
	prev, exists := f[in.Path]
	if exists == in.Create {
		return nil, conflict("Het bestand bestaat al of ontbreekt in deze versie")
	}
	if exists && prev == *in.Content {
		return nil, invalid("Geen verschillen gevonden")
	}
	f[in.Path] = *in.Content
	if e = f.Validate(); e != nil {
		return nil, invalid(e.Error())
	}
	if p.Target == "web" && f.CheckManifest() != nil {
		return nil, denied
	}
	task := artifact.ID()
	ref := fmt.Sprintf("lds/%s/%s/1", id, task)
	sha, e := m.service.Git.Commit(m.ctx, id, p.SHA, ref, f, m.now)
	if e != nil {
		return nil, e
	}
	if len(p.Versions) == 0 {
		p.remember("begin", "", "")
	}
	p.SHA = sha
	p.Source = "bestanden"
	p.Branch = ref
	p.Files = f.Names()
	p.Digest = f.Digest()
	p.Updated = m.now
	p.remember("bewerking", in.Path, in.Base)
	m.emit(id, task, "project.edited", "Bestand vastgelegd in een afzonderlijke taakbranch")
	m.sync(p, task)
	return Result{"id": id, "commit": p.SHA, "branch": ref, "state": p.Git}, nil
}
