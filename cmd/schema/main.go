package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"studio.local/lds/internal/broker"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/studio"
)

func param(where, name string, required bool, s M) M {
	return M{"in": where, "name": name, "required": required, "schema": s}
}
func parameters(r route) []M {
	var p []M
	if strings.Contains(r.path, "{id}") {
		p = append(p, param("path", "id", true, M{"type": "string", "minLength": 1, "maxLength": 80}))
	}
	if r.body != nil {
		if studio.RequiresKey(r.path) || r.path == "tools/call" {
			k := param("header", "Idempotency-Key", r.path != "tools/call", M{"type": "string", "minLength": 8, "maxLength": 100})
			k["description"] = "Gebruik per handeling één unieke waarde en bij een herhaling exact dezelfde aanvraag. Voor hulpmiddelen verplicht bij schrijfacties."
			p = append(p, k)
		}
		return p
	}
	switch r.path {
	case "events":
		seq := M{"type": "integer", "minimum": 0}
		p = append(p, param("query", "cursor", false, seq), param("query", "project", false, text()), param("query", "stream", false, choice("0", "1")), param("query", "recent", false, choice("0", "1")), param("header", "Last-Event-ID", false, seq))
	case "projects/{id}/messages":
		p = append(p, param("query", "before", false, number()))
	case "projects/{id}/source", "projects/{id}/export":
		p = append(p, param("query", "commit", false, text()))
	}
	return p
}
func security(r route) []M {
	switch r.access {
	case "open", "pair":
		return []M{}
	case "key":
		return []M{{"apiKey": []string{}}, {"apiBearer": []string{}}}
	case "hub":
		return []M{{"hub": []string{}}}
	case "worker", "ci":
		return []M{{"worker": []string{}}}
	case "grant":
		return []M{{"taak": []string{}}}
	}
	keys := M{"sessie": []string{}}
	if r.body != nil {
		keys["csrf"] = []string{}
	}
	return []M{keys}
}
func response(c catalog, r route) M {
	code := "200"
	msg := "Verwerkt"
	switch r.path {
	case "projects/import", "goals", "builds", "issues", "runners/provision":
		code = "202"
		msg = "De opdracht is geaccepteerd. Volg de toestand via gebeurtenissen."
	}
	content := M{"application/json": M{"schema": c.reply(r)}}
	download := false
	switch r.path {
	case "projects/{id}/summary":
		content = M{"text/html": M{"schema": text()}}
		download = true
	case "goals/{id}/preview", "projects/{id}/staging":
		content = M{"text/html": M{"schema": text()}}
	case "events":
		content["text/event-stream"] = M{"schema": text()}
	case "workers/{id}/package", "projects/{id}/export", "examples/{id}/download", "releases/{id}/image", "releases/{id}/image-manual":
		media := map[string]string{"workers/{id}/package": "application/zip", "projects/{id}/export": "application/zip", "examples/{id}/download": "application/octet-stream", "releases/{id}/image": "application/x-tar", "releases/{id}/image-manual": "text/markdown"}
		content = M{media[r.path]: M{}}
		download = true
	case "projects/{id}/report", "projects/{id}/brief", "releases/{id}/image-sbom", "releases/{id}/image-profile":
		download = true
	case "artifacts/{id}/download":
		content["application/zip"] = M{}
		content["image/png"] = M{}
		download = true
	}
	ok := M{"description": msg, "content": content}
	if download {
		ok["headers"] = M{"X-Content-SHA256": M{"schema": M{"type": "string", "pattern": "^[a-f0-9]{64}$"}}, "Content-Disposition": M{"schema": text()}}
	}
	result := M{code: ok, "default": failure("Weigering, ongeldige invoer, conflict, limiet of dienstfout", ref("Fout"))}
	switch r.path {
	case "healthz":
		result["503"] = failure("Database niet bereikbaar", object(M{"status": choice("DATABASE_UNAVAILABLE")}, "status"))
	case "readyz", "lifecycle/v1/status":
		result["503"] = failure("Kerndienst niet beschikbaar", lifecycleSchema(r.path, "unavailable"))
	case "integrations/status":
		result["401"] = failure("Ongeldige API-key", ref("Fout"))
	}
	if r.access == "hub" {
		result["401"] = failure("Hub-machtiging geweigerd", ref("HubWeigering"))
		result["503"] = failure("Controle op herhaling niet beschikbaar", ref("HubFout"))
		for _, status := range []string{"400", "409", "413", "422", "501"} {
			result[status] = failure("Connectorfout", ref("HubFout"))
		}
	}
	return result
}
func failure(description string, schema M) M {
	return M{"description": description, "content": M{"application/json": M{"schema": schema}}}
}
func lifecycleSchema(path, status string) M {
	fields := M{"status": choice(status), "version": text(), "last_error": object(M{"code": choice("koppelstatus_onleesbaar")}, "code")}
	required := "status version"
	if path == "lifecycle/v1/status" {
		fields["app_id"] = choice("ai-studio")
		fields["contract_version"] = choice("1.5")
		fields["observed_at"] = M{"type": "string", "format": "date-time"}
		fields["reason_code"] = text()
		fields["portal"] = choice("/")
		fields["capabilities"] = array(text())
		required += " app_id contract_version observed_at reason_code portal capabilities"
	}
	return object(fields, required)
}
func hubError(unauthorized bool) M {
	fields := M{"code": text(), "message": text(), "trace_id": M{"type": "string", "format": "uuid"}, "details": object(M{"reason": text()}, "reason")}
	required := "code message trace_id"
	if unauthorized {
		fields["code"] = choice("unauthorized")
		required += " details"
	}
	return object(fields, required)
}
func documents() map[string]any {
	paths := map[string]M{}
	c := catalog{"HubFout": hubError(false), "HubWeigering": hubError(true), "Fout": object(M{"error": text()}, "error")}
	for _, r := range routes {
		path := "/v1/" + r.path
		if r.path == "healthz" || r.path == "readyz" || strings.HasPrefix(r.path, "connector/") || strings.HasPrefix(r.path, "lifecycle/") {
			path = "/" + r.path
		}
		method := "get"
		if r.body != nil {
			method = "post"
		}
		op := M{"summary": r.summary, "security": security(r), "x-lds-access": r.access, "responses": response(c, r)}
		if params := parameters(r); len(params) > 0 {
			op["parameters"] = params
		}
		if r.body != nil {
			op["requestBody"] = M{"required": true, "content": M{"application/json": M{"schema": c.body(r)}}}
		}
		op["operationId"] = method + "_" + strings.NewReplacer("/", "_", "-", "_", "{id}", "id").Replace(r.path)
		if paths[path] == nil {
			paths[path] = M{}
		}
		if paths[path][method] != nil {
			panic("Dubbele route " + path)
		}
		paths[path][method] = op
	}
	auth := M{
		"apiKey":    M{"type": "apiKey", "in": "header", "name": "X-API-Key"},
		"apiBearer": M{"type": "http", "scheme": "bearer"},
		"sessie":    M{"type": "apiKey", "in": "cookie", "name": "__Host-lds"},
		"csrf":      M{"type": "apiKey", "in": "header", "name": "X-LDS-CSRF"},
		"hub":       M{"type": "http", "scheme": "bearer", "bearerFormat": "JWT", "description": "Alleen de gekoppelde Hub met een ondertekende dienstmachtiging."},
		"worker":    M{"type": "http", "scheme": "bearer", "description": "Alleen de gekoppelde worker."},
		"taak":      M{"type": "http", "scheme": "bearer", "description": "Tijdelijk recht van de actieve toewijzing."},
	}
	openapi := M{"openapi": "3.1.1", "info": M{"title": "Leon Development Studio", "version": contract.Version, "description": "Experimentele beheer-API. Gebruik uitsluitend TLS. De eigenschap x-lds-access beschrijft de vereiste rol. De interne registratieverbinding en de lus voor Git-meldingen zijn afzonderlijke protocollen."}, "paths": paths, "components": M{"schemas": c, "securitySchemes": auth}}
	return map[string]any{"openapi.json": openapi, "project.schema.json": projectSchema(), "event.schema.json": eventSchema(), "tools.json": M{"protocolVersion": broker.Protocol, "tools": broker.Catalog()}}
}
func encode(doc any) []byte {
	data, e := json.MarshalIndent(doc, "", "  ")
	if e != nil {
		panic(e)
	}
	return append(data, '\n')
}
func main() {
	dir := flag.String("uit", "packages/contracts", "Bestemmingsmap")
	check := flag.Bool("controleer", false, "Vergelijk met de vastgelegde bestanden")
	flag.Parse()
	if !*check {
		if e := os.MkdirAll(*dir, 0755); e != nil {
			panic(e)
		}
	}
	docs := documents()
	for name, doc := range docs {
		out := filepath.Join(*dir, name)
		data := encode(doc)
		if *check {
			raw, e := os.ReadFile(out)
			if e != nil || !bytes.Equal(raw, data) {
				fmt.Fprintln(os.Stderr, "Contract wijkt af", name)
				os.Exit(1)
			}
		} else if e := os.WriteFile(out, data, 0644); e != nil {
			panic(e)
		}
	}
	fmt.Printf("%d contracten en %d HTTP-bewerkingen gecontroleerd\n", len(docs), len(routes))
}
