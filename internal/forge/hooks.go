package forge

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

type callback struct {
	ID     int64             `json:"id"`
	Type   string            `json:"type"`
	Active bool              `json:"active"`
	Config map[string]string `json:"config"`
	Events []string          `json:"events"`
}

func (c *Client) EnsureHook(ctx context.Context, id, origin, secret string) error {
	u, e := url.Parse(origin)
	if !safeID.MatchString(id) || e != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || u.Scheme != "http" || u.Hostname() != "localhost" || u.Port() == "" || !strings.HasPrefix(c.Base, "http://localhost:") || len(secret) != 64 {
		return errors.New("alleen de interne ontvangstpoort is toegestaan")
	}
	endpoint := origin + "/v1/hooks/forgejo/" + id
	p := c.path(id) + "/hooks"
	var existing []callback
	if e = c.api(ctx, "GET", p, nil, &existing); e != nil {
		return e
	}
	verify := func(cb callback) error {
		if cb.ID < 1 || cb.Config["url"] != endpoint || cb.Config["content_type"] != "json" || !cb.Active || cb.Type != "forgejo" || len(cb.Events) != 1 || cb.Events[0] != "push" {
			return errors.New("afwijkende configuratie van de berichtendienst")
		}
		return nil
	}
	for _, h := range existing {
		if h.Config["url"] == endpoint {
			return verify(h)
		}
	}
	if len(existing) > 8 {
		return errors.New("te veel bestaande berichtendiensten")
	}
	var cb callback
	data := map[string]any{"type": "forgejo", "active": true, "events": []string{"push"}, "config": map[string]string{"url": endpoint, "secret": secret, "content_type": "json", "http_method": "POST"}}
	if e = c.api(ctx, "POST", p, data, &cb); e != nil {
		return e
	}
	return verify(cb)
}
