package artifact

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"strings"
	"testing"
)

func TestImport(t *testing.T) {
	for _, n := range []string{"../b", "x/../../a", ".git/config", "map/.env", "/ab", "a\\b", "x//a", ".forgejo/workflows/test.yml", "f.key", "./a", "f:stroom", "dir/a.", "nul"} {
		if SafePath(n) {
			t.Error("onverwacht pad", n)
		}
	}
	for _, bad := range []Files{{"a": "x", "A": "B"}, {"a": "x", "a/b": "y"}, {"nu": "\x00"}, {"x": strings.Repeat("x", MaxFile+1)}, {"y": "token=" + Random()}} {
		if bad.Validate() == nil {
			t.Error("foute import aanvaard")
		}
	}
	for _, mode := range []fs.FileMode{fs.ModeSymlink, fs.ModeSocket, fs.ModeDevice, 0644} {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		h := &zip.FileHeader{Name: "bestand"}
		h.SetMode(mode)
		x, _ := w.CreateHeader(h)
		x.Write([]byte("x"))
		if mode == 0644 {
			w.Create("bestand")
		}
		w.Close()
		if _, e := Unpack(b.Bytes()); e == nil {
			t.Errorf("mode %v aanvaard", mode)
		}
	}
	f := Files{"map/b": "hallo", "één": "twee"}
	b, e := f.Pack()
	if e != nil {
		t.Fatal(e)
	}
	g, e := Unpack(b)
	if e != nil || g.Digest() != f.Digest() {
		t.Fatal(e)
	}
	b2, _ := g.Pack()
	if !bytes.Equal(b, b2) {
		t.Error("ongelijke herbouw")
	}
}
func TestTestcontract(t *testing.T) {
	good := string(JSON(Recipe()))
	for _, txt := range []string{good + "{}", strings.Replace(good, "none", "lan", 1), strings.Replace(good, "herbouw", "overslaan", 1), strings.Replace(good, "{", `{"run":"willekeurig",`, 1)} {
		if (Files{"lds.project.json": txt}).CheckManifest() == nil {
			t.Error("testversoepeling aanvaard")
		}
	}
}
