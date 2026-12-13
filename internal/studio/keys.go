package studio

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/checkedjson"
	"studio.local/lds/internal/privatefile"
	"studio.local/lds/internal/vault"
)

type configuration struct {
	Settings  settings `json:"settings"`
	EngineKey string   `json:"engine_key"`
	StudioKey string   `json:"studio_key"`
}

const envelope = "LDS-vault-1\n"

func (s *Service) seal(name string, v any) ([]byte, error) {
	key, err := privatefile.Random(filepath.Join(s.secrets(), "vault.key"), 32)
	if err != nil {
		return nil, err
	}
	raw, err := vault.SealSecret(key, appID+"/"+name, artifact.JSON(v))
	if err != nil {
		return nil, err
	}
	return append([]byte(envelope), raw...), nil
}

func (s *Service) loadIntegrations() error {
	p := &s.platform
	if err := privatefile.Ensure(s.secrets()); err != nil {
		return err
	}
	d, err := privatefile.Open(s.secrets())
	if err != nil {
		return err
	}
	defer d.Close()
	var cfg configuration
	var h link
	legacy := map[string]bool{}
	for name, v := range map[string]any{"settings.json": &cfg, "hub-link.json": &h} {
		raw, e := d.Read(name)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		if strings.HasPrefix(string(raw), envelope) {
			key, e := d.Read("vault.key")
			if e != nil {
				return e
			}
			raw, e = vault.OpenSecret(key, appID+"/"+name, raw[len(envelope):])
			if e != nil {
				return e
			}
		} else {
			// Bestaande installaties kenden alleen openbare instellingen en een Hub-bestand.
			legacy[name] = true
			if name == "settings.json" {
				v = &cfg.Settings
			}
		}
		if checkedjson.Decode(raw, v) != nil {
			return denied
		}
	}
	if !cfg.Settings.valid(p.allowLoopback) || !h.valid() {
		return denied
	}
	if h.State == "gekoppeld" && !validBase(h.URL, true, p.allowLoopback) {
		return denied
	}
	if cfg.EngineKey != "" && (!validKey.MatchString(cfg.EngineKey) || !validBase(cfg.Settings.Engine, true, p.allowLoopback)) {
		return denied
	}
	if cfg.StudioKey != "" && !studioKey.MatchString(cfg.StudioKey) {
		return denied
	}
	if legacy["settings.json"] {
		if err = s.saveConfiguration(cfg); err != nil {
			return err
		}
	}
	// Een opgeslagen bevestiging is geen actueel bewijs na een herstart.
	h.Confirmed = time.Time{}
	if raw, e := d.Read("hub-block.json"); e == nil {
		var blocked link
		if checkedjson.Decode(raw, &blocked) != nil || (blocked.State != "ingetrokken" && blocked.State != "ontkoppeld") || blocked.First.IsZero() {
			return denied
		}
		h = blocked
		p.retryBlock = true
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	p.cfg, p.engineKey, p.studioKey = cfg.Settings, cfg.EngineKey, cfg.StudioKey
	p.hub = h
	if h.Pending != nil || legacy["hub-link.json"] {
		if h.Pending != nil {
			h.Pending = nil
			h.Failure = &linkError{Code: "koppelen_onderbroken", At: s.Now()}
		}
		if err = s.saveLink(h, h.Token); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) saveConfiguration(c configuration) error {
	raw, err := s.seal("settings.json", c)
	if err != nil {
		return err
	}
	return privatefile.Write(filepath.Join(s.secrets(), "settings.json"), raw, true)
}

var validKey = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]{16,512}$`)
var studioKey = regexp.MustCompile(`^lds_[A-Za-z0-9_-]{43}$`)

// Alleen een expliciete eigenaarshandeling met CSRF mag de sleutel teruggeven.
func (a *API) manageKey(b []byte) (Result, error) {
	var in KeyRequest
	if strict(b, &in) != nil || (in.Action != "copy" && in.Action != "rotate" && in.Action != "revoke") {
		return nil, invalid("Onbekende sleutelactie")
	}
	p := &a.platform
	if !p.edit.TryLock() {
		return nil, conflict("Er loopt al een wijziging.")
	}
	defer p.edit.Unlock()
	if p.unreadable {
		return nil, denied
	}
	p.mu.Lock()
	cfg := configuration{p.cfg, p.engineKey, p.studioKey}
	p.mu.Unlock()
	if in.Action == "revoke" {
		cfg.StudioKey = ""
	} else if in.Action == "rotate" || cfg.StudioKey == "" {
		cfg.StudioKey = "lds_" + artifact.Random()
	} else {
		return Result{"api_key": cfg.StudioKey}, nil
	}
	if err := a.saveConfiguration(cfg); err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.studioKey = cfg.StudioKey
	p.mu.Unlock()
	if in.Action == "copy" {
		return Result{"api_key": cfg.StudioKey}, nil
	}
	return Result{"active": cfg.StudioKey != ""}, nil
}

type KeyRequest struct {
	Action string `json:"action"`
}

func (a *API) keyStatus(w http.ResponseWriter, r *http.Request) {
	p := &a.platform
	p.mu.Lock()
	key := p.studioKey
	p.mu.Unlock()
	supplied := bearer(r)
	if len(r.Header.Values("X-API-Key")) == 1 && len(r.Header.Values("Authorization")) == 0 {
		supplied = r.Header.Get("X-API-Key")
	} else if len(r.Header.Values("Authorization")) != 1 || len(r.Header.Values("X-API-Key")) != 0 {
		supplied = ""
	}
	if !same(key, supplied) {
		fail(w, loginRequired)
		return
	}
	writeJSON(w, 200, Result{"app_id": appID, "status": "ok"})
}
