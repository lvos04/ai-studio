// Package worker bevat uitsluitend beheerde, netwerkloze recepten.
// Geen interpreter of commando uit de repository wordt aangeroepen.
package worker

import (
	"bytes"
	"errors"
	"fmt"
	parser "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"html"
	"maps"
	"net/url"
	"path"
	"strings"
	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/webimage"
	"studio.local/lds/templates/web"
)

const css = `:root{color-scheme:light;font:17px/1.5 system-ui,sans-serif;color:#142d37;background:#edf3f1}*{box-sizing:border-box}body{display:grid;place-items:center;min-height:100vh;margin:0;padding:24px}main{width:min(100%,680px);background:white;padding:clamp(20px,6vw,58px);border:1px solid #d5e0dc;border-radius:26px;box-shadow:0 12px 64px #2240350c}small{color:#176554;letter-spacing:.15em;font-weight:700}h1{font-size:clamp(2rem,7vw,3.8rem);line-height:1.04;letter-spacing:-.05em;overflow-wrap:anywhere}p{color:#52626b;overflow-wrap:anywhere}button,input{font:inherit;border:1px solid #afc8c0;border-radius:9px;padding:.65rem .95rem}button{background:#146652;border-color:#146652;color:white;cursor:pointer}button:focus-visible,input:focus-visible{outline:3px solid #0783c2;outline-offset:3px}input{min-width:0;flex:1}output{font-size:3rem;font-weight:700}form,li,section{display:flex;gap:.65rem;flex-wrap:wrap;align-items:center}li{justify-content:space-between;margin-top:.7rem;overflow-wrap:anywhere}ul{padding:0}li button{background:white;color:#146652}`
const todo = `<section aria-label="Taak toevoegen"><input aria-label="Nieuwe taak" id="taak" placeholder="Nieuwe taak" maxlength="120" required><button type="button" id="toevoegen">Voeg toe</button></section><ul id="lijst" aria-live="polite"></ul><script>
const taak=document.querySelector('#taak'), lijst=document.querySelector('#lijst');
function toevoegen(){const tekst=taak.value.trim();if(!tekst)return;
const item=document.createElement('li'), wis=document.createElement('button');item.textContent=tekst;
wis.textContent='Afronden';wis.onclick=()=>item.remove();item.append(wis);lijst.append(item);taak.value='';taak.focus()}
document.querySelector('#toevoegen').onclick=toevoegen;taak.onkeydown=e=>{if(e.key==='Enter')toevoegen()};
</script>`
const counter = `<section><button id="min" aria-label="Verlaag">−</button><output aria-live="polite">0</output><button id="plus" aria-label="Verhoog">+</button><button id="nul">Herstel</button></section>
<script>const el=document.querySelector('output');document.querySelector('#plus').onclick=()=>el.value=Number(el.value)+1;document.querySelector('#min').onclick=()=>el.value=Number(el.value)-1;document.querySelector('#nul').onclick=()=>el.value=0;</script>`
const landing = `<button aria-expanded="false" aria-controls="info" id="open">Meer informatie</button><p hidden id="info">Gemaakt in de lokale werkplaats. Deze pagina werkt ook offline.</p>
<script>const info=document.querySelector('#info'),btn=document.querySelector('#open');btn.onclick=()=>{info.hidden=!info.hidden;btn.setAttribute('aria-expanded',String(!info.hidden));btn.textContent=info.hidden?'Meer informatie':'Sluiten'}</script>`

func Generate(in contract.Claim) (artifact.Files, error) {
	if e := contract.CheckFields(in.Recipe, in.Fields); e != nil {
		return nil, e
	}
	f := maps.Clone(in.Files)
	if e := f.CheckManifest(); e != nil {
		return nil, e
	}
	if in.Recipe == "bestaand" {
		if f["index.html"] == "" {
			return nil, errors.New("index.html ontbreekt")
		}
		return f, nil
	}
	if !artifact.SafeText(in.Name, 100) || !artifact.SafeText(in.Prompt, 1800) {
		return nil, errors.New("ongeldig taakdoel")
	}
	titel, doel := in.Name, strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(in.Prompt, "/doel"), "/goal"))
	accent := "#146652"
	if in.Design != nil {
		if !in.Design.Valid() {
			return nil, errors.New("onjuist lokaal ontwerp")
		}
		titel, doel = in.Design.Title, in.Design.Intro
		accent = map[string]string{"groen": "#146652", "blauw": "#1d51a0", "paars": "#633a93"}[in.Design.Accent]
	}
	var body string
	switch in.Recipe {
	case "register":
		document, err := web.Register(titel, doel, accent, in.Fields)
		if err != nil {
			return nil, err
		}
		f["index.html"] = document
		return f, f.Validate()
	case "taken":
		body = todo
	case "teller":
		body = counter
	case "pagina":
		body = landing
	default:
		return nil, errors.New("onbekend lokaal recept")
	}
	name, prompt := html.EscapeString(titel), html.EscapeString(doel)
	style := css
	if in.Design != nil {
		style = strings.NewReplacer("#146652", accent, "#176554", accent).Replace(style)
	}
	f["index.html"] = fmt.Sprintf(`<!doctype html><html lang="nl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>%s</title><style>%s</style></head>
<body><main><small>MIJN WERKPLAATS</small><h1>%s</h1><p>%s</p>%s</main></body></html>
`, name, style, name, prompt, body)
	return f, f.Validate()
}
func Build(f artifact.Files) ([]byte, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	if err := f.CheckManifest(); err != nil {
		return nil, err
	}
	if len(f["index.html"]) == 0 {
		return nil, errors.New("geen index.html")
	}
	out := artifact.Files{}
	for p, b := range f {
		switch strings.ToLower(path.Ext(p)) {
		case ".html", ".css", ".js", ".txt":
			out[p] = b
		}
	}
	return out.Pack()
}
func Inspect(f artifact.Files) ([]contract.Check, error) {
	checks := []contract.Check{}
	if e := f.Validate(); e != nil {
		return nil, e
	}
	valid := true
	links := true
	h1, title := false, false
	for name, body := range f {
		if !strings.HasSuffix(name, ".html") {
			continue
		}
		doc, e := parser.Parse(strings.NewReader(body))
		if e != nil {
			return nil, errors.New("HTML kan niet worden gelezen")
		}
		var walk func(*parser.Node)
		walk = func(n *parser.Node) {
			if n.Type == parser.ElementNode {
				attrs := map[string]string{}
				for _, a := range n.Attr {
					attrs[a.Key] = a.Val
					switch a.Key {
					case "href", "src", "action", "poster", "formaction":
						u, err := url.Parse(a.Val)
						if err != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(a.Val, "/") || strings.ContainsAny(a.Val, "\\\r\n") {
							links = false
							continue
						}
						if u.Path != "" {
							p := path.Join(path.Dir(name), u.Path)
							if _, ok := f[p]; !ok || !artifact.SafePath(p) {
								links = false
							}
						}
					case "srcdoc", "srcset", "ping":
						valid = false
					}
				}
				switch n.DataAtom {
				case atom.H1, atom.Title:
					if name == "index.html" && n.FirstChild != nil && strings.TrimSpace(n.FirstChild.Data) != "" {
						if n.DataAtom == atom.H1 {
							h1 = true
						} else {
							title = true
						}
					}
				case atom.Button:
					if n.FirstChild == nil && attrs["aria-label"] == "" {
						valid = false
					}
				case atom.Img:
					if _, ok := attrs["alt"]; !ok {
						valid = false
					}
				case atom.Iframe, atom.Object, atom.Embed, atom.Base:
					valid = false
				case atom.Meta:
					if strings.EqualFold(attrs["http-equiv"], "refresh") {
						valid = false
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
	}
	ok := h1 && title && valid
	checks = append(checks, check("html", ok, "Paginatitel, hoofdkop en basiselementen"), check("koppelingen", links, "Lokale HTML-verwijzingen bestaan in het pakket"))
	if !ok || !links {
		return checks, errors.New("HTML- of verwijzingscontrole mislukt")
	}
	return checks, nil
}
func check(name string, ok bool, detail string) contract.Check {
	state := "FAIL"
	if ok {
		state = "PASS"
	}
	return contract.Check{Name: name, Status: state, Detail: detail}
}
func Run(in contract.Claim) contract.Result {
	res := contract.Result{Lease: in.Lease}
	fail := func(s string) contract.Result { res.Summary = s; res.Fault = "TEST_FAILED"; return res }
	if in.Schema != contract.Schema || in.Files.Validate() != nil {
		return fail("Ongeldige werkopdracht")
	}
	switch in.Kind {
	case "inspectie":
		return readTask(in)
	case "analyse":
		if e := in.Files.CheckManifest(); e != nil {
			return fail(e.Error())
		}
		res.Checks = []contract.Check{check("manifest", true, "Versie en testcontract zijn intact")}
		res.Summary = "Bron en afgesproken tests gecontroleerd"
		if in.Delegate {
			return fail("De gevraagde bronanalyse ontbreekt")
		}
		for _, child := range in.Feedback {
			if child.SHA != in.SHA || len(child.Evidence) != 24 || !artifact.SafeText(child.Summary, 480) {
				return fail("Ongeldig bronadvies")
			}
			res.Checks = append(res.Checks, check("advies-"+child.Job, true, "Bronadvies ontvangen over dezelfde commit. Bewijs "+child.Evidence))
		}
	case "advies":
		res.Checks = []contract.Check{check("context", true, "Alleen de toegewezen bron ontvangen")}
		res.Summary = fmt.Sprintf("Bronanalyse van %d bestanden. Projecttype %s.", len(in.Files), in.Files.Detect())
	case "implementatie":
		f, e := Generate(in)
		if e != nil {
			return fail(e.Error())
		}
		res.Files = f
		res.Summary = "Bronversie gemaakt met het lokale recept"
	case "bouw":
		b, e := Build(in.Files)
		if e != nil {
			return fail(e.Error())
		}
		res.Artifact = b
		res.Digest = artifact.Hash(b)
		res.Checks = []contract.Check{check("pakket", true, "Deterministisch webarchief")}
		res.Summary = "Webpakket samengesteld"
		if in.BuildImage {
			bundle, err := webimage.Build(in.Project, in.SHA, b, in.Recipe != "bestaand")
			if err != nil {
				return fail("Vast OCI-recept ontbreekt of komt niet overeen")
			}
			res.Image = &bundle.Identity
			res.Checks = append(res.Checks, check("oci", true, "OCI-archief gemaakt voor Linux op amd64"))
		}
	case "verificatie", "review":
		if len(in.Artifact) == 0 || in.Digest != artifact.Hash(in.Artifact) {
			return fail("Onjuiste bestandshash")
		}
		files, e := artifact.Unpack(in.Artifact)
		if e != nil {
			return fail(e.Error())
		}
		res.Checks, e = Inspect(files)
		if e != nil {
			return fail(e.Error())
		}
		b, e := Build(in.Files)
		if e != nil || !bytes.Equal(b, in.Artifact) {
			return fail("Herbouw wijkt af van het bronbestand")
		}
		res.Digest = in.Digest
		res.Checks = append(res.Checks, check("herbouw", true, "Byte voor byte gelijk aan het getoetste pakket"))
		res.Summary = "HTML en herbouw gecontroleerd"
		if in.BuildImage {
			bundle, err := webimage.Build(in.Project, in.SHA, b, in.Recipe != "bestaand")
			if err != nil || in.Image == nil || *in.Image != bundle.Identity {
				return fail("OCI-herbouw wijkt af van de eerste bouw")
			}
			res.Image = &bundle.Identity
			res.Checks = append(res.Checks, check("oci", true, "Archief, SBOM, configuratie en manifest zijn identiek"))
		}
		if in.Kind == "review" {
			review := Audit(files)
			res.Checks = append(res.Checks, review)
			if review.Status != "PASS" {
				return fail(review.Detail)
			}
			res.Summary = "Afzonderlijke regelcontrole voltooid. Menselijk besluit vereist."
		}
	default:
		return fail("Onbekend taaktype")
	}
	return res
}
