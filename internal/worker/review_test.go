package worker

import (
	"studio.local/lds/internal/artifact"
	"testing"
)

func TestAfzonderlijkeBeoordeling(t *testing.T) {
	for _, s := range []string{`<a href="#afwezig">Naar details</a>`, `<div id="hier"></div><h2 id="hier">Meer</h2>`, `<input aria-describedby="nog-niet">`, `<a href="info.html#vorige">Terug</a>`, `<style>body{background:url(afbeelding)}</style>`, `<label for="id">Etiket</label>`} {
		f := artifact.Files{"index.html": "<title>Proef</title><h1>Inhoud</h1>" + s, "info.html": "<p id='details'>Details</p>"}
		if _, e := Inspect(f); e != nil {
			t.Fatal("basiscontrole", e)
		}
		if c := Audit(f); c.Status != "FAIL" || c.Detail == "" {
			t.Fatal("tweede controle miste een defect")
		}
	}
	ok := artifact.Files{"index.html": `<title>Inhoud</title><h1 id="hier">Titel</h1><a href="info.html#meer">Lees verder</a>`, "info.html": `<p id="meer">Test</p><label for="naam">Naam</label><input id="naam">`}
	if c := Audit(ok); c.Status != "PASS" {
		t.Fatal(c.Detail)
	}
	ok["app.css"] = "@import 'thema.css'"
	if c := Audit(ok); c.Status != "FAIL" {
		t.Fatal("stijlbron aanvaard")
	}
}
