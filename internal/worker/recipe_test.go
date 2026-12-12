package worker

import (
	"strings"
	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"testing"
)

func TestRecepten(t *testing.T) {
	for _, recipe := range []string{"taken", "teller", "pagina"} {
		t.Run(recipe, func(t *testing.T) {
			c := contract.Claim{Schema: contract.Schema, Name: "De proef", Prompt: "/doel <script>ongewenst()</script>", Recipe: recipe, Kind: "implementatie", Files: artifact.Files{"lds.project.json": string(artifact.JSON(artifact.Recipe()))}}
			res := Run(c)
			if res.Fault != "" || strings.Contains(res.Files["index.html"], "<script>ongewenst") {
				t.Fatal(res.Summary)
			}
			c.Files = res.Files
			c.Kind = "bouw"
			res = Run(c)
			if res.Fault != "" {
				t.Fatal(res.Summary)
			}
			c.Digest = res.Digest
			c.Artifact = res.Artifact
			c.Kind = "review"
			res = Run(c)
			if res.Fault != "" || len(res.Checks) != 4 {
				t.Fatal(res.Summary)
			}
			c.Artifact[0] ^= 1
			if Run(c).Fault == "" {
				t.Error("beschadigd pakket geaccepteerd")
			}
		})
	}
}
func TestBewusteFouten(t *testing.T) {
	for _, broken := range []string{`<a href="weg.html">weg</a>`, `<iframe srcdoc="fout"></iframe>`, `<button></button>`, `<img src="https://voorbeeld.invalid/b">`, `<meta http-equiv="refresh" content="0">`} {
		if _, e := Inspect(artifact.Files{"index.html": "<title>Proef</title><h1>Hoi</h1>" + broken}); e == nil {
			t.Error("defect gemist", broken)
		}
	}
}
