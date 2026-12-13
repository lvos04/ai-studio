package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"studio.local/lds/internal/attest"
	"studio.local/lds/internal/broker"
	"studio.local/lds/internal/checkedjson"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/runtimecheck"
)

type bucket struct {
	Count int
	End   time.Time
}
type API struct {
	*Service
	web    http.Handler
	mu     sync.Mutex
	limits map[string]bucket
	Origin string
}

func (s *Service) Handler(web fs.FS, origin string) http.Handler {
	a := &API{Service: s, limits: map[string]bucket{}, Origin: origin}
	if web != nil {
		a.web = http.FileServerFS(web)
	}
	return http.NewCrossOriginProtection().Handler(a)
}
func (a *API) rate(key string, max int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	b := a.limits[key]
	if !b.End.After(now) {
		b = bucket{End: now.Add(time.Minute)}
	}
	b.Count++
	a.limits[key] = b
	if len(a.limits) > 1024 {
		for k, v := range a.limits {
			if v.End.Before(now) {
				delete(a.limits, k)
			}
		}
	}
	return b.Count <= max
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, e error) {
	var f *Fault
	if errors.As(e, &f) {
		writeJSON(w, f.Code, Result{"error": f.Message})
		return
	}
	slog.Error("Aanvraag kon niet worden verwerkt", "type", fmt.Sprintf("%T", e))
	writeJSON(w, 500, Result{"error": "Interne fout. Controleer de databasedienst en de opslag."})
}
func strict(b []byte, out any) error {
	if checkedjson.Decode(b, out) != nil {
		return invalid("Ongeldige JSON of onbekend veld")
	}
	return nil
}
func validPostOrigin(r *http.Request, path string) bool {
	if origins := r.Header.Values("Origin"); len(origins) != 0 {
		return len(origins) == 1 && origins[0] == "https://"+r.Host
	}
	// Alleen deze machineaanroepen gebruiken een eigen machtiging zonder
	// websessie. Een extra sleutelheader maakt een webroute geen machineaanroep.
	switch path {
	case "tools/call", "workers/probe", "workers/pair", "workers/pulse", "workers/claim", "workers/result", "jobs/delegate":
		return len(r.Header.Values("Cookie")) == 0
	}
	return false
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; object-src 'none'; form-action 'self'; base-uri 'none'; connect-src 'self'; img-src 'self' data:")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), usb=()")
	w.Header().Set("Strict-Transport-Security", "max-age=31536000")
	if r.URL.Path == "/healthz" && r.Method == "GET" {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if a.DB == nil || a.DB.Ping(ctx) != nil {
			writeJSON(w, 503, Result{"status": "DATABASE_UNAVAILABLE"})
			return
		}
		writeJSON(w, 200, Result{"status": "ok", "version": contract.Version})
		return
	}
	if r.Method == "GET" && (r.URL.Path == "/readyz" || r.URL.Path == "/lifecycle/v1/status") {
		a.lifecycle(w, r)
		return
	}
	if !a.forwarded(r) {
		fail(w, denied)
		return
	}
	if a.Origin != "" && "https://"+r.Host != a.Origin {
		fail(w, denied)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/connector/v1/") {
		a.connector(w, r)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/v1/") {
		if a.web != nil && r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/favicon.svg" || r.URL.Path == "/manifest.webmanifest" || strings.HasPrefix(r.URL.Path, "/assets/") && !strings.HasSuffix(r.URL.Path, "/")) {
			a.web.ServeHTTP(w, r)
			return
		}
		fail(w, missing)
		return
	}
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	if !a.rate("global:"+peer, 2400) {
		fail(w, &Fault{429, "Tijdelijk te veel aanvragen"})
		return
	}
	if path == "integrations/status" && r.Method == "GET" {
		a.keyStatus(w, r)
		return
	}
	if strings.HasPrefix(path, "ci/") {
		a.runnerCall(w, r, path, peer)
		return
	}
	if r.Method == "POST" {
		if !validPostOrigin(r, path) {
			fail(w, denied)
			return
		}
		mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mt != "application/json" {
			fail(w, &Fault{415, "JSON vereist"})
			return
		}
		limit := int64(32 << 10)
		switch path {
		case "projects/import", "workers/result":
			limit = 6 << 20
		}
		if versionRoute(path) || strings.HasPrefix(path, "projects/") && strings.HasSuffix(path, "/compare") {
			limit = 4 << 20
		}
		if strings.HasPrefix(path, "projects/") && strings.HasSuffix(path, "/messages") {
			limit = 1536 << 10
		}
		input, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if err != nil {
			fail(w, &Fault{413, "Aanvraag is te groot"})
			return
		}
		result, status, err := a.post(w, r, path, peer, input)
		if err != nil {
			a.recordDenial(r, path, peer, err)
			fail(w, err)
			return
		}
		writeJSON(w, status, result)
		return
	}
	if r.Method != "GET" {
		fail(w, &Fault{405, "Methode niet beschikbaar"})
		return
	}
	if path == "session" {
		var exists bool
		if e := a.DB.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM accounts WHERE role='owner')").Scan(&exists); e != nil {
			fail(w, e)
			return
		}
		u, e := a.auth(r)
		res := Result{"bootstrap": !exists, "version": contract.Version}
		if a.Wizard && !exists {
			res["installation"] = a.Installation
		}
		if e == nil {
			res["user"] = u
		}
		writeJSON(w, 200, res)
		return
	}
	u, e := a.auth(r)
	if e != nil {
		fail(w, e)
		return
	}
	if err := a.get(w, r, path, u); err != nil {
		a.recordDenial(r, path, peer, err)
		fail(w, err)
	}
}
func bearer(r *http.Request) string {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") || len(header) > 130 {
		return ""
	}
	return strings.TrimPrefix(header, "Bearer ")
}
func (a *API) post(w http.ResponseWriter, r *http.Request, path, peer string, b []byte) (Result, int, error) {
	ctx := r.Context()
	if path == "bootstrap" || path == "login" {
		if !a.rate("login:"+peer, 10) {
			return nil, 0, &Fault{429, "Wacht een minuut voor een nieuwe poging"}
		}
		var in Login
		if e := strict(b, &in); e != nil {
			return nil, 0, e
		}
		if path == "bootstrap" {
			if err := a.createFirst(ctx, in); err != nil {
				return nil, 0, err
			}
		}
		raw, e := a.signin(ctx, in)
		if e != nil {
			return nil, 0, e
		}
		authCookie(w, raw)
		return Result{"authenticated": true}, 200, nil
	}
	if path == "tools/call" {
		res, err := a.tools(r, peer, b)
		return res, 200, err
	}
	if path == "workers/probe" {
		if err := strict(b, &struct{}{}); err != nil {
			return nil, 0, err
		}
		x, e := a.change(ctx, "runner", once{}, func(m *change) (Result, error) { return m.PullProbe(bearer(r)) })
		return x, 200, e
	}
	if path == "workers/pair" || path == "workers/pulse" || path == "workers/claim" || path == "workers/result" || path == "jobs/delegate" {
		if path == "workers/pair" && !a.rate("pair:"+peer, 18) {
			return nil, 0, &Fault{429, "Wacht een minuut voor een nieuwe poging"}
		}
		key := bearer(r)
		if path != "workers/pair" && key == "" {
			return nil, 0, denied
		}
		op := once{}
		if path == "jobs/delegate" {
			op = once{r.Header.Get("Idempotency-Key"), scopeHash(path, string(b))}
			if op.Key == "" {
				return nil, 0, invalid("Herhaalsleutel vereist")
			}
		}
		principal := "werkaanvraag-" + scopeHash("worker", key)
		out, e := a.scopedChange(ctx, principal, op, func(m *change) error {
			if path != "jobs/delegate" {
				return nil
			}
			n, err := m.node(key)
			if err != nil {
				return err
			}
			var v Delegate
			if err := strict(b, &v); err != nil {
				return err
			}
			j, err := m.toolSession(broker.Call{Job: v.Job, Fence: v.Fence}, v.Grant, m.now)
			if err != nil || j.Worker != n.ID {
				return denied
			}
			return nil
		}, func(m *change) (Result, error) {
			switch path {
			case "workers/pair":
				var v contract.Pair
				if e := strict(b, &v); e != nil {
					return nil, e
				}
				return m.Pair(v)
			case "workers/pulse":
				var v contract.Pulse
				if e := strict(b, &v); e != nil {
					return nil, e
				}
				return m.Pulse(key, v)
			case "workers/claim":
				if e := strict(b, &struct{}{}); e != nil {
					return nil, e
				}
				return m.Claim(key)
			case "workers/result":
				var v contract.Result
				if e := strict(b, &v); e != nil {
					return nil, e
				}
				return m.Finish(key, v)
			case "jobs/delegate":
				var v Delegate
				if e := strict(b, &v); e != nil {
					return nil, e
				}
				return m.Delegate(key, v)
			}
			return nil, missing
		})
		return out, 200, e
	}
	u, e := a.auth(r)
	if e != nil {
		return nil, 0, e
	}
	if path == "logout" || path == "mfa/start" {
		if err := strict(b, &struct{}{}); err != nil {
			return nil, 0, err
		}
	}
	if path == "logout" {
		_, e := a.scopedChange(ctx, u.ID, once{}, u.current, func(m *change) (Result, error) {
			for _, t := range m.Terminals {
				if same(t.Session, u.Digest) {
					m.closeTerminal(t)
				}
			}
			_, e := m.tx.Exec(ctx, "DELETE FROM sessions WHERE digest=$1", u.Digest)
			m.emit("", u.ID, "session.closed", "Afgemeld")
			return nil, e
		})
		authCookie(w, "")
		return Result{"authenticated": false}, 200, e
	}
	if path == "mfa/start" {
		res, e := a.factorStart(u)
		return res, 200, e
	}
	if path == "mfa/confirm" {
		var v struct {
			Challenge string
			OTP       string
		}
		if e := strict(b, &v); e != nil {
			return nil, 0, e
		}
		res, e := a.scopedChange(ctx, u.ID, once{}, u.current, func(m *change) (Result, error) { return m.factorActivate(u, v.Challenge, v.OTP) })
		return res, 200, e
	}
	if !u.Owner() && !(path == "reviews" && u.Role == "reviewer") {
		return nil, 0, denied
	}
	op := once{}
	if RequiresKey(path) {
		op = once{r.Header.Get("Idempotency-Key"), scopeHash(path, string(b))}
		if strings.HasSuffix(path, "/terminal") {
			op.InputHash = scopeHash("terminal", u.Digest, op.InputHash)
		}
		if op.Key == "" {
			return nil, 0, invalid("Herhaalsleutel vereist")
		}
	}
	if path == "integrations/key" {
		if !a.rate("key:"+u.ID, 12) {
			return nil, 0, &Fault{429, "Wacht een minuut voor een nieuwe poging"}
		}
		out, err := a.manageKey(b)
		return out, 200, err
	}
	if path == "integrations" || path == "local-ai" {
		if !a.rate("integrations:"+u.ID, 12) {
			return nil, 0, &Fault{429, "Wacht een minuut voor een nieuwe poging"}
		}
		if path == "local-ai" {
			out, err := a.question(r, u, b)
			return out, 200, err
		}
		out, err := a.configure(r, b)
		return out, 200, err
	}
	if bits := strings.Split(path, "/"); len(bits) == 3 && bits[0] == "workers" && bits[2] == "replace-local" {
		var v struct{ Confirm string }
		if err := strict(b, &v); err != nil {
			return nil, 0, err
		}
		out, e := a.replaceLocal(ctx, u, op, bits[1], v.Confirm)
		return out, 200, e
	}
	if path == "projects/import" {
		out, e := a.importProject(ctx, u, op, b)
		return out, 202, e
	}
	out, e := a.scopedChange(ctx, u.ID, op, u.current, func(m *change) (Result, error) { return a.command(m, path, b, u) })
	status := 200
	if path == "issues" || path == "goals" || path == "runners/provision" || path == "builds" {
		status = 202
	}
	return out, status, e
}
func versionRoute(path string) bool {
	parts := strings.Split(path, "/")
	return len(parts) == 3 && parts[0] == "projects" && parts[2] == "versions"
}

// RequiresKey beschrijft de muterende API-routes met verplichte ontdubbeling.
// Bij hulpmiddelen geldt de verplichting alleen voor schrijfacties.
func RequiresKey(path string) bool {
	if strings.HasPrefix(path, "workers/") && strings.HasSuffix(path, "/replace-local") {
		return true
	}
	if strings.HasPrefix(path, "runners/") && strings.HasSuffix(path, "/upgrade") {
		return true
	}
	if path == "jobs/delegate" || strings.HasPrefix(path, "jobs/") && (strings.HasSuffix(path, "/pause") || strings.HasSuffix(path, "/resume") || strings.HasSuffix(path, "/terminal")) {
		return true
	}
	if versionRoute(path) || strings.HasPrefix(path, "projects/") && (strings.HasSuffix(path, "/messages") || strings.HasSuffix(path, "/cancel-message")) || strings.HasPrefix(path, "issues/") {
		return true
	}
	switch path {
	case "connector/v1/hub-link/unlink", "runtime-checks", "projects/import", "goals", "builds", "runners/provision", "reviews", "issues", "releases", "deployments/request", "deployments":
		return true
	}
	return false
}
func (a *API) command(m *change, path string, b []byte, u session) (Result, error) {
	switch path {
	case "goals", "builds", "goals/proposal":
		var v GoalRequest
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		if path == "goals/proposal" {
			return m.planGoal(v, true)
		}
		if path == "builds" {
			v.Recipe = "bestaand"
			if v.Prompt == "" {
				v.Prompt = "Bouw de vastgelegde bron opnieuw"
			}
		}
		return m.Goal(v)
	case "workers/invite":
		var v InviteRequest
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		return m.Invite(v)
	case "runners/provision":
		var v RunnerRequest
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		return m.Provision(v)
	case "issues":
		var v TicketRequest
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.NewTicket(v)
	case "reviews":
		var v ReviewRequest
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.Review(u.Actor, v)
	case "releases":
		var v PublishRequest
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		return m.Publish(v)
	case "deployments/request":
		var v StagePlan
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.RequestStage(v)
	case "deployments":
		var v DeployRequest
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.Deploy(v)
	case "runtime-checks":
		var v runtimecheck.Report
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.rememberCheck(v)
	case "capacity":
		var v contract.Capacity
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		if !m.service.Lab {
			return nil, denied
		}
		if e := m.PressureUpdate(v, m.now); e != nil {
			return nil, e
		}
		m.emit("", "studio", "capacity.measured", "Gesimuleerd capaciteitsprofiel "+m.Pressure.Mode)
		return Result{"mode": m.Pressure.Mode}, nil
	case "emergency":
		var v struct {
			Stop    *bool
			Confirm string
		}
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		if v.Confirm != "Studio" || v.Stop == nil {
			return nil, denied
		}
		return m.Emergency(*v.Stop)
	case "accounts":
		var v struct{ Login, Password, Project, Role string }
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		return m.addReader(v.Login, v.Password, v.Project, v.Role)
	}
	p := strings.Split(path, "/")
	if len(p) != 3 {
		return nil, missing
	}
	switch p[0] + "/" + p[2] {
	case "runtime-checks/remove":
		var v struct {
			Confirm string `json:"confirm"`
			Digest  string `json:"digest"`
		}
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.removeCheck(p[1], v.Confirm, v.Digest)
	case "releases/signature":
		var v attest.Document
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.AttachSignature(p[1], v)
	case "releases/retry":
		if err := strict(b, &struct{}{}); err != nil {
			return nil, err
		}
		r := m.Releases[p[1]]
		if r == nil {
			return nil, missing
		}
		if r.ForgeStatus != "BLOCKED" || m.Stopped || m.service.Forge == nil {
			return nil, denied
		}
		r.ForgeStatus = "PENDING"
		m.enqueue(r.Project, r.ID, r.Version, r.SHA, "release.sync")
		return Result{"id": r.ID, "state": r.ForgeStatus}, nil
	case "projects/cancel-message":
		var v CancelDialog
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.cancelDialog(p[1], v)
	case "projects/messages":
		if !a.rate("bericht:"+u.ID, 30) {
			return nil, &Fault{429, "Wacht even voor het volgende bericht"}
		}
		var v Question
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.Question(p[1], v)
	case "projects/compare":
		if !a.rate("bronvergelijking:"+u.ID, 25) {
			return nil, &Fault{429, "Wacht even voor de volgende vergelijking"}
		}
		var v CompareRequest
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.Compare(p[1], v)
	case "projects/versions":
		var v EditRequest
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		return m.Edit(p[1], v)
	case "projects/retry":
		if err := strict(b, &struct{}{}); err != nil {
			return nil, err
		}
		return m.RetrySync(p[1])
	case "workers/revoke":
		n := m.Nodes[p[1]]
		if n == nil {
			return nil, missing
		}
		var v struct{ Confirm string }
		if e := strict(b, &v); e != nil || v.Confirm != n.Name {
			return nil, denied
		}
		m.revoke(n)
		return Result{"id": n.ID}, nil
	case "imports/revoke":
		var v struct{ Confirm string }
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.revokeSource(p[1], v.Confirm)
	case "accounts/revoke":
		var v struct{ Confirm string }
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		// De bevestiging uit de gebruikersinterface moet bij het bedoelde account horen.
		if v.Confirm != "" {
			var name string
			if err := m.tx.QueryRow(m.ctx, "SELECT login FROM accounts WHERE id=$1", p[1]).Scan(&name); err != nil || name != v.Confirm {
				return nil, denied
			}
		}
		return m.removeReader(p[1])
	case "issues/action":
		var v TicketAction
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.TicketAction(p[1], v)
	case "runners/upgrade":
		var v UpgradeWorker
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		return m.UpgradeWorker(p[1], v)
	case "runners/action":
		var v struct{ Action, Confirm string }
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		return m.RunnerAction(p[1], v.Action, v.Confirm)
	case "jobs/terminal":
		var v TerminalRequest
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		if !a.rate("terminal:"+u.ID, 45) {
			return nil, &Fault{429, "Wacht even voor de volgende leesopdracht."}
		}
		return m.terminalAction(p[1], u, v)
	case "jobs/pause", "jobs/resume":
		var v JobControl
		if err := strict(b, &v); err != nil {
			return nil, err
		}
		return m.ControlJob(p[1], p[2] == "resume", v)
	case "goals/cancel", "jobs/cancel":
		if err := strict(b, &struct{}{}); err != nil {
			return nil, err
		}
		id := p[1]
		if p[0] == "jobs" {
			j := m.Jobs[id]
			if j == nil {
				return nil, missing
			}
			id = j.Goal
		}
		return m.CancelGoal(id, "Gestopt door beheerder")
	case "approvals/decision":
		var v Decision
		if e := strict(b, &v); e != nil {
			return nil, e
		}
		return m.Decision(p[1], v)
	}
	return nil, missing
}
