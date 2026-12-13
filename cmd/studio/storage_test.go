package main

import (
	"os"
	"path/filepath"
	"testing"

	"studio.local/lds/internal/privatefile"
)

func TestOnveiligeStartbestanden(t *testing.T) {
	for _, name := range []string{"pgpass", ".instelling", "db.url", "app.ini", "forge.token", "tls.key"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(dir, "doel")
			path := filepath.Join(dir, name)
			if err := os.WriteFile(target, nil, 0600); err != nil {
				t.Fatal(err)
			}
			for _, kind := range []string{"openbaar", "symlink", "hardlink"} {
				switch kind {
				case "openbaar":
					if os.WriteFile(path, nil, 0600) != nil || os.Chmod(path, 0644) != nil {
						t.Fatal("testbestand")
					}
				case "symlink":
					if os.Symlink(target, path) != nil {
						t.Fatal("koppeling")
					}
				case "hardlink":
					if os.Link(target, path) != nil {
						t.Fatal("harde koppeling")
					}
				}
				if storage([]string{"bestaat", path}) == nil || privatefile.Write(path, []byte("proef"), false) == nil || privatefile.Write(path, []byte("proef"), true) == nil {
					t.Fatal(kind)
				}
				if name == "tls.key" && localCert("localhost", filepath.Join(dir, "tls.crt"), path) == nil {
					t.Fatal("TLS-bestand overschreven")
				}
				if raw, err := os.ReadFile(path); err != nil || len(raw) != 0 {
					t.Fatal("onveilig bestand beschreven")
				}
				if os.Remove(path) != nil {
					t.Fatal("opruimen")
				}
			}
		})
	}
}
