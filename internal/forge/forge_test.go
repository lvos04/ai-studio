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
	archive, err := f.Pack()
	if err != nil {
		t.Fatal(err)
	}
	d := Distribution{Project: id, Version: "0.1.0-lab.1", SHA: sha, Digest: artifact.Hash(archive), Archive: archive, SBOM: f.SBOM("Controle", sha), Evidence: artifact.JSON(map[string]string{"commit": sha})}
	rid, err := c.Publish(ctx, d)
	if err != nil {
		t.Fatal("uitgifte", err)
	}
	if again, err := c.Publish(ctx, d); err != nil || again != rid {
		t.Fatal("uitgifte herhalen", err)
	}
	d.SHA = base
	if _, err := c.Publish(ctx, d); err == nil {
		t.Fatal("uitgifte bij andere commit aanvaard")
	}
	runnerID := artifact.ID()
	smoke, err := c.Smoke(ctx, id, runnerID)
	if err != nil {
		t.Fatal("proef", err)
	}
	if again, err := c.Smoke(ctx, id, runnerID); err != nil || again != smoke {
		t.Fatal("proef niet herhaalbaar", err)
	}
	var observed SmokeRun
	for range 24 {
		observed, err = c.SmokeStatus(ctx, id, smoke)
		if err != nil {
			t.Fatal("status", err)
		}
		if observed.ID > 0 {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if observed.ID == 0 {
		t.Fatal("proef niet in de wachtrij")
	}
	t.Log("Forgejo-pipeline", observed.Status)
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

func TestActieroute(t *testing.T) {
	for _, path := range []string{"", "/api/v1/user", "/api/actions/runner.v1.RunnerService/Declare/../FetchTask", "/api/actions/runner.v1.RunnerService/Register", "/api/actions/runner.v1.RunnerService/Declare?user=ander"} {
		if ActionRoute(path) {
			t.Fatalf("te ruime runnerroute %s", path)
		}
	}
	if !ActionRoute("/api/actions/runner.v1.RunnerService/Declare") {
		t.Fatal("eigen procedure ontbreekt")
	}
	if Proef("niet-toegestaan") != "" {
		t.Fatal("vrij label aanvaard")
	}
}
