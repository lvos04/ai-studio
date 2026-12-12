package checkedjson

import (
	"strings"
	"testing"
)

func TestContract(t *testing.T) {
	for _, s := range []string{"", "null", "{", `{"actie":true,"actie":false}`, `{"ar\u0067":1,"arg":2}`,
		`{"rol":[{"actie":1,"ACtie":null}]}`, `{"actie":true}{}`, "{\"k\":\"\xff\"}", strings.Repeat("[", 44) + strings.Repeat("]", 44)} {
		var item any
		if Decode([]byte(s), &item) == nil {
			t.Error("Dubbelzinnige invoer aanvaard")
		}
	}
	var one struct {
		Role string `json:"role"`
	}
	if Decode([]byte(`{"role":"beheer","extra":0}`), &one) == nil {
		t.Fatal("Onbekend veld")
	}
	if Decode([]byte(`{"role":"beheer"}`), &one) != nil || one.Role != "beheer" {
		t.Fatal("Geldig object afgewezen")
	}
	var list any
	if Decode([]byte(`[{"a":1},{"a":2}]`), &list) != nil {
		t.Fatal("Gescheiden velden afgewezen")
	}
}
