package studio

import (
	"context"
	"net/http"
	"os"
	"time"

	"studio.local/lds/internal/contract"
)

// Openbare controles bevatten geen adressen, namen, aantallen of foutteksten.
func (s *Service) coreStatus(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if s.DB == nil || s.DB.Ping(ctx) != nil {
		return "database"
	}
	if s.Forge != nil {
		if _, err := s.Forge.Probe(ctx); err != nil {
			return "git"
		}
	}
	probe, err := os.CreateTemp(s.Data, ".ready-*")
	if err != nil {
		return "opslag"
	}
	closeErr := probe.Close()
	if os.Remove(probe.Name()) != nil || closeErr != nil {
		return "opslag"
	}
	return ""
}

func (a *API) lifecycle(w http.ResponseWriter, r *http.Request) {
	failure := a.coreStatus(r.Context())
	status, code := "ready", 200
	if failure != "" {
		status, code = "unavailable", 503
	}
	result := Result{"status": status, "version": contract.Version}
	if a.platform.unreadable {
		result["last_error"] = Result{"code": "koppelstatus_onleesbaar"}
	}
	if r.URL.Path == "/lifecycle/v1/status" {
		result["app_id"] = appID
		result["contract_version"] = "1.5"
		result["observed_at"] = a.Now()
		result["reason_code"] = failure
		result["portal"] = "/"
		result["capabilities"] = []string{"web", "read"}
	}
	writeJSON(w, code, result)
}
