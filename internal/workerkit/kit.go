// Package workerkit verpakt een vaste Linux-worker bij de openbare helft van het actieve TLS-certificaat.
package workerkit

import (
	"archive/zip"
	"bytes"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

//go:embed runtime/lds-worker
var binary []byte

//go:embed koppel.sh
var launcher []byte

type Kit struct {
	origin   string
	leaf     []byte
	certHash string
	binHash  string
}

var validID = regexp.MustCompile("^[a-f0-9]{24}$")

// De keten, privésleutel en omgevingsvariabelen worden nooit aan het pakket doorgegeven.
func New(origin string, der []byte, now time.Time) (*Kit, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.String() != origin || strings.ContainsAny(origin, "\r\n\t ") {
		return nil, errors.New("ongeldig workeradres")
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil || cert.VerifyHostname(u.Hostname()) != nil || now.Before(cert.NotBefore) || !now.Before(cert.NotAfter) {
		return nil, errors.New("het workeradres en het actuele TLS-certificaat komen niet overeen of het certificaat is verlopen")
	}
	return &Kit{origin: origin, leaf: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), certHash: artifact.Hash(cert.Raw), binHash: artifact.Hash(binary)}, nil
}

func (k *Kit) Info() map[string]string {
	if k == nil {
		return nil
	}
	return map[string]string{"certificate_sha256": k.certHash, "worker_sha256": k.binHash, "worker_version": contract.WorkerVersion}
}

// Archive maakt alleen bestanden onder vaste namen aan. De uitnodigingscode blijft buiten de ZIP.
func (k *Kit) Archive(id, role string) ([]byte, error) {
	if k == nil || !validID.MatchString(id) || !slices.Contains([]string{"maker", "ci", "audit"}, role) {
		return nil, errors.New("ongeldige uitnodiging voor dit workerpakket")
	}
	docs := fmt.Sprintf("Leon Development Studio · Worker %s · Linux x86-64\n\nPak uit in een lege privémap met rechten 0700 van de workergebruiker.\nVergelijk de SHA-256 van lds-worker en de SHA-256-vingerafdruk van tls.crt langs een onafhankelijk kanaal.\nVoer sha256sum -c SHA256SUMS uit en controleer koppel.sh. Start dan met bash koppel.sh.\nDe code staat alleen in de Studio en verloopt na tien minuten. Neem hem over op de verborgen invoerregel.\nHerstart op dezelfde manier, zonder code. Bewaar identiteit afgeschermd en verwijder dit bestand na intrekking.\n", contract.WorkerVersion)
	if role == "audit" {
		docs += "\nOptioneel browserprofiel voor vaste webrecepten\n"
		docs += "Gebruik een afgescheiden Linux-omgeving met Bubblewrap en Node. Geef bij het koppelen en bij elke herstart de absolute mappen LDS_BROWSERMAP en LDS_PLAYWRIGHTMAP op. De eerste bevat chrome-headless-shell, de tweede is de vastgelegde map playwright-core. Zie RUNNERS.md voor de versies.\n"
	}
	entries := []struct {
		name       string
		body       []byte
		executable bool
	}{
		{"lds-worker", binary, true}, {"koppel.sh", launcher, true}, {"tls.crt", k.leaf, false},
		{"doel", []byte(k.origin + "\n" + role + "\n" + id + "\n"), false}, {"LEESMIJ.txt", []byte(docs), false},
	}
	var sums strings.Builder
	var buf bytes.Buffer
	buf.Grow(len(binary) + 16384)
	z := zip.NewWriter(&buf)
	add := func(name string, b []byte, exec bool) error {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		if exec {
			h.SetMode(0700)
		} else {
			h.SetMode(0600)
		}
		w, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	}
	for _, e := range entries {
		if err := add(e.name, e.body, e.executable); err != nil {
			return nil, err
		}
		digest := k.binHash
		if e.name != "lds-worker" {
			digest = artifact.Hash(e.body)
		}
		fmt.Fprintf(&sums, "%s  %s\n", digest, e.name)
	}
	if err := add("SHA256SUMS", []byte(sums.String()), false); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
