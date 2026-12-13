//go:build voorbeelden

package examples

import (
	"embed"
	"io/fs"
)

//go:embed pakket/MediaProef.exe pakket/MediaProef.msi pakket/proef-1.apk pakket/proef-2.apk pakket/inventaris.json pakket/inventaris.sig pakket/publiek
var packed embed.FS

func Load() (Catalog, error) {
	sub, e := fs.Sub(packed, "pakket")
	if e != nil {
		return Catalog{}, invalid
	}
	return open(sub)
}
