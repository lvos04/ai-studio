// Package upstream importeert alleen projectgebonden, vooraf ingestelde
// tekstbronnen. De browser levert nooit een URL, Git-opdracht of wachtwoord.
package upstream

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
)

type Source struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Base       string `json:"base"`
	Owner      string `json:"owner"`
	Repository string `json:"repository"`
	KeyFile    string `json:"key_file"`
}
type Catalog map[string]Source
type Snapshot struct {
	ID     string         `json:"id"`
	Commit string         `json:"commit"`
	Files  artifact.Files `json:"-"`
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)
var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,80}$`)
var hash = regexp.MustCompile(`^[a-f0-9]{40}$`)
var ErrConfig = errors.New("ongeldige bronconfiguratie")
var ErrAccess = errors.New("bron is niet bereikbaar of toegang is ingetrokken")
var ErrData = errors.New("geen volledige en controleerbare bronversie")
var ErrChanged = errors.New("de bronbranch is gewijzigd. Controleer de import opnieuw")

func protected(path string, max int64) ([]byte, error) {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || !filepath.IsAbs(path) || info.Mode().Perm()&0077 != 0 || info.Size() > max {
		return nil, ErrConfig
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return nil, ErrConfig
	}
	return data, nil
}
func Load(file string, lab bool) (Catalog, error) {
	raw, err := protected(file, 32768)
	if err != nil {
		return nil, err
	}
	var sources []Source
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&sources) != nil || d.Decode(new(any)) != io.EOF || len(sources) < 1 || len(sources) > 16 {
		return nil, ErrConfig
	}
	out := Catalog{}
	for _, s := range sources {
		if !idPattern.MatchString(s.ID) || !namePattern.MatchString(s.Repository) || !namePattern.MatchString(s.Owner) || !filepath.IsAbs(s.KeyFile) || artifact.Sensitive(s.Owner+"/"+s.Repository) || out[s.ID].ID != "" {
			return nil, ErrConfig
		}
		u, e := url.Parse(s.Base)
		if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || u.ForceQuery || u.Opaque != "" {
			return nil, ErrConfig
		}
		local := lab && u.Scheme == "http" && u.Hostname() == "localhost" && u.Port() != ""
		if !local && u.Scheme != "https" {
			return nil, ErrConfig
		}
		switch s.Kind {
		case "forgejo":
		case "github":
			if !local && s.Base != "https://api.github.com" {
				return nil, ErrConfig
			}
		default:
			return nil, ErrConfig
		}
		out[s.ID] = s
	}
	return out, nil
}

type reader struct {
	source Source
	key    string
	client http.Client
}

func (s Source) open() (*reader, error) {
	b, e := protected(s.KeyFile, 256)
	if e != nil {
		return nil, ErrAccess
	}
	token := strings.TrimSpace(string(b))
	if len(token) < 16 || strings.ContainsAny(token, "\n\r \t") {
		return nil, ErrAccess
	}
	return &reader{source: s, key: token, client: http.Client{Transport: &http.Transport{DisableCompression: true, MaxConnsPerHost: 1}, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (r *reader) get(ctx context.Context, suffix string, out any) error {
	s := r.source
	base := s.Base
	if s.Kind == "forgejo" {
		base += "/api/v1"
	}
	req, e := http.NewRequestWithContext(ctx, "GET", base+"/repos/"+s.Owner+"/"+s.Repository+suffix, nil)
	if e != nil {
		return ErrConfig
	}
	if s.Kind == "github" {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
		req.Header.Set("Authorization", "Bearer "+r.key)
	} else {
		req.Header.Set("Authorization", "token "+r.key)
	}
	resp, e := r.client.Do(req)
	if e != nil {
		return ErrAccess
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ErrAccess
	}
	data, e := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if e != nil || len(data) > 1<<20 || json.Unmarshal(data, out) != nil {
		return ErrData
	}
	return nil
}
func (r *reader) head(ctx context.Context) (string, error) {
	var branch struct {
		Name   string
		Commit struct{ ID, SHA string }
	}
	if e := r.get(ctx, "/branches/main", &branch); e != nil {
		return "", e
	}
	sha := branch.Commit.ID
	if r.source.Kind == "github" {
		sha = branch.Commit.SHA
	}
	if branch.Name != "main" || !hash.MatchString(sha) {
		return "", ErrData
	}
	return sha, nil
}
func (s Source) Check(ctx context.Context) (string, error) {
	r, e := s.open()
	if e != nil {
		return "", e
	}
	defer r.client.CloseIdleConnections()
	return r.head(ctx)
}

type item struct {
	Path, Type, Mode, SHA string
	Size                  int
}
type tree struct {
	SHA       string
	Truncated bool
	Tree      []item
	Total     int `json:"total_count"`
}

// Download vraagt alleen main op. Na inspectie van de hele boom volgen
// uitsluitend de benodigde blobs. SHA-1 wordt alleen als Git-object-ID gebruikt.
func (s Source) Download(ctx context.Context, commit string) (Snapshot, error) {
	var empty Snapshot
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	r, e := s.open()
	if e != nil {
		return empty, e
	}
	defer r.client.CloseIdleConnections()
	ref, e := r.head(ctx)
	if e != nil {
		return empty, e
	}
	if ref != commit {
		return empty, ErrChanged
	}
	type root struct{ SHA string }
	var response struct {
		SHA    string
		Tree   root
		Commit struct{ Tree root }
	}
	if e = r.get(ctx, "/git/commits/"+ref, &response); e != nil {
		return empty, e
	}
	top := response.Tree.SHA
	if s.Kind == "forgejo" {
		top = response.Commit.Tree.SHA
	}
	if response.SHA != ref || !hash.MatchString(top) {
		return empty, ErrData
	}
	var entries tree
	if e = r.get(ctx, "/git/trees/"+top+"?recursive=1", &entries); e != nil {
		return empty, e
	}
	if entries.SHA != top || entries.Truncated || entries.Total > len(entries.Tree) || len(entries.Tree) > 2*artifact.MaxFiles {
		return empty, ErrData
	}
	files := artifact.Files{}
	total := 0
	for _, v := range entries.Tree {
		if !artifact.SafePath(v.Path) || !hash.MatchString(v.SHA) {
			return empty, ErrData
		}
		if v.Type == "tree" && (v.Mode == "040000" || v.Mode == "40000") {
			continue
		}
		if v.Type != "blob" || v.Mode != "100644" || v.Size < 0 || v.Size > artifact.MaxFile {
			return empty, ErrData
		}
		if _, ok := files[v.Path]; ok {
			return empty, ErrData
		}
		total += v.Size
		files[v.Path] = ""
	}
	if total > artifact.MaxInput || files.Validate() != nil {
		return empty, ErrData
	}
	for _, v := range entries.Tree {
		if v.Type != "blob" {
			continue
		}
		var blob struct {
			SHA, Content, Encoding string
			Size                   int
		}
		if e = r.get(ctx, "/git/blobs/"+v.SHA, &blob); e != nil {
			return empty, e
		}
		if blob.Size != v.Size || blob.SHA != v.SHA || blob.Encoding != "base64" {
			return empty, ErrData
		}
		data, e := base64.StdEncoding.DecodeString(blob.Content)
		if e != nil || len(data) != v.Size {
			return empty, ErrData
		}
		h := sha1.New()
		fmt.Fprintf(h, "blob %d%c", len(data), 0)
		h.Write(data)
		if hex.EncodeToString(h.Sum(nil)) != v.SHA {
			return empty, ErrData
		}
		files[v.Path] = string(data)
	}
	if e = files.Validate(); e != nil {
		return empty, e
	}
	end, e := r.head(ctx)
	if e != nil {
		return empty, e
	}
	if end != ref {
		return empty, ErrChanged
	}
	return Snapshot{ID: s.ID, Commit: commit, Files: files}, nil
}
