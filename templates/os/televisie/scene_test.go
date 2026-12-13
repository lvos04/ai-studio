//go:build linux && amd64

package main

import (
	"bytes"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

// B-07. Alleen het menu in geheugen, zonder kernel, apparaat of mediaserver.
func TestVirtueelMenu(t *testing.T) {
	normal, _ = opentype.Parse(goregular.TTF)
	bold, _ = opentype.Parse(gobold.TTF)
	for i := range labels {
		closed := scene(i, false, "A")
		if closed.Bounds().Dx() != 1280 || closed.Bounds().Dy() != 720 {
			t.Fatal("beeldmaat")
		}
		for j := range labels {
			if (closed.RGBAAt(76+384*j, 470) == lime) != (i == j) {
				t.Fatal("verkeerde focus")
			}
		}
		if bytes.Equal(closed.Pix, scene(i, true, "A").Pix) {
			t.Fatal("pagina niet geopend")
		}
	}
}
