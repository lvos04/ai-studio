package broker

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"unicode/utf8"

	"studio.local/lds/internal/artifact"
)

// Validate hanteert dezelfde gesloten verzameling veldtypen als Catalog.
// Er zijn geen geneste argumenten, vrije metadata of extra parameters.
func Validate(name string, raw json.RawMessage) (map[string]any, bool) {
	if len(raw) > 24576 || !utf8.Valid(raw) || !json.Valid(raw) {
		return nil, false
	}
	for _, tool := range Catalog() {
		if tool.Name != name {
			continue
		}
		d := json.NewDecoder(bytes.NewReader(raw))
		start, e := d.Token()
		if e != nil || start != json.Delim('{') {
			return nil, false
		}
		args := fields{}
		for d.More() {
			key, err := d.Token()
			field, ok := key.(string)
			prop, defined := tool.Schema["properties"].(fields)[field].(fields)
			_, duplicate := args[field]
			if err != nil || !ok || !defined || duplicate {
				return nil, false
			}
			var v json.RawMessage
			if d.Decode(&v) != nil || string(v) == "null" {
				return nil, false
			}
			switch prop["type"] {
			case "string":
				var s string
				if json.Unmarshal(v, &s) != nil || !artifact.SafeText(s, 4096) {
					return nil, false
				}
				if n, ok := prop["maxLength"].(int); ok && len(s) > n {
					return nil, false
				}
				if options, ok := prop["enum"].([]string); ok && !slices.Contains(options, s) {
					return nil, false
				}
				if p, ok := prop["pattern"].(string); ok {
					if matches, _ := regexp.MatchString(p, s); !matches {
						return nil, false
					}
				}
				args[field] = s
			case "integer":
				var i int
				if json.Unmarshal(v, &i) != nil || i < prop["minimum"].(int) || i > prop["maximum"].(int) {
					return nil, false
				}
				args[field] = i
			case "boolean":
				var b bool
				if json.Unmarshal(v, &b) != nil || b != prop["const"] {
					return nil, false
				}
				args[field] = b
			default:
				return nil, false
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim('}') {
			return nil, false
		}
		for _, field := range tool.Schema["required"].([]string) {
			if _, ok := args[field]; !ok {
				return nil, false
			}
		}
		return args, true
	}
	return nil, false
}
