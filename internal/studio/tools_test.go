package studio

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/broker"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
)

type helper struct {
	l      *lab
	client broker.Client
}

func (l *lab) helper(web *httptest.Server, c contract.Claim) *helper {
	return &helper{l, broker.Client{Origin: web.URL, HTTP: web.Client(), Lease: c.Lease}}
}
func (h *helper) ask(name string, args Result, request string) Result {
	h.l.t.Helper()
	x, err := h.client.Execute(h.l.ctx, name, artifact.JSON(args), request)
	if err != nil {
		h.l.t.Fatal(name, err)
	}
	if strings.Contains(string(artifact.JSON(x)), h.client.Lease.Grant) {
		h.l.t.Fatal("taakrecht opgenomen in antwoord")
	}
	return x
}
func (h *helper) refuse(name string, args Result) {
	h.l.t.Helper()
	if _, e := h.client.Execute(h.l.ctx, name, artifact.JSON(args), artifact.ID()); e == nil {
		h.l.t.Fatal("niet geweigerd", name)
	}
}

func TestMCPKetengebruik(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	l.runner(false)
	web := httptest.NewTLSServer(l.s.Handler(nil, ""))
	defer web.Close()
	c := l.claim("maker")
	h := l.helper(web, c)
	self := Result{"job_id": c.Job}
	if h.ask("get_job", self, "lees")["state"] != "RUNNING" {
		t.Fatal("eigen taak niet actief")
	}
	h.refuse("get_job", Result{"job_id": artifact.ID()})
	h.refuse("request_agent", Result{"task": "Extra controle", "provider": "lokaal", "role": "audit", "commit": c.SHA, "budget": 1})
	h.refuse("request_agent", Result{"task": "Extra controle", "provider": "lokaal", "role": "maker", "commit": c.SHA, "budget": 0})
	h.refuse("send_message", Result{"job_id": c.Job, "message": "Vraag", "evidence": artifact.ID(), "type": "question"})
	h.refuse("request_review", Result{"commit": c.SHA, "checklist": "web-v1", "independent": true})
	h.refuse("submit_result", Result{"job_id": c.Job, "commit": c.SHA, "summary": "Advies"})
	msg := Result{"job_id": c.Job, "type": "progress", "message": "Inventarisatie gestart"}
	m := h.ask("send_message", msg, "notitie")
	if len(m["event_id"].(string)) != 24 || h.ask("send_message", msg, "notitie")["event_id"] != m["event_id"] {
		t.Fatal("bericht herhaald")
	}
	msg["message"] = "Ander bericht"
	if _, e := h.client.Execute(l.ctx, "send_message", artifact.JSON(msg), "notitie"); e == nil {
		t.Fatal("herhaalsleutel hergebruikt")
	}
	delegate := Result{"task": "Bekijk de versie", "role": "audit", "provider": "lokaal", "commit": c.SHA, "budget": 0}
	// Twee overlappende aanvragen met dezelfde sleutel geven dezelfde deeltaak.
	var wg sync.WaitGroup
	var jobs [2]Result
	var errs [2]error
	for i := range jobs {
		wg.Go(func() {
			jobs[i], errs[i] = h.client.Execute(l.ctx, "request_agent", artifact.JSON(delegate), "gedeeld")
		})
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || jobs[0]["job_id"] != jobs[1]["job_id"] || len(l.read().Jobs) != 6 {
		t.Fatal("dubbele delegatie", errs)
	}
	child := jobs[0]["job_id"].(string)
	if h.ask("get_job", self, "eigen")["state"] != "WAITING_CHILD" || l.read().Grants[c.Job] != "" {
		t.Fatal("uitvoerslot niet vrijgegeven")
	}
	h.refuse("send_message", msg)
	if h.ask("wait_job", Result{"job_id": child, "timeout": 0}, "direct")["terminal"] != false {
		t.Fatal("te vroeg afgesloten")
	}
	sub := l.claim("audit")
	other := l.helper(web, sub)
	other.refuse("get_job", self)
	other.refuse("cancel_job", Result{"job_id": c.Job, "reason": "Toets"})
	other.refuse("submit_result", Result{"job_id": child, "commit": strings.Repeat("a", 40), "summary": "Andere bron"})
	result := other.ask("submit_result", Result{"job_id": child, "commit": c.SHA, "summary": "Geen afwijkende bron gevonden", "open_issues": "Handmatige proef volgt"}, "advies")
	if result["state"] != "SUCCEEDED" {
		t.Fatal("advies")
	}
	read := h.ask("wait_job", Result{"job_id": child, "timeout": 2}, "wacht")
	if read["terminal"] != true || read["evidence"] != result["result_id"] {
		t.Fatal("bewijs ontbreekt")
	}
	t.Log("Aanvraag, notitie, ophalen, wachten en resultaat begrensd. Gelijktijdig verzoek leverde één deeltaak.")
	resumed := l.claim("maker")
	if len(resumed.Feedback) != 1 || resumed.Feedback[0].Job != child {
		t.Fatal("advies niet ontvangen")
	}
	h.refuse("get_job", self)
	l.finish("maker", resumed)
	l.step("maker")
	build := l.claim("ci")
	ci := l.helper(web, build)
	ci.refuse("request_build", Result{"commit": build.SHA, "project": artifact.ID(), "template": "static-web/v1", "profile": "linux-docker-amd64"})
	b := ci.ask("request_build", Result{"commit": build.SHA, "project": l.project, "template": "static-web/v1", "profile": "linux-docker-amd64"}, "bouw")
	if b["build_id"] != build.Job {
		t.Fatal("andere bouw")
	}
	ci.refuse("request_agent", Result{"task": "Toets", "role": "audit", "provider": "lokaal", "commit": build.SHA, "budget": 0})
	ci.refuse("request_review", Result{"commit": build.SHA, "checklist": "web-v1", "independent": false})
	r := ci.ask("request_review", Result{"commit": build.SHA, "checklist": "web-v1", "independent": true}, "review")
	l.finish("ci", build)
	l.step("ci")
	review := l.claim("audit")
	if r["review_id"] != review.Job {
		t.Fatal("andere controle aangevraagd")
	}
	audit := l.helper(web, review)
	a := audit.ask("request_approval", Result{"operation": "release.candidate", "target": review.SHA, "impact": "Kandidaat voor lokaal gebruik", "expiry": 240}, "besluit")
	if len(l.read().Approvals) != 0 || a["state"] != "WAITING_REVIEW" {
		t.Fatal("ongetoetste kandidaat voorgelegd")
	}
	l.finish("audit", review)
	ap := l.read().Approvals[a["approval_id"].(string)]
	if ap == nil || ap.Status != "PENDING" || ap.Target != review.SHA || !ap.Expires.Equal(l.now.Add(240*time.Second)) {
		t.Fatal("verkeerde besluitbinding")
	}
	audit.refuse("send_message", Result{"job_id": review.Job, "message": "Niet meer actief", "type": "finding"})
	t.Log("Bouw- en reviewverzoek gebonden aan de taakcommit. Aanvraag van toestemming blijft een wachtend besluit.")
}

func TestMCPProces(t *testing.T) {
	l := startLab(t, false)
	exe := filepath.Join(t.TempDir(), "lds-mcp")
	if b, e := exec.Command("go", "build", "-p", "2", "-trimpath", "-o", exe, "../../cmd/mcp").CombinedOutput(); e != nil {
		t.Fatalf("bouw mislukt %s", string(b))
	}
	l.setup()
	web := httptest.NewTLSServer(l.s.Handler(nil, ""))
	defer web.Close()
	c := l.claim("maker")
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: web.Certificate().Raw})
	file := filepath.Join(t.TempDir(), "sessie")
	if err := os.WriteFile(file, artifact.JSON(broker.Session{Origin: web.URL, Certificate: string(cert), Lease: c.Lease}), 0600); err != nil {
		t.Fatal(err)
	}
	var input bytes.Buffer
	write := func(v Result) {
		v["jsonrpc"] = "2.0"
		if e := json.NewEncoder(&input).Encode(v); e != nil {
			t.Fatal(e)
		}
	}
	write(Result{"id": 1, "method": "initialize", "params": Result{"protocolVersion": broker.Protocol, "capabilities": Result{}, "clientInfo": Result{"name": "lokale-proef", "version": "1"}}})
	write(Result{"method": "notifications/initialized"})
	write(Result{"id": 2, "method": "tools/list"})
	for i, name := range []string{"get_job", "cancel_job", "send_message"} {
		args := Result{"job_id": c.Job}
		if i == 1 {
			args["reason"] = "Test afgebroken"
		}
		if i == 2 {
			args["type"] = "progress"
			args["message"] = "Buiten bevoegdheid"
		}
		write(Result{"id": 3 + i, "method": "tools/call", "params": Result{"name": name, "arguments": args}})
	}
	cmd := exec.Command(exe, "-sessie", file)
	cmd.Env = []string{"HOME=" + t.TempDir(), "TMPDIR=" + t.TempDir()}
	cmd.Stdin = &input
	b, e := cmd.Output()
	if e != nil || bytes.Contains(b, []byte(c.Grant)) || bytes.Contains(b, []byte(l.keys["maker"])) {
		t.Fatal("afscherming van het proces", e)
	}
	lines := bytes.Split(bytes.TrimSpace(b), []byte("\n"))
	if len(lines) != 5 {
		t.Fatal("aantal antwoorden", len(lines))
	}
	for i, expected := range []string{"protocolVersion", "request_agent", "RUNNING", "CANCELED", `"isError":true`} {
		if !json.Valid(lines[i]) || !strings.Contains(string(lines[i]), expected) {
			t.Fatalf("onjuist protocolantwoord %d, verwacht %s", i, expected)
		}
	}
	state := l.read()
	for _, j := range state.Jobs {
		if j.State != "CANCELED" {
			t.Fatal("annulering niet doorgezet")
		}
	}
	if state.Projects[l.project].SHA != c.SHA {
		t.Fatal("bron gewijzigd")
	}
	if os.Chmod(file, 0644) != nil {
		t.Fatal("rechten wijzigen")
	}
	if _, e := broker.Open(file); e == nil {
		t.Fatal("onveilige toegang geaccepteerd")
	}
	t.Log("Afzonderlijk stdio-proces, lokale TLS, catalogus en annulering met behoud van commit getoetst.")
}

func TestMCPRechten(t *testing.T) {
	for _, scenario := range []string{"verlopen", "ingetrokken", "noodstop"} {
		t.Run(scenario, func(t *testing.T) {
			l := startLab(t, false)
			l.setup()
			web := httptest.NewTLSServer(l.s.Handler(nil, ""))
			defer web.Close()
			c := l.claim("maker")
			h := l.helper(web, c)
			body := artifact.JSON(broker.Call{Job: c.Job, Fence: c.Fence, Name: "send_message", Arguments: artifact.JSON(Result{"job_id": c.Job, "type": "question", "message": "Lokale test"})})
			call := func(key, idem, cookie string) int {
				req, _ := http.NewRequest("POST", web.URL+"/v1/tools/call", bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+key)
				req.Header.Set("Idempotency-Key", idem)
				if cookie != "" {
					req.Header.Set("Cookie", cookie)
				}
				res, e := web.Client().Do(req)
				if e != nil {
					t.Fatal(e)
				}
				res.Body.Close()
				return res.StatusCode
			}
			if call(c.Grant, "", "") != 400 || call(c.Grant, "herhalen", "proef=1") != 403 || call(l.keys["maker"], "herhalen", "") != 403 || call(c.Grant, "herhalen", "") != 200 {
				t.Fatal("ontbrekende scheiding tussen identiteit en taak")
			}
			switch scenario {
			case "verlopen":
				l.now = l.now.Add(leaseTTL)
			case "ingetrokken":
				l.do(func(m *change) (Result, error) { m.revoke(m.Nodes[l.ids["maker"]]); return Result{}, nil })
			case "noodstop":
				l.do(func(m *change) (Result, error) { return m.Emergency(true) })
			}
			h.refuse("get_job", Result{"job_id": c.Job})
			if call(c.Grant, "herhalen", "") != 403 {
				t.Fatal("na intrekking opnieuw leesbaar")
			}
		})
	}
}
func TestExtraAdviesVerplicht(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	l.refuse(func(m *change) (Result, error) {
		return m.Goal(GoalRequest{Project: l.project, Advice: true, Prompt: "Te klein", MaxRequests: 6})
	})
	c := l.claim("maker")
	l.do(func(m *change) (Result, error) { m.Goals[c.Goal].Advice = true; return Result{}, nil })
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["maker"], worker.Run(c)) })
}

func TestGeenTaakrechtNaAnnulering(t *testing.T) {
	l := startLab(t, false)
	l.setup()
	web := httptest.NewTLSServer(l.s.Handler(nil, ""))
	defer web.Close()
	eerste := l.claim("maker")
	h := l.helper(web, eerste)
	invoer := Result{"job_id": eerste.Job, "type": "progress", "message": "Werk begonnen"}
	h.ask("send_message", invoer, "melding")
	l.finish("maker", eerste)
	later := l.claim("maker")
	tweede := l.helper(web, later)
	tweede.ask("get_job", Result{"job_id": later.Job}, "lezen")
	l.do(func(m *change) (Result, error) { return m.CancelGoal(l.goal, "Opdracht ingetrokken") })
	h.refuse("get_job", Result{"job_id": eerste.Job})
	tweede.refuse("get_job", Result{"job_id": later.Job})
	if _, e := h.client.Execute(l.ctx, "send_message", artifact.JSON(invoer), "melding"); e == nil {
		t.Fatal("oude toestemming voor herhaling na intrekking")
	}
	s := l.read()
	if len(s.Grants) != 0 || len(s.OperationKeys) != 0 {
		t.Fatal("taakrechten niet ingetrokken")
	}
	if s.Jobs[eerste.Job].State != "SUCCEEDED" || s.Jobs[later.Job].State != "CANCELED" {
		t.Fatal("verkeerde historische toestand")
	}
}
