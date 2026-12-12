// Package broker beschrijft de enige hulpmiddelen die aan een tijdelijke
// opdracht kunnen worden aangeboden. De server bepaalt alle bevoegdheden.
package broker

import (
	"encoding/json"
	"slices"
)

const Protocol = "2025-11-25"

type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"inputSchema"`
}
type Call struct {
	Job       string          `json:"job_id"`
	Fence     int64           `json:"fence"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func stringField(max int) map[string]any {
	return map[string]any{"type": "string", "minLength": 1, "maxLength": max}
}
func choice(values ...string) map[string]any { return map[string]any{"type": "string", "enum": values} }
func pattern(s string) map[string]any        { return map[string]any{"type": "string", "pattern": s} }
func integer(max int) map[string]any {
	return map[string]any{"type": "integer", "minimum": 0, "maximum": max}
}

type fields = map[string]any

func definition(name, description string, properties fields, required ...string) Tool {
	return Tool{Name: name, Description: description, Schema: fields{"type": "object", "properties": properties, "required": required, "additionalProperties": false}}
}
func Catalog() []Tool {
	id := pattern("^[0-9a-f]{24}$")
	sha := pattern("^[0-9a-f]{40}$")
	return []Tool{
		definition("request_agent", "Vraag een begrensde lokale bronanalyse aan op de toegewezen commit.", fields{"task": stringField(200), "provider": choice("lokaal"), "role": choice("audit"), "commit": sha, "budget": integer(0)}, "task", "provider", "role", "commit", "budget"),
		definition("get_job", "Lees uitsluitend de eigen taak, een deeltaak of een gekoppelde processtap.", fields{"job_id": id}, "job_id"),
		definition("wait_job", "Wacht maximaal vijf seconden op een eindtoestand.", fields{"job_id": id, "timeout": integer(5)}, "job_id", "timeout"),
		definition("send_message", "Schrijf een korte projectnotitie met een optionele bewijsreferentie.", fields{"job_id": id, "type": choice("progress", "finding", "question"), "message": stringField(400), "evidence": id}, "job_id", "type", "message"),
		definition("request_build", "Vind de reeds begrensde bouwtaak van deze exacte bronversie.", fields{"project": id, "commit": sha, "template": choice("static-web/v1"), "profile": choice("linux-docker-amd64")}, "project", "commit", "template", "profile"),
		definition("request_review", "Vraag de vaste, onafhankelijke controle uit het lopende plan op.", fields{"commit": sha, "checklist": choice("web-v1"), "independent": fields{"type": "boolean", "const": true}}, "commit", "checklist", "independent"),
		definition("request_approval", "Reserveer het besluit voor de getoetste kandidaat. Dit geeft zelf geen toestemming.", fields{"operation": choice("release.candidate"), "target": sha, "impact": stringField(240), "expiry": integer(1800)}, "operation", "target", "impact", "expiry"),
		definition("submit_result", "Lever een advies en open punten in voor de toegewezen adviestaak.", fields{"job_id": id, "commit": sha, "summary": stringField(300), "open_issues": stringField(160)}, "job_id", "commit", "summary"),
		definition("cancel_job", "Stop het toegewezen pad met de afhankelijke taken en behoud de bron.", fields{"job_id": id, "reason": stringField(180)}, "job_id", "reason"),
	}
}
func Known(name string) bool {
	return slices.ContainsFunc(Catalog(), func(t Tool) bool { return t.Name == name })
}
func ReadOnly(name string) bool { return name == "get_job" || name == "wait_job" }
