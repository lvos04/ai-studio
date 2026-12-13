package studio

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/checkedjson"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/privatefile"
)

func traceID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

type hubClaims struct {
	Iss, Sub, Aud, Jti string
	Roles              []string
	Use                string `json:"token_use"`
	Service            string `json:"service_id"`
	Exp, Iat, Nbf      int64
}

// Een dienst-JWT heeft alleen leesrecht en mag zijn eigen koppeling beëindigen.
func (h link) verify(header string, now time.Time, c *hubClaims) string {
	if h.State == "ingetrokken" {
		return "revoked"
	}
	if h.State != "gekoppeld" || h.Confirmed.IsZero() {
		return "not_linked"
	}
	if strings.HasPrefix(header, "Bearer svc_") {
		return "service_token_not_accepted"
	}
	raw, ok := strings.CutPrefix(header, "Bearer ")
	parts := strings.Split(raw, ".")
	if !ok || len(raw) > 4096 || len(parts) != 3 {
		return "invalid_token"
	}
	var meta struct{ Kid, Alg, Typ string }
	head, e := raw64.DecodeString(parts[0])
	if e != nil || checkedjson.Decode(head, &meta) != nil || meta.Alg != "EdDSA" || meta.Typ != "JWT" {
		return "invalid_token"
	}
	var key []byte
	for _, k := range h.Keys {
		if k.Kid == meta.Kid {
			key, _ = raw64.DecodeString(k.X)
		}
	}
	if len(key) != ed25519.PublicKeySize {
		return "unknown_key"
	}
	sig, e := raw64.DecodeString(parts[2])
	if e != nil || !ed25519.Verify(key, []byte(parts[0]+"."+parts[1]), sig) {
		return "invalid_token"
	}
	payload, e := raw64.DecodeString(parts[1])
	if e != nil || checkedjson.Decode(payload, c) != nil || c.Iss != "hub" || c.Aud != appID || c.Iat <= 0 || c.Iat < h.Linked.Unix() || c.Nbf <= 0 || c.Iat > now.Unix() || c.Nbf > now.Unix() || c.Exp <= c.Iat || c.Exp-c.Iat > 120 {
		return "invalid_token"
	}
	if now.Unix() >= c.Exp {
		return "token_expired"
	}
	if c.Use != "hub_service" || c.Sub != "hub" || len(c.Roles) != 1 || c.Roles[0] != "service" || c.Service != h.ID {
		return "token_use_invalid"
	}
	if !uuid.MatchString(c.Jti) || c.Jti[14] != '4' {
		return "jti_missing"
	}
	return ""
}

func (a *API) connector(w http.ResponseWriter, r *http.Request) {
	trace := traceID()
	w.Header().Set("X-Trace-Id", trace)
	reject := func(status int, code, reason string) {
		result := Result{"code": code, "message": "Deze connectoraanvraag is geweigerd.", "trace_id": trace}
		if reason != "" {
			result["details"] = Result{"reason": reason}
		}
		writeJSON(w, status, result)
	}
	input, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		reject(413, "payload_too_large", "")
		return
	}
	p := &a.platform
	p.mu.Lock()
	h := p.hub
	p.mu.Unlock()
	now := a.Now()
	var claims hubClaims
	if reason := h.verify(r.Header.Get("Authorization"), now, &claims); reason != "" {
		reject(401, "unauthorized", reason)
		return
	}
	if !p.registered(r.Context(), h) {
		reject(401, "unauthorized", "not_linked")
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		fresh, err := a.rememberJWT(claims, now)
		if err != nil {
			reject(503, "replay_check_unavailable", "")
			return
		}
		if !fresh {
			reject(401, "unauthorized", "token_replayed")
			return
		}
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /connector/v1/discover":
		writeJSON(w, 200, Result{"app_id": appID, "source_version": contract.Version, "schema_version": "1.0", "capabilities": []string{"read"}, "permissions": []string{"status.read"}, "limits": Result{"max_age_s": Result{"read": 60}}, "timestamp_utc": now})
	case "GET /connector/v1/health":
		reason := a.coreStatus(r.Context())
		status := "healthy"
		if reason != "" {
			status = "down"
		}
		checks := []Result{}
		for _, name := range []string{"database", "git", "opslag"} {
			value := "healthy"
			if reason == name {
				value = "down"
			} else if reason != "" {
				value = "unknown"
			}
			checks = append(checks, Result{"name": name, "status": value, "observed_at": now, "detail": Result{}})
		}
		writeJSON(w, 200, Result{"status": status, "observed_at": now, "reason_code": reason, "checks": checks})
	case "GET /connector/v1/hub-link":
		ids := []string{}
		for _, k := range h.Keys {
			ids = append(ids, k.Kid)
		}
		writeJSON(w, 200, Result{"state": h.State, "service_id": h.ID, "koppelen_bezig": h.Pending != nil, "first_linked_at": h.First, "keyset_fingerprint": h.Fingerprint, "via": h.Via, "linked_at": h.Linked, "rotation_sequence": h.Sequence, "pinned_kids": Result{"jwt": ids, "policy": []string{h.Policy.Kid}}})
	case "POST /connector/v1/hub-link/unlink":
		if !uuid.MatchString(r.Header.Get("Idempotency-Key")) {
			reject(400, "idempotency_key_invalid", "")
			return
		}
		if len(input) != 0 && checkedjson.Decode(input, &struct{}{}) != nil {
			reject(422, "validation_error", "")
			return
		}
		// De enige mutatie verwijdert duurzaam het vertrouwen zelf. Ook gelijktijdige
		// herhaling met dezelfde JWT kan de nieuwe registratie nooit raken.
		if a.blockHub(h, "ontkoppeld", true) != nil {
			reject(409, "conflict", "koppelen_bezig")
			return
		}
		writeJSON(w, 200, Result{"state": "ontkoppeld"})
	default:
		reject(501, "capability_unavailable", "")
	}
}

// Eén actieve schrijver per installatie. Bewaar alleen eenmalige identificaties
// tot het einde van het tijdvenster, ook over ontkoppeling en herstart heen.
func (s *Service) rememberJWT(c hubClaims, now time.Time) (bool, error) {
	p := &s.platform
	p.write.Lock()
	defer p.write.Unlock()
	dir, err := privatefile.Open(s.secrets())
	if err != nil {
		return false, err
	}
	defer dir.Close()
	used := map[string]int64{}
	raw, err := dir.Read("replay.json")
	if !errors.Is(err, os.ErrNotExist) && (err != nil || checkedjson.Decode(raw, &used) != nil) {
		return false, denied
	}
	for key, end := range used {
		if end <= now.Unix() {
			delete(used, key)
		}
	}
	if _, exists := used[c.Jti]; exists {
		return false, nil
	}
	if len(used) >= 2048 {
		return false, denied
	}
	used[c.Jti] = c.Exp + 30
	return true, dir.Write("replay.json", artifact.JSON(used), true)
}
