//go:build acties && linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/forge"
)

const binary = "/usr/local/bin/forgejo-runner"

var allowed = regexp.MustCompile(`^[0-9A-Za-z_./+=-]{9,240}$`)
var runnerID = regexp.MustCompile(`^[0-9a-f]{24}$`)

type probeState struct {
	stop func()
	id   string
}

func initProbe(c *client) (func(), error) {
	if c.role != "ci" || os.Geteuid() == 0 || os.Getenv("LDS_ISOLATED_CI") != "1" {
		return nil, errors.New("proef vereist een geïsoleerde CI-omgeving zonder beheerdersrechten")
	}
	f, err := os.Open(binary)
	if err != nil {
		return nil, errors.New("de vastgelegde runner ontbreekt")
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil || hex.EncodeToString(h.Sum(nil)) != contract.RunnerDigest {
		return nil, errors.New("afwijkende runnerbinary")
	}
	state := &probeState{}
	c.probe = state.poll
	c.native = contract.RunnerVersion
	return state.close, nil
}
func (p *probeState) close() {
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
	p.id = ""
}
func (p *probeState) poll(ctx context.Context, c *client) error {
	var out struct {
		Probe   *contract.Probe
		Pending string
	}
	if err := c.post(ctx, "probe", struct{}{}, &out); err != nil {
		return err
	}
	if out.Pending != "" && out.Pending == p.id {
		return nil
	}
	p.close()
	if out.Probe == nil {
		return nil
	}
	x := out.Probe
	if !runnerID.MatchString(x.ID) || !allowed.MatchString(x.UUID) || !allowed.MatchString(x.Token) || time.Until(x.Until) > 2*time.Minute || time.Until(x.Until) < time.Second {
		return revoked
	}
	session, cancel := context.WithDeadline(ctx, x.Until)
	done := make(chan struct{})
	p.id = x.ID
	p.stop = func() { cancel(); <-done }
	go func() {
		defer close(done)
		if err := c.startRunner(session, *x); err != nil && session.Err() == nil {
			slog.Warn("Proefdienst beëindigd.", "categorie", fmt.Sprintf("%T", err))
		}
	}()
	return nil
}

// Alleen de vaste runnerprocedure kan het tijdelijke lusadres gebruiken. De
// bestaande HTTPS-client verifieert het installatiecertificaat van de studio.
func (c *client) startRunner(ctx context.Context, reg contract.Probe) error {
	work, e := os.MkdirTemp("", "controle-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(work)
	sock, e := net.Listen("tcp4", "localhost:0")
	if e != nil {
		return e
	}
	defer sock.Close()
	url := "http://" + sock.Addr().String()
	server := &http.Server{ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16384}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !forge.ActionRoute(r.URL.Path) || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" {
			slog.Warn("Runnerprocedure buiten het afgesproken contract")
			w.WriteHeader(403)
			return
		}
		buf, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
		if err != nil || len(buf) > 1<<20 {
			w.WriteHeader(413)
			return
		}
		req, err := http.NewRequestWithContext(ctx, "POST", c.base+"/v1/ci/"+reg.ID+r.URL.Path, bytes.NewReader(buf))
		if err != nil {
			w.WriteHeader(400)
			return
		}
		req.Header = r.Header.Clone()
		req.Header.Set("X-Lds-Worker", c.cred.Token)
		res, err := c.http.Do(req)
		if err != nil {
			w.WriteHeader(502)
			return
		}
		defer res.Body.Close()
		if res.StatusCode >= 400 {
			slog.Warn("Runneroproep geweigerd", "methode", filepath.Base(r.URL.Path), "status", res.StatusCode)
		}
		for _, k := range []string{"Content-Type", "Content-Encoding", "Connect-Protocol-Version", "Connect-Content-Encoding"} {
			if v := res.Header.Get(k); v != "" {
				w.Header().Set(k, v)
			}
		}
		w.WriteHeader(res.StatusCode)
		_, _ = io.Copy(w, io.LimitReader(res.Body, 1<<20))
	})
	go func() { _ = server.Serve(sock) }()
	defer server.Close()
	data := fmt.Sprintf(`log:
  level: warn
runner:
  capacity: 1
  labels: ["lds-%s:host"]
  fetch_interval: 1s
  timeout: 1m
  shutdown_timeout: 4s
cache:
  enabled: false
container:
  docker_host: "-"
  valid_volumes: []
  privileged: false
host:
  workdir_parent: %q
server:
  connections:
    proef:
      url: %q
      uuid: %q
      token: %q
`, reg.ID, filepath.Join(work, "taak"), url, reg.UUID, reg.Token)
	if e := os.WriteFile(filepath.Join(work, "controle.yml"), []byte(data), 0600); e != nil {
		return e
	}
	p := exec.CommandContext(ctx, binary, "-c", "controle.yml", "one-job", "--wait")
	p.Dir = work
	p.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "GOMAXPROCS=1", "HOME=" + work, "TMPDIR=" + work, "NO_PROXY=localhost"}
	p.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	p.Cancel = func() error { return syscall.Kill(-p.Process.Pid, syscall.SIGTERM) }
	p.WaitDelay = 4 * time.Second
	slog.Info("Eenmalige runner gestart", "versie", contract.RunnerVersion)
	var diag diagnostic
	p.Stderr = &diag
	p.Stdout = &diag
	err := p.Run()
	if err != nil && ctx.Err() == nil {
		data := strings.ToLower(string(diag))
		reason := "onbekend"
		for _, marker := range []string{"refused", "unauthenticated", "permission denied", "not found", "unimplemented", "access denied", "connection reset", "not permitted", "unsupported", "out of memory", "read-only", "forbidden", "timeout", "certificate"} {
			if strings.Contains(data, marker) {
				reason = marker
				break
			}
		}
		code := -1
		if p.ProcessState != nil {
			code = p.ProcessState.ExitCode()
		}
		slog.Warn("Verbinding proefworker afgebroken", "oorzaak", reason, "exitcode", code)
	}
	return err
}

// Alleen voor foutclassificatie. Ruwe CLI-tekst komt nooit in een logbericht.
type diagnostic []byte

func (d *diagnostic) Write(b []byte) (int, error) {
	*d = append(*d, b[:min(16384-len(*d), len(b))]...)
	return len(b), nil
}
