package studio

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"studio.local/lds/internal/artifact"
)

type browser struct {
	t      *testing.T
	client *http.Client
	base   string
	csrf   string
}

func (b *browser) request(path string, data any, status int) Result {
	b.t.Helper()
	method := "GET"
	var body io.Reader
	if data != nil {
		method = "POST"
		body = bytes.NewReader(artifact.JSON(data))
	}
	req, e := http.NewRequest(method, b.base+"/v1/"+path, body)
	if e != nil {
		b.t.Fatal(e)
	}
	req.Header.Set("Content-Type", "application/json")
	if method == "POST" {
		req.Header.Set("Origin", b.base)
	}
	req.Header.Set("X-LDS-CSRF", b.csrf)
	req.Header.Set("Idempotency-Key", artifact.ID())
	res, e := b.client.Do(req)
	if e != nil {
		b.t.Fatal("geen TLS-antwoord")
	}
	defer res.Body.Close()
	if res.StatusCode != status {
		b.t.Fatalf("%s %s kreeg %d, verwacht %d", method, path, res.StatusCode, status)
	}
	if !strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
		b.t.Fatal("gevoelige respons is cachebaar")
	}
	var out Result
	if status == 200 && path == "login" {
		c := res.Cookies()
		if len(c) != 1 || !c[0].HttpOnly || !c[0].Secure || c[0].SameSite != http.SameSiteStrictMode {
			b.t.Fatal("onvoldoende cookiebeveiliging")
		}
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return out
}
func (b *browser) session() {
	b.t.Helper()
	b.csrf = b.request("session", nil, 200)["user"].(Result)["csrf"].(string)
}
func TestWebrechten(t *testing.T) {
	l := startLab(t, false)
	if e := l.s.Bootstrap(l.ctx); e != nil {
		t.Fatal(e)
	}
	code, e := ReadFile(filepath.Join(l.s.Data, "startcode"))
	if e != nil {
		t.Fatal(e)
	}
	web := httptest.NewTLSServer(l.s.Handler(nil, ""))
	defer web.Close()
	newBrowser := func() *browser {
		jar, _ := cookiejar.New(nil)
		return &browser{t: t, client: &http.Client{Transport: web.Client().Transport, Jar: jar}, base: web.URL}
	}
	owner := newBrowser()
	reader := newBrowser()
	login := Login{Login: "beheer", Password: artifact.Random(), Code: code}
	owner.request("state", nil, 401)
	owner.request("bootstrap", login, 200)
	owner.request("bootstrap", login, 403)
	login.Code = ""
	if _, e := os.Stat(filepath.Join(l.s.Data, "startcode")); !os.IsNotExist(e) {
		t.Fatal("startcode niet verwijderd")
	}
	owner.request("emergency", Result{}, 403)
	owner.session()
	owner.request("projects/import", Result{"unexpected": true}, 400)
	own := owner.request("projects/import", ImportRequest{Name: "Mijn bron", Target: "web", Confirm: true}, 202)["id"].(string)
	other := owner.request("projects/import", ImportRequest{Name: "Andere bron", Target: "web", Confirm: true}, 202)["id"].(string)
	var otherFile string
	l.do(func(m *change) (Result, error) {
		otherFile = m.put(other, artifact.ID(), m.Projects[other].SHA, "checks.json", artifact.JSON(Result{"fixture": true}))
		return nil, nil
	})
	password := artifact.Random()
	user := owner.request("accounts", Result{"login": "lezer", "password": password, "role": "viewer", "project": own}, 200)
	reader.request("login", Login{Login: "lezer", Password: password}, 200)
	reader.session()
	view := reader.request("state", nil, 200)
	if strings.Contains(string(artifact.JSON(view)), other) {
		t.Fatal("ander project zichtbaar")
	}
	reader.request("projects/"+own+"/source", nil, 200)
	reader.request("projects/"+other+"/source", nil, 404)
	reader.request("artifacts/"+otherFile+"/download", nil, 404)
	reader.request("events?project="+other, nil, 403)
	reader.request("projects/import", Result{}, 403)
	reader.request("emergency", Result{}, 403)
	reader.request("integrations/key", KeyRequest{Action: "copy"}, 403)
	reader.request("integrations", nil, 403)
	reader.request("integrations", Result{"action": "unlink"}, 403)
	reader.request("local-ai", Result{}, 403)
	reader.request("workers/claim", Result{}, 403)
	invitation := owner.request("workers/invite", InviteRequest{Name: "Koppelproef", Role: "maker", Project: own}, 200)
	reader.request("workers/"+invitation["id"].(string)+"/package", nil, 403)
	if view["worker_kit"] != nil {
		t.Fatal("pakketgegevens voor projectlezer")
	}
	reader.request("deployments", Result{}, 403)
	owner.request("accounts/"+user["id"].(string)+"/revoke", Result{}, 200)
	reader.request("state", nil, 401)
	owner.request("logout", Result{}, 200)
	owner.request("state", nil, 401)
	owner.request("login", login, 200)
	owner.session()
	owner.request("workers/invite", InviteRequest{Role: "host", Name: "Gast"}, 403)
	owner.request("deployments", Result{"target": "production"}, 403)
}
func TestTweedeFactor(t *testing.T) {
	l := startLab(t, false)
	file := filepath.Join(l.s.Data, "herstel")
	if err := os.WriteFile(file, []byte(artifact.Random()), 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.s.LoadMaster(file); err != nil {
		t.Fatal(err)
	}
	s := session{Digest: artifact.Random()}
	result, e := l.s.factorStart(s)
	if e != nil || result["seed"] == nil {
		t.Fatal("geen uitdaging", e)
	}
	l.refuse(func(m *change) (Result, error) { return m.factorActivate(s, result["challenge"].(string), "ongeldig") })
}

func TestEigenOnderhoudGeweigerd(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	id := l.runner(false)
	if e := l.s.Bootstrap(l.ctx); e != nil {
		t.Fatal(e)
	}
	code, e := ReadFile(filepath.Join(l.s.Data, "startcode"))
	if e != nil {
		t.Fatal(e)
	}
	web := httptest.NewTLSServer(l.s.Handler(nil, ""))
	defer web.Close()
	jar, _ := cookiejar.New(nil)
	b := browser{t: t, client: &http.Client{Transport: web.Client().Transport, Jar: jar}, base: web.URL}
	b.request("bootstrap", Login{Login: "beheer", Password: artifact.Random(), Code: code}, 200)
	b.session()
	vorig := l.read()
	for _, pad := range []string{"studio/update", "maintenance/apply", "system/install"} {
		b.request(pad, Result{"version": "nieuw"}, 404)
	}
	b.request("deployments/request", StagePlan{Target: "studio", Action: "install"}, 403)
	b.request("deployments", DeployRequest{Target: "production"}, 403)
	b.request("runners/"+id+"/action", Result{"action": "update"}, 409)
	b.request("runners/"+id+"/action", Result{"action": "restart", "command": "andere actie"}, 400)
	b.request("workers/invite", InviteRequest{Role: "beheerder", Name: "Buiten het profiel"}, 403)
	b.request("mfa/start", Result{"extra": "afgewezen"}, 400)
	b.request("logout", Result{"extra": "afgewezen"}, 400)
	b.request("emergency", json.RawMessage(`{"stop":true,"STOP":false,"confirm":"Studio"}`), 400)
	na := l.read()
	if na.Stopped || na.Projects[l.project].SHA != vorig.Projects[l.project].SHA || na.Runners[id].State != vorig.Runners[id].State || len(na.Deployments) != 0 || len(na.Approvals) != 0 {
		t.Fatal("Niet-ondersteunde beheeractie wijzigde de werkplaats")
	}
	b.request("state", nil, 200)
	t.Log("Zelfupdate 404, implementatie naar Studio of productie 403, andere workerversie 409, dubbelzinnige opdracht 400. Git, runner en sessie intact.")
}

func TestWebOriginLab(t *testing.T) {
	s := startLab(t, false).s
	b, _ := ownerBrowser(t, s)
	for _, tc := range []struct {
		path    string
		origins []string
		site    string
	}{
		{"integrations/key", nil, ""},
		{"integrations/key", nil, "same-origin"},
		{"integrations/key", []string{"null"}, ""},
		{"integrations/key", []string{"https://vreemd.invalid"}, "same-origin"},
		{"integrations/key", []string{b.base, b.base}, ""},
		{"integrations/key", []string{b.base}, "same-site"},
		{"integrations/key", []string{b.base}, "cross-site"},
		{"workers/invite", nil, ""},
		{"login", nil, ""},
		{"bootstrap", nil, ""},
	} {
		req, err := http.NewRequest("POST", b.base+"/v1/"+tc.path, bytes.NewReader(artifact.JSON(KeyRequest{Action: "copy"})))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-LDS-CSRF", b.csrf)
		req.Header.Set("X-API-Key", artifact.Random())
		req.Header.Set("Authorization", "Bearer "+artifact.Random())
		for _, origin := range tc.origins {
			req.Header.Add("Origin", origin)
		}
		if tc.site != "" {
			req.Header.Set("Sec-Fetch-Site", tc.site)
		}
		client := b.client
		if tc.path == "login" || tc.path == "bootstrap" {
			client = &http.Client{Transport: b.client.Transport}
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal("geen TLS-antwoord")
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Errorf("%s met %d herkomstkoppen en site %q kreeg %d", tc.path, len(tc.origins), tc.site, res.StatusCode)
		}
	}
	if b.request("integrations", nil, 200)["key_active"] != false {
		t.Fatal("sleutel aangemaakt na geweigerde herkomst")
	}
	b.request("integrations/key", KeyRequest{Action: "copy"}, 200)
}

func TestHubLokaleOntkoppelingGeweigerdLab(t *testing.T) {
	s := startLab(t, false).s
	b, _ := ownerBrowser(t, s)
	h := testHubLink(s.Now())
	if err := s.saveLink(h, ""); err != nil {
		t.Fatal(err)
	}
	b.request("integrations", IntegrationRequest{Action: "unlink"}, 403)
	if b.request("integrations", nil, 200)["link"] != "gekoppeld" || startOffline(t, s.Data).platform.hub.Token != h.Token {
		t.Fatal("lokale eigenaar kon de actieve koppeling wijzigen")
	}
}
