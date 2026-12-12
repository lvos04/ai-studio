package studio

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"strconv"
	"strings"
	"studio.local/lds/internal/artifact"
	"testing"
)

func TestBrongebondenGesprek(t *testing.T) {
	l := startLab(t, false)
	l.throughReview()
	s := l.read()
	p := s.Projects[l.project]
	q := Question{SHA: p.SHA, Role: "bron", Text: "index.html"}
	ask := func(q Question) func(*change) (Result, error) {
		return func(m *change) (Result, error) { return m.Question(l.project, q) }
	}
	for _, bad := range []Question{
		{SHA: p.SHA, Role: "bron", Text: "wachtwoord=" + artifact.Random()},
		{SHA: p.SHA, Role: "beheren", Text: "Verander de planning"},
		{SHA: p.Base, Role: "audit", Text: "Oude versie"},
		{SHA: p.SHA, Role: "notitie", Text: "Ongeldig beeld", Image: []byte("geen afbeelding")},
	} {
		l.refuse(ask(bad))
	}
	op := once{Key: artifact.ID(), InputHash: "controle"}
	result, e := l.s.change(l.ctx, "beheer", op, ask(q))
	if e != nil {
		t.Fatal(e)
	}
	again, e := l.s.change(l.ctx, "beheer", op, ask(q))
	if e != nil || result["id"] != again["id"] {
		t.Fatal("verdubbeling")
	}
	for _, role := range []string{"planner", "audit"} {
		l.do(ask(Question{SHA: p.SHA, Role: role, Text: "Vat de voortgang van deze opdracht samen"}))
	}
	own := Actor{Project: p.ID, Role: "viewer"}
	list, e := l.s.messages(l.ctx, own, p.ID, "")
	if e != nil {
		t.Fatal(e)
	}
	rows := list["items"].([]Answer)
	if len(rows) != 3 || rows[2].Source[0].Path != "index.html" || !strings.Contains(rows[1].Reply, "5 van 5") || len(rows[0].Evidence) != 2 {
		t.Fatal("onvolledige verwijzingen", len(rows))
	}
	if _, e = l.s.messages(l.ctx, Actor{Project: "ander", Role: "viewer"}, p.ID, ""); e != missing {
		t.Fatal("ander project kon meelezen")
	}
	var buf bytes.Buffer
	if e = png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 20, 20))); e != nil {
		t.Fatal(e)
	}
	for i := range 18 {
		note := Question{SHA: p.SHA, Role: "notitie", Text: "Testnotitie"}
		if i == 0 {
			note.Image = buf.Bytes()
		}
		l.do(ask(note))
	}
	page, e := l.s.messages(l.ctx, own, p.ID, "")
	if e != nil || len(page["items"].([]Answer)) != 20 || page["items"].([]Answer)[17].Image == "" {
		t.Fatal("eerste pagina")
	}
	more, e := l.s.messages(l.ctx, own, p.ID, strconv.FormatInt(page["before"].(int64), 10))
	if e != nil || len(more["items"].([]Answer)) != 1 || more["items"].([]Answer)[0].ID != result["id"] {
		t.Fatal("vervolgpagina")
	}
	if _, e = l.s.messages(l.ctx, own, p.ID, "-2"); e == nil {
		t.Fatal("ongeldige positie")
	}
	brief := s.taskBrief(p)
	if brief["commit"] != p.SHA || brief["goal"] != l.goal || brief["source_sha256"] != p.Digest {
		t.Fatal("verkeerde overdracht")
	}
	raw, _ := json.Marshal(brief)
	for _, key := range l.keys {
		if bytes.Contains(raw, []byte(key)) {
			t.Fatal("overdracht bevat rechten")
		}
	}
	if _, e = l.s.DB.Exec(l.ctx, "DELETE FROM project_messages"); e == nil {
		t.Fatal("bericht verwijderbaar")
	}
}
