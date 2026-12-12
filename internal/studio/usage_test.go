package studio

import (
	"studio.local/lds/internal/contract"
	"testing"
	"time"
)

func TestGebruiksregister(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	owner := Actor{Role: "owner"}
	if _, e := l.s.Usage(l.ctx, Actor{Role: "viewer", Project: l.project}); e != denied {
		t.Fatal("onvoldoende rechten")
	}
	u, e := l.s.Usage(l.ctx, owner)
	if e != nil || len(u.Entries) != 0 || u.Assignments != 0 || u.ExternalQuota != "UNKNOWN_QUOTA" {
		t.Fatal("lege meting", e)
	}
	c := l.claim("maker")
	l.do(func(m *change) (Result, error) {
		return m.Finish(l.keys["maker"], contract.Result{Lease: c.Lease, Fault: "NETWORK"})
	})
	l.now = l.now.Add(6 * time.Second)
	again := l.claim("maker")
	if again.Job != c.Job || again.Fence == c.Fence {
		t.Fatal("onjuist hervat")
	}
	l.finish("maker", again)
	l.step("maker")
	u, e = l.s.Usage(l.ctx, owner)
	if e != nil || u.Assignments != 3 || u.Jobs != 2 || u.CostCents != 0 || u.AllowedPaidCents != 0 || len(u.Entries) != 2 || u.Entries[0].Role != "maker" || u.Entries[0].Project != l.project || u.Entries[1].Role != "totaal" {
		t.Fatal("telling", u, e)
	}
	if _, e = l.s.DB.Exec(l.ctx, "UPDATE usage_events SET requests=2"); e == nil {
		t.Fatal("meting veranderbaar")
	}
	if _, e = l.s.DB.Exec(l.ctx, "DELETE FROM usage_events"); e == nil {
		t.Fatal("meting verwijderbaar")
	}
	if _, e = l.s.DB.Exec(l.ctx, "INSERT INTO usage_events(id,project,job,provider,source,confidence,requests,cost_cents) VALUES('oud',$1,$2,'lokaal','planner','observed',1,0)", l.project, c.Job); e != nil {
		t.Fatal(e)
	}
	u, e = l.s.Usage(l.ctx, owner)
	if e != nil || u.Jobs != 2 || u.Assignments != 4 || len(u.Entries) != 3 || u.Entries[1].Role != "onbekend" {
		t.Fatal("onterecht gereconstrueerde historie", u, e)
	}
	if e = l.s.Migrate(l.ctx); e != nil {
		t.Fatal("migratie niet herhaalbaar", e)
	}
}
