package contextual

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"studio.local/lds/internal/artifact"
	"testing"
)

func TestBronzoeker(t *testing.T) {
	f := artifact.Files{"tél": "é", "tél.md": "\n" + strings.Repeat("工", 300) + "TÉL\n" + strings.Repeat("tél\n", 10)}
	entries, more := Search(f, " Tél ")
	if !more || len(entries) != Hits || entries[0].Path != "tél" || entries[1].Path != "tél.md" || entries[2].Line != 2 || !strings.Contains(entries[2].Text, "TÉL") {
		t.Fatal("volgorde of zoekterm")
	}
	if all, _ := Search(f, "niets"); len(all) != 0 {
		t.Fatal("andere bron")
	}
	if Clip("een foto", 4) != "een…" || Clip("tekst", 0) != "" {
		t.Fatal("limiet")
	}
}
func TestAlleenBeeld(t *testing.T) {
	for _, size := range []int{120, 1601} {
		bi := image.NewRGBA(image.Rect(0, 0, size, 150))
		var b bytes.Buffer
		for _, kind := range []string{"png", "jpeg"} {
			b.Reset()
			if kind == "png" {
				if e := png.Encode(&b, bi); e != nil {
					t.Fatal(e)
				}
			} else if e := jpeg.Encode(&b, bi, nil); e != nil {
				t.Fatal(e)
			}
			b.WriteString("achtergevoegde metadata")
			out, e := Picture(b.Bytes())
			if size > 1600 {
				if e == nil {
					t.Fatal("te breed")
				}
				continue
			}
			if e != nil || bytes.Contains(out, []byte("achtergevoegde")) {
				t.Fatal("ongeldige uitvoer")
			}
			if pic, e := png.Decode(bytes.NewReader(out)); e != nil || pic.Bounds() != bi.Bounds() {
				t.Fatal("afmetingen")
			}
		}
	}
	for _, raw := range [][]byte{nil, []byte("tekst"), make([]byte, 1<<20+1)} {
		if b, e := Picture(raw); e == nil || len(b) != 0 {
			t.Fatal("onjuiste invoer")
		}
	}
}
