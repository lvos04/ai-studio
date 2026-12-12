package forge

import (
	"context"
	"os"
	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/gitstore"
	"testing"
	"time"
)

func TestLokaleForgejo(t *testing.T) {
	if os.Getenv("LDS_LAB") != "1" {
		t.Skip("start via lab.py")
	}
	c, e := New(os.Getenv("LDS_FORGE_URL"), os.Getenv("LDS_FORGE_USER"), os.Getenv("LDS_FORGE_TOKEN_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	store := gitstore.Store{Root: t.TempDir()}
	id := artifact.ID()
	if e = store.Init(ctx, id); e != nil {
		t.Fatal(e)
	}
	f := artifact.Files{"README.md": "Werkplaats\n"}
	base, e := store.Commit(ctx, id, "", "main", f, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if e = c.Sync(ctx, store, id, "main", base); e != nil {
		t.Fatal("eerste publicatie", e)
	}
	if e = c.Sync(ctx, store, id, "main", base); e != nil {
		t.Fatal("herhaling", e)
	}
	ref := "lds/" + artifact.ID() + "/" + artifact.ID() + "/1"
	f["voorbeeld.txt"] = "nieuw"
	sha, e := store.Commit(ctx, id, base, ref, f, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if e = c.Sync(ctx, store, id, ref, sha); e != nil {
		t.Fatal("taakbranch", e)
	}
	if e = c.Sync(ctx, store, id, "main", sha); e == nil {
		t.Fatal("main gewijzigd")
	}
	if tip, e := c.Tip(ctx, id, "main"); e != nil || tip != base {
		t.Fatal("main verloren")
	}
	runnerID := artifact.ID()
	r, e := c.Register(ctx, id, runnerID, true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.Register(ctx, id, runnerID, true); e == nil {
		t.Fatal("dubbele registratie")
	}
	if e = c.Revoke(ctx, id, r.ID); e != nil {
		t.Fatal(e)
	}
}
func TestURL(t *testing.T) {
	for _, u := range []string{"http://test.invalid", "https://user@test.invalid", "file:///data", "https://test.invalid/onverwacht"} {
		if _, e := New(u, "studio", ""); e == nil || e.Error() != "ongeldig Forgejo-adres of serviceaccount" {
			t.Error("url geweigerd vóór lezen tokenbestand", u)
		}
	}
}
