package studio

import (
	"encoding/json"
	"regexp"
	"time"
)

// Opslag volgens paragraaf 3.5. Alleen pins uit de actieve set geven vertrouwen.
// Bij een nieuwe koppeling blijft de eerste inschrijfdatum behouden.
type pin struct {
	Kid string `json:"kid"`
	Key struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		X   string `json:"x"`
	} `json:"jwk"`
	Thumbprint string    `json:"thumbprint"`
	At         time.Time `json:"pinned_at"`
	Source     string    `json:"source"`
}
type pinSet struct {
	JWT         []pin  `json:"jwt"`
	Policy      []pin  `json:"policy"`
	Fingerprint string `json:"keyset_fingerprint"`
	Sequence    *int   `json:"rotation_sequence"`
}
type attempt struct {
	Kind     string    `json:"kind"`
	Digest   string    `json:"secret_sha256"`
	URL      string    `json:"hub_url"`
	Started  time.Time `json:"started_at"`
	Attempts int       `json:"attempts"`
}
type linkError struct {
	Code string    `json:"code"`
	At   time.Time `json:"at"`
}
type linkFile struct {
	Schema    string     `json:"schema_version"`
	State     string     `json:"state"`
	App       string     `json:"app_id"`
	URL       string     `json:"hub_url,omitempty"`
	ID        string     `json:"service_id,omitempty"`
	Via       string     `json:"via,omitempty"`
	First     time.Time  `json:"first_linked_at,omitzero"`
	Linked    time.Time  `json:"linked_at,omitzero"`
	Confirmed time.Time  `json:"confirmed_at,omitzero"`
	Token     string     `json:"service_token,omitempty"`
	Last      string     `json:"service_token_last4,omitempty"`
	Pins      *pinSet    `json:"pins"`
	Previous  *pinSet    `json:"previous_pins"`
	Pending   *attempt   `json:"pending"`
	Used      []string   `json:"used_enrollment_token_sha256"`
	Failure   *linkError `json:"last_error"`
}

func (h link) pins() *pinSet {
	if h.State != "gekoppeld" {
		return nil
	}
	makePin := func(k hubKey) pin {
		v := pin{Kid: k.Kid, Thumbprint: k.thumbprint(), At: h.Linked, Source: "enroll"}
		v.Key.Kty, v.Key.Crv, v.Key.X = k.Kty, k.Crv, k.X
		return v
	}
	result := &pinSet{Sequence: &h.Sequence, Fingerprint: h.Fingerprint, Policy: []pin{makePin(h.Policy)}}
	for _, k := range h.Keys {
		result.JWT = append(result.JWT, makePin(k))
	}
	return result
}
func (h link) MarshalJSON() ([]byte, error) {
	f := linkFile{Schema: "1.3", State: h.State, App: appID, URL: h.URL, ID: h.ID, Via: h.Via, First: h.First, Linked: h.Linked, Confirmed: h.Confirmed, Token: h.Token, Pins: h.pins(), Previous: h.Previous, Pending: h.Pending, Failure: h.Failure, Used: []string{}}
	if len(h.Token) >= 4 {
		f.Last = h.Token[len(h.Token)-4:]
	}
	return json.Marshal(f)
}
func (v pin) key() hubKey {
	k := hubKey{Kid: v.Kid, Kty: v.Key.Kty, Crv: v.Key.Crv, X: v.Key.X, Use: "sig", Alg: "EdDSA"}
	if v.At.IsZero() || v.Source != "enroll" || v.Thumbprint != k.thumbprint() {
		return hubKey{}
	}
	return k
}

var majorOne = regexp.MustCompile(`^1\.[0-9]+$`)

func (h *link) UnmarshalJSON(raw []byte) error {
	var f linkFile
	if json.Unmarshal(raw, &f) != nil || f.App != appID || !majorOne.MatchString(f.Schema) || f.State == "" {
		return denied
	}
	v := link{Schema: f.Schema, State: f.State, URL: f.URL, ID: f.ID, Via: f.Via, First: f.First, Linked: f.Linked, Confirmed: f.Confirmed, Token: f.Token, Previous: f.Previous, Pending: f.Pending, Failure: f.Failure}
	if f.State == "gekoppeld" {
		if f.Pins == nil || f.Pins.Sequence == nil || len(f.Pins.Policy) != 1 || f.First.IsZero() || f.Linked.IsZero() || f.First.After(f.Linked) || (f.Via != "token" && f.Via != "koppelcode") || len(f.Token) < 4 || f.Last != f.Token[len(f.Token)-4:] {
			return denied
		}
		v.Policy = f.Pins.Policy[0].key()
		v.Fingerprint = f.Pins.Fingerprint
		v.Sequence = *f.Pins.Sequence
		for _, k := range f.Pins.JWT {
			v.Keys = append(v.Keys, k.key())
		}
	} else if f.Pins != nil || f.Token != "" || f.URL != "" || f.ID != "" {
		return denied
	}
	if !v.valid() {
		return denied
	}
	*h = v
	return nil
}
