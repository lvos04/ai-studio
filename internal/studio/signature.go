package studio

import (
	"bytes"
	"context"
	"errors"
	"os"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/attest"
)

// Eenmaal vastgelegd mag het weglaten van de sleutel bij herstart de vereiste
// ondertekening niet uitschakelen. De privéhelft wordt hier nooit ingelezen.
func (s *Service) ConfigureTrust(ctx context.Context, file string) error {
	if file != "" {
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 256 || info.Mode().Perm()&0022 != 0 {
			return errors.New("vertrouwde publieke sleutel ontbreekt of is beschrijfbaar door anderen")
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return errors.New("publieke sleutel niet leesbaar")
		}
		pub, err := attest.Public(string(raw))
		if err != nil {
			return err
		}
		s.Trust = pub
	}
	_, err := s.change(ctx, "opstart", once{}, func(m *change) (Result, error) {
		if len(s.Trust) == 0 {
			if m.SigningKey != "" {
				return nil, errors.New("publieke sleutel vereist voor deze installatie")
			}
			return nil, unchanged
		}
		keyID := attest.Hash(s.Trust)
		if m.SigningKey == keyID {
			return nil, unchanged
		}
		if m.SigningKey != "" {
			return nil, errors.New("publieke sleutel wijkt af van het vastgelegde vertrouwen")
		}
		if len(m.Deployments) > 0 {
			for _, p := range m.Projects {
				if d := m.Deployments[p.Staging]; d != nil && d.Release != "" {
					return nil, errors.New("leeg eerst alle actieve testomgevingen")
				}
			}
		}
		m.SigningKey = keyID
		m.emit("", "studio", "signing.enabled", "Ondertekening voor de testomgeving ingeschakeld")
		return nil, nil
	})
	return err
}

func (m *change) signatureValid(r *Release) bool {
	if m.SigningKey == "" {
		return len(m.service.Trust) == 0 && r.Signature == ""
	}
	if len(m.service.Trust) == 0 || m.SigningKey != attest.Hash(m.service.Trust) || r.Signature == "" {
		return false
	}
	b, e := m.blob(r.Project, r.Signature)
	if e != nil {
		return false
	}
	d, e := attest.Read(bytes.NewReader(b))
	if e != nil {
		return false
	}
	return m.checkSignature(r, d)
}
func (m *change) checkSignature(r *Release, d attest.Document) bool {
	b, e := m.blob(r.Project, r.Evidence)
	return e == nil && artifact.Hash(b) == r.EvidenceDigest && attest.Verify(m.service.Trust, "release", r.EvidenceDigest, d)
}
func (m *change) AttachSignature(id string, d attest.Document) (Result, error) {
	r := m.Releases[id]
	if r == nil {
		return nil, missing
	}
	if m.Stopped || m.SigningKey == "" || d.KeyID != m.SigningKey || !m.checkSignature(r, d) {
		return nil, denied
	}
	if r.Signature != "" {
		if !m.signatureValid(r) {
			return nil, conflict("Afwijkende ondertekening")
		}
		return Result{"id": r.Signature}, unchanged
	}
	r.Signature = m.put(r.Project, r.ID, r.SHA, "signature.json", artifact.JSON(d))
	m.emit(r.Project, r.ID, "release.signed", "Handtekening op het uitgiftebewijs bevestigd met de vastgelegde publieke sleutel")
	return Result{"id": r.Signature}, nil
}
