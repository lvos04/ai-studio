package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/forge"
	"studio.local/lds/internal/worker"
)

// Alleen de eigen testbinary krijgt een kleine, wegwerpbare opdracht via stdin.
// De productiecode bevat geen testknop om een uitval te veroorzaken.
type onderbreking struct {
	Schema, Data, Key string
	Claim             contract.Claim
	Nu                time.Time
}

func afbrekenNaGit(t *testing.T) {
	t.Helper()
	var in onderbreking
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil ||
		!strings.HasPrefix(in.Schema, "proef_") || len(in.Schema) != len("proef_")+24 ||
		!strings.HasPrefix(filepath.Clean(in.Data), filepath.Clean(os.TempDir())+"/") ||
		os.Getenv("LDS_LAB") != "1" || !strings.HasPrefix(os.Getenv("LDS_FORGE_URL"), "http://localhost:") {
		t.Fatal("Proef vereist een eigen lab")
	}
	dsn, err := ReadFile(os.Getenv("LDS_DB_FILE"))
	if err != nil || !strings.HasPrefix(dsn, "postgres://studio:") || !strings.Contains(dsn, "@localhost:") {
		t.Fatal("Ongeldige proefdatabase")
	}
	f, err := forge.New(os.Getenv("LDS_FORGE_URL"), "werkplaats", os.Getenv("LDS_FORGE_TOKEN_FILE"))
	if err != nil {
		t.Fatal("Lokale Git-dienst ontbreekt")
	}
	ctx := context.Background()
	s, err := Open(ctx, dsn+"&search_path="+in.Schema, in.Data, f, true)
	if err != nil {
		t.Fatal("Lab heropenen")
	}
	defer s.DB.Close()
	s.Now = func() time.Time { return in.Nu }
	_, err = s.change(ctx, "beheer", once{}, func(m *change) (Result, error) {
		r, e := m.Finish(in.Key, worker.Run(in.Claim))
		if e != nil {
			return nil, e
		}
		p := m.Projects[in.Claim.Project]
		sha, e := s.Git.Tip(ctx, p.ID, p.Branch)
		if e != nil || p.SHA != sha || sha == in.Claim.SHA || p.Git != "PENDING" {
			t.Fatal("Verkeerd onderbrekingsmoment")
		}
		// De servicemutatie en update-ref zijn voltooid. De buitenste
		// PostgreSQL-transactie is hier nog open en heeft geen commit.
		fmt.Println("VASTGELEGD", sha)
		if e := syscall.Kill(os.Getpid(), syscall.SIGKILL); e != nil {
			t.Fatal(e)
		}
		return r, nil
	})
	t.Fatal("Proces niet onderbroken", err)
}

func TestHerstartTussenGitEnDatabase(t *testing.T) {
	if os.Getenv("LDS_TEST_ONDERBREKING") == "eigen-proces" {
		afbrekenNaGit(t)
		return
	}
	l := startLab(t, true)
	l.setup()
	l.runner(false)
	l.step("maker")
	c := l.claim("maker")
	if c.Kind != "implementatie" {
		t.Fatal("Verkeerd taaktype")
	}
	cfg := l.s.DB.Config()
	dsn := cfg.ConnString()
	data, f := l.s.Data, l.s.Forge
	args, err := json.Marshal(onderbreking{
		Schema: cfg.ConnConfig.RuntimeParams["search_path"], Data: data, Key: l.keys["maker"], Claim: c, Nu: l.now,
	})
	if err != nil {
		t.Fatal(err)
	}
	l.s.DB.Close()
	ctx, cancel := context.WithTimeout(l.ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHerstartTussenGitEnDatabase$")
	cmd.Env = append(os.Environ(), "LDS_TEST_ONDERBREKING=eigen-proces")
	cmd.Stdin = bytes.NewReader(args)
	out, err := cmd.CombinedOutput()
	fields := strings.Fields(string(out))
	if ctx.Err() != nil || err == nil || cmd.ProcessState == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL || len(fields) != 2 || fields[0] != "VASTGELEGD" || len(fields[1]) != 40 {
		t.Fatalf("Het eigen proces stopte niet op de verwachte grens (%v, %d bytes)", err, len(out))
	}
	sha := fields[1]
	l.s, err = Open(l.ctx, dsn, data, f, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.s.DB.Close)
	l.s.Now = func() time.Time { return l.now }
	before := l.read()
	if before.Projects[l.project].SHA != c.SHA || before.Jobs[c.Job].State != "RUNNING" || before.Goals[l.goal].SHA != c.SHA {
		t.Fatal("Afgebroken databasewijzigingen zijn zichtbaar")
	}
	ref := fmt.Sprintf("lds/%s/%s/1", l.goal, c.Job)
	if got, e := l.s.Git.Tip(l.ctx, l.project, ref); e != nil || got != sha {
		t.Fatal("De taakversie verdween tijdens de herstart")
	}
	tel := func(want int) {
		t.Helper()
		var matches int
		for _, q := range []string{
			"SELECT count(*) FROM outbox WHERE job=$1 AND operation='git.sync'",
			"SELECT count(*) FROM events WHERE aggregate_id=$1 AND type='job.succeeded'",
		} {
			if e := l.s.DB.QueryRow(ctx, q, c.Job).Scan(&matches); e != nil || matches != want {
				t.Fatalf("Aantal mutaties %d, verwacht %d (%v)", matches, want, e)
			}
		}
	}
	tel(0)
	l.now = l.now.Add(3 * time.Second)
	l.pulse("maker", &c.Lease)
	l.finish("maker", c)
	tel(1)
	p := l.read().Projects[l.project]
	if p.SHA != sha || p.Git != "SYNCED" || len(p.Versions) != 2 || p.Branch != ref || p.Versions[1].Base != c.SHA {
		t.Fatal("Herhaling maakt een afwijkende taakversie of laat synchronisatie achterwege")
	}
	for _, role := range []string{"ci", "ci", "audit"} {
		l.step(role)
	}
	rel := l.publishGoal()
	state := l.read()
	if rel == nil || rel.ForgeStatus != "SYNCED" || len(state.Releases) != 1 || len(state.Approvals) != 1 || state.Goals[l.goal].SHA != sha || state.Goals[l.goal].Used != 5 {
		t.Fatal("Dubbele of ontbrekende uitgave na onderbreking")
	}
	tel(1)
	fmt.Println("F115 PASS Dienst onderbroken na Git en vóór databasecommit, herstart met dezelfde Git-versie, één synchronisatie en één uitgave")
}
