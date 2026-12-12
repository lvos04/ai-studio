package worker

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

// Audit is een tweede test op een reeds geverifieerd pakket. De gewone
// bouwcontrole kijkt naar bestanden. Deze beoordeling volgt ook verwijzingen
// naar elementen in andere pagina's en de relaties tussen bediening en tekst.
func Audit(files artifact.Files) contract.Check {
	type link struct{ from, to, id string }
	pages := map[string]map[string]bool{}
	links := []link{}
	finding := func(file, problem string) contract.Check {
		detail := fmt.Sprintf("%s · %s", file, problem)
		if !artifact.SafeText(detail, 250) {
			detail = problem
		}
		return check("review", false, detail)
	}
	for _, file := range files.Names() {
		body := files[file]
		switch strings.ToLower(path.Ext(file)) {
		case ".css":
			if !localStyle(body) {
				return finding(file, "Hoge prioriteit. Gebruik uitsluitend lokale stijlen zonder bronnen of imports.")
			}
			continue
		case ".html":
		default:
			continue
		}
		doc, err := html.Parse(strings.NewReader(body))
		if err != nil {
			return finding(file, "Leesfout in het HTML-bestand.")
		}
		ids := map[string]bool{}
		pages[file] = ids
		for node := range doc.Descendants() {
			if node.Type != html.ElementNode {
				continue
			}
			if node.DataAtom == atom.Style && node.FirstChild != nil && !localStyle(node.FirstChild.Data) {
				return finding(file, "Hoge prioriteit. Verwijder verwijzingen naar bronnen uit het stijlblok.")
			}
			for _, a := range node.Attr {
				switch a.Key {
				case "style":
					if !localStyle(a.Val) {
						return finding(file, "Hoge prioriteit. Verwijder de externe stijlbron.")
					}
				case "id":
					if strings.TrimSpace(a.Val) == "" || strings.ContainsAny(a.Val, " \n\t\r\f") || ids[a.Val] {
						return finding(file, "Dubbele of lege element-ID. Gebruik een unieke ID zonder spaties.")
					}
					ids[a.Val] = true
				case "for", "aria-controls", "aria-labelledby", "aria-describedby", "aria-owns", "list", "headers":
					for _, id := range strings.Fields(a.Val) {
						links = append(links, link{file, file, id})
					}
				case "href":
					u, e := url.Parse(a.Val)
					if e != nil {
						return finding(file, "Ongeldige koppeling. Controleer het adres.")
					}
					if u.Fragment != "" {
						dest := file
						if u.Path != "" {
							dest = path.Join(path.Dir(file), u.Path)
						}
						if strings.EqualFold(path.Ext(dest), ".html") {
							links = append(links, link{file, dest, u.Fragment})
						}
					}
				}
			}
		}
	}
	for _, l := range links {
		if !pages[l.to][l.id] {
			return finding(l.from, "Verwijzing naar ontbrekend element. Controleer het anker, label of de bedieningsrelatie.")
		}
	}
	return check("review", true, "Unieke element-ID’s, ankers, bediening en lokale stijlen gecontroleerd")
}

// Conservatief stijlprofiel voor het offline recept. CSS-escapes en
// commentaarconstructies worden niet als alternatief voor een URL geaccepteerd.
var styleReference = regexp.MustCompile(`(?i)(url|(?:-webkit-)?image-set|src|image)\s*\(|@import|@namespace|\\|/\*`)

var styleComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

func localStyle(css string) bool {
	return !styleReference.MatchString(styleComment.ReplaceAllString(css, ""))
}
