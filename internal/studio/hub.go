package studio

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/privatefile"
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
var enrollmentToken = regexp.MustCompile(`^enr_[a-zA-Z0-9_-]{43}$`)
var hubInput = regexp.MustCompile(`^[a-zA-Z0-9 -]+$`)
var crockford = strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1")
var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// Normaliseer alleen de door de gebruiker overgenomen tekst (§4.5).
func hubDigits(value string, length, max int) string {
	if len(value) > max || !hubInput.MatchString(value) {
		return ""
	}
	digits := crockford.Replace(strings.ToUpper(value))
	if len(digits) != length || strings.Contains(digits, "U") {
		return ""
	}
	return digits
}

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
	return validBase(h.URL, true, true) && uuid.MatchString(h.ID) && serviceToken.MatchString(h.Token) && h.Sequence >= 0 && h.Fingerprint != "" && fingerprint(h.Keys, h.Policy) == h.Fingerprint
}
func (h link) firstAllowed() bool {
	return h.First.IsZero() && (h.State == "" || h.State == "nooit_gekoppeld") && h.Previous == nil
}

func (s *Service) persistLink(h link) error {
	d, err := privatefile.Open(s.secrets())
	if err != nil {
		return err
	}
	defer d.Close()
	lock, err := d.Lock("hub-link.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	body, err := s.seal("hub-link.json", h)
	if err != nil {
		return err
	}
	return d.Write("hub-link.json", body, true)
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
	if err := s.persistLink(h); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hub.Token != expected {
		return denied
	}
	p.hub = h
	p.heartbeat = observation{}
	return nil
}

// Bewaar de blokkade ook buiten het vergrendelde bestand. Bij een volle of
// alleen-lezen schijf vereist elke herstart alsnog een nieuwe Hub-bevestiging.
func (s *Service) flushBlock() error {
	p := &s.platform
	p.write.Lock()
	defer p.write.Unlock()
	p.mu.Lock()
	h, retry := p.hub, p.retryBlock
	p.mu.Unlock()
	if !retry {
		return nil
	}
	marker := filepath.Join(s.secrets(), "hub-block.json")
	markerErr := privatefile.Write(marker, artifact.JSON(h), true)
	if err := s.persistLink(h); err != nil {
		return err
	}
	if markerErr != nil {
		return markerErr
	}
	d, err := privatefile.Open(s.secrets())
	if err != nil {
		return err
	}
	defer d.Close()
	if err = unix.Unlinkat(int(d.Fd()), "hub-block.json", 0); err != nil {
		return err
	}
	if err = d.Sync(); err != nil {
		return err
	}
	p.mu.Lock()
	p.retryBlock = false
	p.mu.Unlock()
	return nil
}

func (s *Service) blockHub(old link, state string, wait bool) error {
	p := &s.platform
	p.mu.Lock()
	if old.Token == "" || p.hub.Token != old.Token || p.hub.ID != old.ID {
		p.mu.Unlock()
		return denied
	}
	h := link{State: state, Schema: "1.3", First: old.First, Previous: old.pins()}
	if state == "ingetrokken" {
		h.Failure = &linkError{Code: "ingetrokken_door_hub", At: s.Now()}
	}
	p.hub = h
	p.retryBlock = true
	p.heartbeat = observation{}
	run := p.reporting
	if run != nil {
		run.cancel()
	}
	p.mu.Unlock()
	if wait && run != nil {
		<-run.done
	}
	return s.flushBlock()
}

func (s *Service) identity() (string, error) {
	seed, err := privatefile.Random(filepath.Join(s.secrets(), "service.key"), ed25519.SeedSize)
	if err != nil {
		return "", denied
	}
	return raw64.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)), nil
}

func (a *API) enroll(r *http.Request, in IntegrationRequest) error {
	p := &a.platform
	p.mu.Lock()
	allowed := p.hub.firstAllowed()
	p.mu.Unlock()
	if !allowed {
		return conflict("Opnieuw koppelen kan alleen via de Hub of de TrueNAS-beheerder.")
	}
	if in.APIKey != "" {
		key, pin, combined := strings.Cut(in.APIKey, "#")
		if in.Code != "" || (combined && in.Fingerprint != "") {
			return invalid("Geef de Hub-sleutel en de vingerafdruk elk één keer op.")
		}
		in.Code = key
		if combined {
			in.Fingerprint = pin
		}
	}
	expected := hubDigits(in.Fingerprint, 16, 64)
	if expected == "" || len(in.Address) > 512 || !validBase(in.Address, true, p.allowLoopback) {
		return invalid("Controleer het HTTPS-adres, de koppelcode en de vingerafdruk.")
	}
	token := enrollmentToken.MatchString(in.Code)
	pairing := hubDigits(in.Code, 12, 32)
	if !token && pairing == "" {
		return invalid("Ongeldige koppelcode")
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
	if token {
		request["enrollment_token"] = in.Code
	} else {
		kind = "koppelcode"
		request["pairing_code"] = pairing
	}
	if !p.poll.TryLock() {
		return conflict("Wacht tot de controle van de koppelingen klaar is.")
	}
	defer p.poll.Unlock()
	p.mu.Lock()
	old := p.hub
	p.mu.Unlock()
	if !old.firstAllowed() {
		return denied
	}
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
	if !h.valid() || strings.ReplaceAll(h.Fingerprint, "-", "") != expected {
		failure = "hub_vingerafdruk_onjuist"
		return conflict("De sleutelcontrole is mislukt. Controleer de vingerafdruk via de Hub.")
	}
	if _, err = a.auth(r); err != nil {
		return err
	}
	// Pas na deze atomaire opslag mag refresh het diensttoken voor het eerst
	// gebruiken. Tot dat moment kan de Hub de inschrijving nog herhalen.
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

type hubRun struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func (p *integrations) registered(ctx context.Context, h link) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return ctx.Err() == nil && h.Token != "" && p.hub.Token == h.Token && p.hub.ID == h.ID && p.hub.State == "gekoppeld"
}

func (s *Service) report(ctx context.Context, h link) {
	p := &s.platform
	p.mu.Lock()
	if ctx.Err() != nil || p.reporting != nil || p.hub.Token != h.Token || p.hub.ID != h.ID || h.Token == "" {
		p.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	run := &hubRun{cancel, make(chan struct{})}
	p.reporting = run
	p.mu.Unlock()
	defer func() {
		cancel()
		p.mu.Lock()
		p.reporting = nil
		close(run.done)
		p.mu.Unlock()
	}()
	status := "onbereikbaar"
	defer func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.hub.Token == h.Token {
			p.heartbeat = observation{status, s.Now()}
		}
	}()
	if h.Confirmed.IsZero() {
		if !p.registered(ctx, h) {
			return
		}
		code, ok := s.confirm(ctx, h)
		if !ok {
			if code == 401 {
				s.checkRevocation(ctx, h)
			}
			return
		}
		h.Confirmed = s.Now()
		if s.saveLink(h, h.Token) != nil {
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
	if !p.registered(ctx, h) {
		return
	}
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
	if !s.platform.registered(ctx, h) {
		return
	}
	if code, _ := s.confirm(ctx, h); code == 401 {
		// De lopende rapportage mag niet op zichzelf wachten.
		if err := s.blockHub(h, "ingetrokken", false); err != nil {
			slog.Warn("Hub lokaal geblokkeerd, opslag wordt opnieuw geprobeerd")
		}
	}
}
