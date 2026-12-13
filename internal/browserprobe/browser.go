// Package browserprobe bedient uitsluitend de drie ingebouwde webrecepten.
// Het testproces heeft geen toegang tot de workeridentiteit of de beheer-API.
package browserprobe

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/worker"
)

type Engine struct{ chrome, core, temp string }

func tree(dir, want string) error {
	if !filepath.IsAbs(dir) || dir == "/" || filepath.Clean(dir) != dir {
		return errors.New("een absolute programmamap is vereist")
	}
	var files []string
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0022 != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return errors.New("browsermap bevat een koppeling of onveilige rechten")
		}
		if info.IsDir() {
			return nil
		}
		files = append(files, path)
		if len(files) > 500 {
			return errors.New("onverwacht veel browserbestanden")
		}
		return nil
	}); err != nil {
		return err
	}
	slices.Sort(files)
	total := sha256.New()
	for _, path := range files {
		f, e := os.Open(path)
		if e != nil {
			return e
		}
		h := sha256.New()
		_, e = io.Copy(h, f)
		f.Close()
		if e != nil {
			return e
		}
		fmt.Fprintf(total, "%s\x00%x\n", path[len(dir)+1:], h.Sum(nil))
	}
	if fmt.Sprintf("%x", total.Sum(nil)) != want {
		return errors.New("bestanden wijken af van de vastgelegde browser of Playwright")
	}
	return nil
}

func New(chrome, core, temp string) (*Engine, error) {
	e := &Engine{chrome, core, temp}
	if !filepath.IsAbs(temp) {
		return nil, errors.New("tijdelijke browserwerkmap ontbreekt")
	}
	if err := e.check(); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *Engine) check() error {
	if e == nil {
		return errors.New("geen browseromgeving")
	}
	for _, p := range []string{"/usr/bin/bwrap", "/usr/bin/node"} {
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
			return errors.New("Bubblewrap of Node ontbreekt")
		}
	}
	if err := tree(e.chrome, contract.ChromiumTree); err != nil {
		return err
	}
	return tree(e.core, contract.PlaywrightTree)
}

func (e *Engine) run(ctx context.Context, recipe, html string) (*contract.BrowserProof, error) {
	if err := e.check(); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(e.temp, "scherm-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	script := filepath.Join(work, "controle.mjs")
	if err := os.WriteFile(script, []byte(contract.BrowserScript), 0600); err != nil {
		return nil, err
	}
	dir := filepath.Join(work, "werk")
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	args := []string{"--unshare-all", "--die-with-parent", "--new-session", "--cap-drop", "ALL", "--clearenv",
		"--ro-bind", "/usr", "/usr", "--symlink", "usr/bin", "/bin", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64",
		"--ro-bind", "/etc/ld.so.cache", "/etc/ld.so.cache", "--ro-bind", "/etc/fonts", "/etc/fonts", "--dev", "/dev", "--proc", "/proc",
		"--ro-bind", e.chrome, "/browser", "--ro-bind", e.core, "/node_modules/playwright-core", "--ro-bind", script, "/controle.mjs",
		"--bind", dir, "/werk", "--chdir", "/werk", "--symlink", "/werk", "/tmp",
		"--setenv", "PATH", "/usr/bin:/bin", "--setenv", "HOME", "/werk", "--setenv", "TMPDIR", "/werk", "--setenv", "LANG", "C.UTF-8",
		"/usr/bin/node", "/controle.mjs"}
	cmd := exec.CommandContext(ctx, "/usr/bin/bwrap", args...)
	cmd.Dir = work
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "TMPDIR=" + dir}
	cmd.Stdin = bytes.NewReader(artifact.JSON(map[string]string{"html": html, "recipe": recipe}))
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var raw struct {
		Version string                   `json:"version"`
		Screens []contract.BrowserScreen `json:"screens"`
	}
	if len(out) > 3<<20 || json.Unmarshal(out, &raw) != nil {
		return nil, errors.New("ongeldig browserantwoord")
	}
	return &contract.BrowserProof{Version: raw.Version, Screens: raw.Screens, Recipe: recipe, Contract: contract.BrowserContract(), Playwright: contract.CoreVersion}, nil
}

// Het importprofiel en bestanden buiten de vaste indexpagina worden nooit
// aan de browser doorgegeven, ook niet via een foutief toegewezen taak.
func (e *Engine) Inspect(ctx context.Context, in contract.Claim) (*contract.BrowserProof, error) {
	if in.Kind != "review" || contract.BrowserSteps(in.Recipe) == nil || artifact.Hash(in.Artifact) != in.Digest {
		return nil, errors.New("geen toetsbaar pakket")
	}
	body, err := artifact.Unpack(in.Artifact)
	if err != nil {
		return nil, err
	}
	known, err := worker.Generate(in)
	if err != nil || known["index.html"] != body["index.html"] {
		return nil, errors.New("alleen het gecontroleerde recept mag in de browser starten")
	}
	proof, err := e.run(ctx, in.Recipe, body["index.html"])
	if err != nil {
		return nil, err
	}
	proof.Commit = in.SHA
	proof.Digest = in.Digest
	if _, ok := proof.Summary(); !ok {
		return nil, errors.New("onvolledige browsercontrole")
	}
	return proof, nil
}
