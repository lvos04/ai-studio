package contract

import (
	_ "embed"
	"fmt"
	"slices"
	"studio.local/lds/internal/artifact"
)

// Het vaste script reist met de worker mee. Het project kan dit testcontract
// niet aanpassen. De controleworker en de beheerlaag vergelijken dezelfde hash.
//
//go:embed browser.mjs
var BrowserScript string

const (
	CoreVersion     = "1.66.0"
	ChromiumVersion = "160.0.8195.19"
	ChromiumTree    = "66cdd34471c29bbec32eabb3c9cf870891f63d9f18460c2b60594adeacc4e92b"
	PlaywrightTree  = "d23e001ffe62d7c5dd15566922223fdb601743c5ff4dc7042e1a6a1c7cf256c0"
)

func BrowserContract() string {
	return artifact.Hash([]byte(BrowserScript + "\n" + ChromiumTree + "\n" + PlaywrightTree))
}

type BrowserScreen struct {
	Width  int      `json:"width"`
	Height int      `json:"height"`
	Checks []string `json:"checks"`
	Failed string   `json:"failed,omitempty"`
	Denied int      `json:"denied"`
	Errors int      `json:"errors"`
	PNG    []byte   `json:"png,omitempty"`
	ID     string   `json:"id,omitempty"`
	Digest string   `json:"sha256,omitempty"`
}
type BrowserProof struct {
	Commit     string          `json:"commit"`
	Digest     string          `json:"digest"`
	Recipe     string          `json:"recipe"`
	Contract   string          `json:"contract_sha256"`
	Version    string          `json:"version"`
	Playwright string          `json:"playwright"`
	Screens    []BrowserScreen `json:"screens"`
}

func BrowserSteps(recipe string) []string {
	var actions []string
	switch recipe {
	case "taken":
		actions = []string{"lege-invoer", "toevoegen", "enter", "afronden"}
	case "teller":
		actions = []string{"nul", "verhogen", "verlagen", "herstellen"}
	case "register":
		actions = []string{"verplicht", "toevoegen", "totalen", "zoeken", "annuleren", "wijzigen", "kopie", "weigeren", "verwijderen", "terugzetten"}
	case "pagina":
		actions = []string{"ingeklapt", "openen", "sluiten"}
	default:
		return nil
	}
	return slices.Concat([]string{"basis"}, actions, []string{"breedte", "meldingen"})
}

// Het eerste afwijkende scherm en de mislukte stap blijven zichtbaar.
// De server berekent zelf de beknopte uitslag, los van de worker.
func (b *BrowserProof) Summary() (Check, bool) {
	if b == nil || len(b.Screens) != 2 || b.Contract != BrowserContract() || b.Version != ChromiumVersion || b.Playwright != CoreVersion {
		return Check{}, false
	}
	need := BrowserSteps(b.Recipe)
	if need == nil {
		return Check{}, false
	}
	total := 0
	failure := ""
	for i, size := range [][2]int{{1280, 800}, {390, 844}} {
		shot := b.Screens[i]
		n := len(shot.Checks)
		if shot.Width != size[0] || shot.Height != size[1] || n > len(need) || !slices.Equal(need[:n], shot.Checks) || shot.Errors < 0 || shot.Errors > 1000 || shot.Denied < 0 || shot.Denied > 1000 {
			return Check{}, false
		}
		total += n
		if n == len(need) {
			if shot.Failed != "" || shot.Denied > 0 || shot.Errors > 0 {
				return Check{}, false
			}
		} else if shot.Failed != need[n] {
			return Check{}, false
		} else if failure == "" {
			failure = fmt.Sprintf("Stap %s wijkt af bij %d pixels breed", shot.Failed, shot.Width)
		}
	}
	c := Check{Name: "playwright", Status: "PASS", Detail: fmt.Sprintf("%d controles in Chromium op desktop en telefoonbreedte", total)}
	if failure != "" {
		c.Status = "FAIL"
		c.Detail = failure
	}
	return c, true
}
