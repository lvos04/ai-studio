package gitstore

import (
	"context"
	"errors"
	"strings"
	"studio.local/lds/internal/artifact"
	"testing"
	"time"
)

func TestWijzigingZonderVerlies(t *testing.T) {
	id := artifact.ID()
	ctx := context.Background()
	store := Store{t.TempDir()}
	at := time.Now()
	if err := store.Init(ctx, id); err != nil {
		t.Fatal(err)
	}
	f := artifact.Files{"a/b.txt": "regel\n\n", "map/é": "a", "leeg": ""}
	base, e := store.Commit(ctx, id, "", "main", f, at)
	if e != nil {
		t.Fatal(e)
	}
	g, e := store.Files(ctx, id, base)
	if e != nil || g.Digest() != f.Digest() {
		t.Fatal("bron wijkt af", e)
	}
	ref := "lds/" + artifact.ID() + "/" + artifact.ID() + "/1"
	f["a/b.txt"] = "links"
	sha, err := store.Commit(ctx, id, base, ref, f, at)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := store.Commit(ctx, id, base, ref, f, at)
	if err != nil || sha != replay {
		t.Fatal("herhaling", err)
	}
	f["a/b.txt"] = "rechts"
	if _, e = store.Commit(ctx, id, base, ref, f, at); !errors.Is(e, ErrConflict) {
		t.Fatal("overschreven", e)
	}
	if tip, e := store.Tip(ctx, id, ref); e != nil || tip != sha {
		t.Fatal("bron verloren")
	}
	if _, e = store.Commit(ctx, id, base, "main", f, at); e == nil {
		t.Fatal("schrijven op main")
	}
	if _, e = store.Files(ctx, "../weg", sha); e == nil {
		t.Fatal("pad buiten project")
	}
}

func TestSamenvoegenMetGescheidenGitIndexen(t *testing.T) {
	id := artifact.ID()
	ctx := context.Background()
	store := Store{t.TempDir()}
	at := time.Now()
	if e := store.Init(ctx, id); e != nil {
		t.Fatal(e)
	}
	f := artifact.Files{"proef.md": "Eerste\nTweede\nDerde\nVierde\n"}
	base, e := store.Commit(ctx, id, "", "main", f, at)
	if e != nil {
		t.Fatal(e)
	}
	refs := []string{"lds/" + id + "/" + artifact.ID() + "/1", "lds/" + id + "/" + artifact.ID() + "/1"}
	contents := []string{"Lokaal\nTweede\nDerde\nVierde\n", "Elders\nTweede\nDerde\nVierde\n"}
	type created struct {
		index int
		sha   string
		err   error
	}
	outputs := make(chan created, 2)
	for i, branch := range refs {
		go func() {
			sha, e := store.Commit(ctx, id, base, branch, artifact.Files{"proef.md": contents[i]}, at)
			outputs <- created{i, sha, e}
		}()
	}
	var versions [2]string
	for range 2 {
		out := <-outputs
		if out.err != nil {
			t.Fatal(out.err)
		}
		versions[out.index] = out.sha
	}
	common, e := store.git(ctx, id, "", nil, "merge-base", versions[0], versions[1])
	if e != nil || common != base || versions[0] == versions[1] {
		t.Fatal("Geen twee onafhankelijke versies op dezelfde basis")
	}
	merged, n, e := Combine(ctx, contents[0], f["proef.md"], contents[1])
	if e != nil || n != 1 || !HasMarkers(merged) || !strings.Contains(merged, "Lokaal") || !strings.Contains(merged, "Elders") || !strings.Contains(merged, "Eerste") {
		t.Fatal("Onvolledige weergave van botsing", e)
	}
	for i, ref := range refs {
		sha, e := store.Tip(ctx, id, ref)
		if e != nil || sha != versions[i] {
			t.Fatal("Branch gewijzigd")
		}
		files, e := store.Files(ctx, id, sha)
		if e != nil || files["proef.md"] != contents[i] {
			t.Fatal("Een van beide bronnen ontbreekt")
		}
	}
	merged, n, e = Combine(ctx, contents[0], f["proef.md"], "Eerste\nTweede\nDerde\nAnders\n")
	if e != nil || n != 0 || merged != "Lokaal\nTweede\nDerde\nAnders\n" {
		t.Fatal("Gescheiden regels zijn niet gecombineerd", e)
	}
	if tip, e := store.Tip(ctx, id, "main"); e != nil || tip != base {
		t.Fatal("Hoofdtak gewijzigd")
	}
	t.Log("Twee gelijktijdige branches, gemeenschappelijke basis, één werkelijk conflict en één conflictvrije combinatie. Alle originele versies ongewijzigd.")
}
