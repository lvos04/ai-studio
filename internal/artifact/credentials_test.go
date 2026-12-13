package artifact

import "testing"

func TestSafeTextDienstsleutels(t *testing.T) {
	for _, prefix := range []string{"svc_", "enr_", "lds_"} {
		value := prefix + Random()
		for _, limit := range []int{500, 8192} {
			if SafeText(value, limit) || SafeText("Voorbeeld ("+value+").", limit) {
				t.Fatal("sleutel in vraag of antwoord aanvaard")
			}
		}
	}
	if !SafeText("Houd de kop kort", 500) {
		t.Fatal("gewone vraag geweigerd")
	}
}
