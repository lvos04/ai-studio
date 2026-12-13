package contract

import (
	"slices"
	"strings"
	"testing"

	"studio.local/lds/internal/artifact"
)

func TestVeldgrenzen(t *testing.T) {
	tek := Field{Label: "Titel", Kind: "tekst"}
	twee := Field{Label: "Príjs (€)", Kind: "bedrag"}
	for _, rij := range [][]Field{
		nil, {}, {tek}, {twee, tek}, {tek, tek}, {tek, {Label: "TiTeL", Kind: "aantal"}},
		{tek, {Label: "Start  dag", Kind: "datum"}}, {tek, {Label: "Start ", Kind: "datum"}},
		{tek, {Label: "<label>", Kind: "tekst"}}, {tek, {Label: "Geen", Kind: "script"}},
		{tek, {Label: "Prijs", Kind: "bedrag"}, {Label: "1", Kind: "aantal"}, {Label: "2", Kind: "aantal"}, {Label: "3", Kind: "aantal"}, {Label: "4", Kind: "aantal"}, {Label: "5", Kind: "aantal"}},
		{tek, {Label: strings.Repeat("a", 33), Kind: "tekst"}},
		{tek, {Label: "Dag\nNaam", Kind: "aantal"}},
	} {
		if CheckFields("register", rij) == nil {
			t.Fatalf("Ongeldige lijst aanvaard: %v", rij)
		}
	}
	if CheckFields("teller", []Field{}) == nil || CheckFields("bestaand", []Field{tek, twee}) == nil {
		t.Fatal("Velden zonder passend recept")
	}
	if CheckFields("register", []Field{tek, {Label: "Maart (jaar 1)", Kind: "datum"}, {Label: "Zoë", Kind: "tekst"}}) != nil {
		t.Fatal("Geldige veldnaam geweigerd")
	}
}

func TestCatalogusZonderKernwijziging(t *testing.T) {
	lijst := Starters()
	if len(lijst) < 3 {
		t.Fatal("Ontbrekende voorbeelden")
	}
	eerste := lijst[0].ID
	lijst[0].Fields[0].Label = "Aangepast"
	if LookupStarter(eerste).Fields[0].Label == "Aangepast" {
		t.Fatal("Partijen delen velden")
	}
	ander := lijst[0]
	ander.ID = "inschrijving-v2"
	ander.Version = "2.1"
	ander.Name = "Inschrijving"
	gewijzigd := append(lijst, ander)
	if n, e := loadCatalog(artifact.JSON(gewijzigd)); e != nil || len(n) != len(gewijzigd) {
		t.Fatal("Extra sjabloon niet uit gegevens geladen", e)
	}
	if _, e := loadCatalog(artifact.JSON(append(lijst, lijst[0]))); e == nil {
		t.Fatal("Dubbele code")
	}
	for _, verander := range []func(*Starter){
		func(s *Starter) { s.Profile = "ander" },
		func(s *Starter) { s.Goal = "" },
		func(s *Starter) { s.License = "onbekend" },
		func(s *Starter) { s.Recipe = "anders" },
		func(s *Starter) { s.Version = "3.1" },
		func(s *Starter) { s.ID = "../bestand" },
		func(s *Starter) { s.Fields = slices.Clone(s.Fields[:1]) },
	} {
		v := ander
		verander(&v)
		if _, e := loadCatalog(artifact.JSON([]Starter{v})); e == nil {
			t.Error("Beschadigd sjabloon aanvaard")
		}
	}
	if _, e := loadCatalog([]byte(`[{"id":"a-v1","id":"b-v1"}]`)); e == nil {
		t.Error("Dubbele sleutel")
	}
}
