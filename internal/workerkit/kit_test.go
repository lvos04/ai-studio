package workerkit

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
)

func TestUitsluitendOpenbareOnderdelen(t *testing.T) {
	s := httptest.NewTLSServer(nil)
	defer s.Close()
	c := s.Certificate()
	for _, origin := range []string{"http://localhost", "https://studio.invalid", s.URL + "/", s.URL + "?leeg", "https://gebruiker@localhost", s.URL + "\n"} {
		if _, err := New(origin, c.Raw, time.Now()); err == nil {
			t.Fatal("accepteerde onjuist adres")
		}
	}
	for _, now := range []time.Time{c.NotBefore.Add(-time.Hour), c.NotAfter} {
		if _, err := New(s.URL, c.Raw, now); err == nil {
			t.Fatal("accepteerde ongeldig certificaat")
		}
	}
	k, err := New(s.URL, c.Raw, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	id := artifact.ID()
	if _, err = k.Archive(id, "eigenaar"); err == nil {
		t.Fatal("onbekende rol")
	}
	if _, err = k.Archive("../"+id, "maker"); err == nil {
		t.Fatal("onbekend nummer")
	}
	if k.Info()["certificate_sha256"] != artifact.Hash(c.Raw) || k.Info()["worker_sha256"] != artifact.Hash(binary) {
		t.Fatal("onjuiste vingerafdruk")
	}
	data, err := k.Archive(id, "audit")
	if err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(r.File) != 6 {
		t.Fatal("onvolledige ZIP")
	}
	files := map[string][]byte{}
	for _, f := range r.File {
		if f.Mode().Perm()&0077 != 0 || !f.Mode().IsRegular() {
			t.Fatal("te ruime rechten")
		}
		reader, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name], err = io.ReadAll(reader)
		reader.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(files["lds-worker"], binary) || !bytes.Equal(files["koppel.sh"], launcher) || !bytes.Equal(files["tls.crt"], k.leaf) || string(files["doel"]) != s.URL+"\naudit\n"+id+"\n" {
		t.Fatal("onjuiste inhoud")
	}
	if strings.Count(string(files["SHA256SUMS"]), "\n") != 5 || len(files["LEESMIJ.txt"]) == 0 {
		t.Fatal("controlelijst of handleiding ontbreekt")
	}
}
