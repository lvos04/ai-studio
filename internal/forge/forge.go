// Package forge is de versiegebonden Forgejo-adapter. Alleen de beheerder
// kan bij het starten de basis-URL en het lokale tokenbestand aanwijzen.
package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/gitstore"
	"studio.local/lds/internal/privatefile"
)

type Client struct {
	Base, User string
	token      string
	http       *http.Client
}
type Runner struct {
	ID    int64  `json:"id"`
	UUID  string `json:"uuid"`
	Token string `json:"token"`
}
type Repo struct {
	ID          int64  `json:"id"`
	Private     bool   `json:"private"`
	Name        string `json:"name"`
	Description string `json:"description"`
}
type Branch struct {
	Commit struct {
		ID string `json:"id"`
	} `json:"commit"`
}
type httpError int

func (e httpError) Error() string { return fmt.Sprintf("Forgejo antwoordde met HTTP %d", int(e)) }

var safeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{1,63}$`)
var safeID = regexp.MustCompile(`^[0-9a-f]{24}$`)

func New(base, user, file string) (*Client, error) {
	u, e := url.Parse(strings.TrimSuffix(base, "/"))
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || !safeName.MatchString(user) || (u.Scheme != "https" && !(u.Scheme == "http" && u.Hostname() == "localhost")) {
		return nil, errors.New("ongeldig Forgejo-adres of serviceaccount")
	}
	token, e := privatefile.Read(file, false)
	if e != nil || len(bytes.TrimSpace(token)) < 16 {
		return nil, errors.New("Forgejo-sleutel niet beschikbaar")
	}
	return &Client{u.String(), user, strings.TrimSpace(string(token)), &http.Client{Transport: &http.Transport{MaxConnsPerHost: 5}, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) api(ctx context.Context, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(artifact.JSON(body))
	}
	return c.exchange(ctx, method, path, "application/json", r, out)
}
func (c *Client) exchange(ctx context.Context, method, path, typ string, r io.Reader, out any) error {
	req, e := http.NewRequestWithContext(ctx, method, c.Base+"/api/v1/"+path, r)
	if e != nil {
		return errors.New("ongeldige Forgejo-aanvraag")
	}
	req.Header.Set("Authorization", "token "+c.token)
	req.Header.Set("Content-Type", typ)
	res, e := c.http.Do(req)
	if e != nil {
		return errors.New("Forgejo is niet bereikbaar")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return httpError(res.StatusCode)
	}
	if out == nil {
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return nil
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out); e != nil {
		return errors.New("onbekend Forgejo-antwoord")
	}
	return nil
}
func (c *Client) Probe(ctx context.Context) (string, error) {
	var v struct {
		Version string `json:"version"`
	}
	if e := c.api(ctx, "GET", "version", nil, &v); e != nil {
		return "", e
	}
	if strings.Split(v.Version, "+")[0] != "15.0.13" {
		return "", errors.New("Forgejo-versie valt buiten het getoetste contract")
	}
	return v.Version, nil
}
func (c *Client) path(id string) string { return "repos/" + c.User + "/lds-" + id }
func (c *Client) ensure(ctx context.Context, id string) (Repo, error) {
	var r Repo
	if !safeID.MatchString(id) {
		return r, errors.New("ongeldig project")
	}
	e := c.api(ctx, "GET", c.path(id), nil, &r)
	if errors.Is(e, httpError(404)) {
		e = c.api(ctx, "POST", "user/repos", map[string]any{"name": "lds-" + id, "description": "LDS/" + id, "private": true, "default_branch": "main", "auto_init": false}, &r)
	}
	if e != nil {
		return r, e
	}
	if r.ID < 1 || !r.Private || r.Name != "lds-"+id || r.Description != "LDS/"+id {
		return r, errors.New("eigendom van Forgejo-repository niet bevestigd")
	}
	return r, nil
}
func (c *Client) Tip(ctx context.Context, id, ref string) (string, error) {
	if !safeID.MatchString(id) {
		return "", errors.New("ongeldig project")
	}
	var b Branch
	e := c.api(ctx, "GET", c.path(id)+"/branches/"+url.PathEscape(ref), nil, &b)
	return b.Commit.ID, e
}
func (c *Client) protect(ctx context.Context, id string) error {
	p := c.path(id) + "/branch_protections"
	var rule struct {
		Approvals int  `json:"required_approvals"`
		Push      bool `json:"enable_push"`
		Checks    bool `json:"enable_status_check"`
		Admins    bool `json:"apply_to_admins"`
	}
	e := c.api(ctx, "GET", p+"/main", nil, &rule)
	if errors.Is(e, httpError(404)) {
		e = c.api(ctx, "POST", p, map[string]any{"rule_name": "main", "branch_name": "main", "enable_push": false, "required_approvals": 1, "enable_status_check": true, "status_check_contexts": []string{"lds/ci"}, "block_on_rejected_reviews": true, "dismiss_stale_approvals": true, "apply_to_admins": true}, nil)
		if e == nil {
			e = c.api(ctx, "GET", p+"/main", nil, &rule)
		}
	}
	if e != nil {
		return e
	}
	if rule.Push || rule.Approvals < 1 || !rule.Checks || !rule.Admins {
		return errors.New("branchbescherming is onvoldoende")
	}
	return nil
}
func (c *Client) Sync(ctx context.Context, store gitstore.Store, id, ref, sha string) error {
	if _, e := c.Probe(ctx); e != nil {
		return e
	}
	if _, e := c.ensure(ctx, id); e != nil {
		return e
	}
	got, e := c.Tip(ctx, id, ref)
	if e != nil && !errors.Is(e, httpError(404)) {
		return e
	}
	if got != "" && got != sha {
		return gitstore.ErrConflict
	}
	if got == "" {
		if err := store.Push(ctx, id, ref, sha, c.Base+"/"+c.User+"/lds-"+id+".git", c.User, c.token); err != nil {
			return err
		}
	}
	if err := c.confirmRef(ctx, id, ref, sha); err != nil {
		return err
	}
	// Ook bescherming is een harde voorwaarde, los van de push en de SHA.
	if e := c.protect(ctx, id); e != nil {
		return fmt.Errorf("bevestiging branchbescherming: %w", e)
	}
	return nil
}

// De branch-API kan vlak na een push nog een 404 geven. Wacht uitsluitend
// op zichtbaarheid van dezelfde commit. Een afwijkende SHA blokkeert direct.
func (c *Client) confirmRef(ctx context.Context, id, ref, sha string) error {
	for i := 0; i <= 12; i++ {
		got, err := c.Tip(ctx, id, ref)
		if err == nil {
			if got != sha || !hash.MatchString(got) {
				return gitstore.ErrConflict
			}
			return nil
		}
		if !errors.Is(err, httpError(404)) || i == 12 {
			return fmt.Errorf("Forgejo-referentie ontbreekt: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(min(500, 100<<i)) * time.Millisecond):
		}
	}
	return gitstore.ErrConflict
}
func (c *Client) Register(ctx context.Context, project, id string, ephemeral bool) (Runner, error) {
	var r Runner
	if !safeID.MatchString(project) || !safeID.MatchString(id) {
		return r, errors.New("ongeldige runnerscope")
	}
	if _, err := c.Probe(ctx); err != nil {
		return r, err
	}
	p := c.path(project) + "/actions/runners"
	var current []struct {
		Name string
		ID   int64
	}
	if err := c.api(ctx, "GET", p, nil, &current); err != nil {
		return r, err
	}
	for _, old := range current {
		if old.Name == "lds-"+id {
			return r, errors.New("runner bestaat al, trek de vorige registratie in")
		}
	}
	e := c.api(ctx, "POST", p, map[string]any{"name": "lds-" + id, "ephemeral": ephemeral}, &r)
	if e == nil && (r.ID < 1 || r.Token == "" || r.UUID == "") {
		return Runner{}, errors.New("ongeldige runnerregistratie")
	}
	return r, e
}
func (c *Client) Revoke(ctx context.Context, project string, n int64) error {
	if !safeID.MatchString(project) || n < 1 {
		return errors.New("ongeldige runnerscope")
	}
	err := c.api(ctx, "DELETE", c.path(project)+"/actions/runners/"+strconv.FormatInt(n, 10), nil, nil)
	if errors.Is(err, httpError(404)) {
		return nil
	}
	return err
}

// Diagnosis vertaalt fouten uit de adapter naar vaste categorieën. Een
// externe tekst, URL, autorisatieheader of pad mag nooit een logregel worden.
func Diagnosis(err error) string {
	var status httpError
	if errors.As(err, &status) {
		scope := ""
		if strings.Contains(err.Error(), "branchbescherming") {
			scope = " (bescherming)"
		}
		if strings.Contains(err.Error(), "referentie ontbreekt") {
			scope = " (referentie)"
		}
		return status.Error() + scope
	}
	if errors.Is(err, gitstore.ErrConflict) {
		return "referentieconflict"
	}
	for _, word := range []string{"Git-bewerking push", "niet bereikbaar", "branchbescherming", "onbekend Forgejo-antwoord", "eigendom", "referentie ontbreekt", "versie valt buiten", "referentie wijkt af", "upload"} {
		if strings.Contains(err.Error(), word) {
			return word
		}
	}
	return "onbekende synchronisatiefout"
}
