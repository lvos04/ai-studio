// Package contextual levert beperkte bronfragmenten uit één expliciete
// projectversie. Het start geen indexserver en voert nooit broninhoud uit.
package contextual

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"studio.local/lds/internal/artifact"
)

const Hits = 8

type Source struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

func Clip(text string, n int) string {
	if n < 1 {
		return ""
	}
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n-1]) + "…"
}

// Een bestandsnaam die precies overeenkomt komt vóór een deel van een pad.
// Daarna volgen de tekstregels, stabiel op pad en regelnummer.
func Search(files artifact.Files, term string) ([]Source, bool) {
	var exact, partial, lines []Source
	term = strings.ToLower(strings.TrimSpace(term))
	if term == "" {
		return []Source{}, false
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		low := strings.ToLower(name)
		if low == term {
			exact = append(exact, Source{Path: name})
		} else if strings.Contains(low, term) {
			partial = append(partial, Source{Path: name})
		}
		if len(lines) > Hits {
			continue
		}
		n := 0
		for line := range strings.SplitSeq(files[name], "\n") {
			n++
			raw := strings.TrimSpace(line)
			lower := strings.ToLower(raw)
			start := strings.Index(lower, term)
			if start < 0 {
				continue
			}
			if len(raw) > 200 {
				offset := max(0, utf8.RuneCountInString(lower[:start])-45)
				if offset > 0 {
					raw = "…" + string([]rune(raw)[offset:])
				}
			}
			lines = append(lines, Source{name, n, Clip(raw, 200)})
			if len(lines) > Hits {
				break
			}
		}
	}
	all := append(append(append([]Source{}, exact...), partial...), lines...)
	return all[:min(Hits, len(all))], len(all) > Hits
}

var badImage = errors.New("kies een PNG of JPEG van maximaal 1 MiB en 1600 bij 1600 pixels")

func Picture(raw []byte) ([]byte, error) {
	if len(raw) == 0 || len(raw) > 1<<20 {
		return nil, badImage
	}
	c, kind, e := image.DecodeConfig(bytes.NewReader(raw))
	if e != nil || (kind != "png" && kind != "jpeg") || c.Width < 1 || c.Height < 1 || c.Width > 1600 || c.Height > 1600 || c.Width*c.Height > 1600000 {
		return nil, badImage
	}
	value, format, e := image.Decode(bytes.NewReader(raw))
	if e != nil || format != kind || value.Bounds().Dx() != c.Width || value.Bounds().Dy() != c.Height {
		return nil, badImage
	}
	// Alleen de pixels worden opgenomen. Metagegevens, bestandsnaam en een
	// eventueel aanhangsel uit het origineel komen niet in de objectopslag.
	var buf bytes.Buffer
	if e = png.Encode(&buf, value); e != nil || buf.Len() > 2<<20 {
		return nil, badImage
	}
	return buf.Bytes(), nil
}
