package studio

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/broker"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/examples"
	"studio.local/lds/internal/runtimecheck"
	"studio.local/lds/internal/webimage"
)

func (a *API) get(w http.ResponseWriter, r *http.Request, path string, u session) error {
	ctx := r.Context()
	if path == "events" {
		return a.events(w, r, u)
	}
	if path == "accounts" {
		if !u.Owner() {
			return denied
		}
		rows, e := a.DB.Query(ctx, "SELECT id,login,role,project FROM accounts WHERE NOT revoked ORDER BY created_at")
		if e != nil {
			return e
		}
		defer rows.Close()
		users := []Actor{}
		for rows.Next() {
			var ac Actor
			if e = rows.Scan(&ac.ID, &ac.Name, &ac.Role, &ac.Project); e != nil {
				return e
			}
			users = append(users, ac)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		writeJSON(w, 200, users)
		return nil
	}
	if path == "usage" {
		data, e := a.Usage(ctx, u.Actor)
		if e != nil {
			return e
		}
		writeJSON(w, 200, data)
		return nil
	}
	if path == "integrations" {
		if !u.Owner() {
			return denied
		}
		writeJSON(w, 200, a.integrationStatus())
		return nil
	}
	if path == "health" {
		if !u.Owner() {
			return denied
		}
		forgeVersion := "LOCAL"
		if a.Forge != nil {
			v, e := a.Forge.Probe(ctx)
			if e == nil {
				forgeVersion = v
			} else {
				forgeVersion = "BLOCKED"
			}
		}
		var db string
		if e := a.DB.QueryRow(ctx, "SHOW server_version").Scan(&db); e != nil {
			return e
		}
		var events, pending, bytes, schema int64
		if e := a.DB.QueryRow(ctx, `SELECT (SELECT count(*) FROM migrations),(SELECT count(*) FROM events),(SELECT count(*) FROM outbox WHERE done_at IS NULL),(SELECT coalesce(sum(size),0) FROM objects)`).Scan(&schema, &events, &pending, &bytes); e != nil {
			return e
		}
		writeJSON(w, 200, Result{"capacity": a.Guard.Read(a.Now()), "schema": schema, "forgejo": forgeVersion, "postgres": strings.Fields(db)[0], "events": events, "pending": pending, "storage": bytes, "lab": a.Lab, "version": contract.Version})
		return nil
	}
	s, revision, e := a.read(ctx)
	if e != nil {
		return e
	}
	if path == "state" {
		localIDs := []string{}
		var kit map[string]string
		var programs map[string]contract.Program
		var samples []examples.Info
		var sources []Result
		var checks map[string]runtimecheck.Record
		if u.Owner() {
			localIDs = a.workbench.localIDs()
			kit = a.WorkerKit.Info()
			programs = a.Programs
			samples = a.Examples.Items
			checks = s.RuntimeChecks
			sources = a.sourceOptions(s)
		}
		view := s.View(u.Actor)
		view.Pressure = a.pressure(view.Pressure, a.Now())
		writeJSON(w, 200, Result{"local_workers": localIDs, "worker_kit": kit, "local_programs": programs, "examples": samples, "image_available": webimage.Available(), "providers": runtimecheck.Catalog, "runtime_checks": checks, "tools": broker.Catalog(), "imports": sources, "revision": revision, "studio": view, "targets": contract.Targets, "starters": contract.Starters(), "forgejo": a.Forge != nil, "lab": a.Lab, "mfa_available": a.Seal != nil, "now": a.Now(), "version": contract.Version})
		return nil
	}
	parts := strings.Split(path, "/")
	if len(parts) == 2 && parts[0] == "jobs" {
		j := s.Jobs[parts[1]]
		if j == nil || !u.Can(j.Project) {
			return missing
		}
		writeJSON(w, 200, j)
		return nil
	}
	if len(parts) != 3 {
		return missing
	}
	id := parts[1]
	switch parts[0] + "/" + parts[2] {
	case "jobs/terminal":
		if !u.Owner() {
			return denied
		}
		if s.Jobs[id] == nil {
			return missing
		}
		writeJSON(w, 200, s.terminalView(id, u, a.Now()))
		return nil
	case "workers/package":
		if !u.Owner() {
			return denied
		}
		n := s.Nodes[id]
		if a.WorkerKit == nil || s.Stopped || n == nil || n.State != "PAIRING" || n.Program != nil || !n.Expires.After(a.Now()) {
			return missing
		}
		if !a.rate("workerpakket:"+u.ID, 8) {
			return &Fault{429, "Wacht even voor de volgende download"}
		}
		b, err := a.WorkerKit.Archive(id, n.Role)
		if err != nil {
			return err
		}
		download(w, "lds-worker-"+n.Role+"-linux-amd64.zip", "application/zip", b)
		return nil
	case "examples/download":
		if !u.Owner() {
			return denied
		}
		name, b, ok := a.Examples.Read(id)
		if !ok {
			return missing
		}
		if !a.rate("voorbeeld:"+u.ID, 12) {
			return &Fault{429, "Wacht even voor de volgende download"}
		}
		download(w, name, "application/octet-stream", b)
		return nil
	case "projects/source", "projects/export", "projects/report", "projects/summary", "projects/brief", "projects/messages":
		p := s.Projects[id]
		if p == nil || !u.Can(p.ID) {
			return missing
		}
		if parts[2] == "brief" {
			download(w, "overdracht-"+p.SHA[:10]+".json", "application/json", artifact.JSON(s.taskBrief(p)))
			return nil
		}
		if parts[2] == "messages" {
			data, e := a.messages(ctx, u.Actor, id, r.URL.Query().Get("before"))
			if e != nil {
				return e
			}
			writeJSON(w, 200, data)
			return nil
		}
		if parts[2] == "summary" {
			b, err := a.projectReport(ctx, s, p, revision)
			if err != nil {
				return err
			}
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; style-src 'unsafe-inline'; form-action 'none'; sandbox")
			download(w, "projectrapport-"+p.SHA[:10]+".html", "text/html; charset=utf-8", b)
			return nil
		}
		if parts[2] == "report" {
			scoped := s.View(Actor{Project: id})
			events, e := a.Events(ctx, u.Actor, 0, id, true)
			if e != nil {
				return e
			}
			matrix := map[string][]Result{}
			for _, g := range scoped.Goals {
				matrix[g.ID] = s.Trace(g)
			}
			b := artifact.JSON(Result{"traceability": matrix, "schema": "lds.report/v1", "status": "EXPERIMENTAL", "revision": revision, "studio": scoped, "recent_events": events, "generated": a.Now()})
			download(w, "projectrapport.json", "application/json", b)
			return nil
		}
		commit, digest, e := p.source(r.URL.Query().Get("commit"))
		if e != nil {
			return e
		}
		files, e := a.Git.Files(ctx, id, commit)
		if e != nil {
			return e
		}
		if files.Digest() != digest {
			return conflict("Broncontrole mislukt")
		}
		if parts[2] == "source" {
			writeJSON(w, 200, Result{"files": files, "commit": commit})
			return nil
		}
		b, e := files.Pack()
		if e != nil {
			return e
		}
		download(w, "bron-"+commit[:10]+".zip", "application/zip", b)
		return nil
	case "releases/image", "releases/image-sbom", "releases/image-manual", "releases/image-profile":
		return a.releaseImage(w, r, u, s.Releases[id], parts[2])
	case "artifacts/download":
		var pid, kind, digest string
		var b []byte
		if e = a.DB.QueryRow(ctx, "SELECT project,kind,digest,content FROM objects WHERE id=$1 AND ($2 OR project=$3)", id, u.Owner(), u.Project).Scan(&pid, &kind, &digest, &b); e != nil || !u.Can(pid) {
			return missing
		}
		if kind == "webdienst.tar.gz" {
			return missing
		}
		if artifact.Hash(b) != digest {
			return conflict("Afwijkende digest")
		}
		typ := "application/json"
		if kind == "scherm.png" || kind == "browser-breed.png" || kind == "browser-smal.png" {
			typ = "image/png"
		}
		if kind == "web.zip" {
			typ = "application/zip"
		}
		download(w, "lds-"+id[:8]+"-"+kind, typ, b)
		return nil
	case "projects/repository":
		p := s.Projects[id]
		if p == nil || !u.Can(id) || a.Forge == nil {
			return missing
		}
		if !a.rate("overzicht:"+u.ID, 30) {
			return &Fault{429, "Wacht even voor de volgende controle"}
		}
		view, err := a.Forge.Overview(ctx, p.ID, p.Branch)
		if err != nil {
			return conflict("De Git-status kon niet worden gecontroleerd. Probeer opnieuw na de synchronisatie.")
		}
		if view.Tip != p.SHA || view.Main != p.Base || !view.Protected {
			return conflict("De branch of bescherming wijkt af. Controleer Forgejo.")
		}
		writeJSON(w, 200, view)
		return nil
	case "imports/check":
		if !u.Owner() || !a.rate("bron:"+u.ID, 12) {
			return denied
		}
		src, e := a.sourceReader(ctx, id)
		if e != nil {
			return e
		}
		sha, e := src.Check(ctx)
		if e != nil {
			return conflict("Bron niet bereikbaar of leestoegang ingetrokken")
		}
		writeJSON(w, 200, Result{"id": src.ID, "commit": sha, "branch": "main"})
		return nil
	case "goals/requirements":
		g := s.Goals[id]
		if g == nil || !u.Can(g.Project) {
			return missing
		}
		writeJSON(w, 200, Result{"goal": id, "commit": g.SHA, "rows": s.Trace(g)})
		return nil
	case "goals/preview", "projects/staging":
		if parts[0] == "projects" {
			p := s.Projects[id]
			if p == nil || !u.Can(id) || s.Stopped {
				return missing
			}
			d := s.Deployments[p.Staging]
			if d == nil || d.Project != id || d.Release == "" {
				return missing
			}
			release := s.Releases[d.Release]
			if release == nil || release.Project != id || release.Digest != d.Digest {
				return missing
			}
			id = release.Goal
			if goal := s.Goals[id]; goal == nil || goal.Digest != release.Digest || goal.SHA != release.SHA || goal.State != "SUCCEEDED" {
				return missing
			}
			w.Header().Set("X-LDS-Release", release.Version)
			w.Header().Set("X-LDS-Digest", release.Digest)
		}
		g := s.Goals[id]
		if g == nil || !u.Can(g.Project) || !s.previewAllowed(g) {
			return missing
		}
		var b []byte
		if e = a.DB.QueryRow(ctx, "SELECT content FROM objects WHERE id=$1 AND project=$2 AND sha=$3 AND kind='web.zip'", g.Artifact, g.Project, g.SHA).Scan(&b); e != nil || artifact.Hash(b) != g.Digest {
			return missing
		}
		f, err := artifact.Unpack(b)
		if err != nil {
			return err
		}
		// Alleen byte-identieke ingebouwde recepten krijgen scriptrecht.
		scripts := ""
		p := s.Projects[g.Project]
		if g.Recipe != "bestaand" {
			original, e := a.Git.Files(ctx, p.ID, g.Base)
			if e != nil {
				return e
			}
			expected, e := g.regenerate(p, original)
			if e == nil && expected["index.html"] == f["index.html"] {
				scripts = " allow-scripts; script-src 'unsafe-inline'"
			}
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'; base-uri 'none'; style-src 'unsafe-inline'; form-action 'none'; sandbox"+scripts)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(f["index.html"]))
		return nil
	}
	return missing
}

// Het bestaan van een webpakket bewijst nog niet dat de aparte
// regelcontrole klaar is. Bind ook de preview aan dezelfde bronversie.
func (s *State) previewAllowed(g *Goal) bool {
	if s.Stopped || g == nil || g.SHA == "" || g.Digest == "" || g.Artifact == "" || len(g.Plan) != len(plan) {
		return false
	}
	switch g.State {
	case "WAITING_REVIEW", "WAITING_APPROVAL", "SUCCEEDED":
	default:
		return false
	}
	for i, id := range g.Plan {
		j := s.Jobs[id]
		if j == nil || j.Project != g.Project || j.Goal != g.ID || j.Kind != plan[i].kind || j.State != "SUCCEEDED" || j.Evidence == "" || (i > 0 && j.SHA != g.SHA) {
			return false
		}
	}
	if g.BrowserContract != "" && !g.hasBrowserProof() {
		return false
	}
	reviewer := s.Jobs[g.Plan[4]].Worker
	return reviewer != "" && reviewer != s.Jobs[g.Plan[1]].Worker && reviewer != s.Jobs[g.Plan[2]].Worker
}

func download(w http.ResponseWriter, name, typ string, b []byte) {
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	w.Header().Set("X-Content-SHA256", artifact.Hash(b))
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(200)
	_, _ = w.Write(b)
}
func (a *API) events(w http.ResponseWriter, r *http.Request, u session) error {
	q := r.URL.Query()
	cursor := int64(0)
	project := q.Get("project")
	if project != "" && !u.Can(project) {
		return denied
	}
	for _, v := range []string{q.Get("cursor"), r.Header.Get("Last-Event-ID")} {
		if v != "" {
			n, e := strconv.ParseInt(v, 10, 64)
			if e != nil || n < 0 {
				return invalid("Ongeldige cursor")
			}
			cursor = max(cursor, n)
		}
	}
	ctx := r.Context()
	if q.Get("stream") != "1" {
		log, e := a.Events(ctx, u.Actor, cursor, project, q.Get("recent") == "1")
		if e != nil {
			return e
		}
		writeJSON(w, 200, log)
		return nil
	}
	flush, ok := w.(http.Flusher)
	if !ok {
		return invalid("Stroom niet mogelijk")
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	fmt.Fprint(w, "retry: 1200\n\n")
	flush.Flush()
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	for {
		if _, e := a.auth(r); e != nil {
			return nil
		}
		list, e := a.Events(ctx, u.Actor, cursor, project, false)
		if e != nil {
			return nil
		}
		for _, ev := range list {
			cursor = ev.Sequence
			if _, e = fmt.Fprintf(w, "id: %d\ndata: %s\n\n", cursor, artifact.JSON(ev)); e != nil {
				return nil
			}
		}
		if len(list) > 0 {
			flush.Flush()
		}
		if len(list) == 100 {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(950 * time.Millisecond):
		}
	}
}
