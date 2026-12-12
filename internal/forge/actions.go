package forge

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/gitstore"
)

// Proef gebruikt uitsluitend een vast vooraf gecontroleerd recept. Noch een
// import noch een taakomschrijving kan opdrachten voor deze pipeline leveren.
func Proef(id string) string {
	if !safeID.MatchString(id) {
		return ""
	}
	return fmt.Sprintf(`name: Controle van de toegewezen runner
on:
  push:
    branches:
      - lds-proef-%s
permissions:
  contents: read
jobs:
  controle:
    runs-on: lds-%s
    timeout-minutes: 1
    steps:
      - name: Controleer lokale verwerking en verwijder het proefbestand
        shell: sh
        run: |
          set -eu
          umask 077
          printf '%%s' '%s' > controle.txt
          printf '%%s  controle.txt\n' '%s' | sha256sum -c -
          rm controle.txt
          test ! -f controle.txt
`, id, id, id, artifact.Hash([]byte(id)))
}
func (c *Client) Smoke(ctx context.Context, project, id string) (string, error) {
	if !safeID.MatchString(project) || !safeID.MatchString(id) {
		return "", errors.New("ongeldig runnerproject")
	}
	if _, e := c.Probe(ctx); e != nil {
		return "", e
	}
	branch := "lds-proef-" + id
	body := Proef(id)
	path := c.path(project) + "/contents/.forgejo/workflows/lds-proef.yaml"
	var existing struct {
		Content string
		SHA     string `json:"last_commit_sha"`
	}
	e := c.api(ctx, "GET", path+"?ref="+branch, nil, &existing)
	if errors.Is(e, httpError(404)) {
		var result struct{ Commit struct{ SHA string } }
		err := c.api(ctx, "POST", path, map[string]any{
			"message": "Controleer de eenmalige projectrunner\n\n" + gitstore.CommitTrailer,
			"branch":  "main", "new_branch": branch, "content": base64.StdEncoding.EncodeToString([]byte(body)),
		}, &result)
		if err != nil {
			return "", fmt.Errorf("proefbranch aanmaken: %w", err)
		}
		if !hash.MatchString(result.Commit.SHA) {
			return "", errors.New("geen proefcommit")
		}
		e = c.api(ctx, "GET", path+"?ref="+branch, nil, &existing)
	}
	if e != nil {
		return "", e
	}
	raw, e := base64.StdEncoding.DecodeString(existing.Content)
	if e != nil || string(raw) != body {
		return "", gitstore.ErrConflict
	}
	tip, e := c.Tip(ctx, project, branch)
	if e != nil || !hash.MatchString(tip) || tip != existing.SHA {
		return "", gitstore.ErrConflict
	}
	return tip, nil
}

type SmokeRun struct {
	ID       int64  `json:"id"`
	SHA      string `json:"commit_sha"`
	Status   string `json:"status"`
	Workflow string `json:"workflow_id"`
}

func (c *Client) SmokeStatus(ctx context.Context, project, sha string) (SmokeRun, error) {
	if !safeID.MatchString(project) || !hash.MatchString(sha) {
		return SmokeRun{}, errors.New("ongeldig proefdoel")
	}
	var list struct {
		Runs []SmokeRun `json:"workflow_runs"`
	}
	if err := c.api(ctx, "GET", c.path(project)+"/actions/runs?head_sha="+sha+"&limit=10", nil, &list); err != nil {
		return SmokeRun{}, err
	}
	for _, r := range list.Runs {
		if r.SHA == sha && r.ID > 0 && r.Workflow == "lds-proef.yaml" {
			return r, nil
		}
	}
	return SmokeRun{Status: "pending"}, nil
}

// Het transport laat alleen de officiële service van de runner door. De studio
// voegt nooit zijn eigen Forgejo-rechten toe aan aanvragen van een worker.
func ActionRoute(path string) bool {
	name, ok := strings.CutPrefix(path, "/api/actions/runner.v1.RunnerService/")
	return ok && slices.Contains([]string{"Declare", "FetchTask", "UpdateTask", "UpdateLog", "Ping", "FetchTaskVersion"}, name)
}
func (c *Client) Forward(w http.ResponseWriter, r *http.Request, path string) error {
	if r.Method != "POST" || !ActionRoute(path) || r.URL.RawQuery != "" {
		return errors.New("niet-toegestane runneraanvraag")
	}
	data, e := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
	if e != nil || len(data) > 1<<20 {
		return errors.New("runnerbericht te groot")
	}
	req, e := http.NewRequestWithContext(r.Context(), "POST", c.Base+path, bytes.NewReader(data))
	if e != nil {
		return errors.New("ongeldige route")
	}
	req.Header = r.Header.Clone()
	for _, k := range []string{"Cookie", "X-Lds-Worker", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "Forwarded", "Host", "Origin", "Referer", "Connection", "Transfer-Encoding", "Upgrade", "Proxy-Authorization", "X-Webauth-User"} {
		req.Header.Del(k)
	}
	resp, e := c.http.Do(req)
	if e != nil {
		return errors.New("actieverbinding onderbroken")
	}
	defer resp.Body.Close()
	data, e = io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if e != nil || len(data) > 1<<20 {
		return errors.New("runnerantwoord te groot")
	}
	for _, h := range []string{"Content-Type", "Content-Encoding", "Connect-Content-Encoding", "Connect-Protocol-Version"} {
		if value := resp.Header.Get(h); value != "" {
			w.Header().Set(h, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(data)
	return nil
}

// RevokeProbe ruimt ook de registratie op wanneer de API na aanmaak is
// onderbroken en het lokale registratienummer niet meer beschikbaar is.
func (c *Client) RevokeProbe(ctx context.Context, project, id string, n int64) error {
	if !safeID.MatchString(project) || !safeID.MatchString(id) {
		return errors.New("ongeldig runnerdoel")
	}
	p := c.path(project) + "/actions/runners"
	for range 2 {
		var active []struct {
			Name      string
			ID        int64
			Ephemeral bool
		}
		if err := c.api(ctx, "GET", p, nil, &active); err != nil {
			return err
		}
		found := false
		for _, old := range active {
			if old.Name != "lds-"+id {
				continue
			}
			if !old.Ephemeral || n != 0 && old.ID != n {
				return gitstore.ErrConflict
			}
			if err := c.Revoke(ctx, project, old.ID); err != nil {
				return err
			}
			found = true
			break
		}
		if !found {
			return nil
		}
	}
	return errors.New("intrekking nog niet bevestigd")
}
