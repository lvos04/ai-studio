package attest

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLosseHandtekening(t *testing.T) {
	pubText, secret, e := Keys()
	if e != nil {
		t.Fatal(e)
	}
	pub, e := Public(pubText)
	if e != nil {
		t.Fatal(e)
	}
	hash := Hash([]byte("lokale proefversie"))
	d, e := Sign(secret, "release", hash)
	if e != nil || !Verify(pub, "release", hash, d) {
		t.Fatal("handtekening niet geverifieerd")
	}
	b, _ := json.Marshal(d)
	if _, e := Read(strings.NewReader(string(b))); e != nil {
		t.Fatal(e)
	}
	if _, e := Read(strings.NewReader(string(b) + "{}")); e == nil {
		t.Fatal("twee documenten")
	}
	other, _, _ := Keys()
	wrong, _ := Public(other)
	if Verify(wrong, "release", hash, d) || Verify(pub, "inventaris", hash, d) || Verify(pub, "release", Hash(nil), d) {
		t.Fatal("andere sleutel, toepassing of inhoud toegelaten")
	}
	if _, e := Sign(pubText, "release", hash); e == nil {
		t.Fatal("publieke sleutel kan ondertekenen")
	}
	if _, e := Public(secret); e == nil {
		t.Fatal("privébestand als publiek bestand gelezen")
	}
	d.Signature = d.Signature[:12]
	if Verify(pub, "release", hash, d) {
		t.Fatal("onvolledige handtekening aanvaard")
	}
}
