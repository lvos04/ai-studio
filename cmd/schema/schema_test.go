package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"studio.local/lds/internal/studio"
)

func TestBroncontract(t *testing.T) {
	for file, data := range documents() {
		b, e := os.ReadFile(filepath.Join("..", "..", "packages", "contracts", file))
		if e != nil || !bytes.Equal(b, encode(data)) {
			t.Fatalf("%s wijkt af, vernieuw met go run ./cmd/schema", file)
		}
	}
}
func TestBevoegdhedenEnHerhaling(t *testing.T) {
	names := map[string]bool{}
	for _, r := range routes {
		method := "GET"
		if r.body != nil {
			method = "POST"
		}
		names[method+" "+r.path] = true
		schemes := security(r)
		switch r.access {
		case "open", "pair":
			if len(schemes) > 0 {
				t.Error(r.path)
			}
		case "key":
			if schemes[0]["apiKey"] == nil || schemes[1]["apiBearer"] == nil {
				t.Error(r.path)
			}
		case "hub":
			if schemes[0]["hub"] == nil {
				t.Error(r.path)
			}
		case "grant":
			if schemes[0]["taak"] == nil {
				t.Error(r.path)
			}
		case "ci", "worker":
			if schemes[0]["worker"] == nil {
				t.Error(r.path)
			}
		case "owner", "owner-lab", "session", "project", "reviewer":
			if schemes[0]["sessie"] == nil || r.body != nil && schemes[0]["csrf"] == nil {
				t.Error(r.path)
			}
		default:
			t.Error(r.path)
		}
		if r.body != nil && studio.RequiresKey(strings.ReplaceAll(r.path, "{id}", "voorbeeld")) {
			has := false
			for _, p := range parameters(r) {
				has = has || p["name"] == "Idempotency-Key" && p["required"] == true
			}
			if !has {
				t.Error("Ontbrekende herhaalsleutel", r.path)
			}
		}
	}
	for _, name := range []string{"POST projects/import", "POST goals/proposal", "POST goals", "POST jobs/delegate", "GET jobs/{id}", "POST jobs/{id}/cancel", "POST jobs/{id}/pause", "POST jobs/{id}/resume", "GET events", "POST runners/provision", "POST workers/pair", "POST builds", "POST reviews", "POST approvals/{id}/decision", "POST releases", "GET artifacts/{id}/download", "POST deployments"} {
		if !names[name] {
			t.Error("Verplichte bewerking ontbreekt", name)
		}
	}
}
