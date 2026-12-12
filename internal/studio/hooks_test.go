package studio

import (
	"bytes"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
)

func (l *lab) listenHook() {
	l.t.Helper()
	listener, e := net.Listen("tcp4", "localhost:0")
	if e != nil {
		l.t.Fatal("geen interne proefpoort")
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	listener.Close()
	stop, e := l.s.EnableHooks(port)
	if e != nil {
		l.t.Fatal(e)
	}
	l.t.Cleanup(stop)
}

func TestEchteGitMelding(t *testing.T) {
	l := startLab(t, true)
	l.listenHook()
	l.setup()
	l.step("maker")
	l.step("maker")
	for i := 0; i < 60; i++ {
		if !l.read().Projects[l.project].LastPush.IsZero() {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	p := l.read().Projects[l.project]
	if p.LastPush.IsZero() {
		t.Fatal("ondertekende push ontbreekt")
	}
	if id, e := l.s.ReconcileRepo(l.ctx, ""); e != nil || id != l.project {
		t.Fatal("hercontrole ontbreekt", e)
	}
	old := p.Base
	l.do(func(m *change) (Result, error) { m.Projects[l.project].Base = strings.Repeat("a", 40); return nil, nil })
	if _, e := l.s.ReconcileRepo(l.ctx, l.project); e != nil || l.read().Projects[l.project].Git != "DIVERGED" {
		t.Fatal("afwijking gemist", e)
	}
	if tip, e := l.s.Forge.Tip(l.ctx, l.project, "main"); e != nil || tip != old {
		t.Fatal("hoofdbranch aangetast")
	}
	l.do(func(m *change) (Result, error) { m.Projects[l.project].Base = old; return nil, nil })
	if _, e := l.s.ReconcileRepo(l.ctx, ""); e != nil || l.read().Projects[l.project].Git != "SYNCED" {
		t.Fatal("herstel niet bevestigd", e)
	}
}

func TestDubbeleEnAfwijkendeBerichten(t *testing.T) {
	l := startLab(t, true)
	l.setup()
	l.listenHook()
	p := l.read().Projects[l.project]
	delivery := artifact.Hash([]byte(artifact.ID()))[:36]
	post := func(key, sha, name string, want int) {
		t.Helper()
		body := artifact.JSON(Result{"ref": "refs/heads/main", "after": sha, "repository": Result{"full_name": name, "private": true}})
		req, e := http.NewRequest("POST", l.s.hookOrigin+"/v1/hooks/forgejo/"+l.project, bytes.NewReader(body))
		if e != nil {
			t.Fatal("verzoek niet gemaakt")
		}
		req.Header.Set("X-Forgejo-Delivery", delivery)
		req.Header.Set("X-Forgejo-Event", "push")
		req.Header.Set("X-Forgejo-Signature", hex.EncodeToString(sign([]byte(key), body)))
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal("geen antwoord")
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("status %d in plaats van %d", resp.StatusCode, want)
		}
	}
	owner := l.s.Forge.User + "/lds-" + l.project
	secret := l.s.hookSecret(l.project)
	post(artifact.Random(), p.Base, owner, 403)
	post(secret, p.Base, "ander", 403)
	post(secret, p.Base, owner, 204)
	post(secret, p.Base, owner, 204)
	post(secret, strings.Repeat("b", 40), owner, 403)
	events, e := l.s.Events(l.ctx, Actor{Role: "owner"}, 0, l.project, false)
	if e != nil {
		t.Fatal(e)
	}
	count := 0
	for _, event := range events {
		if event.Type == "git.received" {
			count++
		}
	}
	if count != 1 || l.read().Projects[l.project].SHA != p.SHA {
		t.Fatal("push dubbel verwerkt of branch gewijzigd")
	}
}
