package main

import (
	"encoding/base64"
	"net/http/httptest"
	"strings"
	"testing"

	"studio.local/lds/internal/artifact"
)

func TestWebdienst(t *testing.T) {
	b, e := artifact.Files{"index.html": "<h1>Test</h1>", "stijl.css": "p{margin:0}", "tekst.txt": "bewijs", "app.js": "x"}.Pack()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = handler(b, artifact.Hash(nil), ""); e == nil {
		t.Fatal("afwijkende herkomst")
	}
	if _, e = handler(b, artifact.Hash(b), "vrij"); e == nil {
		t.Fatal("onbekend script")
	}
	for _, script := range []string{"", base64.StdEncoding.EncodeToString(make([]byte, 32))} {
		h, e := handler(b, artifact.Hash(b), script)
		if e != nil {
			t.Fatal(e)
		}
		for _, c := range []struct {
			verb, url string
			code      int
			body      string
		}{{"GET", "/", 200, "<h1>Test</h1>"}, {"GET", "/healthz", 200, artifact.Hash(b)}, {"HEAD", "/stijl.css", 200, ""}, {"GET", "/tekst.txt", 200, "bewijs"}, {"POST", "/", 405, ""}, {"GET", "/app.js", 404, ""}, {"GET", "/anders", 404, ""}, {"GET", "/../tekst.txt", 404, ""}} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(c.verb, c.url, nil))
			if w.Code != c.code || c.code == 200 && w.Body.String() != c.body {
				t.Fatalf("%s %s gaf %d", c.verb, c.url, w.Code)
			}
			csp := w.Header().Get("Content-Security-Policy")
			if strings.Contains(csp, "allow-scripts") != (script != "") || !strings.Contains(csp, "default-src 'none'") {
				t.Fatal("scriptbeleid")
			}
		}
	}
}
