// Package checkedjson verwerpt dubbelzinnige veldnamen voordat een contract
// wordt ingelezen. Geldt ook voor geneste objecten, lijsten en Unicode-escapes.
package checkedjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

var ErrFormat = errors.New("onbekend, onvolledig of dubbelzinnig JSON-formaat")

func Decode(b []byte, target any) error {
	if !utf8.Valid(b) || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return ErrFormat
	}
	scan := json.NewDecoder(bytes.NewReader(b))
	scan.UseNumber()
	if !value(scan, 0) {
		return ErrFormat
	}
	if _, err := scan.Token(); err != io.EOF {
		return ErrFormat
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil {
		return ErrFormat
	}
	return nil
}

func value(d *json.Decoder, depth int) bool {
	if depth > 40 {
		return false
	}
	v, err := d.Token()
	if err != nil {
		return false
	}
	switch v {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			k, e := d.Token()
			key, ok := k.(string)
			if e != nil || !ok || len(seen) >= 4096 {
				return false
			}
			key = strings.ToUpper(key)
			if seen[key] || !value(d, depth+1) {
				return false
			}
			seen[key] = true
		}
		end, e := d.Token()
		return e == nil && end == json.Delim('}')
	case json.Delim('['):
		count := 0
		for d.More() {
			count++
			if count > 4096 || !value(d, depth+1) {
				return false
			}
		}
		end, e := d.Token()
		return e == nil && end == json.Delim(']')
	default:
		return true
	}
}
