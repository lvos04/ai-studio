package studio

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

type hubKey struct {
	Kty, Crv, X, Kid, Use, Alg string
	D                          *string `json:"d,omitempty"`
}
type link struct {
	Schema, State, URL, ID, Token, Fingerprint, Via string
	Keys                                            []hubKey
	Policy                                          hubKey
	Sequence                                        int
	First, Linked, Confirmed                        time.Time
	Previous                                        *pinSet
	Pending                                         *attempt
	Failure                                         *linkError
}
type enrollment struct {
	App         string `json:"app_id"`
	Schema      string `json:"schema_version"`
	ID          string `json:"service_id"`
	Token       string `json:"service_token"`
	Type        string `json:"token_type"`
	Issuer      string `json:"hub_issuer"`
	JWKS        struct{ Keys []hubKey }
	Policy      hubKey `json:"policy_public_key"`
	Fingerprint string `json:"keyset_fingerprint"`
	Sequence    *int   `json:"rotation_sequence"`
	Replayed    *bool  `json:"enrollment_replayed"`
	JWKSURL     string `json:"jwks_url"`
	EventsURL   string `json:"events_inbox_url"`
	RotationURL string `json:"key_rotation_url"`
}

var raw64 = base64.RawURLEncoding.Strict()
var serviceToken = regexp.MustCompile(`^svc_[A-Za-z0-9_-]{43}$`)
var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func (k hubKey) thumbprint() string {
	key, err := raw64.DecodeString(k.X)
	if err != nil || len(key) != ed25519.PublicKeySize || len(k.X) != 43 || k.Kty != "OKP" || k.Crv != "Ed25519" || k.Use != "sig" || k.Alg != "EdDSA" || k.Kid == "" || k.D != nil {
		return ""
	}
	hash := sha256.Sum256(artifact.JSON(Result{"crv": k.Crv, "kty": k.Kty, "x": k.X}))
	return raw64.EncodeToString(hash[:])
}
func fingerprint(keys []hubKey, policy hubKey) string {
	var prints []string
	seen := map[string]bool{}
	for _, k := range keys {
		v := k.thumbprint()
		if v == "" || seen[k.Kid] {
			return ""
		}
		seen[k.Kid] = true
		prints = append(prints, v)
	}
	if len(prints) == 0 || policy.thumbprint() == "" {
		return ""
	}
	sort.Strings(prints)
	sum := sha256.Sum256([]byte("jl-hub-keyset-v1\njwt:" + strings.Join(prints, ",") + "\npolicy:" + policy.thumbprint()))
	value := base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").EncodeToString(sum[:10])
	return value[:4] + "-" + value[4:8] + "-" + value[8:12] + "-" + value[12:]
}
func (h link) valid() bool {
	if h.State == "" {
		return h.Token == "" && h.ID == ""
	}
	if !majorOne.MatchString(h.Schema) {
		return false
	}
	if h.State != "gekoppeld" {
		return (h.State == "nooit_gekoppeld" || h.State == "ontkoppeld" || h.State == "ingetrokken") && h.Token == ""
	}
	return localBase(h.URL, true) && uuid.MatchString(h.ID) && serviceToken.MatchString(h.Token) && h.Sequence >= 0 && h.Fingerprint != "" && fingerprint(h.Keys, h.Policy) == h.Fingerprint
}
func privatePath(path string, dir bool) bool {
	info, err := os.Lstat(path)
	if err != nil || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || (os.Geteuid() == 568 && info.Sys().(*syscall.Stat_t).Gid != 568) {
		return false
	}
	if dir {
		return info.IsDir() && info.Mode().Perm() == 0700
	}
	return info.Mode().IsRegular() && info.Mode().Perm() == 0600
}
func (s *Service) saveLink(h link, expected string) error {
	p := &s.platform
	p.write.Lock()
	defer p.write.Unlock()
	p.mu.Lock()
	current := p.hub
	p.mu.Unlock()
	if current.Token != expected {
		return denied
	}
	if !current.First.IsZero() {
		h.First = current.First
	}
	if h.State == "gekoppeld" && h.First.IsZero() {
		h.First = h.Linked
	}
	if current.Token != "" && current.Token != h.Token {
		h.Previous = current.pins()
	} else if h.Previous == nil {
		h.Previous = current.Previous
	}
	dir := s.secrets()
	lock, err := os.OpenFile(filepath.Join(dir, "hub-link.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	if err = atomicFile(filepath.Join(dir, "hub-link.json"), artifact.JSON(h)); err != nil {
		return err
	}
	s.platform.mu.Lock()
	s.platform.hub = h
	s.platform.heartbeat = observation{}
	s.platform.mu.Unlock()
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func (s *Service) unlink(state string) error {
	s.platform.mu.Lock()
	token := s.platform.hub.Token
	s.platform.mu.Unlock()
	return s.saveLink(link{State: state, Schema: "1.3"}, token)
}
func (s *Service) identity() (string, error) {
	path := filepath.Join(s.secrets(), "service.key")
	seed, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		seed = make([]byte, ed25519.SeedSize)
		rand.Read(seed)
		err = atomicFile(path, seed)
	}
	if err != nil || !privatePath(path, false) || len(seed) != ed25519.SeedSize {
		return "", denied
	}
	return raw64.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)), nil
}

func (a *API) enroll(r *http.Request, in IntegrationRequest) error {
	if !localBase(in.Address, true) || len(in.Fingerprint) != 19 || len(in.Code) > 47 {
		return invalid("Controleer het HTTPS-adres, de koppelcode en de vingerafdruk.")
	}
	x, err := a.identity()
	if err != nil {
		return err
	}
	var portal any
	if localBase(a.Origin, true) {
		portal = a.Origin
	}
	kind := "token"
	request := Result{"app_id": appID, "version": contract.Version, "base_url": portal, "public_key_jwk": Result{"kty": "OKP", "crv": "Ed25519", "x": x}}
	switch {
	case regexp.MustCompile(`^enr_[a-zA-Z0-9_-]{43}$`).MatchString(in.Code):
		request["enrollment_token"] = in.Code
	case regexp.MustCompile(`^[a-zA-Z0-9 -]{12,32}$`).MatchString(in.Code):
		kind = "koppelcode"
		normalized := strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(in.Code))
		if !regexp.MustCompile(`^[0123456789ABCDEFGHJKMNPQRSTVWXYZ]{12}$`).MatchString(normalized) {
			return invalid("Ongeldige koppelcode")
		}
		request["pairing_code"] = normalized
	default:
		return invalid("Ongeldige koppelcode")
	}
	p := &a.platform
	if !p.poll.TryLock() {
		return conflict("Wacht tot de controle van de koppelingen klaar is.")
	}
	defer p.poll.Unlock()
	p.mu.Lock()
	old := p.hub
	p.mu.Unlock()
	if old.State == "" {
		old.State = "nooit_gekoppeld"
		old.Schema = "1.3"
	}
	pending := old
	pending.Pending = &attempt{Kind: kind, Digest: artifact.Hash([]byte(in.Code)), URL: in.Address, Started: a.Now(), Attempts: 1}
	if err := a.saveLink(pending, old.Token); err != nil {
		return err
	}
	failure := "hub_onbereikbaar"
	defer func() {
		if failure != "" {
			old.Failure = &linkError{Code: failure, At: a.Now()}
			_ = a.saveLink(old, old.Token)
		}
	}()
	var res enrollment
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	code, err := a.platform.call(ctx, "POST", in.Address+"/api/v1/services/enroll", "", request, &res)
	if err != nil || code != 200 {
		switch code {
		case 401:
			failure = "hub_weigerde"
		case 404:
			failure = "enroll_endpoint_ontbreekt"
		case 413, 422:
			failure = "hub_incompatibel"
		case 429:
			failure = "rate_limited"
		case 200:
			failure = "hub_antwoord_ongeldig"
		}
		return conflict("Hub niet bereikbaar of koppeling geweigerd. Controleer het adres en de code.")
	}
	failure = "hub_antwoord_ongeldig"
	if res.Schema == "1.2" && res.Sequence == nil {
		res.Sequence = new(int)
	}
	if res.Sequence == nil || res.Replayed == nil || res.App != appID || res.Type != "Bearer" || res.Issuer != "hub" ||
		res.JWKSURL != "/api/v1/auth/jwks" || res.EventsURL != "/api/v1/events/inbox" || res.RotationURL != "/api/v1/auth/key-rotations" {
		return denied
	}
	h := link{Via: kind, Schema: res.Schema, State: "gekoppeld", URL: in.Address, ID: res.ID, Token: res.Token, Keys: res.JWKS.Keys, Policy: res.Policy, Fingerprint: res.Fingerprint, Sequence: *res.Sequence, Linked: a.Now()}
	if !h.valid() || h.Fingerprint != strings.ToUpper(in.Fingerprint) {
		failure = "hub_vingerafdruk_onjuist"
		return conflict("De sleutelcontrole is mislukt. Controleer de vingerafdruk via de Hub.")
	}
	if _, err = a.auth(r); err != nil {
		return err
	}
	failure = ""
	return a.saveLink(h, old.Token)
}

func (s *Service) confirm(ctx context.Context, h link) (int, bool) {
	var me struct {
		App         string `json:"app_id"`
		ID          string `json:"service_id"`
		Fingerprint string `json:"keyset_fingerprint"`
		Status      string
	}
	code, err := s.platform.call(ctx, "GET", h.URL+"/api/v1/services/self", h.Token, nil, &me)
	return code, err == nil && code == 200 && me.Status == "active" && me.ID == h.ID && me.App == appID && me.Fingerprint == h.Fingerprint
}

func (s *Service) report(ctx context.Context, h link) {
	p := &s.platform
	status := "onbereikbaar"
	defer func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.hub.Token == h.Token {
			p.heartbeat = observation{status, s.Now()}
		}
	}()
	if h.Confirmed.IsZero() {
		code, ok := s.confirm(ctx, h)
		if !ok {
			if code == 401 {
				s.checkRevocation(ctx, h)
			}
			return
		}
		h.Confirmed = s.Now()
		if !s.updateLink(h, h) {
			return
		}
	}
	now := s.Now()
	health := "healthy"
	if s.coreStatus(ctx) != "" {
		health = "down"
	}
	body := Result{"observed_at": now, "verwacht_interval_s": 60}
	if state, _, err := s.read(ctx); err == nil {
		var pending, busy int
		var done, last time.Time
		for _, j := range state.Jobs {
			switch {
			case j.Terminal():
				if j.Updated.After(done) {
					done = j.Updated
				}
			case j.State == "LEASED" || j.State == "RUNNING":
				busy++
			default:
				pending++
			}
		}
		for _, n := range state.Nodes {
			if n.State != "REVOKED" && n.LastSeen.After(last) {
				last = n.LastSeen
			}
		}
		worker := Result{"wachtrij": pending, "bezig": busy}
		if !last.IsZero() {
			worker["laatste_hartslag"] = last
		}
		if !done.IsZero() {
			worker["laatste_job_klaar"] = done
		}
		body["worker"] = worker
		if health == "healthy" && (state.Stopped || pending > 0 && now.Sub(last) > offlineTTL) {
			health = "degraded"
		}
	} else {
		health = "down"
	}
	body["status"] = health
	var answer struct{ Status string }
	code, err := p.call(ctx, "POST", h.URL+"/api/v1/monitoring/heartbeat", h.Token, body, &answer)
	if code == 401 {
		s.checkRevocation(ctx, h)
		return
	}
	if err == nil && (code == 202 && answer.Status == "accepted" || code == 200 && answer.Status == "duplicate") {
		status = "bevestigd"
	}
}
func (s *Service) checkRevocation(ctx context.Context, h link) {
	if code, _ := s.confirm(ctx, h); code == 401 {
		s.updateLink(h, link{Schema: "1.3", State: "ingetrokken", Failure: &linkError{Code: "ingetrokken_door_hub", At: s.Now()}})
	}
}
func (s *Service) updateLink(old, next link) bool {
	return old.Token != "" && s.saveLink(next, old.Token) == nil
}
