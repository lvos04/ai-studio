package upstream

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"studio.local/lds/internal/artifact"
)

func TestBronnenUitPriverepositories(t *testing.T) {
	if os.Getenv("LDS_LAB") != "1" || os.Getenv("LDS_TEST_IMPORT") != "1" {
		t.Skip("start via het eigen bronnenlab")
	}
	dir := os.Getenv("LDS_TEST_ROOT")
	sources, e := Load(filepath.Join(dir, "bronkeuze.json"), true)
	if e != nil || len(sources) != 2 {
		t.Fatal("bronconfiguratie", e)
	}
	ctx := context.Background()
	for id, s := range sources {
		sha, e := s.Check(ctx)
		if e != nil {
			t.Fatal("onbekende bron", e)
		}
		if _, e = s.Download(ctx, strings.Repeat("a", 40)); e != ErrChanged {
			t.Fatal("gewijzigde commit geaccepteerd", e)
		}
		snapshot, e := s.Download(ctx, sha)
		if e != nil {
			t.Fatal("bronbestanden", e)
		}
		if !strings.Contains(snapshot.Files["index.html"], "<h1>"+id+"</h1>") {
			t.Fatal("ontbrekende pagina")
		}
	}
	wrong := sources["tuinboek"]
	wrong.KeyFile = sources["bouwarchief"].KeyFile
	if _, e = wrong.Check(ctx); e != ErrAccess {
		t.Fatal("onbevoegde leesactie toegelaten")
	}
}

func TestGitHubContractMetSimulator(t *testing.T) {
	for _, mode := range []string{"toegestaan", "ingetrokken", "omleiding", "symlink", "uitvoerbaar", "submodule", "geheim", "teveel", "afgebroken", "onjuiste-blob", "workflow", "onjuiste-boom"} {
		t.Run(mode, func(t *testing.T) {
			repo := strings.Repeat("a", 40)
			treeID := strings.Repeat("b", 40)
			text := "Projectarchief"
			if mode == "geheim" {
				text = "password=" + artifact.Random()
			}
			blob := fmt.Sprintf("%x", sha1.Sum([]byte(fmt.Sprintf("blob %d%c%s", len(text), 0, text))))
			cred := artifact.Random()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer "+cred || r.Header.Get("X-GitHub-Api-Version") != "2026-03-10" || r.Method != "GET" || !strings.HasPrefix(r.URL.Path, "/repos/atelier/archief/") {
					w.WriteHeader(403)
					return
				}
				switch q := strings.TrimPrefix(r.URL.Path, "/repos/atelier/archief"); q {
				case "/branches/main":
					if mode == "ingetrokken" {
						w.WriteHeader(401)
						return
					}
					if mode == "omleiding" {
						http.Redirect(w, r, "/niet-toegestaan", 302)
						return
					}
					fmt.Fprintf(w, `{"name":"main","commit":{"sha":%q}}`, repo)
				case "/git/commits/" + repo:
					fmt.Fprintf(w, `{"sha":%q,"tree":{"sha":%q}}`, repo, treeID)
				case "/git/trees/" + treeID:
					data := tree{SHA: treeID, Tree: []item{{Path: "lees.md", Size: len(text), Type: "blob", Mode: "100644", SHA: blob}}}
					switch mode {
					case "symlink":
						data.Tree[0].Mode = "120000"
					case "uitvoerbaar":
						data.Tree[0].Mode = "100755"
					case "submodule":
						data.Tree[0].Type = "commit"
					case "afgebroken":
						data.Truncated = true
					case "teveel":
						data.Tree[0].Size = artifact.MaxFile + 1
					case "workflow":
						data.Tree[0].Path = ".github/workflows/test.yml"
					case "onjuiste-boom":
						data.SHA = repo
					}
					json.NewEncoder(w).Encode(data)
				case "/git/blobs/" + blob:
					body := text
					if mode == "onjuiste-blob" {
						body = "F" + body[1:]
					}
					fmt.Fprintf(w, `{"sha":%q,"content":%q,"size":%d,"encoding":"base64"}`, blob, base64.StdEncoding.EncodeToString([]byte(body)), len(text))
				default:
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			dir := t.TempDir()
			config := filepath.Join(dir, "catalogus")
			key := filepath.Join(dir, "sleutel")
			serverURL := "http://localhost:" + strings.Split(server.URL, ":")[2]
			s := Source{ID: "aanvoer", Kind: "github", Base: serverURL, Owner: "atelier", Repository: "archief", KeyFile: key}
			if e := os.WriteFile(config, artifact.JSON([]Source{s}), 0600); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(key, []byte(cred), 0600); e != nil {
				t.Fatal(e)
			}
			if _, e := Load(config, false); e == nil {
				t.Fatal("labbron buiten lab")
			}
			sources, e := Load(config, true)
			if e != nil {
				t.Fatal(e)
			}
			got, e := sources["aanvoer"].Download(context.Background(), repo)
			if mode == "toegestaan" {
				if e != nil || got.Files["lees.md"] != text {
					t.Fatal("contract onjuist", e)
				}
			} else if e == nil {
				t.Fatal("negatieve controle geaccepteerd")
			}
		})
	}
}
