// Referentietoepassing van het Windows-profiel. Werkt uitsluitend met
// kunstmatige bestanden. Er zijn geen koppelingen naar mediadiensten.
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
	"studio.local/lds/internal/artifact"
)

const format = "lds.media.fixture/v1"
const magic = "LDS-MEDIA-v1\n"
const stepMagic = "LDS-RESUME-v1\n"
const maximum = 512 << 10

var badData = errors.New("Dit is geen geldige, synthetische proefset van versie 1.")
var conflict = errors.New("Tegenstrijdige vermeldingen. Er is niets hersteld.")
var refused = errors.New("Controleer de wachtzin, de back-up en het hervatbestand.")
var user = regexp.MustCompile("^proef-[1-9][0-9]{0,4}$")
var title = regexp.MustCompile("^titel-[1-9][0-9]{0,4}$")
var item = regexp.MustCompile("^item-[1-9][0-9]{0,4}$")
var request = regexp.MustCompile("^verzoek-[1-9][0-9]{0,4}$")

type view struct {
	User     string    `json:"persoon"`
	Title    string    `json:"titel"`
	Position int       `json:"seconden"`
	Updated  time.Time `json:"gewijzigd"`
}
type ticket struct {
	ID     string `json:"nummer"`
	Title  string `json:"titel"`
	Status string `json:"status"`
}
type link struct {
	Title string `json:"titel"`
	Item  string `json:"doel"`
}
type fixture struct {
	Schema    string   `json:"schema"`
	Synthetic bool     `json:"synthetisch"`
	Views     []view   `json:"watch_history"`
	Requests  []ticket `json:"seerr"`
	Links     []link   `json:"mediaguard"`
}
type plan struct {
	History   int    `json:"historie"`
	Requests  int    `json:"aanvragen"`
	Mappings  int    `json:"koppelingen"`
	Duplicate int    `json:"dubbel"`
	Count     int    `json:"aantal"`
	Digest    string `json:"sha256"`
}

func (f fixture) count() int { return len(f.Views) + len(f.Requests) + len(f.Links) }
func example() fixture {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	return fixture{format, true,
		[]view{{"proef-1", "titel-1", 152, at}, {"proef-1", "titel-1", 224, at.Add(time.Hour)}, {"proef-2", "titel-2", 90, at}},
		[]ticket{{"verzoek-1", "titel-2", "open"}, {"verzoek-1", "titel-2", "open"}, {"verzoek-2", "titel-1", "voltooid"}},
		[]link{{"titel-1", "item-5"}, {"titel-2", "item-8"}, {"titel-2", "item-8"}},
	}
}
func decode(b []byte, out any) bool {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return len(b) > 0 && d.Decode(out) == nil && d.Decode(new(any)) == io.EOF
}
func normal(data []byte) (fixture, plan, error) {
	fail := func(e error) (fixture, plan, error) { return fixture{}, plan{}, e }
	var f fixture
	if len(data) > maximum || !decode(data, &f) || f.Schema != format || !f.Synthetic || f.count() < 1 || f.count() > 2000 || f.Links == nil || f.Requests == nil || f.Views == nil {
		return fail(badData)
	}
	catalog := map[string]link{}
	destinations := map[string]string{}
	views := map[string]view{}
	requests := map[string]ticket{}
	for _, v := range f.Links {
		if !title.MatchString(v.Title) || !item.MatchString(v.Item) {
			return fail(badData)
		}
		if old, ok := catalog[v.Title]; ok && old != v {
			return fail(conflict)
		}
		if old, ok := destinations[v.Item]; ok && old != v.Title {
			return fail(conflict)
		}
		catalog[v.Title] = v
		destinations[v.Item] = v.Title
	}
	for _, v := range f.Views {
		if !user.MatchString(v.User) || catalog[v.Title].Item == "" || v.Position < 0 || v.Position > 172800 || v.Updated.IsZero() {
			return fail(badData)
		}
		v.Updated = v.Updated.UTC()
		key := v.User + "/" + v.Title
		if old, ok := views[key]; ok {
			if old.Updated.Equal(v.Updated) && old.Position != v.Position {
				return fail(conflict)
			}
			if old.Updated.After(v.Updated) {
				continue
			}
		}
		views[key] = v
	}
	for _, v := range f.Requests {
		if !request.MatchString(v.ID) || catalog[v.Title].Item == "" || !slices.Contains([]string{"open", "afgewezen", "voltooid"}, v.Status) {
			return fail(badData)
		}
		if old, ok := requests[v.ID]; ok && old != v {
			return fail(conflict)
		}
		requests[v.ID] = v
	}
	out := fixture{format, true, []view{}, []ticket{}, []link{}}
	for _, k := range slices.Sorted(maps.Keys(catalog)) {
		out.Links = append(out.Links, catalog[k])
	}
	for _, k := range slices.Sorted(maps.Keys(views)) {
		out.Views = append(out.Views, views[k])
	}
	for _, k := range slices.Sorted(maps.Keys(requests)) {
		out.Requests = append(out.Requests, requests[k])
	}
	return out, plan{len(out.Views), len(out.Requests), len(out.Links), f.count() - out.count(), out.count(), artifact.Hash(artifact.JSON(out))}, nil
}

func box(pass string, salt []byte) (cipher.AEAD, error) {
	if len(pass) > 160 || len(strings.TrimSpace(pass)) < 12 || len(salt) != 16 {
		return nil, refused
	}
	key := argon2.IDKey([]byte(pass), salt, 3, 64*1024, 1, 32)
	defer clear(key)
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, refused
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func encrypt(f fixture, pass string) ([]byte, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	a, e := box(pass, salt)
	if e != nil {
		return nil, e
	}
	header := append([]byte(magic), salt...)
	return a.Seal(bytes.Clone(header), nil, artifact.JSON(f), header), nil
}

type checkpoint struct {
	Hash    string  `json:"backup"`
	Next    int     `json:"volgende"`
	Partial fixture `json:"tussenstand"`
}
type response struct {
	Plan     plan   `json:"plan"`
	Position int    `json:"positie"`
	File     []byte `json:"bestand,omitempty"`
	Resume   []byte `json:"hervatten,omitempty"`
}

func subset(f fixture, n int) fixture {
	// Eerst de koppelingen. Iedere opgeslagen tussenstand is zelfstandig geldig.
	sub := f
	sub.Links = f.Links[:min(n, len(f.Links))]
	n -= len(sub.Links)
	sub.Views = f.Views[:min(n, len(f.Views))]
	n -= len(sub.Views)
	sub.Requests = f.Requests[:min(n, len(f.Requests))]
	return sub
}
func restore(backup, restart []byte, pass string, dry bool) (response, error) {
	invalid := response{}
	split := len(magic) + 16
	if len(backup) < split+28 || len(backup) > maximum+64 || !bytes.HasPrefix(backup, []byte(magic)) || len(restart) > maximum+1024 {
		return invalid, refused
	}
	a, e := box(pass, backup[len(magic):split])
	if e != nil {
		return invalid, e
	}
	data, e := a.Open(nil, nil, backup[split:], backup[:split])
	if e != nil {
		return invalid, refused
	}
	defer clear(data)
	f, p, e := normal(data)
	if e != nil || artifact.Hash(data) != p.Digest {
		return invalid, refused
	}
	start := 0
	hash := artifact.Hash(backup)
	aad := []byte(stepMagic + hash)
	if len(restart) > 0 {
		if !bytes.HasPrefix(restart, []byte(stepMagic)) {
			return invalid, refused
		}
		part, e := a.Open(nil, nil, restart[len(stepMagic):], aad)
		if e != nil {
			return invalid, refused
		}
		defer clear(part)
		var cp checkpoint
		if !decode(part, &cp) || cp.Next < 1 || cp.Next >= p.Count || cp.Hash != hash || !bytes.Equal(artifact.JSON(cp.Partial), artifact.JSON(subset(f, cp.Next))) {
			return invalid, refused
		}
		start = cp.Next
	}
	out := response{Plan: p, Position: start}
	if dry {
		return out, nil
	}
	// Twee begrensde transacties. De download wordt pas na de laatste
	// controle vrijgegeven. Een hervatbestand is aan één archief gebonden.
	out.Position = min(start+(p.Count+1)/2, p.Count)
	if out.Position == p.Count {
		out.File = bytes.Clone(data)
	} else {
		cp := checkpoint{hash, out.Position, subset(f, out.Position)}
		out.Resume = a.Seal([]byte(stepMagic), nil, artifact.JSON(cp), aad)
	}
	return out, nil
}
