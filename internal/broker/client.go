package broker

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

type Session struct {
	Origin      string         `json:"origin"`
	Certificate string         `json:"certificate"`
	Lease       contract.Lease `json:"lease"`
}
type Client struct {
	HTTP   *http.Client
	Origin string
	Lease  contract.Lease
}

var refused = errors.New("geen geldige taakbevoegdheid")

func Open(path string) (*Client, error) {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 16384 {
		return nil, refused
	}
	b, e := os.ReadFile(path)
	var s Session
	if e != nil || json.Unmarshal(b, &s) != nil || len(s.Lease.Job) != 24 || len(s.Lease.Grant) != 43 || s.Lease.Fence <= 0 || !s.Lease.Until.After(time.Now()) {
		return nil, refused
	}
	u, e := url.Parse(s.Origin)
	pool := x509.NewCertPool()
	if e != nil || u.Hostname() == "" || u.User != nil || u.Scheme != "https" || u.Path != "" || u.Fragment != "" || u.RawQuery != "" || u.ForceQuery || !pool.AppendCertsFromPEM([]byte(s.Certificate)) {
		return nil, refused
	}
	client := &http.Client{Timeout: 9 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Client{HTTP: client, Origin: u.String(), Lease: s.Lease}, nil
}

func (c *Client) Execute(ctx context.Context, name string, args json.RawMessage, request string) (map[string]any, error) {
	if !Known(name) || !json.Valid(args) || len(args) > 24576 || !c.Lease.Until.After(time.Now()) || request == "" {
		return nil, refused
	}
	ctx, cancel := context.WithDeadline(ctx, c.Lease.Until)
	defer cancel()
	call := Call{Job: c.Lease.Job, Fence: c.Lease.Fence, Name: name, Arguments: args}
	req, e := http.NewRequestWithContext(ctx, "POST", c.Origin+"/v1/tools/call", bytes.NewReader(artifact.JSON(call)))
	if e != nil {
		return nil, refused
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Lease.Grant)
	req.Header.Set("Idempotency-Key", artifact.Hash(artifact.JSON([]string{call.Job, request})))
	resp, e := c.HTTP.Do(req)
	if e != nil {
		return nil, refused
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, refused
	}
	var result map[string]any
	if json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&result) != nil || result == nil {
		return nil, refused
	}
	return result, nil
}
