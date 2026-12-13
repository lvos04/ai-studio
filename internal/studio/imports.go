package studio

import (
	"context"
	"errors"
	"maps"
	"slices"
	"studio.local/lds/internal/upstream"
)

func (s *Service) LoadImports(path string) error {
	sources, e := upstream.Load(path, s.Lab)
	if e == nil {
		s.Imports = sources
	}
	return e
}
func (s *Service) sourceOptions(state *State) []Result {
	choices := []Result{}
	for _, id := range slices.Sorted(maps.Keys(s.Imports)) {
		x := s.Imports[id]
		choices = append(choices, Result{"id": id, "kind": x.Kind, "name": x.Owner + "/" + x.Repository, "disabled": state.DisabledImports[id]})
	}
	return choices
}
func (s *Service) sourceReader(ctx context.Context, id string) (upstream.Source, error) {
	var empty upstream.Source
	src, ok := s.Imports[id]
	if !ok {
		return empty, missing
	}
	state, _, err := s.read(ctx)
	if err != nil {
		return empty, err
	}
	if state.Stopped || state.DisabledImports[id] {
		return empty, denied
	}
	return src, nil
}

func (m *change) revokeSource(id, confirm string) (Result, error) {
	source, ok := m.service.Imports[id]
	if !ok {
		return nil, missing
	}
	if source.Owner+"/"+source.Repository != confirm {
		return nil, denied
	}
	if m.DisabledImports[id] {
		return Result{"id": id}, unchanged
	}
	m.DisabledImports[id] = true
	m.emit("", id, "source.revoked", "Verdere import via deze bronkoppeling geblokkeerd. Bestaande kopieën blijven behouden.")
	return Result{"id": id}, nil
}

// Lees de externe repository buiten de transactievergrendeling. De tweede
// controle onder de lock dekt ook intrekking tijdens het ophalen.
func (a *API) importProject(ctx context.Context, u session, op once, b []byte) (Result, error) {
	var v ImportRequest
	if err := strict(b, &v); err != nil {
		return nil, err
	}
	if v.SourceID == "" {
		if v.Commit != "" {
			return nil, invalid("Bron voor commit ontbreekt")
		}
		return a.scopedChange(ctx, u.ID, op, u.current, func(m *change) (Result, error) { return m.Import(v) })
	}
	if v.Starter != "" || v.Files != nil || len(v.Archive) > 0 || v.Commit == "" || !v.Confirm {
		return nil, invalid("Bevestig alleen de geselecteerde repository met de gecontroleerde commit")
	}
	source, err := a.sourceReader(ctx, v.SourceID)
	if err != nil {
		return nil, err
	}
	snapshot, err := source.Download(ctx, v.Commit)
	if err != nil {
		if errors.Is(err, upstream.ErrAccess) {
			return nil, denied
		}
		return nil, conflict(err.Error())
	}
	v.Files = snapshot.Files
	return a.scopedChange(ctx, u.ID, op, func(m *change) error {
		if m.Stopped || m.DisabledImports[source.ID] {
			return denied
		}
		return u.current(m)
	}, func(m *change) (Result, error) {
		result, e := m.Import(v)
		if e != nil {
			return nil, e
		}
		p := m.Projects[result["id"].(string)]
		p.Source = source.Kind
		p.OriginCommit = snapshot.Commit
		p.OriginID = snapshot.ID
		m.emit(p.ID, p.ID, "source.imported", "Eenrichtingskopie van de bevestigde commit. De oorspronkelijke repository blijft ongewijzigd.")
		return result, nil
	})
}
