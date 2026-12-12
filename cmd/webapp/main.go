// Dit programma levert alleen de in een geautoriseerde webuitgave opgenomen bestanden.
// Het heeft geen schrijfpad, doorstuurfunctie of verbinding met de beheerlaag.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	"studio.local/lds/internal/artifact"
)

const port = ":8080"

var invalid = errors.New("ongeldig webpakket")

func handler(b []byte, digest, script string) (http.Handler, error) {
	if digest != artifact.Hash(b) {
		return nil, invalid
	}
	files, e := artifact.Unpack(b)
	if e != nil || files["index.html"] == "" {
		return nil, invalid
	}
	scripts := "sandbox"
	if script != "" {
		decoded, e := base64.StdEncoding.Strict().DecodeString(script)
		if e != nil || len(decoded) != 32 || base64.StdEncoding.EncodeToString(decoded) != script {
			return nil, invalid
		}
		scripts += " allow-scripts; script-src 'sha256-" + script + "'"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; style-src 'self' 'unsafe-inline'; form-action 'none'; base-uri 'none'; "+scripts)
		header.Set("Cross-Origin-Resource-Policy", "same-origin")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Cache-Control", "no-store")
		if r.Method != "GET" && r.Method != "HEAD" {
			w.WriteHeader(405)
			return
		}
		file, ok := strings.CutPrefix(r.URL.Path, "/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		if file == "" {
			file = "index.html"
		}
		kind, good := map[string]string{".html": "text/html", ".css": "text/css", ".txt": "text/plain"}[strings.ToLower(path.Ext(file))]
		data, present := files[file]
		if file == "healthz" {
			kind, good, data, present = "text/plain", true, digest, true
		}
		if !present || !good || !artifact.SafePath(file) {
			http.NotFound(w, r)
			return
		}
		header.Set("Content-Type", kind+"; charset=utf-8")
		header.Set("Content-Length", strconv.Itoa(len(data)))
		if r.Method == "GET" {
			_, _ = io.WriteString(w, data)
		}
	}), nil
}

func run() error {
	digest := flag.String("pakket", "", "Verwachte SHA-256 van het webarchief")
	script := flag.String("script", "", "Vingerafdruk van het goedgekeurde inline-script")
	health := flag.Bool("controle", false, "Controleer de draaiende uitgave")
	flag.Parse()
	if *health {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		client := http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://localhost"+port+"/healthz", nil)
		res, e := client.Do(req)
		if e != nil {
			return invalid
		}
		defer res.Body.Close()
		got, e := io.ReadAll(io.LimitReader(res.Body, 65))
		if e != nil || res.StatusCode != 200 || len(got) != 64 || string(got) != *digest {
			return invalid
		}
		fmt.Println("Webpakket bereikbaar en digest bevestigd")
		return nil
	}
	st, e := os.Lstat("/web.zip")
	if e != nil || !st.Mode().IsRegular() || st.Size() > artifact.MaxInput {
		return invalid
	}
	b, e := os.ReadFile("/web.zip")
	if e != nil {
		return invalid
	}
	h, e := handler(b, *digest, *script)
	if e != nil {
		return e
	}
	s := &http.Server{Addr: port, Handler: h, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	stop, done := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer done()
	result := make(chan error, 1)
	go func() { result <- s.ListenAndServe() }()
	select {
	case <-stop.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.Shutdown(ctx)
	case e := <-result:
		return e
	}
}
func main() {
	if run() != nil {
		fmt.Fprintln(os.Stderr, "Webapp kon niet worden gestart of gecontroleerd.")
		os.Exit(1)
	}
}
