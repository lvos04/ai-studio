// Package artifact begrenst de importzone. Een archief wordt nooit op de host uitgepakt.
package artifact

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	MaxInput = 2 << 20
	MaxFile  = 512 << 10
	MaxFiles = 128
)

type Files map[string]string

func ID() string { var b [12]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func Random() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func Hash(b []byte) string { d := sha256.Sum256(b); return hex.EncodeToString(d[:]) }
func JSON(v any) []byte {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}

var part = regexp.MustCompile(`^[\pL\pN._][\pL\pN._+ @()-]{0,89}$`)
var sensitive = regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY-----|(?:password|passwd|secret|access[_-]?key|api[_-]?key|token|authorization|wachtwoord)\s*['"]?\s*[:=]\s*['"]?[^\s'"]{6,}|(?:https?|ssh)://[^/\s]+:[^/\s]+@|(?:gh[pousr]_|github_pat_|sk-)[a-zA-Z0-9_-]{16,}|bearer\s+\S{8,})`)

func Sensitive(s string) bool { return sensitive.MatchString(s) }
func SafeText(s string, max int) bool {
	return len(strings.TrimSpace(s)) > 0 && len(s) <= max && utf8.ValidString(s) && !strings.ContainsRune(s, 0) && !Sensitive(s)
}
func SafePath(p string) bool {
	if p == "." || !fs.ValidPath(p) || len(p) > 180 || strings.Count(p, "/") > 7 {
		return false
	}
	for _, name := range strings.Split(strings.ToLower(p), "/") {
		if !part.MatchString(name) || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || strings.HasPrefix(name, ".env") || strings.HasPrefix(name, ".git") || strings.HasPrefix(name, ".forgejo") || strings.HasPrefix(name, ".gitea") {
			return false
		}
		switch name {
		case ".lds", ".ssh", ".npmrc", ".netrc", ".docker", ".config", "node_modules", "id_rsa", "id_ed25519", "credentials", "con", "aux", "nul", "prn":
			return false
		}
		switch path.Ext(name) {
		case ".pem", ".pfx", ".key", ".kdbx", ".p12", ".crt", ".cer", ".exe", ".dll", ".so", ".cmd", ".bat", ".com":
			return false
		}
	}
	return true
}
func (f Files) Validate() error {
	if len(f) < 1 || len(f) > MaxFiles {
		return errors.New("selecteer 1 tot 128 tekstbestanden")
	}
	used := map[string]bool{}
	total := 0
	for n, s := range f {
		l := strings.ToLower(n)
		if !SafePath(n) || used[l] {
			return errors.New("onveilig, dubbel of gereserveerd bestandspad")
		}
		used[l] = true
		total += len(s)
		if len(s) > MaxFile || total > MaxInput || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return errors.New("bestand te groot of geen UTF-8-tekst")
		}
		if Sensitive(s) {
			return errors.New("mogelijk geheim in invoer")
		}
	}
	for n := range used {
		for d := path.Dir(n); d != "."; d = path.Dir(d) {
			if used[d] {
				return errors.New("pad is bestand én map")
			}
		}
	}
	return nil
}
func Unpack(b []byte) (Files, error) {
	if len(b) > MaxInput {
		return nil, errors.New("ZIP groter dan 2 MiB")
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil || len(z.File) > 2*MaxFiles {
		return nil, errors.New("ongeldig of te groot ZIP-archief")
	}
	out := Files{}
	total := 0
	for _, file := range z.File {
		if file.FileInfo().IsDir() && file.Mode()&fs.ModeSymlink == 0 && SafePath(strings.TrimSuffix(file.Name, "/")) {
			continue
		}
		_, dup := out[file.Name]
		if dup || !file.Mode().IsRegular() || !SafePath(file.Name) || file.UncompressedSize64 > MaxFile || file.Flags&1 != 0 {
			return nil, errors.New("onveilige archiefingang")
		}
		r, e := file.Open()
		if e != nil {
			return nil, errors.New("onleesbaar ZIP-bestand")
		}
		block, err := io.ReadAll(io.LimitReader(r, MaxFile+1))
		r.Close()
		total += len(block)
		if err != nil || len(block) > MaxFile || total > MaxInput {
			return nil, errors.New("beschadigd of te groot ZIP-bestand")
		}
		out[file.Name] = string(block)
	}
	return out, out.Validate()
}
func (f Files) Names() []string { return slices.Sorted(maps.Keys(f)) }
func (f Files) Pack() ([]byte, error) {
	if e := f.Validate(); e != nil {
		return nil, e
	}
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, n := range f.Names() {
		h := &zip.FileHeader{Name: n, Method: zip.Deflate}
		h.SetMode(0644)
		part, e := w.CreateHeader(h)
		if e != nil {
			return nil, e
		}
		if _, e = io.WriteString(part, f[n]); e != nil {
			return nil, e
		}
	}
	if e := w.Close(); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func (f Files) Digest() string { return Hash(JSON(f)) }
func (f Files) Detect() string {
	for _, n := range f.Names() {
		switch path.Base(n) {
		case "build.gradle", "build.gradle.kts", "AndroidManifest.xml":
			return "android"
		case "Dockerfile", "Containerfile":
			return "truenas"
		case "Package.swift":
			return "macos"
		case "go.mod", "Cargo.toml", "pyproject.toml":
			return "linux"
		}
		switch path.Ext(n) {
		case ".sln", ".csproj":
			return "windows"
		}
	}
	if _, ok := f["index.html"]; ok {
		return "web"
	}
	if _, ok := f["package.json"]; ok {
		return "node"
	}
	return "bron"
}

type Manifest struct {
	Schema  string   `json:"schema"`
	Target  string   `json:"target"`
	Recipe  string   `json:"recipe"`
	Network string   `json:"network"`
	Tests   []string `json:"tests"`
}

func Recipe() Manifest {
	return Manifest{"lds.project/v1", "web", "static-web/v1", "none", []string{"html", "koppelingen", "herbouw", "review"}}
}
func (f Files) CheckManifest() error {
	body, ok := f["lds.project.json"]
	if !ok {
		return errors.New("bevestig eerst het projectmanifest")
	}
	var m Manifest
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&m) != nil || dec.Decode(new(any)) != io.EOF || !bytes.Equal(JSON(m), JSON(Recipe())) {
		return errors.New("onbekend recept of gewijzigd testcontract")
	}
	return nil
}
func (f Files) SBOM(name, sha string) []byte {
	var components []any
	for _, n := range f.Names() {
		components = append(components, map[string]any{"type": "file", "name": n, "hashes": []any{map[string]string{"alg": "SHA-256", "content": Hash([]byte(f[n]))}}})
	}
	return JSON(map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1, "metadata": map[string]any{"component": map[string]string{"type": "application", "name": name, "version": sha}}, "components": components})
}
func (f Files) Checksums() string {
	var out strings.Builder
	for _, n := range f.Names() {
		fmt.Fprintf(&out, "%s  %s\n", Hash([]byte(f[n])), n)
	}
	return out.String()
}
