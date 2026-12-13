//go:build browserproef

package browserprobe

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
)

func TestDrieReceptenEnGebrokenKnop(t *testing.T) {
	dir := os.Getenv("KETEN")
	chrome := os.Getenv("LDS_CHROMIUM")
	if chrome == "" {
		chrome = filepath.Join(dir, "cache/browsers/chromium_headless_shell-1259/chrome-headless-shell-linux64/chrome-headless-shell")
	}
	core, err := filepath.Abs("../../node_modules/playwright-core")
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	e, err := New(filepath.Dir(chrome), core, temp)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for _, name := range []string{"teller", "taken", "pagina"} {
		in := contract.Claim{Schema: contract.Schema, Kind: "review", Name: "Workshop", Prompt: "Een afgeschermde werkruimte", Recipe: name, Files: artifact.Files{"lds.project.json": string(artifact.JSON(artifact.Recipe()))}, SHA: strings.Repeat("a", 40)}
		in.Files, err = worker.Generate(in)
		if err != nil {
			t.Fatal(err)
		}
		in.Artifact, err = worker.Build(in.Files)
		if err != nil {
			t.Fatal(err)
		}
		in.Digest = artifact.Hash(in.Artifact)
		proof, err := e.Inspect(ctx, in)
		if err != nil {
			t.Fatal(name, err)
		}
		c, ok := proof.Summary()
		if !ok || c.Status != "PASS" || proof.Digest != in.Digest || proof.Commit != in.SHA {
			t.Fatal("afwijkende proef", name, c)
		}
		for _, frame := range proof.Screens {
			config, err := png.DecodeConfig(bytes.NewReader(frame.PNG))
			if err != nil || config.Width != frame.Width || config.Height != frame.Height {
				t.Fatal("scherm ontbreekt")
			}
		}
		fmt.Println(name, c.Detail)
		if name != "teller" {
			continue
		}
		broken := strings.Replace(in.Files["index.html"], "Number(el.value)+1", "Number(el.value)+0", 1)
		tested, err := e.run(ctx, name, broken)
		if err != nil {
			t.Fatal(err)
		}
		result, ok := tested.Summary()
		if !ok || result.Status != "FAIL" || tested.Screens[0].Failed != "verhogen" || tested.Screens[1].Failed != "verhogen" {
			t.Fatal("defect niet herkend", result)
		}
		logs := filepath.Join(dir, "logs", "browserworker")
		if err := os.MkdirAll(logs, 0700); err != nil {
			t.Fatal(err)
		}
		for i, screen := range tested.Screens {
			if err := os.WriteFile(filepath.Join(logs, []string{"149-defect-breed.png", "149-defect-smal.png"}[i]), screen.PNG, 0600); err != nil {
				t.Fatal(err)
			}
		}
		fmt.Println("F149 PASS Een opzettelijk defecte tellertoets op beide breedtes herkennen en het foutbeeld bewaren")
		in.Files["index.html"] = broken
		in.Artifact, err = worker.Build(in.Files)
		if err != nil {
			t.Fatal(err)
		}
		in.Digest = artifact.Hash(in.Artifact)
		if _, err = e.Inspect(ctx, in); err == nil {
			t.Fatal("gewijzigde index uitgevoerd")
		}
		in.Recipe = "bestaand"
		if _, err = e.Inspect(ctx, in); err == nil {
			t.Fatal("import uitgevoerd")
		}
		fmt.Println("F150 PASS Een afwijkend bestand en een geïmporteerd script vóór het openen afwijzen")
	}
	if entries, err := os.ReadDir(temp); err != nil || len(entries) != 0 {
		t.Fatal("browsergegevens achtergebleven")
	}
	fmt.Println("F151 PASS Takenlijst, teller en informatiepagina werkelijk bedienen op twee schermformaten zonder extern netwerk")
}

func TestCatalogusEnVrijeVelden(t *testing.T) {
	d := os.Getenv("KETEN")
	chrome := os.Getenv("LDS_CHROMIUM")
	if chrome == "" {
		chrome = filepath.Join(d, "cache/browsers/chromium_headless_shell-1259/chrome-headless-shell-linux64/chrome-headless-shell")
	}
	core, err := filepath.Abs("../../node_modules/playwright-core")
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(filepath.Dir(chrome), core, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range contract.Starters() {
		in := contract.Claim{Schema: contract.Schema, Kind: "review", Name: s.Name, Prompt: s.Goal, Fields: s.Fields, Recipe: s.Recipe, Files: artifact.Files{"lds.project.json": string(artifact.JSON(artifact.Recipe()))}, SHA: strings.Repeat("a", 40)}
		in.Files, err = worker.Generate(in)
		if err != nil {
			t.Fatal(err)
		}
		if c := worker.Audit(in.Files); c.Status != "PASS" {
			t.Fatal(c)
		}
		in.Artifact, err = worker.Build(in.Files)
		if err != nil {
			t.Fatal(err)
		}
		in.Digest = artifact.Hash(in.Artifact)
		proof, err := e.Inspect(t.Context(), in)
		if err != nil {
			t.Fatal(s.ID, err)
		}
		c, ok := proof.Summary()
		if !ok || c.Status != "PASS" || proof.Digest != in.Digest || proof.Commit != in.SHA || len(proof.Screens) != 2 {
			t.Fatal("Ongeldige sjabloonproef", s.ID, c)
		}
		for _, shot := range proof.Screens {
			cfg, err := png.DecodeConfig(bytes.NewReader(shot.PNG))
			if err != nil || cfg.Width != shot.Width || cfg.Height != shot.Height || len(shot.Checks) != 13 {
				t.Fatal("Onvolledige schermproef", s.ID)
			}
		}
		plek := filepath.Join(d, "logs", "browserworker")
		if err := os.MkdirAll(plek, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(plek, s.ID+".html"), []byte(in.Files["index.html"]), 0600); err != nil {
			t.Fatal(err)
		}
		in.Fields[0].Label = "Afwijkend"
		if _, err = e.Inspect(t.Context(), in); err == nil {
			t.Fatal("Vreemde invoervelden bij ongewijzigd pakket")
		}
		fmt.Println(s.ID, c.Detail)
	}
	fmt.Println("F187 PASS Elk sjabloon op twee breedtes bedienen en een afwijkende velddefinitie vóór het openen weigeren")
}
