package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"studio.local/lds/internal/studio"
)

func TestHTTPFoutcontract(t *testing.T) {
	handler := (&studio.Service{Now: time.Now}).Handler(nil, "")
	api := documents()["openapi.json"].(M)
	var input bytes.Buffer
	for path, status := range map[string]int{"/connector/v1/discover": 401, "/connector/v1/health": 401, "/connector/v1/hub-link": 401, "/readyz": 503, "/lifecycle/v1/status": 503, "/healthz": 503, "/v1/integrations/status": 401} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Fatalf("%s gaf %d", path, w.Code)
		}
		op := api["paths"].(map[string]M)[path]["get"].(M)
		response := op["responses"].(M)[strconv.Itoa(status)].(M)
		schema := response["content"].(M)["application/json"].(M)["schema"].(M)
		if ref, ok := schema["$ref"].(string); ok {
			schema = api["components"].(M)["schemas"].(catalog)[ref[len("#/components/schemas/"):]]
		}
		var reply M
		if json.Unmarshal(w.Body.Bytes(), &reply) != nil {
			t.Fatal(path)
		}
		for _, field := range schema["required"].([]string) {
			if reply[field] == nil {
				t.Errorf("%s mist %s", path, field)
			}
		}
		for field := range reply {
			if schema["properties"].(M)[field] == nil {
				t.Errorf("%s onverwacht veld %s", path, field)
			}
		}
		if err := json.NewEncoder(&input).Encode(M{"path": path, "method": "GET", "status": status, "type": "application/json", "reply": reply}); err != nil {
			t.Fatal(err)
		}
	}
	// Gebruik in de contractomgeving ook de volledige JSON Schema-validator.
	if os.Getenv("LDS_CONTRACT_TEST") == "1" {
		cmd := exec.Command("python3", "-B", filepath.Join("tests", "integratie", "contract.py"))
		cmd.Dir = "../.."
		cmd.Stdin = &input
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("Contractcontrole: %s", out)
		}
	}
}
