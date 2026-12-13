// Command schema leidt de machineschema's af uit de berichten van de beheerlaag.
package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/broker"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/studio"
)

type M = map[string]any
type catalog map[string]M

func ref(name string) M        { return M{"$ref": "#/components/schemas/" + name} }
func text() M                  { return M{"type": "string"} }
func number() M                { return M{"type": "integer"} }
func yes() M                   { return M{"type": "boolean"} }
func choice(names ...string) M { return M{"type": "string", "enum": names} }
func object(properties M, keys string) M {
	result := M{"type": "object", "properties": properties, "additionalProperties": false}
	if keys != "" {
		result["required"] = strings.Fields(keys)
	}
	return result
}
func array(item M) M { return M{"type": "array", "items": item} }
func (c catalog) properties(t reflect.Type) M {
	fields := M{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" && f.Anonymous {
			for k, v := range c.properties(f.Type) {
				fields[k] = v
			}
			continue
		}
		if name == "" {
			name = strings.ToLower(f.Name)
		}
		entry := c.typ(f.Type)
		switch name {
		case "api_key", "password", "otp", "grant", "code":
			entry["writeOnly"] = true
		case "sha256", "data_sha256", "dialog_sha256", "engine_sha256", "draft_sha256", "plan_sha256", "arguments_hash":
			entry["pattern"] = "^[0-9a-f]{64}$"
		}
		fields[name] = entry
	}
	return fields
}
func (c catalog) typ(t reflect.Type) M {
	if t == reflect.TypeOf(time.Time{}) {
		return M{"type": "string", "format": "date-time"}
	}
	if t == reflect.TypeOf(json.RawMessage{}) {
		return M{"type": "object"}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return c.typ(t.Elem())
	case reflect.String:
		return text()
	case reflect.Bool:
		return yes()
	case reflect.Int, reflect.Int64, reflect.Int32, reflect.Int16, reflect.Uint, reflect.Uint64:
		return number()
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return M{"type": "string", "contentEncoding": "base64"}
		}
		return M{"type": []string{"array", "null"}, "items": c.typ(t.Elem())}
	case reflect.Map:
		return M{"type": []string{"object", "null"}, "additionalProperties": c.typ(t.Elem())}
	case reflect.Interface:
		return M{}
	case reflect.Struct:
		n := t.Name()
		if n == "" {
			return object(c.properties(t), "")
		}
		if c[n] == nil {
			c[n] = M{}
			c[n] = object(c.properties(t), "")
		}
		return ref(n)
	}
	panic("Onbekend gegevenstype " + t.String())
}

func (c catalog) body(r route) M {
	fields := c.properties(reflect.TypeOf(r.body))
	schema := object(fields, r.required)
	switch r.path {
	case "projects/import":
		var names []string
		for _, t := range contract.Targets {
			names = append(names, t.ID)
		}
		fields["target"] = choice(names...)
		fields["confirm"] = M{"const": true}
		var starters []string
		for _, v := range contract.Starters() {
			starters = append(starters, v.ID)
		}
		fields["starter"] = choice(starters...)
	case "goals", "builds", "goals/proposal":
		if r.path == "goals/proposal" {
			delete(fields, "plan_sha256")
		}
		fields["budget"] = M{"const": 0}
		fields["provider"] = choice("lokaal", "")
		fields["minutes"] = M{"type": "integer", "minimum": 0, "maximum": 720, "default": 60}
		fields["max_requests"] = M{"type": "integer", "anyOf": []M{{"const": 0}, {"minimum": 5, "maximum": 64}}, "default": 16}
		fields["recipe"] = choice("taken", "teller", "pagina", "bestaand", "register", "")
		fields["fields"].(M)["minItems"] = 2
		fields["fields"].(M)["maxItems"] = 6
		fields["fields"].(M)["items"] = object(M{"label": M{"type": "string", "minLength": 1, "maxLength": 32}, "kind": choice("tekst", "aantal", "bedrag", "datum", "keuze")}, "label kind")
		fields["requirements"].(M)["maxItems"] = 12
	case "capacity":
		fields["health"] = choice("ok", "alarm")
	case "workers/pair", "workers/pulse":
		fields["schema"] = M{"const": contract.Schema}
		if r.path == "workers/pair" {
			fields["browser_contract"] = M{"const": contract.BrowserContract()}
			fields["version"] = choice(contract.PreviousWorker, contract.WorkerVersion)
			fields["worker_sha256"] = M{"type": "string", "pattern": "^[a-f0-9]{64}$"}
			fields["role"] = choice("maker", "ci", "audit")
		}
	case "workers/invite":
		fields["role"] = choice("maker", "ci", "audit")
	case "projects/{id}/messages":
		fields["role"] = choice("bron", "planner", "audit", "notitie", "programma")
	case "runners/provision":
		fields["profile"] = M{"const": "linux-docker-amd64"}
		fields["cpu"] = M{"type": "integer", "minimum": 1, "maximum": 4}
		fields["memory"] = M{"type": "integer", "minimum": 512, "maximum": 8192}
		fields["confirm"] = M{"const": true}
	case "runners/{id}/upgrade":
		fields["worker_sha256"] = M{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	case "runners/{id}/action":
		fields["action"] = choice("pause", "drain", "resume", "restart", "revoke", "update")
	case "accounts":
		fields["role"] = choice("viewer", "reviewer")
	case "reviews":
		fields["verdict"] = choice("ACCEPTED", "REJECTED")
	case "deployments", "deployments/request":
		fields["target"] = M{"const": "staging"}
		if r.path == "deployments/request" {
			fields["action"] = choice("install", "rollback", "remove")
		}
	case "jobs/delegate":
		fields["provider"] = M{"const": "lokaal"}
		fields["budget"] = M{"const": 0}
	case "emergency":
		fields["confirm"] = M{"const": "Studio"}
	case "tools/call":
		var alternatives []M
		for _, tool := range broker.Catalog() {
			alternatives = append(alternatives, M{"properties": M{"name": M{"const": tool.Name}, "arguments": tool.Schema}})
		}
		schema["oneOf"] = alternatives
	}
	for _, k := range strings.Fields(r.required) {
		if fields[k] == nil {
			panic(fmt.Sprintf("Ontbrekend veld %s voor %s", k, r.path))
		}
	}
	return schema
}

func (c catalog) reply(r route) M {
	if r.body == nil {
		switch r.path {
		case "readyz", "lifecycle/v1/status":
			return lifecycleSchema(r.path, "ready")
		case "integrations/status":
			return object(M{"app_id": choice("ai-studio"), "status": choice("ok")}, "app_id status")
		case "healthz":
			return object(M{"status": text(), "version": text()}, "status version")
		case "accounts":
			return array(c.typ(reflect.TypeOf(studio.Actor{})))
		case "events":
			return array(c.typ(reflect.TypeOf(studio.Event{})))
		case "usage":
			return c.typ(reflect.TypeOf(studio.Usage{}))
		case "state":
			return M{"type": "object", "properties": M{"local_workers": array(text()), "worker_kit": M{"oneOf": []M{{"type": "null"}, object(M{"worker_sha256": text(), "certificate_sha256": text(), "worker_version": text()}, "worker_sha256 certificate_sha256 worker_version")}}, "studio": c.typ(reflect.TypeOf(studio.Public{})), "revision": number(), "version": text(), "starters": array(c.typ(reflect.TypeOf(contract.Starter{}))), "targets": array(c.typ(reflect.TypeOf(contract.Target{})))}, "required": []string{"studio", "version", "revision", "targets", "starters", "local_workers"}}
		case "releases/{id}/image-profile":
			return c.typ(reflect.TypeOf(contract.InstallProfile{}))
		case "projects/{id}/source":
			return object(M{"files": c.typ(reflect.TypeOf(artifact.Files{})), "commit": text()}, "files commit")
		case "jobs/{id}/terminal":
			return c.typ(reflect.TypeOf(studio.TerminalView{}))
		case "jobs/{id}":
			return c.typ(reflect.TypeOf(studio.Job{}))
		case "session":
			user := c.properties(reflect.TypeOf(studio.Actor{}))
			user["csrf"] = text()
			user["mfa"] = yes()
			return object(M{"installation": text(), "bootstrap": yes(), "version": text(), "user": object(user, "id name role project csrf mfa")}, "bootstrap version")
		case "projects/{id}/messages":
			return object(M{"items": array(c.typ(reflect.TypeOf(studio.Answer{}))), "before": number()}, "items before")
		}
	} else {
		switch r.path {
		case "integrations/key":
			return M{"oneOf": []M{object(M{"api_key": text()}, "api_key"), object(M{"active": yes()}, "active")}}
		case "bootstrap", "login", "logout":
			return object(M{"authenticated": yes()}, "authenticated")
		case "goals/proposal":
			return object(M{"plan": c.typ(reflect.TypeOf(studio.Proposal{})), "sha256": M{"type": "string", "pattern": "^[0-9a-f]{64}$"}}, "plan sha256")
		case "goals", "builds":
			return object(M{"id": text(), "job_id": text(), "state": text()}, "id state")
		case "projects/import":
			return object(M{"id": text(), "commit": text(), "state": text()}, "id commit state")
		case "workers/{id}/replace-local":
			return object(M{"id": text()}, "id")
		case "workers/invite":
			return object(M{"id": text(), "code": text(), "expires": M{"type": "string", "format": "date-time"}}, "id code expires")
		case "workers/claim":
			return object(M{"claim": c.typ(reflect.TypeOf(contract.Claim{}))}, "")
		case "workers/pair":
			return c.typ(reflect.TypeOf(contract.Credential{}))
		case "runners/provision", "runners/{id}/upgrade", "issues", "jobs/{id}/terminal", "jobs/{id}/pause", "jobs/{id}/resume":
			return object(M{"id": text(), "state": text()}, "id state")
		case "jobs/delegate":
			return object(M{"job_id": text()}, "job_id")
		case "releases":
			return object(M{"id": text(), "version": text(), "digest": text()}, "id version digest")
		case "approvals/{id}/decision":
			return object(M{"id": text(), "status": text()}, "id status")
		}
	}
	return M{"type": "object"}
}

func projectSchema() M {
	m := artifact.Recipe()
	result := object(M{"schema": M{"const": m.Schema}, "target": M{"const": m.Target}, "recipe": M{"const": m.Recipe}, "network": M{"const": m.Network}, "tests": M{"const": m.Tests}}, "schema target recipe network tests")
	result["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	result["title"] = "Projectmanifest voor het vaste webrecept"
	return result
}

func eventSchema() M {
	s := object(catalog{}.properties(reflect.TypeOf(studio.Event{})), "sequence event_id schema_version project aggregate_id type occurred_at actor_ref correlation_id causation_id payload")
	s["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	p := s["properties"].(M)
	p["schema_version"] = M{"const": 1}
	p["sequence"] = M{"type": "integer", "minimum": 1}
	p["payload"] = object(M{"message": text()}, "message")
	s["title"] = "Gebeurtenis in de studio"
	return s
}
