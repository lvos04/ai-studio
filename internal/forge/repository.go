package forge

import (
	"context"
	"errors"
	"fmt"

	"regexp"
	"strconv"
	"strings"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/gitstore"
)

type Overview struct {
	Project   string   `json:"project"`
	Private   bool     `json:"private"`
	Main      string   `json:"main"`
	Branch    string   `json:"branch"`
	Tip       string   `json:"tip"`
	Protected bool     `json:"protected"`
	Approvals int      `json:"required_approvals"`
	Checks    []string `json:"required_checks"`
}

var studioBranch = regexp.MustCompile(`^(main|lds/[0-9a-f]{24}/[0-9a-f]{24}/[1-3])$`)

func (c *Client) Overview(ctx context.Context, id, ref string) (Overview, error) {
	var o Overview
	if !safeID.MatchString(id) || !studioBranch.MatchString(ref) {
		return o, gitstore.ErrConflict
	}
	p := c.path(id)
	var repo Repo
	if e := c.api(ctx, "GET", p, nil, &repo); e != nil {
		return o, e
	}
	if repo.Name != "lds-"+id || repo.Description != "LDS/"+id || !repo.Private {
		return o, gitstore.ErrConflict
	}
	var rule struct {
		Approvals int      `json:"required_approvals"`
		Push      bool     `json:"enable_push"`
		Checks    bool     `json:"enable_status_check"`
		Admins    bool     `json:"apply_to_admins"`
		Required  []string `json:"status_check_contexts"`
	}
	if e := c.api(ctx, "GET", p+"/branch_protections/main", nil, &rule); e != nil {
		return o, e
	}
	main, e := c.Tip(ctx, id, "main")
	if e != nil {
		return o, e
	}
	tip := main
	if ref != "main" {
		tip, e = c.Tip(ctx, id, ref)
		if e != nil {
			return o, e
		}
	}
	o = Overview{Project: id, Private: true, Main: main, Branch: ref, Tip: tip, Approvals: rule.Approvals}
	for _, check := range rule.Required {
		if check == "lds/ci" {
			o.Checks = append(o.Checks, check)
		}
	}
	o.Protected = !rule.Push && rule.Admins && rule.Approvals > 0 && rule.Checks && len(o.Checks) > 0
	return o, nil
}

type Ticket struct {
	ID      string
	Project string
	SHA     string
	Title   string
	Body    string
	Closed  bool
	Number  int64
}
type issue struct {
	Number int64     `json:"number"`
	Title  string    `json:"title"`
	Body   string    `json:"body"`
	State  string    `json:"state"`
	Pull   *struct{} `json:"pull_request"`
}

// EnsureTicket zoekt bij hervatting eerst de eigen markering. Nooit een
// afwijkend issue overschrijven of een samenvoegverzoek aanmaken.
func (c *Client) EnsureTicket(ctx context.Context, t Ticket) (int64, error) {
	if !safeID.MatchString(t.Project) || !safeID.MatchString(t.ID) || !hash.MatchString(t.SHA) || !artifact.SafeText(t.Title, 100) || !artifact.SafeText(t.Body, 1500) || t.Number < 0 {
		return 0, gitstore.ErrConflict
	}
	p := c.path(t.Project) + "/issues"
	marker := "LDS-" + t.ID
	body := t.Body + "\n\n" + marker + " · commit " + t.SHA
	state := "open"
	if t.Closed {
		state = "closed"
	}
	match := func(i issue) bool { return i.Number > 0 && i.Pull == nil && i.Title == t.Title && i.Body == body }
	number := t.Number
	if number == 0 {
		// Geen afhankelijkheid van de asynchrone zoekindex bij hervatting.
		var existing []issue
		for page := 1; page <= 6; page++ {
			var batch []issue
			if e := c.api(ctx, "GET", p+"?state=all&type=issues&limit=50&page="+strconv.Itoa(page), nil, &batch); e != nil {
				return 0, e
			}
			existing = append(existing, batch...)
			if len(batch) == 0 {
				break
			}
			if page == 6 {
				return 0, errors.New("onvolledige lijst van meldingen")
			}
		}
		for _, i := range existing {
			if !strings.Contains(i.Body, marker) {
				continue
			}
			if !match(i) || number != 0 {
				return 0, gitstore.ErrConflict
			}
			number = i.Number
		}
		if number == 0 {
			var made issue
			if e := c.api(ctx, "POST", p, map[string]any{"title": t.Title, "body": body}, &made); e != nil {
				return 0, e
			}
			if !match(made) {
				return 0, gitstore.ErrConflict
			}
			number = made.Number
		}
	}
	var found issue
	route := p + "/" + strconv.FormatInt(number, 10)
	if e := c.api(ctx, "GET", route, nil, &found); e != nil {
		return 0, e
	}
	if !match(found) || found.Number != number {
		return 0, gitstore.ErrConflict
	}
	if found.State != state {
		if t.Number == 0 {
			return 0, gitstore.ErrConflict
		}
		if e := c.api(ctx, "PATCH", route, map[string]string{"state": state}, nil); e != nil {
			return 0, e
		}
		if e := c.api(ctx, "GET", route, nil, &found); e != nil {
			return 0, e
		}
	}
	if !match(found) || found.Number != number || found.State != state {
		return 0, fmt.Errorf("melding niet bevestigd: %w", gitstore.ErrConflict)
	}
	return number, nil
}
