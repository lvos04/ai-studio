package worker

import (
	"strings"
	"testing"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

func TestLeesopdrachtBlijftInBron(t *testing.T) {
	f := artifact.Files{"lds.project.json": string(artifact.JSON(artifact.Recipe())), "index.html": "<p>één</p>", "map/tekst met ruimte.txt": "één"}
	pakket, err := Build(f)
	if err != nil {
		t.Fatal(err)
	}
	c := contract.Claim{Schema: contract.Schema, Kind: "inspectie", Files: f, Digest: artifact.Hash(pakket), SHA: strings.Repeat("a", 40), Reading: &contract.Reading{SourceJob: artifact.ID()}}
	c.Job = artifact.ID()
	for opdracht, uit := range map[string]string{
		"ls":                 "index.html\nlds.project.json\nmap/tekst met ruimte.txt",
		"git rev-parse HEAD": c.SHA, "wc -c map/tekst met ruimte.txt": "5  map/tekst met ruimte.txt",
		"sha256sum index.html": artifact.Hash([]byte(f["index.html"])) + "  index.html", "herbouw": c.Digest + "  web.zip",
	} {
		c.Reading.Command = opdracht
		res := Run(c)
		if res.Readback == nil || res.Readback.Command != opdracht || res.Readback.Output != uit || res.Files != nil || res.Artifact != nil || res.Fault != "" {
			t.Fatalf("afwijkende leesuitvoer voor %q", opdracht)
		}
	}
	for _, line := range []string{"", "..", "wc -c boven.txt", "wc -c ./index.html", "ls\nls", "wc -c map/../index.html", "ander programma"} {
		c.Reading.Command = line
		if res := Run(c); res.Fault == "" || res.Readback != nil {
			t.Fatal("niet toegestane lezing")
		}
	}
	c.Reading.Command = "herbouw"
	c.Digest = strings.Repeat("a", 64)
	if res := Run(c); res.Fault == "" || res.Readback != nil {
		t.Fatal("ongeldige ZIP-hash geaccepteerd")
	}
	c.Reading = nil
	if res := Run(c); res.Fault == "" || res.Readback != nil {
		t.Fatal("ontbrekende opdracht geaccepteerd")
	}
}
