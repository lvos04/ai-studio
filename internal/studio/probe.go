package studio

import (
	"net/http"
	"strings"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/forge"
	"time"
)

func (m *change) cleanProbe(r *Runner) error {
	if r.Cleaned || !r.Native {
		return nil
	}
	if m.service.Forge == nil {
		return denied
	}
	if e := m.service.Forge.RevokeProbe(m.ctx, r.Project, r.ID, r.ForgeID); e != nil {
		return e
	}
	r.Cleaned = true
	m.emit(r.Project, r.ID, "runner.cleaned", "Eenmalige Forgejo-registratie niet meer aanwezig")
	return nil
}

// PullProbe levert de inloggegevens alleen in het antwoord op de eerste aanvraag.
// De vooraf gekoppelde CI-worker heeft geen algemene Forgejo- of Git-sleutel.
func (m *change) PullProbe(key string) (Result, error) {
	n, e := m.node(key)
	if e != nil || n.Role != "ci" || n.Native != contract.RunnerVersion || m.service.Forge == nil {
		return nil, denied
	}
	for _, r := range m.Runners {
		if r.Node != n.ID || !r.Native || r.State != "REGISTERING" || r.Cleaned {
			continue
		}
		if !r.ProbeUntil.After(m.now) {
			return Result{}, unchanged
		}
		if r.Probe == "PENDING" {
			if m.Pressure.Mode != "NORMAL" {
				return Result{}, unchanged
			}
			sha, err := m.service.Forge.Smoke(m.ctx, r.Project, r.ID)
			if err != nil {
				return nil, err
			}
			reg, err := m.service.Forge.Register(m.ctx, r.Project, r.ID, true)
			if err != nil {
				if clean := m.cleanProbe(r); clean != nil {
					return nil, clean
				}
				r.State = "FAILED"
				r.Probe = "BLOCKED"
				r.Reason = "De projectregistratie kon niet worden bevestigd."
				m.emit(r.Project, r.ID, "runner.failed", r.Reason)
				return Result{}, nil
			}
			r.ForgeID = reg.ID
			r.ProbeCommit = sha
			r.Probe = "RUNNING"
			r.Reason = "Vast proefrecept in uitvoering"
			m.emit(r.Project, r.ID, "runner.registered", "Eenmalige projectregistratie uitgegeven voor de proefbranch")
			return Result{"probe": contract.Probe{ID: r.ID, UUID: reg.UUID, Token: reg.Token, Until: r.ProbeUntil}}, nil
		}
		run, e := m.service.Forge.SmokeStatus(m.ctx, r.Project, r.ProbeCommit)
		if e != nil {
			return nil, e
		}
		switch run.Status {
		case "success":
			if run.ID <= 0 || run.SHA != r.ProbeCommit {
				return nil, denied
			}
			if e := m.cleanProbe(r); e != nil {
				return nil, e
			}
			r.ProbeRun = run.ID
			r.State = "VERIFYING"
			r.Probe = "SYNCED"
			r.Reason = "Pipeline bevestigd. Nieuwe heartbeat vereist."
			m.emit(r.Project, r.ID, "runner.smoke", "Forgejo bevestigt de proef voor de exacte controlecommit")
			return Result{}, nil
		case "failure", "cancelled", "canceled", "skipped", "blocked":
			if e := m.cleanProbe(r); e != nil {
				return nil, e
			}
			r.State = "FAILED"
			r.Probe = "BLOCKED"
			r.Reason = "De Forgejo-proef is gestopt. Controleer het uitvoerprofiel."
			m.emit(r.Project, r.ID, "runner.failed", r.Reason)
			return Result{}, nil
		default:
			return Result{"pending": r.ID}, unchanged
		}
	}
	return Result{}, unchanged
}

func (a *API) runnerCall(w http.ResponseWriter, req *http.Request, path, peer string) {
	id, rest, ok := strings.Cut(strings.TrimPrefix(path, "ci/"), "/")
	endpoint := "/" + rest
	if !ok || a.Forge == nil || req.Method != "POST" || req.Header.Get("Origin") != "" || !forge.ActionRoute(endpoint) || !a.rate("ci:"+peer, 320) {
		fail(w, denied)
		return
	}
	s, _, e := a.read(req.Context())
	if e != nil {
		fail(w, e)
		return
	}
	r := s.Runners[id]
	now := a.Now()
	if s.Stopped || r == nil || !r.Native || r.Probe != "RUNNING" || r.State != "REGISTERING" || r.Cleaned || !r.ProbeUntil.After(now) {
		fail(w, denied)
		return
	}
	n := s.Nodes[r.Node]
	if n == nil || n.State != "READY" || n.Role != "ci" || !n.Expires.After(now) || now.Sub(n.LastSeen) > 45*time.Second ||
		!same(s.Keys[n.ID], scopeHash("worker", req.Header.Get("X-Lds-Worker"))) {
		fail(w, denied)
		return
	}
	if e = a.Forge.Forward(w, req, endpoint); e != nil {
		fail(w, denied)
	}
}
