package studio

import (
	"os"
	"path/filepath"
	"testing"

	"studio.local/lds/internal/attest"
)

func TestOndertekeningEnSleutelverlies(t *testing.T) {
	l := startLab(t, false)
	pub, secret, e := attest.Keys()
	if e != nil {
		t.Fatal(e)
	}
	f := filepath.Join(t.TempDir(), "publiek")
	if e = os.WriteFile(f, []byte(pub), 0600); e != nil {
		t.Fatal(e)
	}
	if e = l.s.ConfigureTrust(l.ctx, f); e != nil {
		t.Fatal(e)
	}
	l.throughReview()
	r := l.publishGoal()
	in := l.stageRequest(r, "install")
	l.refuse(func(m *change) (Result, error) { return m.RequestStage(in) })
	d, e := attest.Sign(secret, "release", r.EvidenceDigest)
	if e != nil {
		t.Fatal(e)
	}
	attach := func(m *change) (Result, error) { return m.AttachSignature(r.ID, d) }
	orig := d
	d.Signature = d.Signature[1:]
	l.refuse(attach)
	d = orig
	d.Digest = r.Digest
	l.refuse(attach)
	d = orig
	r1 := l.do(attach)
	if l.do(attach)["id"] != r1["id"] {
		t.Fatal("bewijs dubbel opgeslagen")
	}
	l.stage(r, "install")
	l.s.Trust = nil
	if e = l.s.ConfigureTrust(l.ctx, ""); e == nil {
		t.Fatal("ontbrekende sleutel geaccepteerd")
	}
	other, _, _ := attest.Keys()
	if e = os.WriteFile(f, []byte(other), 0600); e != nil {
		t.Fatal(e)
	}
	if e = l.s.ConfigureTrust(l.ctx, f); e == nil {
		t.Fatal("sleutelwissel geaccepteerd")
	}
	if e = os.WriteFile(f, []byte(pub), 0600); e != nil {
		t.Fatal(e)
	}
	if e = l.s.ConfigureTrust(l.ctx, f); e != nil {
		t.Fatal(e)
	}
}
