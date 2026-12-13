// Package web maakt alleen data-gedreven webvoorbeelden uit ingebouwde sjablonen.
package web

import (
	_ "embed"
	"html/template"
	"strings"

	"studio.local/lds/internal/contract"
)

//go:embed register.html
var bron string
var formulier = template.Must(template.New("register").Parse(bron))

func Register(titel, doel, accent string, velden []contract.Field) (string, error) {
	if e := contract.CheckFields("register", velden); e != nil {
		return "", e
	}
	var html strings.Builder
	e := formulier.Execute(&html, struct {
		Titel, Doel, Accent string
		Velden              []contract.Field
	}{titel, doel, accent, velden})
	return html.String(), e
}
