package forge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/gitstore"
)

type Distribution struct {
	Project, Version, SHA, Digest string
	Archive, SBOM, Evidence       []byte
}

type asset struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Size int    `json:"size"`
	URL  string `json:"browser_download_url"`
}
type edition struct {
	ID     int64   `json:"id"`
	Title  string  `json:"name"`
	Tag    string  `json:"tag_name"`
	Body   string  `json:"body"`
	Pre    bool    `json:"prerelease"`
	Draft  bool    `json:"draft"`
	Assets []asset `json:"assets"`
}

var version = regexp.MustCompile(`^0\.1\.0-lab\.[1-9][0-9]{0,5}$`)
var hash = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Publish maakt één proefversie. Na een onderbreking worden bestaande onderdelen
// eerst teruggelezen. Afwijkende tags of bestanden worden nooit overschreven.
func (c *Client) Publish(ctx context.Context, d Distribution) (int64, error) {
	if !safeID.MatchString(d.Project) || !version.MatchString(d.Version) || !hash.MatchString(d.SHA) ||
		len(d.Archive) == 0 || artifact.Hash(d.Archive) != d.Digest || len(d.Evidence) == 0 || len(d.SBOM) == 0 {
		return 0, errors.New("onvolledige proefversie")
	}
	if _, err := c.Probe(ctx); err != nil {
		return 0, err
	}
	if _, err := c.ensure(ctx, d.Project); err != nil {
		return 0, err
	}
	if err := c.protect(ctx, d.Project); err != nil {
		return 0, err
	}
	base := c.path(d.Project)
	tag := "v" + d.Version
	name := "Proefversie " + d.Version
	body := fmt.Sprintf("Lokale proefversie. Geen productievrijgave.\n\nGit %s\n\nSHA-256 %s\n\nStuklijst %s\n\nBewijs %s", d.SHA, d.Digest, artifact.Hash(d.SBOM), artifact.Hash(d.Evidence))
	var r edition
	e := c.api(ctx, "GET", base+"/releases/tags/"+tag, nil, &r)
	if errors.Is(e, httpError(404)) {
		// Een reeds bestaande losse tag kan buiten LDS om zijn gemaakt.
		if err := c.api(ctx, "GET", base+"/tags/"+tag, nil, nil); !errors.Is(err, httpError(404)) {
			if err == nil {
				return 0, gitstore.ErrConflict
			}
			return 0, err
		}
		e = c.api(ctx, "POST", base+"/releases", map[string]any{
			"name": name, "tag_name": tag, "target_commitish": d.SHA, "body": body,
			"prerelease": true, "draft": false, "hide_archive_links": true,
		}, &r)
	}
	if e != nil {
		return 0, e
	}
	if r.ID < 1 || r.Tag != tag || r.Title != name || !r.Pre || r.Draft || r.Body != body {
		return 0, gitstore.ErrConflict
	}
	var proof struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := c.api(ctx, "GET", base+"/tags/"+tag, nil, &proof); err != nil {
		return 0, err
	}
	if proof.Commit.SHA != d.SHA {
		return 0, gitstore.ErrConflict
	}
	data := map[string][]byte{"web.zip": d.Archive, "sbom.json": d.SBOM, "bewijs.json": d.Evidence}
	pending := map[string]bool{}
	for _, v := range r.Assets {
		if _, ok := data[v.Name]; !ok || pending[v.Name] {
			return 0, gitstore.ErrConflict
		}
		pending[v.Name] = true
	}
	for _, file := range []string{"web.zip", "sbom.json", "bewijs.json"} {
		index := slices.IndexFunc(r.Assets, func(v asset) bool { return v.Name == file })
		var obj asset
		if index >= 0 {
			obj = r.Assets[index]
		} else {
			path := base + "/releases/" + strconv.FormatInt(r.ID, 10) + "/assets"
			if err := c.upload(ctx, path, file, data[file], &obj); err != nil {
				return 0, fmt.Errorf("toevoegen van %s: %w", file, err)
			}
		}
		if obj.ID <= 0 || obj.Name != file || len(data[file]) != obj.Size {
			return 0, gitstore.ErrConflict
		}
		// Gebruik het verwachte pad op dezelfde installatie, nooit een antwoord-URL als bestemming.
		if err := c.verify(ctx, d.Project, tag, file, data[file]); err != nil {
			return 0, fmt.Errorf("teruglezen van %s: %w", file, err)
		}
	}
	return r.ID, nil
}
func (c *Client) upload(ctx context.Context, path, file string, data []byte, out *asset) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	p, e := w.CreateFormFile("attachment", file)
	if e != nil {
		return e
	}
	if _, e = p.Write(data); e != nil {
		return e
	}
	if e = w.Close(); e != nil {
		return e
	}
	return c.exchange(ctx, "POST", path+"?name="+file, w.FormDataContentType(), &buf, out)
}
func (c *Client) verify(ctx context.Context, project, tag, file string, data []byte) error {
	path := c.Base + "/" + c.User + "/lds-" + project + "/releases/download/" + tag + "/" + file
	req, e := http.NewRequestWithContext(ctx, "GET", path, nil)
	if e != nil {
		return errors.New("ongeldig uitgiftepad")
	}
	req.Header.Set("Authorization", "token "+c.token)
	res, e := c.http.Do(req)
	if e != nil {
		return errors.New("bestand niet bereikbaar")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return httpError(res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, int64(len(data))+1))
	if e != nil || !bytes.Equal(b, data) {
		return gitstore.ErrConflict
	}
	return nil
}
