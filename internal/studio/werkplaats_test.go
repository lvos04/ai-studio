package studio

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

func TestWerkplaatsNaVerloop(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	id := l.ids["ci"]
	l.refuse(func(m *change) (Result, error) { _, e := m.renewal(id, "Lab ci"); return nil, e })
	if _, e := l.s.AttachWorkbench("1"); e == nil {
		t.Fatal("Standaarduitvoer is geen werkplaatskanaal")
	}
	local, peer := net.Pipe()
	defer local.Close()
	defer peer.Close()
	b := &workbench{conn: local}
	l.s.workbench = b
	klaar := make(chan struct{})
	go func() { b.initialize(); close(klaar) }()
	if _, e := peer.Write(artifact.JSON(l.ids)); e != nil {
		t.Fatal(e)
	}
	<-klaar
	if len(b.localIDs()) != 3 || !slices.Contains(b.localIDs(), id) {
		t.Fatal("De vaste rollen ontbreken")
	}
	vraag := func(id, name string) func(*change) (Result, error) {
		return func(m *change) (Result, error) { _, e := m.renewal(id, name); return nil, e }
	}
	l.refuse(vraag(id, "Lab ci"))
	l.now = l.now.Add(24 * time.Hour)
	l.do(func(m *change) (Result, error) { m.reconcile(); return nil, nil })
	if l.read().Nodes[id].State != "REVOKED" {
		t.Fatal("De 24 uur oude koppeling is nog actief")
	}
	l.refuse(func(m *change) (Result, error) {
		return m.Pulse(l.keys["ci"], contract.Pulse{Schema: contract.Schema, Ready: true})
	})
	l.refuse(vraag(id, "Lab maker"))
	l.refuse(vraag(artifact.ID(), "Lab ci"))
	l.refuse(func(m *change) (Result, error) { m.Stopped = true; return vraag(id, "Lab ci")(m) })
	l.refuse(func(m *change) (Result, error) { m.Nodes[id].Project = l.project; return vraag(id, "Lab ci")(m) })
	l.s.Lab = false
	l.refuse(vraag(id, "Lab ci"))
	l.s.Lab = true
	if e := l.s.Bootstrap(l.ctx); e != nil {
		t.Fatal(e)
	}
	code, e := ReadFile(l.s.Data + "/startcode")
	if e != nil {
		t.Fatal(e)
	}
	web := httptest.NewTLSServer(l.s.Handler(nil, ""))
	defer web.Close()
	nieuw := func() *browser {
		jar, _ := cookiejar.New(nil)
		return &browser{t: t, client: &http.Client{Transport: web.Client().Transport, Jar: jar, Timeout: 25 * time.Second}, base: web.URL}
	}
	owner, viewer := nieuw(), nieuw()
	owner.request("bootstrap", Login{Login: "beheer", Password: artifact.Random(), Code: code}, 200)
	owner.session()
	wachtwoord := artifact.Random()
	owner.request("accounts", Result{"login": "bezoeker", "password": wachtwoord, "role": "viewer", "project": l.project}, 200)
	viewer.request("login", Login{Login: "bezoeker", Password: wachtwoord}, 200)
	viewer.session()
	if v := viewer.request("state", nil, 200); len(v["local_workers"].([]any)) != 0 {
		t.Fatal("De lezer ziet lokale koppelingen")
	}
	route := "workers/" + id + "/replace-local"
	invoer := Result{"confirm": "Lab ci"}
	viewer.request(route, invoer, 403)
	owner.request(route, Result{"confirm": "Lab audit"}, 403)
	owner.request(route, Result{"confirm": "Lab ci", "role": "maker"}, 400)
	if !RequiresKey(route) {
		t.Fatal("Herhaling is niet begrensd")
	}
	antwoord := make(chan renewal, 1)
	go func() {
		var buf [1024]byte
		n, err := peer.Read(buf[:])
		var r renewal
		if err == nil && json.Unmarshal(buf[:n], &r) == nil {
			peer.Write(artifact.JSON(Result{"id": r.ID, "ok": false}))
		}
		antwoord <- r
	}()
	request := httptest.NewRequest("GET", web.URL+"/v1/session", nil)
	for _, c := range owner.client.Jar.Cookies(request.URL) {
		request.AddCookie(c)
	}
	actor, err := l.s.auth(request)
	if err != nil {
		t.Fatal(err)
	}
	op := once{artifact.ID(), "werkplaats"}
	for i := 0; i < 2; i++ {
		if result, err := l.s.replaceLocal(l.ctx, actor, op, id, "Lab ci"); err == nil || result != nil {
			t.Fatal("Geweigerde vervanging alsnog geaccepteerd")
		}
	}
	r := <-antwoord
	if r.Role != "ci" || r.Previous != id || len(r.Code) != 43 || !localID.MatchString(r.ID) {
		t.Fatal("Verkeerd koppelbericht")
	}
	if n := l.read().Nodes[r.ID]; n == nil || n.State != "REVOKED" || !b.matches(l.read().Nodes[id]) {
		t.Fatal("Een geweigerde vervanging wijzigde de koppeling")
	}
	l.refuse(func(m *change) (Result, error) {
		return m.Pair(contract.Pair{Schema: contract.Schema, Version: contract.Version, Invitation: r.ID, Role: r.Role, Code: r.Code})
	})
	for _, q := range []string{"SELECT body::text FROM lds_state", "SELECT response::text FROM replay", "SELECT payload::text FROM events"} {
		rows, err := l.s.DB.Query(l.ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var body string
			if rows.Scan(&body) != nil || strings.Contains(body, r.Code) {
				rows.Close()
				t.Fatal("Een eenmalige code is blijven staan")
			}
		}
		if rows.Err() != nil {
			t.Fatal(rows.Err())
		}
		rows.Close()
	}
	peer.Close()
	owner.request(route, invoer, 409)
	if len(b.localIDs()) != 0 {
		t.Fatal("Een verbroken kanaal accepteert nog een vervanging")
	}
}

func TestWerkplaatsWeigertDubbeleRollen(t *testing.T) {
	for _, slots := range []map[string]string{{}, {"ci": artifact.ID(), "maker": artifact.ID()}, {"ci": "ongeldig", "maker": artifact.ID(), "audit": artifact.ID()}, {"ci": strings.Repeat("a", 24), "maker": strings.Repeat("a", 24), "audit": artifact.ID()}} {
		a, b := net.Pipe()
		w := &workbench{conn: a}
		go func() { b.Write(artifact.JSON(slots)); b.Close() }()
		w.initialize()
		a.Close()
		if len(w.localIDs()) > 0 {
			t.Fatal("Onvolledige of dubbele werkplaats aanvaard")
		}
	}
}
