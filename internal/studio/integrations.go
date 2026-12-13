package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/checkedjson"
)

const appID = "ai-studio"

type IntegrationRequest struct {
	APIKey      string `json:"api_key"`
	Action      string `json:"action"`
	Address     string `json:"address"`
	Fingerprint string `json:"fingerprint"`
	Code        string `json:"code"`
}

type settings struct {
	Proxy   string `json:"proxy"`
	Engine  string `json:"engine"`
	Manager string `json:"manager"`
}

type observation struct {
	Status string    `json:"status"`
	At     time.Time `json:"at"`
}

type integrations struct {
	mu                         sync.Mutex
	edit                       sync.Mutex
	write                      sync.Mutex
	poll                       sync.Mutex
	cfg                        settings
	engineKey, studioKey       string
	reporting                  *hubRun
	retryBlock                 bool
	allowLoopback              bool
	hub                        link
	unreadable                 bool
	engine, manager, heartbeat observation
	active                     context.CancelFunc
	client                     *http.Client
}

// Valideer bij het verbinden de werkelijke bestemming, ook na een DNS-wijziging.
// Geen omgevingsproxy, doorverwijzing, publiek adres of link-local metadatadienst.
func localClient() *http.Client { return networkClient(false) }
func networkClient(allowLoopback bool) *http.Client {
	transport := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 16384,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, denied
			}
			addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(addresses) == 0 {
				return nil, denied
			}
			for _, ip := range addresses {
				if !ip.Unmap().IsPrivate() && !(allowLoopback && ip.Unmap().IsLoopback()) {
					return nil, denied
				}
			}
			dialer := net.Dialer{Timeout: 3 * time.Second}
			return dialer.DialContext(ctx, network, net.JoinHostPort(addresses[0].String(), port))
		}}
	return &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

var hostname = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,251}[a-zA-Z0-9]$`)

func localBase(raw string, secure bool) bool {
	return validBase(raw, secure, false)
}
func validBase(raw string, secure, allowLoopback bool) bool {
	u, err := url.Parse(raw)
	if err != nil || !hostname.MatchString(u.Hostname()) || u.User != nil || raw != u.Scheme+"://"+u.Host || strings.HasSuffix(raw, ":") {
		return false
	}
	if !allowLoopback {
		ip, _ := netip.ParseAddr(u.Hostname())
		if strings.EqualFold(u.Hostname(), "localhost") || (ip.IsValid() && !ip.Unmap().IsPrivate()) {
			return false
		}
	}
	if u.Scheme != "https" && (secure || u.Scheme != "http") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	return true
}

func (p *integrations) call(ctx context.Context, method, target, token string, body, out any) (int, error) {
	var data []byte
	if body != nil {
		data = artifact.JSON(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(data))
	if err != nil {
		return 0, denied
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := p.client.Do(req)
	if err != nil {
		return 0, denied
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return res.StatusCode, denied
	}
	if out == nil {
		return res.StatusCode, nil
	}
	const maxResponse = 128 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	var valid any
	if err != nil || len(raw) > maxResponse || checkedjson.Decode(raw, &valid) != nil || json.Unmarshal(raw, out) != nil {
		return res.StatusCode, denied
	}
	return res.StatusCode, nil
}

func (s *Service) secrets() string {
	if s.Wizard {
		return "/appdata/secrets"
	}
	return filepath.Join(s.Data, "secrets")
}

func (s *Service) StartIntegrations(ctx context.Context) {
	p := &s.platform
	p.allowLoopback = s.Lab
	p.client = networkClient(p.allowLoopback)
	if err := s.loadIntegrations(); err != nil {
		p.unreadable = true
		p.hub = link{}
		p.cfg = settings{}
		p.engineKey, p.studioKey = "", ""
		return
	}
	if ctx.Err() != nil {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			s.refresh(ctx, "check")
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (c settings) valid(allowLoopback bool) bool {
	if c.Proxy != "" {
		ip, err := netip.ParseAddr(c.Proxy)
		if err != nil || !ip.IsPrivate() || ip.Zone() != "" {
			return false
		}
	}
	return (c.Engine == "" || validBase(c.Engine, false, allowLoopback)) && (c.Manager == "" || validBase(c.Manager, true, allowLoopback))
}

func (a *API) forwarded(r *http.Request) bool {
	p := &a.platform
	p.mu.Lock()
	proxy := p.cfg.Proxy
	p.mu.Unlock()
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	if proxy == "" || peer != proxy {
		for k := range r.Header {
			if strings.HasPrefix(strings.ToLower(k), "x-forwarded-") || strings.EqualFold(k, "Forwarded") || strings.EqualFold(k, "X-Real-IP") {
				r.Header.Del(k)
			}
		}
		return true
	}
	// De Gateway moet deze velden vervangen. Vertrouw geen keten van tussenstations.
	for _, k := range []string{"X-Forwarded-Proto", "X-Forwarded-Host", "X-Forwarded-For"} {
		if len(r.Header.Values(k)) != 1 {
			return false
		}
	}
	ip, err := netip.ParseAddr(r.Header.Get("X-Forwarded-For"))
	if err != nil || ip.Zone() != "" || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-Proto") != "https" ||
		"https://"+r.Header.Get("X-Forwarded-Host") != a.Origin {
		return false
	}
	r.RemoteAddr = net.JoinHostPort(ip.String(), "0")
	return true
}

func (s *Service) integrationStatus() Result {
	p := &s.platform
	p.mu.Lock()
	defer p.mu.Unlock()
	fresh := func(o observation) observation {
		if o.Status == "" || time.Since(o.At) > 3*time.Minute {
			o.Status = "onbekend"
		}
		return o
	}
	return Result{
		"first_allowed": !p.unreadable && p.hub.firstAllowed(),
		"key_active":    p.studioKey != "", "fingerprint": p.hub.Fingerprint,
		"storage_pending": p.retryBlock, "settings": p.cfg, "hub": p.hub.URL,
		"link": p.hub.State, "unreadable": p.unreadable,
		"heartbeat": fresh(p.heartbeat), "engine": fresh(p.engine), "manager": fresh(p.manager)}
}

func (a *API) configure(r *http.Request, b []byte) (Result, error) {
	var in IntegrationRequest
	if err := strict(b, &in); err != nil {
		return nil, err
	}
	if in.APIKey != "" && in.Action != "enroll" && in.Action != "engine" {
		return nil, invalid("Onverwachte sleutel")
	}
	if in.Action != "enroll" && (in.Fingerprint != "" || in.Code != "") {
		return nil, invalid("Onverwachte koppelgegevens")
	}
	if in.Action == "unlink" {
		return nil, &Fault{http.StatusForbidden, "Ontkoppelen kan alleen via de Centrale Hub."}
	}
	if in.Action == "check" && in.Address != "" {
		return nil, invalid("Onverwacht adres")
	}
	p := &a.platform
	if in.Action == "check" && !p.unreadable {
		a.refresh(r.Context(), "check")
		return a.integrationStatus(), nil
	}
	if !p.edit.TryLock() {
		return nil, conflict("Er loopt al een wijziging.")
	}
	defer p.edit.Unlock()
	if p.unreadable {
		return nil, conflict("Controleer de rechten en integratiebestanden.")
	}
	p.mu.Lock()
	cfg, engineKey, own := p.cfg, p.engineKey, p.studioKey
	p.mu.Unlock()
	switch in.Action {
	case "enroll":
		if err := a.enroll(r, in); err != nil {
			return nil, err
		}
	case "proxy", "engine", "manager":
		switch in.Action {
		case "proxy":
			cfg.Proxy = in.Address
		case "engine":
			cfg.Engine = in.Address
			engineKey = in.APIKey
			if in.Address == "" && engineKey != "" {
				return nil, invalid("URL ontbreekt.")
			}
			if in.Address != "" && (!validKey.MatchString(engineKey) || !validBase(in.Address, true, p.allowLoopback)) {
				return nil, invalid("Gebruik de HTTPS-URL en de API-key van de Local AI Engine.")
			}
		case "manager":
			cfg.Manager = in.Address
		}
		if !cfg.valid(p.allowLoopback) {
			return nil, invalid("Controleer het lokale basisadres of het privé-adres van de proxy.")
		}
		if in.Action == "engine" && cfg.Engine != "" {
			if _, err := p.detect(r.Context(), cfg.Engine, engineKey); err != nil {
				return nil, conflict("Controleer de URL, het certificaat en de API-key. De vorige instelling is behouden.")
			}
		}
		if _, err := a.auth(r); err != nil {
			return nil, err
		}
		if err := a.saveConfiguration(configuration{cfg, engineKey, own}); err != nil {
			return nil, err
		}
		p.mu.Lock()
		if p.active != nil {
			p.active()
		}
		p.cfg, p.engineKey = cfg, engineKey
		if in.Action == "engine" {
			p.engine = observation{}
			if cfg.Engine != "" {
				p.engine = observation{"beschikbaar", time.Now().UTC()}
			}
		}
		if in.Action == "manager" {
			p.manager = observation{}
		}
		p.mu.Unlock()
	default:
		return nil, invalid("Onbekende instelling")
	}
	if in.Action == "enroll" || in.Action == "manager" {
		a.refresh(r.Context(), in.Action)
	}
	if in.Action == "enroll" {
		p.mu.Lock()
		confirmed := !p.hub.Confirmed.IsZero()
		p.mu.Unlock()
		if !confirmed {
			return nil, conflict("De Hub heeft de koppeling nog niet bevestigd. Controleer de status bij Koppelingen.")
		}
	}
	return a.integrationStatus(), nil
}

func (s *Service) refresh(ctx context.Context, action string) {
	p := &s.platform
	if !p.poll.TryLock() {
		return
	}
	defer p.poll.Unlock()
	p.mu.Lock()
	cfg, h, engineKey, retry := p.cfg, p.hub, p.engineKey, p.retryBlock
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if retry {
		_ = s.flushBlock()
	}
	var wg sync.WaitGroup
	if cfg.Engine != "" {
		wg.Go(func() {
			status := "onbereikbaar"
			if _, err := p.detect(ctx, cfg.Engine, engineKey); err == nil {
				status = "beschikbaar"
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.cfg.Engine == cfg.Engine && p.engineKey == engineKey {
				p.engine = observation{status, time.Now().UTC()}
			}
		})
	}
	if cfg.Manager != "" {
		wg.Go(func() {
			status := "onbereikbaar"
			var health struct{ Status string }
			if code, err := p.call(ctx, "GET", cfg.Manager+"/readyz", "", nil, &health); err == nil && code == 200 && (health.Status == "ready" || health.Status == "ok") {
				status = "bereikbaar"
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.cfg.Manager == cfg.Manager {
				p.manager = observation{status, time.Now().UTC()}
			}
		})
	}
	if h.State == "gekoppeld" && (action == "check" || action == "enroll") {
		wg.Go(func() { s.report(ctx, h) })
	}
	wg.Wait()
}
