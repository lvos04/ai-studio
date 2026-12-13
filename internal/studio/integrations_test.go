package studio

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
)

func testKey(kid, x string) hubKey {
	return hubKey{Kty: "OKP", Crv: "Ed25519", Use: "sig", Alg: "EdDSA", Kid: kid, X: x}
}
func TestHubVingerafdruk(t *testing.T) {
	// Publieke contractvector uit paragraaf 4.5.
	j := testKey("j", "11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo")
	k := testKey("p", "A6EHv_POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg")
	if fingerprint([]hubKey{j}, k) != "MEGG-8GFG-2E4Y-K2RQ" || fingerprint([]hubKey{j, j}, k) != "" {
		t.Fatal("afwijkende sleutelcontrole")
	}
}

func TestProxyEnLokaleBestemming(t *testing.T) {
	for _, bad := range []string{"https://gebruiker@dienst.invalid", "https://dienst.invalid?x", "https://dienst.invalid/#", "file://dienst.invalid", "http://dienst.invalid:0", "https://dienst.invalid:99999"} {
		if localBase(bad, false) {
			t.Error("ongeldige basis aanvaard")
		}
	}
	a := API{Service: &Service{}, Origin: "https://studio.invalid"}
	req := httptest.NewRequest("GET", a.Origin, nil)
	req.Header.Set("X-Forwarded-Host", "vreemd.invalid")
	if !a.forwarded(req) || req.Header.Get("X-Forwarded-Host") != "" {
		t.Fatal("onvertrouwde kop gebruikt")
	}
	host, _, _ := net.SplitHostPort(req.RemoteAddr)
	a.platform.cfg.Proxy = host
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "vreemd.invalid")
	req.Header.Set("X-Forwarded-For", netip.IPv6Loopback().String())
	if a.forwarded(req) {
		t.Fatal("andere host aanvaard")
	}
	req.Header.Set("X-Forwarded-Host", req.Host)
	req.Header.Add("X-Forwarded-For", host)
	if a.forwarded(req) {
		t.Fatal("dubbele afzender aanvaard")
	}
	req.Header.Set("X-Forwarded-For", netip.IPv6Loopback().String())
	if !a.forwarded(req) || req.RemoteAddr != net.JoinHostPort(netip.IPv6Loopback().String(), "0") {
		t.Fatal("proxyadres niet verwerkt")
	}
	var redirects atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirects.Add(1)
		if r.URL.Path != "/v1/models" {
			t.Error("doorverwijzing gevolgd")
		}
		http.Redirect(w, r, "/verboden", http.StatusFound)
	}))
	defer server.Close()
	p := integrations{client: networkClient(true)}
	if _, err := p.detect(t.Context(), server.URL, ""); err == nil || redirects.Load() != 1 {
		t.Fatal("omleiding geaccepteerd")
	}
}

func TestHubMachtiging(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now().UTC()
	h := link{Schema: "1.3", State: "gekoppeld", ID: traceID(), Confirmed: now, Token: artifact.Random(), Keys: []hubKey{testKey("j", raw64.EncodeToString(public))}}
	claims := hubClaims{Iss: "hub", Sub: "hub", Aud: appID, Jti: traceID(), Use: "hub_service", Service: h.ID, Roles: []string{"service"}, Iat: now.Unix(), Nbf: now.Unix(), Exp: now.Add(time.Minute).Unix()}
	jwt := func(c hubClaims) string {
		msg := raw64.EncodeToString(artifact.JSON(Result{"alg": "EdDSA", "kid": "j", "typ": "JWT"})) + "." + raw64.EncodeToString(artifact.JSON(c))
		return "Bearer " + msg + "." + raw64.EncodeToString(ed25519.Sign(key, []byte(msg)))
	}
	if h.verify(jwt(claims), now, &hubClaims{}) != "" || h.verify(jwt(claims), now.Add(time.Minute), &hubClaims{}) != "token_expired" {
		t.Fatal("tijdvenster onjuist")
	}
	for _, change := range []func(*hubClaims){
		func(c *hubClaims) { c.Aud = "andere-app" }, func(c *hubClaims) { c.Use = "user" }, func(c *hubClaims) { c.Service = traceID() }, func(c *hubClaims) { c.Exp += 120 }, func(c *hubClaims) { c.Jti = "" }, func(c *hubClaims) { c.Roles = []string{"admin"} },
	} {
		c := claims
		change(&c)
		if h.verify(jwt(c), now, &hubClaims{}) == "" {
			t.Error("onjuiste bevoegdheid aanvaard")
		}
	}
	s := &Service{Data: t.TempDir(), Now: func() time.Time { return now }}
	if err := os.Mkdir(s.secrets(), 0700); err != nil {
		t.Fatal(err)
	}
	s.platform.hub = h
	handler := s.Handler(nil, "")
	request := func(method, path string) int {
		r := httptest.NewRequest(method, "/connector/v1/"+path, nil)
		r.Header.Set("Authorization", jwt(claims))
		r.Header.Set("Idempotency-Key", traceID())
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), h.Token) {
			t.Fatal("gevoelige uitvoer")
		}
		return w.Code
	}
	if request("GET", "discover") != 200 || request("POST", "apply") != 501 || request("POST", "hub-link/unlink") != 401 {
		t.Fatal("herhaalde machtiging geaccepteerd")
	}
	claims.Jti = traceID()
	if request("POST", "hub-link/unlink") != 200 || request("POST", "hub-link/unlink") != 401 {
		t.Fatal("ontkoppeling of herhaling onjuist")
	}
}

func ownerBrowser(t *testing.T, s *Service) (*browser, Login) {
	t.Helper()
	if err := s.Bootstrap(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.secrets(), 0700); err != nil {
		t.Fatal(err)
	}
	code, _ := ReadFile(filepath.Join(s.Data, "startcode"))
	web := httptest.NewTLSServer(s.Handler(nil, ""))
	t.Cleanup(web.Close)
	jar, _ := cookiejar.New(nil)
	b := browser{t: t, base: web.URL, client: &http.Client{Transport: web.Client().Transport, Jar: jar}}
	login := Login{Login: "beheer", Password: artifact.Random(), Code: code}
	b.request("bootstrap", login, 200)
	b.session()
	login.Code = ""
	return &b, login
}

func TestPlatformLab(t *testing.T) {
	l := startLab(t, false)
	s := l.s
	b, _ := ownerBrowser(t, s)
	project := b.request("projects/import", ImportRequest{Name: "Spelproef", Target: "web", Confirm: true}, 202)["id"].(string)
	q := LocalQuestion{Project: project, Commit: l.read().Projects[project].SHA, Text: "Welke kleur past bij de kop?"}
	public, _, _ := ed25519.GenerateKey(rand.Reader)
	policy, _, _ := ed25519.GenerateKey(rand.Reader)
	keys := []hubKey{testKey("dienst", raw64.EncodeToString(public))}
	k := testKey("beleid", raw64.EncodeToString(policy))
	pin := fingerprint(keys, k)
	sid, token, grant := traceID(), "svc_"+artifact.Random(), "enr_"+artifact.Random()
	engineKey := artifact.Random()
	var revoked, refuse, offline atomic.Bool
	var sent, released atomic.Int32
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			w.WriteHeader(503)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), project) || strings.Contains(string(raw), "Spelproef") {
			t.Error("projectcontext gedeeld")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/v1/services/enroll" {
			if r.Header.Get("Authorization") != "Bearer "+token {
				t.Error("onjuiste dienstidentiteit")
			}
			if revoked.Load() {
				w.WriteHeader(401)
				return
			}
		} else if r.URL.Path == "/v1/models" || r.URL.Path == "/v1/chat/completions" {
			if r.Header.Get("Authorization") != "Bearer "+engineKey {
				t.Error("onjuiste tekstsleutel")
				w.WriteHeader(401)
				return
			}
		} else if r.Header.Get("Authorization") != "" {
			t.Error("dienstidentiteit doorgegeven")
		}
		switch r.URL.Path {
		case "/api/v1/services/enroll":
			var in Result
			if json.Unmarshal(raw, &in) != nil || in["app_id"] != appID || in["enrollment_token"] != grant || in["public_key_jwk"] == nil {
				t.Error("inschrijving ongeldig")
			}
			writeJSON(w, 200, Result{"app_id": appID, "schema_version": "1.3", "service_id": sid, "service_token": token, "hub_issuer": "hub", "token_type": "Bearer", "keyset_fingerprint": pin, "jwks": Result{"keys": keys}, "policy_public_key": k, "rotation_sequence": 0, "jwks_url": "/api/v1/auth/jwks", "events_inbox_url": "/api/v1/events/inbox", "key_rotation_url": "/api/v1/auth/key-rotations", "enrollment_replayed": false})
		case "/api/v1/services/self":
			writeJSON(w, 200, Result{"app_id": appID, "service_id": sid, "status": "active", "keyset_fingerprint": pin})
		case "/api/v1/monitoring/heartbeat":
			if strings.Contains(string(raw), q.Text) {
				t.Error("vraag gedeeld")
			}
			writeJSON(w, 202, Result{"status": "accepted"})
		case "/readyz":
			writeJSON(w, 200, Result{"status": "ready"})
		case "/v1/models":
			writeJSON(w, 200, Result{"data": []Result{{"id": artifact.ID()}}})
		case "/v1/leases":
			if refuse.Load() {
				w.WriteHeader(409)
				return
			}
			writeJSON(w, 201, computeLease{ID: sid, Until: time.Now().Add(30 * time.Second)})
		case "/v1/leases/" + sid:
			if r.Method != "DELETE" {
				t.Error("geen vrijgave")
			}
			released.Add(1)
			w.WriteHeader(204)
		case "/v1/chat/completions":
			sent.Add(1)
			if !strings.Contains(string(raw), q.Text) {
				t.Error("vraag ontbreekt")
			}
			writeJSON(w, 200, Result{"choices": []Result{{"finish_reason": "stop", "message": Result{"role": "assistant", "content": "Blauw"}}}})
		default:
			t.Error("onbekende route")
			w.WriteHeader(404)
		}
	}))
	defer mock.Close()
	s.platform.client = mock.Client()
	s.platform.allowLoopback = true
	enroll := IntegrationRequest{Action: "enroll", Address: mock.URL, Code: grant, Fingerprint: "XXXX-XXXX-XXXX-XXXX"}
	b.request("integrations", enroll, 409)
	enroll = IntegrationRequest{Action: "enroll", Address: mock.URL, APIKey: grant + "#" + pin}
	out := b.request("integrations", enroll, 200)
	if out["heartbeat"].(Result)["status"] != "bevestigd" || strings.Contains(string(artifact.JSON(out)), token) || strings.Contains(string(artifact.JSON(out)), grant) {
		t.Fatal("onveilige of onbevestigde koppeling")
	}
	for _, action := range []string{"engine", "manager"} {
		request := IntegrationRequest{Action: action, Address: mock.URL}
		if action == "engine" {
			request.APIKey = engineKey
		}
		result := b.request("integrations", request, 200)
		if strings.Contains(string(artifact.JSON(result)), engineKey) {
			t.Fatal("tekstsleutel in status")
		}
	}
	wrong := q
	wrong.Commit = artifact.ID()
	b.request("local-ai", wrong, 403)
	b.request("local-ai", Result{"project": project, "commit": q.Commit, "text": q.Text, "extra": true}, 400)
	refuse.Store(true)
	b.request("local-ai", q, 409)
	refuse.Store(false)
	if b.request("local-ai", q, 200)["reply"] != "Blauw" || sent.Load() != 1 || released.Load() != 1 {
		t.Fatal("verkeerde vraag of vrijgave")
	}
	offline.Store(true)
	b.request("local-ai", q, 409)
	b.request("integrations", IntegrationRequest{Action: "check"}, 200)
	b.request("projects/import", ImportRequest{Name: "Zelfstandig", Target: "web", Confirm: true}, 202)
	publicClient := &http.Client{Transport: b.client.Transport}
	for _, path := range []string{"/readyz", "/healthz", "/lifecycle/v1/status"} {
		res, err := publicClient.Get(b.base + path)
		if err != nil {
			t.Fatal("controle mislukt")
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Error("optionele uitval blokkeert Studio")
		}
	}
	offline.Store(false)
	revoked.Store(true)
	out = b.request("integrations", IntegrationRequest{Action: "check"}, 200)
	if out["link"] != "ingetrokken" {
		t.Fatal("intrekking niet verwerkt")
	}
	revoked.Store(false)
	b.request("integrations", enroll, 409)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	restart := &Service{Lab: true, Data: s.Data, Now: s.Now, DB: s.DB}
	restart.StartIntegrations(ctx)
	if restart.platform.hub.State != "ingetrokken" || restart.platform.hub.Token != "" || restart.platform.hub.First.IsZero() || restart.platform.engineKey != engineKey || restart.platform.cfg.Engine != mock.URL {
		t.Fatal("koppeling na herstart ontbreekt")
	}
}

func TestReserveringVerval(t *testing.T) {
	var released atomic.Int32
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			released.Add(1)
			w.WriteHeader(204)
			return
		}
		writeJSON(w, 201, computeLease{ID: traceID(), Until: time.Now().Add(-time.Second)})
	}))
	defer mock.Close()
	p := integrations{client: mock.Client()}
	if _, _, err := p.reserve(t.Context(), mock.URL); err == nil || released.Load() != 1 {
		t.Fatal("verlopen reservering niet geweigerd of vrijgegeven")
	}
}

func TestStopTeksthulp(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	l := startLab(t, false)
	l.s.platform.active = cancel
	l.do(func(m *change) (Result, error) { return m.Emergency(true) })
	if ctx.Err() == nil {
		t.Fatal("tekstverzoek loopt door na noodstop")
	}
}

func TestHubOpslag(t *testing.T) {
	now := time.Now().UTC()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dir := t.TempDir()
	start := func() *Service {
		s := &Service{Data: dir, Now: func() time.Time { return now }}
		s.StartIntegrations(ctx)
		return s
	}
	s := start()
	key := func(kid string) hubKey {
		pub, _, _ := ed25519.GenerateKey(rand.Reader)
		return testKey(kid, raw64.EncodeToString(pub))
	}
	h := link{Schema: "1.3", State: "gekoppeld", ID: traceID(), Token: "svc_" + artifact.Random(), URL: "https://hub.invalid", Via: "koppelcode", Linked: now, Confirmed: now, Keys: []hubKey{key("j")}, Policy: key("p")}
	h.Fingerprint = fingerprint(h.Keys, h.Policy)
	h.Pending = &attempt{Kind: "koppelcode", URL: h.URL, Started: now, Digest: artifact.Hash([]byte(artifact.Random())), Attempts: 1}
	if s.saveLink(h, "") != nil {
		t.Fatal("opslaan mislukt")
	}
	s = start()
	latest := s.platform.hub
	if latest.Failure == nil || latest.Failure.Code != "koppelen_onderbroken" || latest.Pending != nil || latest.Token != h.Token || !latest.First.Equal(now) {
		t.Fatal("oude registratie niet behouden na afgebroken poging")
	}
	if s.blockHub(latest, "ontkoppeld", true) != nil {
		t.Fatal("ontkoppeling mislukt")
	}
	latest = start().platform.hub
	if latest.State != "ontkoppeld" || latest.Previous == nil || latest.Previous.Fingerprint != h.Fingerprint || !latest.First.Equal(now) || latest.Token != "" || len(latest.Keys) > 0 {
		t.Fatal("audit of intrekking niet behouden")
	}
	path := filepath.Join(s.secrets(), "hub-link.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	s = start()
	if !s.platform.unreadable || s.platform.hub.Token != "" {
		t.Fatal("onvolledige status geaccepteerd")
	}
}

func TestTekstfilterLab(t *testing.T) {
	l := startLab(t, false)
	s := l.s
	if s.Bootstrap(l.ctx) != nil || os.Mkdir(s.secrets(), 0700) != nil {
		t.Fatal("testopslag")
	}
	code, _ := ReadFile(filepath.Join(s.Data, "startcode"))
	web := httptest.NewTLSServer(s.Handler(nil, ""))
	defer web.Close()
	jar, _ := cookiejar.New(nil)
	b := browser{t: t, base: web.URL, client: &http.Client{Transport: web.Client().Transport, Jar: jar}}
	b.request("bootstrap", Login{Login: "beheer", Password: artifact.Random(), Code: code}, 200)
	b.request("integrations/key", KeyRequest{Action: "copy"}, 403)
	b.session()
	b.request("integrations/key", KeyRequest{Action: "copy"}, 200)
	project := b.request("projects/import", ImportRequest{Name: "Kleurproef", Target: "web", Confirm: true}, 202)["id"].(string)
	q := LocalQuestion{Project: project, Commit: l.read().Projects[project].SHA, Text: "Welke kleur?"}
	var answer atomic.Value
	var calls atomic.Int32
	engineKey := artifact.Random()
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+engineKey {
			w.WriteHeader(401)
			return
		}
		calls.Add(1)
		if r.URL.Path == "/v1/models" {
			writeJSON(w, 200, Result{"data": []Result{{"id": "auto"}}})
			return
		}
		writeJSON(w, 200, Result{"choices": []Result{{"finish_reason": "stop", "message": Result{"role": "assistant", "content": answer.Load()}}}})
	}))
	defer mock.Close()
	s.platform.client = mock.Client()
	s.platform.allowLoopback = true
	in := IntegrationRequest{Action: "engine", Address: mock.URL, APIKey: engineKey}
	b.request("integrations", in, 200)
	in.APIKey = artifact.Random()
	b.request("integrations", in, 409)
	for _, prefix := range []string{"svc_", "enr_"} {
		bad := q
		bad.Text = prefix + artifact.Random()
		count := calls.Load()
		b.request("local-ai", bad, 400)
		if calls.Load() != count {
			t.Fatal("gevoelige vraag doorgestuurd")
		}
		answer.Store(bad.Text)
		b.request("local-ai", q, 409)
		if calls.Load() != count+2 {
			t.Fatal("antwoordfilter niet bereikt")
		}
	}
}
