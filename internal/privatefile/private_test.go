package privatefile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMapgebondenEnExclusief(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "kluis")
	if err := Ensure(path); err != nil {
		t.Fatal(err)
	}
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	actual := filepath.Join(parent, "oorspronkelijk")
	if os.Rename(path, actual) != nil || os.Mkdir(path, 0700) != nil {
		t.Fatal("mapwissel")
	}
	if err = d.Write("proef", []byte("eerste"), false); err != nil {
		t.Fatal(err)
	}
	if d.Write("proef", []byte("tweede"), false) == nil {
		t.Fatal("bestaand geheim vervangen")
	}
	if _, err = os.Stat(filepath.Join(path, "proef")); !os.IsNotExist(err) {
		t.Fatal("naar andere map geschreven")
	}
	raw, err := d.Read("proef")
	if err != nil || string(raw) != "eerste" {
		t.Fatal("origineel gewijzigd")
	}
	if d.Write("../buiten", raw, false) == nil {
		t.Fatal("pad buiten de map")
	}
	link := filepath.Join(parent, "koppeling")
	if os.Symlink(parent, link) != nil {
		t.Fatal("testkoppeling")
	}
	if _, err = Read(filepath.Join(link, "oorspronkelijk", "proef"), false); err == nil {
		t.Fatal("symlink hoger in pad gevolgd")
	}
}
