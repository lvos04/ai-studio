// Package gitstore gebruikt alleen Git-plumbing op LDS-eigen, kale repositories.
// Er worden geen hooks, filters, submodules of scripts uit de import gestart.
package gitstore

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
)

type Store struct{ Root string }

var idPattern = regexp.MustCompile(`^[0-9a-f]{24}$`)
var refPattern = regexp.MustCompile(`^(main|lds/[0-9a-f]{24}/[0-9a-f]{24}/[1-3])$`)
var shaPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
var ErrConflict = errors.New("de branch is gewijzigd, controleer beide versies")

const CommitTrailer = "Co-Authored-By: Claude <noreply@anthropic.com>"

func (s Store) repo(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", errors.New("ongeldig repository-ID")
	}
	return filepath.Join(s.Root, id+".git"), nil
}
func (s Store) git(ctx context.Context, id, stdin string, extra []string, args ...string) (string, error) {
	dir, e := s.repo(id)
	if e != nil {
		return "", e
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	args = append([]string{"-c", "core.hooksPath=/dev/null", "-c", "protocol.allow=never", "-c", "protocol.http.allow=always", "-c", "protocol.https.allow=always", "-c", "http.followRedirects=false", "-c", "gc.auto=0"}, args...)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + s.Root, "TMPDIR=" + os.Getenv("TMPDIR"),
		"GIT_DIR=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1",
		"GIT_AUTHOR_NAME=Studio", "GIT_AUTHOR_EMAIL=studio@lds.invalid", "GIT_COMMITTER_NAME=Studio", "GIT_COMMITTER_EMAIL=studio@lds.invalid", "LC_ALL=C"}, extra...)
	cmd.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("Git-bewerking %s mislukt", args[12])
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}
func (s Store) Init(ctx context.Context, id string) error {
	dir, e := s.repo(id)
	if e != nil {
		return e
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	_, e = s.git(ctx, id, "", nil, "init", "--bare", "--initial-branch=main", "--quiet")
	return e
}
func (s Store) Tip(ctx context.Context, id, ref string) (string, error) {
	if !refPattern.MatchString(ref) {
		return "", errors.New("ongeldige branch")
	}
	tip, e := s.git(ctx, id, "", nil, "rev-parse", "--verify", "refs/heads/"+ref)
	if e != nil || !shaPattern.MatchString(tip) {
		return "", errors.New("onbekende branch")
	}
	return tip, nil
}

// Commit maakt een nieuwe taakbranch met compare-and-swap. Main kan alleen bij creatie worden gevuld.
func (s Store) Commit(ctx context.Context, id, base, ref string, f artifact.Files, at time.Time) (string, error) {
	if !refPattern.MatchString(ref) || (ref == "main") != (base == "") || base != "" && !shaPattern.MatchString(base) {
		return "", errors.New("bron of doel geweigerd")
	}
	if err := f.Validate(); err != nil {
		return "", err
	}
	dir, e := s.repo(id)
	if e != nil {
		return "", e
	}
	idx := filepath.Join(dir, "lds-"+artifact.ID()+".index")
	defer os.Remove(idx)
	extra := []string{"GIT_INDEX_FILE=" + idx, "GIT_AUTHOR_DATE=" + at.UTC().Format(time.RFC3339), "GIT_COMMITTER_DATE=" + at.UTC().Format(time.RFC3339)}
	var index strings.Builder
	for _, p := range f.Names() {
		sha, err := s.git(ctx, id, f[p], extra, "hash-object", "-w", "--stdin")
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&index, "100644 %s\t%s%c", sha, p, 0)
	}
	if _, e = s.git(ctx, id, index.String(), extra, "update-index", "-z", "--index-info"); e != nil {
		return "", e
	}
	tree, e := s.git(ctx, id, "", extra, "write-tree")
	if e != nil {
		return "", e
	}
	args := []string{"commit-tree", tree}
	msg := "Leg de gecontroleerde projectimport vast"
	if base != "" {
		args = append(args, "-p", base)
		msg = "Bouw de taakversie vanaf de vastgelegde bron"
	}
	sha, e := s.git(ctx, id, msg+"\n\n"+CommitTrailer+"\n", extra, args...)
	if e != nil {
		return "", e
	}
	_, e = s.git(ctx, id, "", nil, "update-ref", "refs/heads/"+ref, sha, strings.Repeat("0", 40))
	if e != nil {
		if tip, err := s.Tip(ctx, id, ref); err != nil || tip != sha {
			return "", ErrConflict
		}
	}
	return sha, nil
}
func (s Store) Files(ctx context.Context, id, sha string) (artifact.Files, error) {
	if !shaPattern.MatchString(sha) {
		return nil, errors.New("ongeldige commit")
	}
	data, e := s.git(ctx, id, "", nil, "ls-tree", "-rz", "--full-tree", sha)
	if e != nil {
		return nil, e
	}
	names := strings.Split(strings.TrimSuffix(data, "\x00"), "\x00")
	if len(names) > artifact.MaxFiles {
		return nil, errors.New("te veel bestanden")
	}
	out := artifact.Files{}
	for _, line := range names {
		header, name, ok := strings.Cut(line, "\t")
		parts := strings.Fields(header)
		if !ok || len(parts) != 3 || parts[0] != "100644" || parts[1] != "blob" || !shaPattern.MatchString(parts[2]) || !artifact.SafePath(name) {
			return nil, errors.New("onveilige boom")
		}
		size, err := s.git(ctx, id, "", nil, "cat-file", "-s", parts[2])
		if err != nil {
			return nil, err
		}
		n, err := strconv.Atoi(size)
		if err != nil || n < 0 || n > artifact.MaxFile {
			return nil, errors.New("onverwachte bestandsgrootte")
		}
		blob, err := s.git(ctx, id, "", nil, "cat-file", "blob", parts[2])
		if err != nil {
			return nil, err
		}
		if len(blob) == n-1 {
			blob += "\n"
		}
		if len(blob) != n {
			return nil, io.ErrUnexpectedEOF
		}
		out[name] = blob
	}
	return out, out.Validate()
}
func (s Store) Push(ctx context.Context, id, ref, sha, url, user, token string) error {
	tip, e := s.Tip(ctx, id, ref)
	if e != nil || tip != sha {
		return ErrConflict
	}
	auth := base64.StdEncoding.EncodeToString([]byte(user + ":" + token))
	extra := []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + auth}
	_, e = s.git(ctx, id, "", extra, "push", "--porcelain", "--", url, sha+":refs/heads/"+ref)
	return e
}
