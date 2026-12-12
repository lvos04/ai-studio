package runtimecheck

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Een lokale, door de beheerder aangewezen executable. De beheer-API
// installeert niets en kan deze opdracht niet starten.
type Probe struct {
	Provider   string
	Executable string
}

var ErrProbe = errors.New("geen bruikbare versie- of hulpuitvoer")
var ErrList = errors.New("geen gecontroleerd overzicht van de werkruimte")
var firstVersion = regexp.MustCompile(`\bv?([0-9]{1,5}[.][0-9]{1,5}[.][0-9]{1,7})\b`)

type limited struct{ buf bytes.Buffer }

func (b *limited) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 512<<10 {
		return 0, ErrProbe
	}
	return b.buf.Write(p)
}

func (p Probe) digest() (string, error) {
	info, e := os.Lstat(p.Executable)
	if !Known(p.Provider) || !filepath.IsAbs(p.Executable) || e != nil || !info.Mode().IsRegular() || info.Size() > 768<<20 || info.Mode().Perm()&0002 != 0 {
		return "", ErrProbe
	}
	f, e := os.Open(p.Executable)
	if e != nil {
		return "", ErrProbe
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", ErrProbe
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func (p Probe) run(ctx context.Context, home string, extra []string, args ...string) ([]byte, error) {
	child, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(child, p.Executable, args...)
	// Geen login, proxyconfiguratie, shell of projectdirectory uit de omgeving.
	cmd.Dir = home
	cmd.Env = append([]string{"HOME=" + home, "USERPROFILE=" + home, "TMPDIR=" + home, "TEMP=" + home, "TMP=" + home, "PATH=/usr/bin:/bin", "XDG_CONFIG_HOME=" + home + "/.config", "XDG_DATA_HOME=" + home + "/.local/share", "XDG_CACHE_HOME=" + home + "/.cache", "CI=true", "NO_COLOR=true", "LANG=C.UTF-8", "GOMAXPROCS=2"}, extra...)
	out := limited{}
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if args[len(args)-1] == "--help" {
		cmd.Stderr = &out
	}
	cmd.WaitDelay = time.Second
	if e := cmd.Run(); e != nil || out.buf.Len() == 0 || child.Err() != nil {
		return nil, ErrProbe
	}
	return out.buf.Bytes(), nil
}

func (p Probe) Inspect(ctx context.Context) (Report, error) {
	sum, e := p.digest()
	if e != nil {
		return Report{}, e
	}
	home, e := os.MkdirTemp("", "lds-observatie-")
	if e != nil {
		return Report{}, ErrProbe
	}
	defer os.RemoveAll(home)
	v := "--version"
	args := []string{"--help"}
	switch p.Provider {
	case "multica":
		v = "version"
		args = []string{"agent", "list", "--help"}
	case "openai":
		args = []string{"exec", "--help"}
	case "opencode":
		args = []string{"run", "--help"}
	}
	raw, e := p.run(ctx, home, nil, v)
	if e != nil {
		return Report{}, ErrProbe
	}
	number := strings.TrimPrefix(firstVersion.FindString(string(raw)), "v")
	if number == "" {
		return Report{}, ErrProbe
	}
	help, e := p.run(ctx, home, nil, args...)
	if e != nil {
		return Report{}, ErrProbe
	}
	if len(args) > 1 {
		if base, e := p.run(ctx, home, nil, "--help"); e == nil {
			help = append(append(help, '\n'), base...)
		}
	}
	r := Report{Schema: Schema, Provider: p.Provider, Version: number, Platform: runtime.GOOS + "/" + runtime.GOARCH, Digest: sum, Observed: time.Now().UTC(), Hints: []string{}}
	// Alleen aanwijzingen uit de helptekst, geen bewezen functionaliteit.
	text := strings.ToLower(string(help))
	for _, hint := range Hints {
		found := false
		switch hint {
		case "headless":
			found = strings.Contains(text, "--print ") || strings.Contains(text, "non-interactive") || strings.Contains(text, "headless") || p.Provider == "opencode" && strings.Contains(text, "run ")
		case "json":
			found = strings.Contains(text, "json")
		case "image":
			found = strings.Contains(text, "--image")
		case "overview":
			found = p.Provider == "multica" && strings.Contains(text, "agent list") && strings.Contains(text, "--output")
		default:
			found = strings.Contains(text, hint)
		}
		if found {
			r.Hints = append(r.Hints, hint)
		}
	}
	if r.Validate(time.Now()) != nil {
		return Report{}, ErrProbe
	}
	return r, nil
}

// Overview leest uitsluitend aantallen. De CLI leest zelf het expliciet
// gekozen native profiel. De uitvoer bevat geen namen of accountkenmerken.
func (p Probe) Overview(ctx context.Context, r Report, profile string) (Report, error) {
	return p.overview(ctx, r, profile, nil)
}
func (p Probe) overview(ctx context.Context, r Report, profile string, labEnv []string) (Report, error) {
	info, e := os.Lstat(profile)
	if e != nil || !filepath.IsAbs(profile) || !info.IsDir() || info.Mode().Perm()&0077 != 0 || p.Provider != "multica" || r.Provider != p.Provider || r.Version != MulticaVersion || r.Validate(time.Now()) != nil {
		return Report{}, ErrList
	}
	if hash, e := p.digest(); e != nil || hash != r.Digest {
		return Report{}, ErrList
	}
	agents, e := p.run(ctx, profile, labEnv, "agent", "list", "--output", "json")
	var records []struct {
		ID string `json:"id"`
	}
	if e != nil || json.Unmarshal(agents, &records) != nil || records == nil {
		return Report{}, ErrList
	}
	for _, a := range records {
		if a.ID == "" {
			return Report{}, ErrList
		}
	}
	issues, e := p.run(ctx, profile, labEnv, "issue", "list", "--output", "json", "--limit", "25", "--fields", "id,status")
	var page struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"issues"`
		More *bool `json:"has_more"`
	}
	if e != nil || json.Unmarshal(issues, &page) != nil || page.Items == nil || page.More == nil {
		return Report{}, ErrList
	}
	for _, x := range page.Items {
		if x.ID == "" {
			return Report{}, ErrList
		}
	}
	r.Snapshot = &Snapshot{Agents: len(records), Issues: len(page.Items), More: *page.More, Lab: labEnv != nil}
	if r.Validate(time.Now()) != nil {
		return Report{}, ErrList
	}
	return r, nil
}
