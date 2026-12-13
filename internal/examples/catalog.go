// Package examples ontsluit de gecontroleerde proefbestanden uit de
// distributie. Het voert geen projectcode uit en gebruikt geen uploadmap.
package examples

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"

	"studio.local/lds/internal/attest"
)

type Info struct {
	ID       string `json:"id"`
	Platform string `json:"platform"`
	File     string `json:"file"`
	Size     int    `json:"size"`
	Digest   string `json:"sha256"`
}
type Inventory struct {
	Schema string `json:"schema"`
	Items  []Info `json:"items"`
}
type Catalog struct {
	Items []Info
	bytes map[string][]byte
}

var invalid = errors.New("proefbestanden of ondertekening wijken af")
var spec = []Info{
	{ID: "mediaproef", Platform: "windows", File: "MediaProef.exe"},
	{ID: "media-installatie", Platform: "windows", File: "MediaProef.msi"},
	{ID: "teller-1", Platform: "android", File: "proef-1.apk"},
	{ID: "teller-2", Platform: "android", File: "proef-2.apk"},
}

func (c Catalog) Read(id string) (string, []byte, bool) {
	for _, i := range c.Items {
		if i.ID == id && c.bytes[id] != nil {
			return i.File, c.bytes[id], true
		}
	}
	return "", nil, false
}

// De verificatiesleutel zit vast in dezelfde toepassing. De controles
// beschermen tegen verwisseling van de inventaris en de losse bestanden.
// De identiteit van de uitgever vereist daarnaast vertrouwen in het image.
func open(source fs.FS) (Catalog, error) {
	var c Catalog
	raw, e := fs.ReadFile(source, "publiek")
	if e != nil {
		return c, invalid
	}
	pub, e := attest.Public(string(raw))
	if e != nil {
		return c, invalid
	}
	index, e := fs.ReadFile(source, "inventaris.json")
	if e != nil || len(index) > 4096 {
		return c, invalid
	}
	sig, e := fs.ReadFile(source, "inventaris.sig")
	if e != nil {
		return c, invalid
	}
	doc, e := attest.Read(bytes.NewReader(sig))
	if e != nil || !attest.Verify(pub, "inventaris", attest.Hash(index), doc) {
		return c, invalid
	}
	var data Inventory
	if json.Unmarshal(index, &data) != nil || data.Schema != "lds.examples/v1" || len(data.Items) != len(spec) {
		return c, invalid
	}
	files := map[string][]byte{}
	for pos, want := range spec {
		info := data.Items[pos]
		if info.ID != want.ID || info.Platform != want.Platform || info.File != want.File || info.Size < 1 || info.Size > 16<<20 {
			return c, invalid
		}
		b, err := fs.ReadFile(source, want.File)
		if err != nil || len(b) != info.Size || attest.Hash(b) != info.Digest {
			return c, invalid
		}
		files[info.ID] = b
	}
	return Catalog{Items: data.Items, bytes: files}, nil
}
