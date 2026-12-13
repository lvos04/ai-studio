package contract

import (
	_ "embed"
	"errors"
	"regexp"
	"slices"
	"strings"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/checkedjson"
)

// Een veld is uitsluitend data. Het voegt geen eigen code of bouwopdracht toe.
type Field struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

type Starter struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Version string  `json:"version"`
	License string  `json:"license"`
	Profile string  `json:"profile"`
	Recipe  string  `json:"recipe"`
	Goal    string  `json:"goal"`
	Fields  []Field `json:"fields"`
}

var labelPattern = regexp.MustCompile(`^[\pL\pN][\pL\pM\pN ()+.,/-]{0,31}$`)
var starterID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,32}-v[1-9][0-9]?$`)
var starterVersion = regexp.MustCompile(`^[1-9][0-9]?\.[0-9]{1,3}$`)

func CheckFields(recipe string, fields []Field) error {
	if recipe != "register" {
		if fields != nil {
			return errors.New("Velden horen alleen bij het recept Formulier en lijst")
		}
		return nil
	}
	if len(fields) < 2 || len(fields) > 6 || fields[0].Kind != "tekst" {
		return errors.New("Gebruik twee tot zes velden met eerst een tekstveld")
	}
	names := map[string]bool{}
	for _, f := range fields {
		if !labelPattern.MatchString(f.Label) || !artifact.SafeText(f.Label, 80) || strings.TrimSpace(f.Label) != f.Label || strings.Contains(f.Label, "  ") {
			return errors.New("Begin elke veldnaam met een letter of cijfer en gebruik maximaal 32 tekens zonder dubbele spaties")
		}
		name := strings.ToLower(f.Label)
		if names[name] {
			return errors.New("Geef elk veld een andere naam")
		}
		names[name] = true
		if !slices.Contains([]string{"tekst", "aantal", "bedrag", "datum", "keuze"}, f.Kind) {
			return errors.New("Kies een ondersteund veldtype")
		}
	}
	return nil
}

//go:embed starters.json
var starterData []byte

var starters = func() []Starter {
	items, err := loadCatalog(starterData)
	if err != nil {
		panic(err)
	}
	return items
}()

func loadCatalog(data []byte) ([]Starter, error) {
	var items []Starter
	if err := checkedjson.Decode(data, &items); err != nil || len(items) == 0 || len(items) > 32 {
		return nil, errors.New("Onleesbare sjablooncatalogus")
	}
	seen := map[string]bool{}
	for _, x := range items {
		if !starterID.MatchString(x.ID) || seen[x.ID] || !starterVersion.MatchString(x.Version) || !strings.HasSuffix(x.ID, "-v"+strings.Split(x.Version, ".")[0]) ||
			x.License != "NOASSERTION" || x.Profile != "linux-docker-amd64" || x.Recipe != "register" ||
			!labelPattern.MatchString(x.Name) || !artifact.SafeText(x.Goal, 240) || strings.ContainsAny(x.Goal, "\r\n\t") || CheckFields(x.Recipe, x.Fields) != nil {
			return nil, errors.New("Ongeldig of dubbel projectsjabloon")
		}
		seen[x.ID] = true
	}
	return items, nil
}

func Starters() []Starter {
	out := slices.Clone(starters)
	for i := range out {
		out[i].Fields = slices.Clone(out[i].Fields)
	}
	return out
}

func LookupStarter(id string) *Starter {
	for _, s := range Starters() {
		if s.ID == id {
			return &s
		}
	}
	return nil
}
