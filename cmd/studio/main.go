// De API en webinterface draaien zonder uitvoerders, shell of hostbeheer.
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/examples"
	"studio.local/lds/internal/forge"
	"studio.local/lds/internal/privatefile"
	"studio.local/lds/internal/studio"
	"studio.local/lds/internal/workerkit"
	"studio.local/lds/ui"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
func localCert(name, cert, key string) error {
	if _, e := privatefile.Read(cert, true); !errors.Is(e, os.ErrNotExist) {
		return e
	}
	private, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return e
	}
	id, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if e != nil {
		return e
	}
	now := time.Now()
	template := x509.Certificate{SerialNumber: id, Subject: pkix.Name{CommonName: name}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(0, 3, 0), DNSNames: []string{name}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, e := x509.CreateCertificate(rand.Reader, &template, &template, &private.PublicKey, private)
	if e != nil {
		return e
	}
	raw, e := x509.MarshalPKCS8PrivateKey(private)
	if e != nil {
		return e
	}
	if e = privatefile.Write(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}), false); e != nil {
		return e
	}
	return privatefile.Write(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), false)
}
func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	origin := env("LDS_ORIGIN", "https://localhost:8443")
	u, e := url.Parse(origin)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.Fragment != "" || u.RawQuery != "" {
		return errors.New("ongeldig TLS-adres")
	}
	data := env("LDS_DATA", "/data/studio")
	lab := os.Getenv("LDS_LAB") == "1"
	if lab && u.Hostname() != "localhost" {
		return errors.New("lab vereist een lokale URL")
	}
	dsn, e := studio.ReadFile(env("LDS_DB_FILE", filepath.Join(data, "db.url")))
	if e != nil {
		return e
	}
	var f *forge.Client
	if base := os.Getenv("LDS_FORGE_URL"); base != "" {
		f, e = forge.New(base, env("LDS_FORGE_USER", "werkplaats"), env("LDS_FORGE_TOKEN_FILE", filepath.Join(data, "forge.token")))
		if e != nil {
			return e
		}
	}
	s, e := studio.Open(ctx, dsn, data, f, lab)
	if e != nil {
		return e
	}
	defer s.DB.Close()
	if fd := os.Getenv("LDS_WORKBENCH_FD"); fd != "" {
		if !lab || (os.Getenv("LDS_STANDPLAATS") != "nieuw" && os.Getenv("LDS_STANDPLAATS") != "terug") {
			return errors.New("koppeling uitsluitend beschikbaar in de lokale werkplaats")
		}
		detach, err := s.AttachWorkbench(fd)
		if err != nil {
			return errors.New("ongeldig kanaal voor de lokale werkplaats")
		}
		defer detach()
	}
	if s.Examples, e = examples.Load(); e != nil {
		return e
	}
	if err := s.ConfigureLocal(ctx, os.Getenv("LDS_LOCAL_RUNTIME_FILE")); err != nil {
		return err
	}
	if err := s.ConfigureTrust(ctx, os.Getenv("LDS_TRUST_FILE")); err != nil {
		return err
	}
	if sources := os.Getenv("LDS_IMPORTS_FILE"); sources != "" {
		if e = s.LoadImports(sources); e != nil {
			return e
		}
	}
	if master := os.Getenv("LDS_MASTER_FILE"); master != "" {
		if e = s.LoadMaster(master); e != nil {
			return e
		}
	}
	if e = s.Recovery(ctx); e != nil {
		return e
	}
	if port := os.Getenv("LDS_HOOK_PORT"); port != "" {
		closeHooks, e := s.EnableHooks(port)
		if e != nil {
			return e
		}
		defer closeHooks()
	}
	cert := env("LDS_TLS_CERT", filepath.Join(data, "tls.crt"))
	key := env("LDS_TLS_KEY", filepath.Join(data, "tls.key"))
	if os.Getenv("LDS_TLS_CERT") == "" && os.Getenv("LDS_TLS_KEY") == "" {
		if e = localCert(u.Hostname(), cert, key); e != nil {
			return e
		}
		slog.Info("Installatiecertificaat in gebruik. Controleer de vingerafdruk via een onafhankelijk kanaal.")
	}
	public, e := privatefile.Read(cert, true)
	if e != nil {
		return errors.New("TLS-certificaat onleesbaar")
	}
	secret, e := privatefile.Read(key, false)
	if e != nil {
		return errors.New("TLS-sleutel onleesbaar")
	}
	pair, e := tls.X509KeyPair(public, secret)
	if e != nil {
		return errors.New("TLS-sleutelpaar onleesbaar")
	}
	s.Wizard = os.Getenv("LDS_WIZARD") == "1"
	if s.Wizard {
		s.Installation = artifact.Hash(pair.Certificate[0])
		slog.Info("Controleer het publieke TLS-certificaat in de browser", "sha256", s.Installation)
	}
	if e = s.Bootstrap(ctx); e != nil {
		return e
	}
	s.WorkerKit, e = workerkit.New(origin, pair.Certificate[0], time.Now())
	if e != nil {
		return e
	}
	if _, e = fscheck(); e != nil {
		return e
	}
	addr := env("LDS_LISTEN", "localhost:8443")
	if lab && !strings.HasPrefix(addr, "localhost:") {
		return errors.New("labbinding vereist localhost")
	}
	srv := &http.Server{Addr: addr, Handler: s.Handler(ui.FS(), origin), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}}}
	if os.Getenv("LDS_CONTAINER_GUARD") == "1" {
		s.StartGuard(ctx, os.Getenv("LDS_HEALTH_FILE"))
	}
	s.StartIntegrations(ctx)
	go s.Loop(ctx)
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServeTLS("", "") }()
	slog.Info("Lokale beheerlaag gestart", "versie", contract.Version)
	select {
	case <-ctx.Done():
		stop, release := context.WithTimeout(context.Background(), 10*time.Second)
		defer release()
		return srv.Shutdown(stop)
	case err := <-done:
		return err
	}
}
func fscheck() (bool, error) {
	for _, name := range []string{"assets/app.js", "assets/app.css"} {
		f, e := ui.FS().Open(name)
		if e != nil {
			return false, errors.New("webinterface ontbreekt, voer npm run build uit")
		}
		f.Close()
	}
	return true, nil
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "opslag" {
		if storage(os.Args[2:]) != nil {
			fmt.Fprintln(os.Stderr, "Privébestand ontbreekt of is onveilig")
			os.Exit(78)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "vingerafdruk" {
		data := env("LDS_DATA", "/data/studio")
		raw, err := privatefile.Read(env("LDS_TLS_CERT", filepath.Join(data, "tls.crt")), true)
		block, _ := pem.Decode(raw)
		if err != nil || block == nil || block.Type != "CERTIFICATE" {
			fmt.Fprintln(os.Stderr, "Openbaar installatiecertificaat ontbreekt")
			os.Exit(1)
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Ongeldig installatiecertificaat")
			os.Exit(1)
		}
		fmt.Printf("SHA-256 %s\nGeldig tot %s\n", artifact.Hash(cert.Raw), cert.NotAfter.UTC().Format(time.RFC3339))
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(contract.Version)
		return
	}
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "Gebruik lds-studio zonder argumenten of kies version of vingerafdruk")
		os.Exit(2)
	}
	if e := run(); e != nil {
		// Geen database-URL of autorisatiegegevens in het log.
		msg := e.Error()
		if strings.ContainsAny(msg, "@/\r\n") || len(msg) > 130 {
			msg = fmt.Sprintf("dienstfout (%T)", e)
		}
		slog.Error("Start of afsluiting mislukt", "reden", msg)
		os.Exit(1)
	}
}
