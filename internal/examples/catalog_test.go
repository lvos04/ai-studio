package examples

import (
	"encoding/json"
	"studio.local/lds/internal/attest"
	"testing"
	"testing/fstest"
)

func TestVasteInventaris(t *testing.T) {
	pub, priv, e := attest.Keys()
	if e != nil {
		t.Fatal(e)
	}
	f := fstest.MapFS{"publiek": {Data: []byte(pub)}}
	var items []Info
	for _, i := range spec {
		b := []byte(i.ID)
		i.Digest = attest.Hash(b)
		i.Size = len(b)
		f[i.File] = &fstest.MapFile{Data: b}
		items = append(items, i)
	}
	seal := func(purpose string) {
		index, _ := json.Marshal(Inventory{"lds.examples/v1", items})
		sig, _ := attest.Sign(priv, purpose, attest.Hash(index))
		doc, _ := json.Marshal(sig)
		f["inventaris.json"] = &fstest.MapFile{Data: index}
		f["inventaris.sig"] = &fstest.MapFile{Data: doc}
	}
	seal("inventaris")
	c, e := open(f)
	if e != nil {
		t.Fatal(e)
	}
	if name, b, ok := c.Read("mediaproef"); !ok || name != "MediaProef.exe" || string(b) != "mediaproef" {
		t.Fatal("ontbrekende download")
	}
	if name, b, ok := c.Read("media-installatie"); !ok || name != "MediaProef.msi" || string(b) != "media-installatie" {
		t.Fatal("ontbrekend installatiepakket")
	}
	if _, _, ok := c.Read("publiek"); ok {
		t.Fatal("onbekend bestand aangeboden")
	}
	for name, entry := range f {
		old := entry.Data
		entry.Data = []byte("vervangen")
		if _, e = open(f); e == nil {
			t.Fatal("gewijzigd", name)
		}
		entry.Data = old
	}
	seal("release")
	if _, e = open(f); e == nil {
		t.Fatal("verwisseld doel")
	}
	items[0].File = "afwijkend"
	seal("inventaris")
	if _, e = open(f); e == nil {
		t.Fatal("andere bestandsnaam")
	}
}
