package studio

import (
	"studio.local/lds/internal/contract"
	"testing"
	"time"
)

func TestUitnodigingEnKoppelcodeBlijvenBijElkaar(t *testing.T) {
	l := startLab(t, false)
	invite := func(name string) Result {
		return l.do(func(m *change) (Result, error) { return m.Invite(InviteRequest{Role: "audit", Name: name}) })
	}
	one := invite("Gast een")
	two := invite("Gast twee")
	input := contract.Pair{Role: "audit", Version: contract.Version, Schema: contract.Schema, Code: one["code"].(string), Invitation: two["id"].(string)}
	pair := func(m *change) (Result, error) { return m.Pair(input) }
	l.refuse(pair)
	input.Invitation = one["id"].(string)
	if l.do(pair)["id"] != one["id"] {
		t.Fatal("verkeerde koppeling")
	}
	l.refuse(pair)
	l.now = l.now.Add(11 * time.Minute)
	input.Invitation = two["id"].(string)
	input.Code = two["code"].(string)
	l.refuse(pair)
}
