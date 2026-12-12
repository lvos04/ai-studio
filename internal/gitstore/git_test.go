package gitstore

import (
	"context"
	"errors"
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
