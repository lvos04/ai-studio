package vault

import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestHerstel(t *testing.T) {
	data := t.TempDir()
	key := make([]byte, 32)
	rand.Read(key)
	big := make([]byte, 4*block)
	rand.Read(big)
	for _, p := range []string{"db/PG_VERSION", "smid/app.ini", "studio/db.url", ".geconfigureerd", "studio/tmp/sessie"} {
		name := filepath.Join(data, p)
		if e := os.MkdirAll(filepath.Dir(name), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(name, big, 0600); e != nil {
			t.Fatal(e)
		}
	}
	var buf bytes.Buffer
	if e := Backup(data, &buf, key); e != nil {
		t.Fatal(e)
	}
	b := buf.Bytes()
	bad := bytes.Clone(b)
	bad[len(b)/2] ^= 1
	for _, tc := range []struct {
		b, k []byte
		size int64
	}{
		{b, nil, MaxRestore}, {b, make([]byte, 32), MaxRestore}, {bad, key, MaxRestore}, {b[:len(b)-7], key, MaxRestore}, {append(bytes.Clone(b), 0), key, MaxRestore}, {b, key, 1024},
	} {
		dest := t.TempDir()
		if Restore(dest, bytes.NewReader(tc.b), tc.k, tc.size) == nil {
			t.Fatal("afwijking geaccepteerd")
		}
		if items, _ := os.ReadDir(dest); len(items) > 0 {
			t.Fatal("gedeeltelijk herstel zichtbaar")
		}
	}
	dest := t.TempDir()
	if e := Restore(dest, bytes.NewReader(b), key, MaxRestore); e != nil {
		t.Fatal(e)
	}
	if e := Restore(dest, bytes.NewReader(b), key, MaxRestore); e == nil {
		t.Fatal("doelvolume overschreven")
	}
	if _, err := os.Stat(filepath.Join(dest, "studio/tmp/sessie")); err == nil {
		t.Fatal("tijdelijke bestanden hersteld")
	}
	if got, e := os.ReadFile(filepath.Join(dest, "smid/app.ini")); e != nil || !bytes.Equal(got, big) {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(data, "db/postmaster.pid"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e := Backup(data, &buf, key); e == nil {
		t.Fatal("acceptatie actieve database")
	}
}

func TestWizardeigenaars(t *testing.T) {
	h := &tar.Header{Name: "pgpass", Uid: 568, Gid: 568, Typeflag: tar.TypeReg, Mode: 0600}
	if !allowedEntry(h, true) || allowedEntry(h, false) {
		t.Fatal("databasebestand niet profielgebonden")
	}
	h.Mode = 0644
	if allowedEntry(h, true) {
		t.Fatal("te ruim bestand")
	}
	h.Name = "studio/secrets/hub-link.json"
	if allowedEntry(h, true) || allowedEntry(h, false) {
		t.Fatal("oud vertrouwen in herstel")
	}
	h.Name = "studio/db.url"
	h.Uid = 16321
	if allowedEntry(h, true) {
		t.Fatal("oude eigenaar aanvaard")
	}
}
