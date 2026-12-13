// Een worker verbindt uitsluitend uitgaand. Er is geen luisterpoort.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/broker"
	"studio.local/lds/internal/browserprobe"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
)

// Lees op Linux het geopende programma, ook als het pad intussen is vervangen.
// Deze meting is een zelfrapportage. De beheerder controleert ook het pakket.
func executableHash() (string, error) {
	file, err := os.Open("/proc/self/exe")
	if err != nil {
		return "", err
	}
	defer file.Close()
	h := sha256.New()
	if _, err = io.Copy(h, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

type client struct {
	browser    *browserprobe.Engine
	contractID string
	invitation string
	native     string
	probe      func(context.Context, *client) error
	http       *http.Client
	base       string
	cred       contract.Credential
	role       string
}

var revoked = errors.New("worker of lease geweigerd")

func (c *client) post(ctx context.Context, path string, v, out any) error {
	req, e := http.NewRequestWithContext(ctx, "POST", c.base+"/v1/workers/"+path, bytes.NewReader(artifact.JSON(v)))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cred.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.cred.Token)
	}
	res, e := c.http.Do(req)
	if e != nil {
		return errors.New("beheerlaag niet bereikbaar")
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return revoked
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("werkopdracht HTTP %d", res.StatusCode)
	}
	if out == nil {
		io.Copy(io.Discard, io.LimitReader(res.Body, 65536))
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 12<<20)).Decode(out)
}

type saved struct {
	Browser    string              `json:"browser_contract,omitempty"`
	URL        string              `json:"url"`
	Role       string              `json:"role"`
	Credential contract.Credential `json:"credential"`
}

func (c *client) pair(ctx context.Context, state, code string) error {
	if st, e := os.Lstat(state); e == nil {
		if !st.Mode().IsRegular() || st.Size() > 8192 || st.Mode().Perm()&0077 != 0 {
			return errors.New("onveilige workerbestandsrechten")
		}
		b, e := os.ReadFile(state)
		if e != nil {
			return errors.New("identiteit onleesbaar")
		}
		var prev saved
		if json.Unmarshal(b, &prev) != nil || prev.URL != c.base || prev.Browser != c.contractID || prev.Role != c.role || prev.Credential.Token == "" || c.invitation != "" && c.invitation != prev.Credential.ID {
			return errors.New("identiteit hoort bij een andere verbinding of rol")
		}
		c.cred = prev.Credential
		return nil
	}
	var body []byte
	var e error
	if code == "-" {
		body, e = io.ReadAll(io.LimitReader(os.Stdin, 129))
	} else {
		st, err := os.Lstat(code)
		if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 128 {
			return errors.New("kies een afgeschermd bestand met een eenmalige code")
		}
		body, e = os.ReadFile(code)
	}
	if e != nil || len(body) > 128 || len(body) == 0 {
		return errors.New("koppelcode onleesbaar")
	}
	if e = os.MkdirAll(filepath.Dir(state), 0700); e != nil {
		return e
	}
	sha, e := executableHash()
	if e != nil {
		return errors.New("werkend programma kon niet worden gecontroleerd")
	}
	f, e := os.OpenFile(state, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	pair := contract.Pair{Browser: c.contractID, Binary: sha, Invitation: c.invitation, Native: c.native, Code: strings.TrimSpace(string(body)), Role: c.role, Schema: contract.Schema, Version: contract.WorkerVersion}
	if e = c.post(ctx, "pair", pair, &c.cred); e != nil {
		os.Remove(state)
		return e
	}
	if c.cred.ID == "" || c.cred.Token == "" || c.invitation != "" && c.cred.ID != c.invitation {
		os.Remove(state)
		return errors.New("onverwachte workeridentiteit")
	}
	if _, e = f.Write(artifact.JSON(saved{URL: c.base, Role: c.role, Credential: c.cred, Browser: c.contractID})); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if code == "-" {
		return nil
	}
	return os.Remove(code)
}
func (c *client) pulse(ctx context.Context, l *contract.Lease) error {
	return c.post(ctx, "pulse", contract.Pulse{Schema: contract.Schema, Ready: true, Running: l}, nil)
}
func (c *client) execute(ctx context.Context, in contract.Claim) error {
	if in.Schema != contract.Schema || !in.Until.After(time.Now()) || in.Grant == "" {
		return revoked
	}
	if !slices.Contains(map[string][]string{"maker": {"analyse", "implementatie"}, "ci": {"bouw", "verificatie", "inspectie"}, "audit": {"review", "advies"}}[c.role], in.Kind) {
		return revoked
	}
	job, cancel := context.WithDeadline(ctx, in.Until)
	defer cancel()
	if err := c.pulse(job, &in.Lease); err != nil {
		return err
	}
	if in.Delegate && in.Kind == "analyse" {
		tools := broker.Client{Origin: c.base, HTTP: c.http, Lease: in.Lease}
		_, e := tools.Execute(job, "request_agent", artifact.JSON(map[string]any{"task": "Inventariseer de bronbestanden", "provider": "lokaal", "role": "audit", "commit": in.SHA, "budget": 0}), "extra-bronadvies")
		if e == nil {
			slog.Info("Bronadvies aangevraagd", "taak", in.Job)
		}
		return e
	}
	result := worker.Run(in)
	if in.Browser != "" && result.Fault == "" {
		if c.browser == nil || in.Kind != "review" || in.Browser != c.contractID {
			return revoked
		}
		b, err := c.browser.Inspect(job, in)
		if err != nil {
			result.Summary = "Browserproef niet uitgevoerd. Controleer de bestanden en de afscherming van de worker."
			result.Fault = "TEST_FAILED"
			result.Checks = append(result.Checks, contract.Check{Name: "playwright", Status: "BLOCKED", Detail: result.Summary})
		} else {
			check, ok := b.Summary()
			if !ok {
				return revoked
			}
			result.Browser = b
			result.Checks = append(result.Checks, check)
			result.Summary = check.Detail
			if check.Status != "PASS" {
				result.Fault = "TEST_FAILED"
			}
		}
	}
	if job.Err() != nil {
		return job.Err()
	}
	if err := c.post(job, "result", result, nil); err != nil {
		return err
	}
	slog.Info("Taak verwerkt", "soort", in.Kind, "taak", in.Job, "foutcategorie", result.Fault)
	return nil
}
func (c *client) loop(ctx context.Context) error {
	delay := 450 * time.Millisecond
	tick := time.NewTimer(0)
	defer tick.Stop()
	var next, probeAt time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		var e error
		if !time.Now().Before(next) {
			e = c.pulse(ctx, nil)
			if e == nil {
				next = time.Now().Add(8 * time.Second)
			}
		}
		if e == nil && c.probe != nil && !time.Now().Before(probeAt) {
			e = c.probe(ctx, c)
			probeAt = time.Now().Add(2 * time.Second)
		}
		if e == nil {
			var res struct {
				Claim *contract.Claim `json:"claim"`
			}
			e = c.post(ctx, "claim", struct{}{}, &res)
			if e == nil && res.Claim != nil {
				e = c.execute(ctx, *res.Claim)
				if errors.Is(e, revoked) {
					next = time.Time{}
					e = nil
				}
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(e, revoked) {
			return e
		}
		if e != nil {
			slog.Warn("Tijdelijke onderbreking. Taaklease blijft begrensd.")
			delay = min(delay*2, 8*time.Second)
		} else {
			delay = 550 * time.Millisecond
		}
		tick.Reset(delay)
	}
}
func run() error {
	base := flag.String("url", "https://localhost:8443", "TLS-adres van de beheerlaag")
	ca := flag.String("ca", "", "PEM-bestand met gecontroleerd CA- of installatiecertificaat")
	state := flag.String("state", "", "Afgeschermd bestand voor de workeridentiteit")
	invitation := flag.String("invitation", "", "Beperk een koppeling tot deze uitnodiging")
	code := flag.String("code-file", "", "Afgeschermd codebestand of - voor standaardinvoer")
	role := flag.String("role", "", "maker, ci of audit")
	chrome := flag.String("browsermap", "", "Afzonderlijke Chromium-map voor de rol audit")
	core := flag.String("playwrightmap", "", "Map met de bijbehorende Playwright-kern")
	flag.Parse()
	u, e := url.Parse(*base)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || *state == "" || !slices.Contains([]string{"maker", "ci", "audit"}, *role) {
		return errors.New("ongeldige workerinstellingen")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13}
	if *ca != "" {
		b, e := os.ReadFile(*ca)
		if e != nil {
			return errors.New("certificaat onleesbaar")
		}
		cfg.RootCAs = x509.NewCertPool()
		if !cfg.RootCAs.AppendCertsFromPEM(b) {
			return errors.New("onbekend certificaat")
		}
	}
	c := client{invitation: *invitation, http: &http.Client{Transport: &http.Transport{TLSClientConfig: cfg, MaxConnsPerHost: 2}, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, base: *base, role: *role}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	demo := artifact.Files{"lds.project.json": string(artifact.JSON(artifact.Recipe())), "index.html": "<title>Proef</title><h1>Proef</h1>"}
	b, err := worker.Build(demo)
	if err != nil {
		return err
	}
	files, err := artifact.Unpack(b)
	if err != nil {
		return err
	}
	if _, err = worker.Inspect(files); err != nil {
		return err
	}
	if *chrome != "" || *core != "" {
		if *role != "audit" || *chrome == "" || *core == "" {
			return errors.New("browsercontrole vereist de rol audit en beide programmamappen")
		}
		dir, err := filepath.Abs(filepath.Dir(*state))
		if err != nil {
			return err
		}
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		c.browser, err = browserprobe.New(*chrome, *core, dir)
		if err != nil {
			return err
		}
		c.contractID = contract.BrowserContract()
	}
	cleanup, err := initProbe(&c)
	if err != nil {
		return err
	}
	defer cleanup()
	if e = c.pair(ctx, *state, *code); e != nil {
		return e
	}
	slog.Info("Worker gekoppeld", "rol", *role, "versie", contract.WorkerVersion)
	return c.loop(ctx)
}

// Controleer de aparte browseromgeving met een vaste, zelf gebouwde pagina.
// Deze proef koppelt geen worker, leest geen project en maakt geen sessie.
func testBrowser(args []string) error {
	if len(args) != 2 || !filepath.IsAbs(os.Getenv("TMPDIR")) {
		return errors.New("geef de browsermap en de Playwright-map op in een eigen tijdelijke omgeving")
	}
	engine, err := browserprobe.New(args[0], args[1], os.Getenv("TMPDIR"))
	if err != nil {
		return err
	}
	in := contract.Claim{Schema: contract.Schema, Kind: "review", Name: "Browsercontrole", Prompt: "Controle voor de eerste opdracht.", Recipe: "pagina", Files: artifact.Files{"lds.project.json": string(artifact.JSON(artifact.Recipe()))}, SHA: strings.Repeat("a", 40)}
	in.Files, err = worker.Generate(in)
	if err != nil {
		return err
	}
	in.Artifact, err = worker.Build(in.Files)
	if err != nil {
		return err
	}
	in.Digest = artifact.Hash(in.Artifact)
	proof, err := engine.Inspect(context.Background(), in)
	if err != nil {
		return errors.New("de afgeschermde browser kon de testpagina niet bedienen. Controleer de Linux-bibliotheken en gebruikersnaamruimten")
	}
	resultaat, ok := proof.Summary()
	if !ok || resultaat.Status != "PASS" || proof.Digest != in.Digest || proof.Commit != in.SHA {
		return errors.New("de proef op telefoon en computer is onvolledig")
	}
	fmt.Printf("Playwright %s en Chromium %s · afgeschermde proef op twee schermmaten uitgevoerd\n", proof.Playwright, proof.Version)
	return nil
}

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "browserproef" {
		if err := testBrowser(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "Browserproef geweigerd.", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(contract.WorkerVersion)
		return
	}
	if err := run(); err != nil {
		slog.Error("Worker gestopt", "reden", err.Error())
		os.Exit(1)
	}
}
