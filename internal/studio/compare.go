package studio

import (
	"strings"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/gitstore"
)

type CompareRequest struct {
	EditRequest
	Current string `json:"current"`
}

// Compare geeft het voorstel terug aan dezelfde beheerder. Het concept komt
// niet in de gebeurtenis, replaytabel of Git. Bewaren vereist opnieuw een actuele basis.
func (m *change) Compare(id string, in CompareRequest) (Result, error) {
	p := m.Projects[id]
	if p == nil {
		return nil, missing
	}
	if m.Stopped || in.Content == nil || in.Base == "" || strings.EqualFold(in.Path, "lds.project.json") || artifact.Sensitive(in.Path) {
		return nil, denied
	}
	if p.SHA != in.Current || p.SHA == in.Base {
		return nil, conflict("Controleer de actuele bron voordat je vergelijkt.")
	}
	if (artifact.Files{in.Path: *in.Content}).Validate() != nil || gitstore.HasMarkers(*in.Content) {
		return nil, invalid("Controleer het pad en de inhoud van je concept.")
	}
	before, digest, e := p.source(in.Base)
	if e != nil {
		return nil, e
	}
	original, e := m.service.Git.Files(m.ctx, p.ID, before)
	if e != nil || original.Digest() != digest {
		return nil, conflict("De oorspronkelijke versie kon niet worden gecontroleerd.")
	}
	latest, e := m.service.Git.Files(m.ctx, p.ID, p.SHA)
	if e != nil || latest.Digest() != p.Digest {
		return nil, conflict("De huidige versie kon niet worden gecontroleerd.")
	}
	old, existed := original[in.Path]
	now, exists := latest[in.Path]
	if existed == in.Create {
		return nil, conflict("De oorspronkelijke versie bevat een ander bestand.")
	}
	combined, count, e := gitstore.Combine(m.ctx, *in.Content, old, now)
	if e != nil || artifact.Sensitive(combined) {
		return nil, conflict("Deze versies kunnen niet veilig worden gecombineerd. Kopieer eerst je concept.")
	}
	return Result{"commit": p.SHA, "current": now, "exists": exists, "merged": combined, "conflicts": count}, unchanged
}
