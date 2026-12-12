package main

import (
	"bytes"
	"net/http/httptest"
	"slices"
	"testing"

	"studio.local/lds/internal/artifact"
)

func TestProefgegevens(t *testing.T) {
	f := example()
	v, p, e := normal(artifact.JSON(f))
	if e != nil || p.Count != 6 || p.Duplicate != 3 || v.Views[0].Position != 224 || p.History != 2 || p.Requests != 2 || p.Mappings != 2 {
		t.Fatal("ontbrekende deduplicatie", e, p)
	}
	slices.Reverse(f.Views)
	slices.Reverse(f.Links)
	if _, again, e := normal(artifact.JSON(f)); e != nil || again != p {
		t.Fatal("volgorde beïnvloedt resultaat")
	}
	for _, edit := range []func(*fixture){
		func(f *fixture) { f.Schema = "onbekend" },
		func(f *fixture) { f.Synthetic = false },
		func(f *fixture) { f.Requests[0].Status = "afgewezen" },
		func(f *fixture) { f.Views[0].Position = -1 },
		func(f *fixture) { f.Views[1].Updated = f.Views[0].Updated },
		func(f *fixture) { f.Views[1].Title = "titel-9" },
		func(f *fixture) { f.Views[0].User = "eigen profiel" },
		func(f *fixture) { f.Links[0].Item = f.Links[1].Item },
		func(f *fixture) { f.Links[1].Item = "item-9" },
		func(f *fixture) { f.Requests[0].Status = "onbekend" },
	} {
		c := example()
		edit(&c)
		if _, _, e := normal(artifact.JSON(c)); e == nil {
			t.Fatal("ongeldige gegevens toegestaan")
		}
	}
	if _, e := perform("/bewaar", input{File: artifact.JSON(f), Expected: artifact.Hash(nil)}); e == nil {
		t.Error("onjuiste inhoud geaccepteerd")
	}
}
func TestHervatten(t *testing.T) {
	pass := artifact.Random()
	f, p, _ := normal(artifact.JSON(example()))
	if _, e := encrypt(f, "kort"); e == nil {
		t.Fatal("te korte wachtzin")
	}
	a, e := encrypt(f, pass)
	b, err := encrypt(f, pass)
	if e != nil || err != nil || bytes.Equal(a, b) || bytes.Contains(a, []byte("proef-1")) {
		t.Fatal("geen onafhankelijke versleuteling")
	}
	dry, e := restore(a, nil, pass, true)
	if e != nil || dry.Position != 0 || dry.Plan.Digest != p.Digest || dry.Resume != nil || dry.File != nil {
		t.Fatal("proefcontrole schreef uitvoer")
	}
	part, e := restore(a, nil, pass, false)
	if e != nil || part.File != nil || part.Position != 3 || bytes.Contains(part.Resume, []byte("titel-")) {
		t.Fatal("onveilige tussenstand")
	}
	done, e := restore(a, part.Resume, pass, false)
	if e != nil || done.Position != 6 || artifact.Hash(done.File) != p.Digest || done.Resume != nil {
		t.Fatal("hervatting", e)
	}
	damaged := bytes.Clone(a)
	damaged[len(damaged)-1] ^= 1
	for _, req := range []input{{File: a, Pass: artifact.Random()}, {File: b, Resume: part.Resume, Pass: pass}, {File: a[:20], Pass: pass}, {File: damaged, Pass: pass}, {File: a, Pass: pass, Resume: part.Resume[:23]}} {
		out, e := restore(req.File, req.Resume, req.Pass, false)
		if e == nil || out.File != nil || out.Resume != nil {
			t.Fatal("herstel had geweigerd moeten worden")
		}
	}
}
func TestLokaleGrens(t *testing.T) {
	const host = "localhost:9123"
	token := artifact.Random()
	h := handler(host, token, func() {}, func() {})
	for _, c := range []struct {
		host, origin, key string
		status            int
	}{{host, "http://" + host, token, 200}, {host, "https://elders.test", token, 403}, {host, "http://" + host, "", 403}, {"elders.test", "http://" + host, token, 403}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://"+c.host+"/voorbeeld", bytes.NewBufferString("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", c.origin)
		r.Header.Set("X-LDS-Proef", c.key)
		h.ServeHTTP(w, r)
		if w.Code != c.status || bytes.Contains(w.Body.Bytes(), []byte(token)) {
			t.Error("verkeerde sessiegrens", w.Code)
		}
	}
}
