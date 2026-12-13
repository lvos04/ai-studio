package studio

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/privatefile"
)

func TestLoopbackAlleenLab(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.WriteHeader(200) }))
	defer server.Close()
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	for _, base := range []string{"http://localhost:" + port, server.URL} {
		if localBase(base, false) {
			t.Error("loopback-adres geaccepteerd")
		}
		if res, err := localClient().Get(base); !errors.Is(err, denied) {
			if res != nil {
				res.Body.Close()
			}
			t.Error("verbinding niet door het bestemmingsfilter geweigerd")
		}
	}
	if hits.Load() != 0 {
		t.Fatal("dienst bereikt")
	}
	res, err := networkClient(true).Get(server.URL)
	if err != nil {
		t.Fatal("expliciete labverbinding geweigerd")
	}
	res.Body.Close()
	if hits.Load() != 1 {
		t.Fatal("labcontrole ontbreekt")
	}
}

func startOffline(t *testing.T, data string) *Service {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s := &Service{Data: data, Now: time.Now}
	s.StartIntegrations(ctx)
	return s
}

func testHubLink(now time.Time) link {
	key := func(id string) hubKey {
		pub, _, _ := ed25519.GenerateKey(rand.Reader)
		return testKey(id, raw64.EncodeToString(pub))
	}
	h := link{State: "gekoppeld", Schema: "1.3", Via: "token", ID: traceID(), First: now, Linked: now, Confirmed: now, Token: "svc_" + artifact.Random(), URL: "https://hub.invalid", Keys: []hubKey{key("j")}, Policy: key("p")}
	h.Fingerprint = fingerprint(h.Keys, h.Policy)
	return h
}

func activeHub(t *testing.T) (*Service, link) {
	s := startOffline(t, t.TempDir())
	h := testHubLink(s.Now())
	if err := s.saveLink(h, ""); err != nil {
		t.Fatal(err)
	}
	return s, h
}

func TestHubIntrekkingBijOpslagfout(t *testing.T) {
	s, h := activeHub(t)
	d, err := privatefile.Open(s.secrets())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	lock, err := d.Lock("hub-link.lock")
	if err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+h.Token {
			t.Error("verkeerde registratie")
		}
		count.Add(1)
		w.WriteHeader(401)
	}))
	defer mock.Close()
	s.platform.client = mock.Client()
	h.URL = mock.URL
	s.platform.hub = h
	// De eerste 401 op de lopende bevestiging vraagt een tweede controle.
	h.Confirmed = time.Time{}
	s.report(t.Context(), h)
	if count.Load() != 2 || !s.platform.retryBlock || s.platform.hub.verify("", s.Now(), &hubClaims{}) != "revoked" || s.platform.hub.Token != "" {
		t.Fatal("vertrouwen behouden bij vergrendeling")
	}
	restart := startOffline(t, s.Data)
	if restart.platform.hub.State != "ingetrokken" || !restart.platform.retryBlock {
		t.Fatal("blokkade bij herstart verloren")
	}
	lock.Close()
	restart.refresh(t.Context(), "check")
	if restart.platform.retryBlock || startOffline(t, s.Data).platform.hub.State != "ingetrokken" {
		t.Fatal("intrekking niet hersteld")
	}
}

func TestHubHerstartZonderBevestiging(t *testing.T) {
	s, h := activeHub(t)
	raw, err := os.ReadFile(filepath.Join(s.secrets(), "hub-link.json"))
	if err != nil || bytes.Contains(raw, []byte(h.Token)) {
		t.Fatal("diensttoken niet afgeschermd")
	}
	// Geen enkele schrijfactie mogelijk, ook het afzonderlijke blokkeerbestand niet.
	if os.Chmod(s.secrets(), 0500) != nil {
		t.Fatal("rechten")
	}
	if s.blockHub(h, "ingetrokken", false) == nil || s.platform.hub.State != "ingetrokken" {
		t.Fatal("lokale intrekking ontbreekt")
	}
	if os.Chmod(s.secrets(), 0700) != nil {
		t.Fatal("rechten")
	}
	after := startOffline(t, s.Data).platform.hub
	if after.ID != h.ID || after.verify("", time.Now(), &hubClaims{}) != "not_linked" {
		t.Fatal("oude bevestiging vertrouwd")
	}
}

type testRoundTrip func(*http.Request) (*http.Response, error)

func (f testRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHubOntkoppelingWachtEnAnnuleert(t *testing.T) {
	s, h := activeHub(t)
	h.Confirmed = time.Time{}
	s.platform.hub = h
	testCancel(t, s, h, "/api/v1/services/self")
}

func TestHubHeartbeatAnnulerenLab(t *testing.T) {
	l := startLab(t, false)
	s, h := activeHub(t)
	s.DB = l.s.DB
	testCancel(t, s, h, "/api/v1/monitoring/heartbeat")
}

func testCancel(t *testing.T, s *Service, h link, path string) {
	t.Helper()
	entered, cancelled, resume := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	s.platform.client = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) != 1 || r.URL.Path != path {
			t.Error("extra Hub-aanroep")
			return nil, denied
		}
		close(entered)
		<-r.Context().Done()
		close(cancelled)
		<-resume
		return nil, r.Context().Err()
	})}
	go s.refresh(t.Context(), "check")
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("geen Hub-controle")
	}
	done := make(chan error, 1)
	go func() { done <- s.blockHub(h, "ontkoppeld", true) }()
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		close(resume)
		t.Fatal("niet geannuleerd")
	}
	select {
	case <-done:
		t.Fatal("ontkoppeling wachtte niet")
	default:
	}
	close(resume)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ontkoppeling geblokkeerd")
	}
	s.report(t.Context(), h)
	if calls.Load() != 1 || s.platform.hub.State != "ontkoppeld" || s.platform.heartbeat.Status != "" {
		t.Fatal("verouderde rapportage")
	}
}

func TestHubHerkoppelenGeweigerd(t *testing.T) {
	s, h := activeHub(t)
	a := API{Service: s}
	for _, state := range []string{"gekoppeld", "ontkoppeld", "ingetrokken", "nooit_gekoppeld"} {
		s.platform.hub = link{First: h.First, State: state}
		in := IntegrationRequest{Action: "enroll", Address: h.URL, APIKey: "enr_" + artifact.Random(), Fingerprint: h.Fingerprint}
		if _, err := a.configure(httptest.NewRequest("POST", "/", nil), artifact.JSON(in)); err == nil || s.integrationStatus()["first_allowed"] != false {
			t.Fatal(state)
		}
	}
	if _, err := os.Stat(filepath.Join(s.secrets(), "service.key")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("inschrijving gestart")
	}
}

func TestKluisEnSleutelrotatie(t *testing.T) {
	s := startOffline(t, t.TempDir())
	manage := func(action string) string {
		a := API{Service: s}
		result, err := a.manageKey(artifact.JSON(KeyRequest{Action: action}))
		if err != nil {
			t.Fatal(err)
		}
		key, _ := result["api_key"].(string)
		return key
	}
	check := func(key string, want int) {
		r := httptest.NewRequest("GET", "/v1/integrations/status", nil)
		r.Header.Set("X-API-Key", key)
		w := httptest.NewRecorder()
		s.Handler(nil, "").ServeHTTP(w, r)
		if w.Code != want || (key != "" && strings.Contains(w.Body.String(), key)) {
			t.Fatal("ongeldige sleutelcontrole", w.Code)
		}
	}
	check("", 401)
	key := manage("copy")
	check(key, 200)
	check(artifact.Random(), 401)
	raw, err := os.ReadFile(filepath.Join(s.secrets(), "settings.json"))
	if err != nil || bytes.Contains(raw, []byte(key)) || bytes.Contains(artifact.JSON(s.integrationStatus()), []byte(key)) {
		t.Fatal("sleutel zichtbaar")
	}
	s = startOffline(t, s.Data)
	if key != manage("copy") {
		t.Fatal("sleutel veranderd")
	}
	manage("rotate")
	check(key, 401)
	next := manage("copy")
	check(next, 200)
	manage("revoke")
	s = startOffline(t, s.Data)
	check(next, 401)
	raw[len(raw)-1] ^= 1
	if os.WriteFile(filepath.Join(s.secrets(), "settings.json"), raw, 0600) != nil || !startOffline(t, s.Data).platform.unreadable {
		t.Fatal("gewijzigde kluis aanvaard")
	}
}

func TestOnveiligeIntegratiebestanden(t *testing.T) {
	for _, name := range []string{"service.key", "settings.json", "hub-link.json", "replay.json", "vault.key", "hub-link.lock"} {
		s := startOffline(t, t.TempDir())
		target := filepath.Join(s.Data, "doel")
		if os.WriteFile(target, []byte(artifact.Random()), 0600) != nil || os.Symlink(target, filepath.Join(s.secrets(), name)) != nil {
			t.Fatal("testkoppeling")
		}
		var err error
		switch name {
		case "service.key":
			_, err = s.identity()
		case "replay.json":
			_, err = s.rememberJWT(hubClaims{Jti: traceID()}, s.Now())
		case "vault.key":
			err = s.saveConfiguration(configuration{})
		case "hub-link.lock":
			err = s.saveLink(link{}, "")
		default:
			if !startOffline(t, s.Data).platform.unreadable {
				t.Fatal(name)
			}
			continue
		}
		if err == nil {
			t.Fatal(name)
		}
	}
}

func TestHubVingerafdrukVerplicht(t *testing.T) {
	s := startOffline(t, t.TempDir())
	a := API{Service: s}
	s.platform.client = &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("Hub bereikt met ongeldige invoer")
		return nil, denied
	})}
	grant := "enr_" + artifact.Random()
	const pin = "MEGG-8GFG-2E4Y-K2RQ"
	for _, in := range []IntegrationRequest{
		{Code: grant}, {APIKey: grant}, {APIKey: grant + "#"}, {Code: "XXXX-XXXX-XXXX"},
		{APIKey: grant, Fingerprint: strings.Repeat("X", 19)},
		{APIKey: grant, Fingerprint: "UUUU-UUUU-UUUU-UUUU"},
		{APIKey: grant, Fingerprint: pin + strings.Repeat(" ", 46)},
		{APIKey: grant + "#" + pin, Fingerprint: pin},
		{APIKey: grant, Code: grant, Fingerprint: pin},
	} {
		in.Address = "https://hub.invalid"
		err := a.enroll(httptest.NewRequest("POST", "/", nil), in)
		var fault *Fault
		if !errors.As(err, &fault) || fault.Code != 400 {
			t.Fatal("ongeldige inschrijving niet als invoerfout geweigerd")
		}
	}
	if _, err := os.Stat(filepath.Join(s.secrets(), "service.key")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("inschrijving gestart zonder geldige invoer")
	}
}

func TestHubInschrijvingLab(t *testing.T) {
	s := startLab(t, false).s
	b, login := ownerBrowser(t, s)
	h := testHubLink(s.Now())
	in := IntegrationRequest{Action: "enroll", Address: h.URL, APIKey: "enr_" + artifact.Random(), Fingerprint: strings.ToLower(h.Fingerprint)}
	dir, err := privatefile.Open(s.secrets())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	locked := make(chan *os.File, 1)
	var enrolls, confirms, reports atomic.Int32
	s.platform.client = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch r.URL.Path {
		case "/api/v1/services/enroll":
			n := enrolls.Add(1)
			switch n {
			case 1:
				// De poging staat op schijf, het antwoord kan niet meer worden opgeslagen.
				lock, err := dir.Lock("hub-link.lock")
				if err != nil {
					t.Error(err)
				}
				locked <- lock
			case 2:
				if _, err := s.DB.Exec(r.Context(), "DELETE FROM sessions"); err != nil {
					t.Error(err)
				}
			}
			writeJSON(w, 200, Result{"app_id": appID, "schema_version": h.Schema, "service_id": h.ID, "service_token": h.Token,
				"hub_issuer": "hub", "token_type": "Bearer", "keyset_fingerprint": h.Fingerprint, "jwks": Result{"keys": h.Keys},
				"policy_public_key": h.Policy, "rotation_sequence": 0, "jwks_url": "/api/v1/auth/jwks",
				"events_inbox_url": "/api/v1/events/inbox", "key_rotation_url": "/api/v1/auth/key-rotations", "enrollment_replayed": n > 1})
		case "/api/v1/services/self":
			stored := startOffline(t, s.Data).platform.hub
			if stored.Token != h.Token || stored.ID != h.ID || stored.Fingerprint != h.Fingerprint || stored.Pending != nil || stored.First.IsZero() {
				t.Error("bevestiging vóór duurzame opslag van de koppeling")
			}
			if confirms.Add(1) == 1 {
				w.WriteHeader(503)
			} else {
				writeJSON(w, 200, Result{"app_id": appID, "service_id": h.ID, "status": "active", "keyset_fingerprint": h.Fingerprint})
			}
		case "/api/v1/monitoring/heartbeat":
			reports.Add(1)
			writeJSON(w, 202, Result{"status": "accepted"})
		default:
			t.Error("onverwachte Hub-aanroep")
			return nil, denied
		}
		return w.Result(), nil
	})}
	b.request("integrations", in, 500)
	select {
	case lock := <-locked:
		lock.Close()
	default:
		t.Fatal("opslagfout niet op het bedoelde moment opgewekt")
	}
	b.request("integrations", in, 401)
	b.request("login", login, 200)
	b.session()
	wrong := in
	wrong.Fingerprint = "XXXX-XXXX-XXXX-XXXX"
	b.request("integrations", wrong, 409)
	if confirms.Load() != 0 || reports.Load() != 0 || !startOffline(t, s.Data).platform.hub.firstAllowed() {
		t.Fatal("inschrijving verbruikt na opslagfout, sessieverlies of verkeerde vingerafdruk")
	}
	b.request("integrations", in, 409)
	if confirms.Load() != 1 || reports.Load() != 0 || s.integrationStatus()["first_allowed"] != false {
		t.Fatal("onbevestigde registratie niet behouden")
	}
	b.request("integrations", IntegrationRequest{Action: "unlink"}, 403)
	restart := startOffline(t, s.Data)
	restart.platform.client, restart.DB = s.platform.client, s.DB
	restart.refresh(t.Context(), "check")
	if enrolls.Load() != 4 || confirms.Load() != 2 || reports.Load() != 1 || restart.platform.hub.Confirmed.IsZero() {
		t.Fatal("na herstart moet alleen de bevestiging worden herhaald")
	}
}
