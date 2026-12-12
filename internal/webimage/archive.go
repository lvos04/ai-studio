// Package webimage maakt een reproduceerbaar OCI-archief zonder Docker-socket.
// Het enige uitvoerbare bestand is de ingesloten, vooraf gebouwde webdienst.
package webimage

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/buildinfo"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

//go:embed runtime/*
var contents embed.FS

const Version = "web-oci/v1"
const layerMedia = "application/vnd.oci.image.layer.v1.tar+gzip"
const configMedia = "application/vnd.oci.image.config.v1+json"
const manifestMedia = "application/vnd.oci.image.manifest.v1+json"
const indexMedia = "application/vnd.oci.image.index.v1+json"

var refused = errors.New("geen geldig OCI-recept voor deze webuitgave")
var projectID = regexp.MustCompile("^[0-9a-f]{24}$")
var commitID = regexp.MustCompile("^[0-9a-f]{40}$")

type record = map[string]any
type file struct {
	name string
	mode int64
	body []byte
}
type Bundle struct {
	Identity contract.Image
	Archive  []byte
	SBOM     []byte
}
type layer struct {
	data                           []byte
	uncompressed, version, program string
}
type descriptor struct {
	Media       string            `json:"mediaType"`
	Digest      string            `json:"digest"`
	Size        int               `json:"size"`
	Annotations map[string]string `json:"annotations,omitempty"`
	Platform    map[string]string `json:"platform,omitempty"`
}

func Available() bool {
	f, e := contents.Open("runtime/lds-web")
	if e != nil {
		return false
	}
	defer f.Close()
	info, e := f.Stat()
	return e == nil && info.Size() > 0
}
func describe(b []byte, media string) descriptor {
	return descriptor{Digest: "sha256:" + artifact.Hash(b), Size: len(b), Media: media}
}
func (d descriptor) path() string { return "blobs/sha256/" + strings.TrimPrefix(d.Digest, "sha256:") }
func pack(files ...file) ([]byte, error) {
	var buf bytes.Buffer
	writer := tar.NewWriter(&buf)
	for _, f := range files {
		h := tar.Header{Typeflag: tar.TypeReg, Name: f.name, Mode: f.mode, Size: int64(len(f.body)), Format: tar.FormatUSTAR}
		if e := writer.WriteHeader(&h); e != nil {
			return nil, e
		}
		if _, e := writer.Write(f.body); e != nil {
			return nil, e
		}
	}
	if e := writer.Close(); e != nil {
		return nil, e
	}
	return buf.Bytes(), nil
}
func compress(f file) (layer, error) {
	data, e := pack(f)
	if e != nil {
		return layer{}, e
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, e = z.Write(data); e != nil {
		return layer{}, e
	}
	if e = z.Close(); e != nil {
		return layer{}, e
	}
	if buf.Len() > 4<<20 {
		return layer{}, refused
	}
	return layer{data: buf.Bytes(), uncompressed: "sha256:" + artifact.Hash(data)}, nil
}
func verifyProgram(b []byte) (string, error) {
	info, e := buildinfo.Read(bytes.NewReader(b))
	if e != nil || info.Path != "studio.local/lds/cmd/webapp" || len(info.Deps) != 0 {
		return "", refused
	}
	settings := map[string]string{}
	for _, v := range info.Settings {
		settings[v.Key] = v.Value
	}
	if settings["GOOS"] != "linux" || settings["GOARCH"] != "amd64" || settings["CGO_ENABLED"] != "0" {
		return "", refused
	}
	return info.GoVersion, nil
}

var built = sync.OnceValues(func() (layer, error) {
	b, e := contents.ReadFile("runtime/lds-web")
	if e != nil {
		return layer{}, refused
	}
	v, e := verifyProgram(b)
	if e != nil {
		return layer{}, e
	}
	result, e := compress(file{"lds-web", 0555, b})
	result.version = v
	result.program = artifact.Hash(b)
	return result, e
})

func Runtime() ([]byte, error) {
	l, e := built()
	return bytes.Clone(l.data), e
}
func readRuntime(data []byte) (layer, error) {
	if len(data) == 0 || len(data) > 4<<20 {
		return layer{}, refused
	}
	z, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		return layer{}, refused
	}
	defer z.Close()
	raw, e := io.ReadAll(io.LimitReader(z, 12<<20))
	if e != nil || len(raw) >= 12<<20 {
		return layer{}, refused
	}
	input := tar.NewReader(bytes.NewReader(raw))
	h, e := input.Next()
	if e != nil || h.Typeflag != tar.TypeReg || h.Name != "lds-web" || h.Mode != 0555 || h.Size > 10<<20 {
		return layer{}, refused
	}
	program, e := io.ReadAll(input)
	if e != nil {
		return layer{}, refused
	}
	if _, e = input.Next(); e != io.EOF {
		return layer{}, refused
	}
	v, e := verifyProgram(program)
	if e != nil {
		return layer{}, refused
	}
	return layer{data: data, uncompressed: "sha256:" + artifact.Hash(raw), version: v, program: artifact.Hash(program)}, nil
}
func scriptHash(archive []byte, active bool) (string, error) {
	files, e := artifact.Unpack(archive)
	if e != nil || files["index.html"] == "" {
		return "", refused
	}
	if !active {
		return "", nil
	}
	_, tail, ok := strings.Cut(files["index.html"], "<script>")
	if !ok {
		return "", refused
	}
	code, after, ok := strings.Cut(tail, "</script>")
	if !ok || strings.Contains(after, "<script") || code == "" {
		return "", refused
	}
	h := sha256.Sum256([]byte(code))
	return base64.StdEncoding.EncodeToString(h[:]), nil
}
func Build(project, commit string, web []byte, active bool) (Bundle, error) {
	l, e := built()
	if e != nil {
		return Bundle{}, e
	}
	return assemble(project, commit, web, active, l)
}

// Restore gebruikt alleen de laag van deze uitgave. Na een upgrade kan de
// actuele ingebouwde webdienst een andere versie hebben.
func Restore(project, commit string, web, runtime []byte, want contract.Image) (Bundle, error) {
	if want.Runtime != artifact.Hash(runtime) || want.Version != Version {
		return Bundle{}, refused
	}
	l, e := readRuntime(runtime)
	if e != nil {
		return Bundle{}, e
	}
	got, e := assemble(project, commit, web, want.Script != "", l)
	if e != nil || got.Identity != want {
		return Bundle{}, refused
	}
	return got, nil
}

func assemble(project, commit string, web []byte, active bool, l layer) (Bundle, error) {
	if !projectID.MatchString(project) || !commitID.MatchString(commit) {
		return Bundle{}, refused
	}
	script, e := scriptHash(web, active)
	if e != nil {
		return Bundle{}, e
	}
	data, e := compress(file{"web.zip", 0444, web})
	if e != nil {
		return Bundle{}, e
	}
	name := "lds-web-" + project + ":rev-" + commit[:12]
	webHash := artifact.Hash(web)
	launch := []string{"/lds-web", "-pakket", webHash}
	if script != "" {
		launch = append(launch, "-script", script)
	}
	labels := record{"org.opencontainers.image.title": "LDS Webapp", "org.opencontainers.image.revision": commit, "lds.recipe": Version, "lds.web.sha256": webHash}
	cfg := artifact.JSON(record{
		"architecture": "amd64", "os": "linux", "config": record{
			"User": "16324:16324", "Entrypoint": launch, "WorkingDir": "/", "Labels": labels,
			"ExposedPorts": record{"8080/tcp": record{}}, "StopSignal": "SIGTERM",
			"Healthcheck": record{"Test": []string{"CMD", "/lds-web", "-controle", "-pakket", webHash}, "Interval": 15000000000, "Timeout": 3000000000, "StartPeriod": 1000000000, "Retries": 3},
		}, "rootfs": record{"type": "layers", "diff_ids": []string{l.uncompressed, data.uncompressed}},
		"history": []record{{"created_by": "LDS webdienst"}, {"created_by": "LDS webarchief"}},
	})
	cfgDesc := describe(cfg, configMedia)
	layers := []descriptor{describe(l.data, layerMedia), describe(data.data, layerMedia)}
	manifest := artifact.JSON(record{"schemaVersion": 2, "mediaType": manifestMedia, "config": cfgDesc, "layers": layers})
	item := describe(manifest, manifestMedia)
	item.Annotations = map[string]string{"org.opencontainers.image.ref.name": name, "io.containerd.image.name": "docker.io/library/" + name}
	item.Platform = map[string]string{"os": "linux", "architecture": "amd64"}
	index := artifact.JSON(record{"schemaVersion": 2, "mediaType": indexMedia, "manifests": []descriptor{item}})
	legacy := artifact.JSON([]record{{"Config": cfgDesc.path(), "RepoTags": []string{name}, "Layers": []string{layers[0].path(), layers[1].path()}}})
	archive, e := pack(file{"oci-layout", 0444, artifact.JSON(record{"imageLayoutVersion": "1.0.0"})}, file{"index.json", 0444, index},
		file{item.path(), 0444, manifest}, file{cfgDesc.path(), 0444, cfg}, file{layers[0].path(), 0444, l.data}, file{layers[1].path(), 0444, data.data}, file{"manifest.json", 0444, legacy})
	if e != nil {
		return Bundle{}, e
	}
	sbom := bill(name, commit, artifact.Hash(manifest), l, webHash)
	return Bundle{Archive: archive, SBOM: sbom, Identity: contract.Image{Name: name, Digest: item.Digest, Archive: artifact.Hash(archive), Config: artifact.Hash(cfg), Runtime: artifact.Hash(l.data), SBOM: artifact.Hash(sbom), Script: script, Version: Version}}, nil
}

func bill(name, commit, digest string, l layer, web string) []byte {
	component := func(kind, name, version, hash string) record {
		return record{"type": kind, "name": name, "version": version, "hashes": []record{{"alg": "SHA-256", "content": hash}}}
	}
	return artifact.JSON(record{"bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1,
		"metadata":   record{"component": component("container", name, commit, digest)},
		"components": []record{component("file", "web.zip", commit, web), component("application", "lds-web", Version, l.program), {"type": "framework", "name": "Go-standaardbibliotheek", "version": l.version}},
	})
}
func Instructions(c contract.Image, sha string) []byte {
	return []byte(fmt.Sprintf(`# Installatie van de webapp in een afzonderlijk lab

Het archief bevat een Linux-image voor amd64. Getest bronpad %s.

* De vaste lokale naam is %s.
* SHA-256 van het bestand is %s.
* De OCI-manifestdigest is %s.
* De SHA-256 van de configuratie is %s.
* De SHA-256 van de softwarelijst is %s.

Controleer eerst het bestand. Importeer het op een geïsoleerde proefmachine met docker image load. Start als gebruiker en groep 16324, met een alleen-lezen bestandssysteem, zonder extra capabilities, volumes, apparaten of andere toegang. De interne HTTP-poort is 8080. Controleer /healthz. Een aanvangslimiet van een halve CPU en 128 MiB past bij het vaste webrecept. Verbind een vertrouwde TLS-ingang voor toegang door een browser. Het image verwerkt geen aanmeldingen en bewaart geen gegevens.

Voor de gewone Custom App-wizard is een afzonderlijk toegankelijke, vertrouwde registry nodig. Er is niets naar een registry verstuurd. Controleer bij publicatie opnieuw de digest. Kies de gecontroleerde repository en vaste tag, koppel een vrije poort aan containerpoort 8080 en laat hostnetwerk en hostapparaten uit. Draai eerst als aparte testinstallatie. Een Docker-proef bewijst geen TrueNAS-installatie.

Bewaar voor terugkeer het vorige getoetste archief en de bijbehorende softwarelijst. De dienst is stateless. Na vervanging of verwijdering blijft de bronuitgave in Studio beschikbaar.
`, sha, c.Name, c.Archive, c.Digest, c.Config, c.SBOM))
}
