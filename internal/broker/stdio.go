package broker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"studio.local/lds/internal/contract"
)

type Execute func(context.Context, string, json.RawMessage, string) (map[string]any, error)
type frame struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func validID(s json.RawMessage) bool {
	if len(s) == 0 || len(s) > 100 {
		return false
	}
	if s[0] == '"' {
		var id string
		return json.Unmarshal(s, &id) == nil && strings.TrimSpace(id) != ""
	}
	_, e := strconv.ParseInt(string(s), 10, 64)
	return e == nil
}
func response(id json.RawMessage, result any) fields {
	return fields{"jsonrpc": "2.0", "id": id, "result": result}
}
func failure(id json.RawMessage, code int, msg string) fields {
	return fields{"jsonrpc": "2.0", "id": id, "error": fields{"code": code, "message": msg}}
}
func toolReply(id json.RawMessage, result fields, e error) fields {
	data := fields{}
	if e != nil {
		data["content"] = []fields{{"type": "text", "text": "Opdracht geweigerd of tijdelijk niet beschikbaar. Controleer invoer, taakrechten en geldigheid."}}
		data["isError"] = true
	} else {
		b, _ := json.Marshal(result)
		data["content"] = []fields{{"type": "text", "text": string(b)}}
		data["structuredContent"] = result
		data["isError"] = false
	}
	return response(id, data)
}

// Serve spreekt uitsluitend het versiegebonden JSON-RPC-protocol op stdio.
// De identiteit van de werkopdracht is geen onderdeel van de toolargumenten.
func Serve(ctx context.Context, in io.Reader, out io.Writer, exec Execute) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 32768)
	enc := json.NewEncoder(out)
	init, ready := false, false
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		item := bytes.TrimSpace(scanner.Bytes())
		if len(item) == 0 {
			continue
		}
		var f frame
		var result fields
		switch {
		case !json.Valid(item):
			result = failure(nil, -32700, "Ongeldige JSON")
		case json.Unmarshal(item, &f) != nil || f.Version != "2.0" || f.Method == "":
			result = failure(nil, -32600, "Ongeldig verzoek")
		case f.ID == nil:
			if f.Method == "notifications/initialized" && init {
				ready = true
			}
			continue
		case !validID(f.ID):
			result = failure(nil, -32600, "Ongeldig berichtnummer")
		case f.Method == "ping":
			result = response(f.ID, fields{})
		case f.Method == "initialize" && !init:
			var p struct {
				Protocol     string                         `json:"protocolVersion"`
				Capabilities fields                         `json:"capabilities"`
				Client       struct{ Name, Version string } `json:"clientInfo"`
			}
			if json.Unmarshal(f.Params, &p) != nil || p.Protocol == "" || p.Client.Name == "" || p.Client.Version == "" || p.Capabilities == nil {
				result = failure(f.ID, -32602, "Onvolledige aanmelding")
				break
			}
			init = true
			result = response(f.ID, fields{"protocolVersion": Protocol, "capabilities": fields{"tools": fields{"listChanged": false}}, "serverInfo": fields{"name": "lds-opdracht", "version": contract.Version}})
		case !ready:
			result = failure(f.ID, -32002, "Eerst initialiseren")
		case f.Method == "tools/list":
			result = response(f.ID, fields{"tools": Catalog()})
		case f.Method == "tools/call":
			var p struct {
				Name string          `json:"name"`
				Args json.RawMessage `json:"arguments"`
				Meta json.RawMessage `json:"_meta"`
			}
			if json.Unmarshal(f.Params, &p) != nil || !Known(p.Name) || len(p.Args) == 0 || p.Args[0] != '{' {
				result = failure(f.ID, -32602, "Onbekend hulpmiddel of ontbrekende invoer")
				break
			}
			v, err := exec(ctx, p.Name, p.Args, string(f.ID))
			result = toolReply(f.ID, v, err)
		default:
			result = failure(f.ID, -32601, "Methode niet beschikbaar")
		}
		if e := enc.Encode(result); e != nil {
			return errors.New("uitvoerstroom gesloten")
		}
	}
	if scanner.Err() != nil {
		return errors.New("bericht te groot of invoer onderbroken")
	}
	return nil
}
