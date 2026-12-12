package webimage

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"studio.local/lds/internal/artifact"
)

func TestVastWebimage(t *testing.T) {
	if !Available() {
		t.Skip("bouw eerst de webdienst met npm run build")
	}
	zip, e := artifact.Files{"index.html": "<title>Proef</title><h1>Test</h1><script>void 0</script>"}.Pack()
	if e != nil {
		t.Fatal(e)
	}
	id, commit := artifact.ID(), strings.Repeat("a", 40)
	bundle, e := Build(id, commit, zip, true)
	if e != nil {
		t.Fatal(e)
	}
	layer, e := Runtime()
	if e != nil {
		t.Fatal(e)
	}
	restored, e := Restore(id, commit, zip, layer, bundle.Identity)
	if e != nil || !bytes.Equal(bundle.Archive, restored.Archive) || !bytes.Equal(bundle.SBOM, restored.SBOM) {
		t.Fatal("verschillende bouwproducten", e)
	}
	if _, e = Restore(id, commit, zip, layer[:len(layer)-1], bundle.Identity); e == nil {
		t.Fatal("afgekapt archief")
	}
	if _, e = Restore(id, strings.Repeat("b", 40), zip, layer, bundle.Identity); e == nil {
		t.Fatal("andere commit")
	}
	if _, e = Build("../b", commit, zip, true); e == nil {
		t.Fatal("ongeldige referentie")
	}
	passive, e := Build(id, commit, zip, false)
	if e != nil || passive.Identity.Script != "" || passive.Identity.Archive == bundle.Identity.Archive {
		t.Fatal("import kreeg scriptrecht")
	}
	tr := tar.NewReader(bytes.NewReader(bundle.Archive))
	files := map[string][]byte{}
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil || h.Typeflag != tar.TypeReg || files[h.Name] != nil {
			t.Fatal("ongeldige tar")
		}
		data, e := io.ReadAll(tr)
		if e != nil {
			t.Fatal(e)
		}
		if strings.HasPrefix(h.Name, "blobs/") && strings.TrimPrefix(h.Name, "blobs/sha256/") != artifact.Hash(data) {
			t.Fatal("onjuiste descriptor")
		}
		files[h.Name] = data
	}
	var idx struct{ Manifests []descriptor }
	if len(files) != 7 || json.Unmarshal(files["index.json"], &idx) != nil || len(idx.Manifests) != 1 || idx.Manifests[0].Digest != bundle.Identity.Digest {
		t.Fatal("onjuiste index")
	}
	var m struct {
		Config descriptor
		Layers []descriptor
	}
	if json.Unmarshal(files[idx.Manifests[0].path()], &m) != nil || len(m.Layers) != 2 || !bytes.Equal(files[m.Layers[0].path()], layer) {
		t.Fatal("onjuiste lagen")
	}
	var cfg struct {
		Config struct {
			User        string
			Entrypoint  []string
			Healthcheck struct{ Test []string }
		}
	}
	if json.Unmarshal(files[m.Config.path()], &cfg) != nil || cfg.Config.User != "16324:16324" || cfg.Config.Entrypoint[0] != "/lds-web" || cfg.Config.Healthcheck.Test[0] != "CMD" {
		t.Fatal("onjuiste configuratie")
	}
	if artifact.Hash(bundle.SBOM) != bundle.Identity.SBOM || artifact.Hash(bundle.Archive) != bundle.Identity.Archive {
		t.Fatal("onverifieerbaar archief")
	}
	t.Logf("Twee gelijke OCI-archieven van %d bytes met afzonderlijke programmadigest", len(bundle.Archive))
}
