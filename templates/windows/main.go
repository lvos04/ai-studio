package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"studio.local/lds/internal/artifact"
)

//go:embed venster/*
var ui embed.FS

type input struct {
	File     []byte `json:"bestand"`
	Resume   []byte `json:"hervatten"`
	Pass     string `json:"wachtzin"`
	Expected string `json:"verwacht"`
}

func perform(action string, v input) (response, error) {
	switch action {
	case "/voorbeeld":
		return response{File: artifact.JSON(example())}, nil
	case "/analyse", "/bewaar":
		f, p, e := normal(v.File)
		if e != nil {
			return response{}, e
		}
		res := response{Plan: p}
		if action == "/bewaar" {
			if p.Digest != v.Expected {
				return response{}, conflict
			}
			res.File, e = encrypt(f, v.Pass)
		}
		return res, e
	case "/controle", "/herstel":
		out, e := restore(v.File, v.Resume, v.Pass, action == "/controle")
		if e == nil && action == "/herstel" && out.Plan.Digest != v.Expected {
			return response{}, conflict
		}
		return out, e
	}
	return response{}, badData
}
func handler(host, session string, stop context.CancelFunc, reset func()) http.Handler {
	busy := make(chan struct{}, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Host != host {
			w.WriteHeader(403)
			return
		}
		if r.Method == "GET" {
			name, ok := map[string]string{"/": "index.html", "/stijl.css": "stijl.css", "/app.js": "app.js"}[r.URL.Path]
			if !ok {
				w.WriteHeader(404)
				return
			}
			data, e := ui.ReadFile("venster/" + name)
			if e != nil {
				w.WriteHeader(500)
				return
			}
			w.Header().Set("Content-Type", map[string]string{"/": "text/html; charset=utf-8", "/stijl.css": "text/css; charset=utf-8", "/app.js": "text/javascript; charset=utf-8"}[r.URL.Path])
			_, _ = w.Write(data)
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != "http://"+host || subtle.ConstantTimeCompare([]byte(session), []byte(r.Header.Get("X-LDS-Proef"))) != 1 || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(403)
			return
		}
		if r.URL.Path == "/stop" {
			w.WriteHeader(204)
			stop()
			return
		}
		select {
		case busy <- struct{}{}:
			defer func() { <-busy }()
		default:
			w.WriteHeader(429)
			return
		}
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
		if e != nil {
			w.WriteHeader(413)
			return
		}
		defer clear(raw)
		var in input
		if !decode(raw, &in) {
			w.WriteHeader(400)
			return
		}
		reset()
		out, e := perform(r.URL.Path, in)
		w.Header().Set("Content-Type", "application/json")
		if e != nil {
			msg := refused.Error()
			if e == badData || e == conflict {
				msg = e.Error()
			}
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]string{"fout": msg})
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	})
}
func serve() error {
	proef := flag.Bool("browserproef", false, "Gebruik alleen met de lokale testbesturing")
	flag.Parse()
	listener, e := net.Listen("tcp4", "localhost:0")
	if e != nil {
		return e
	}
	defer listener.Close()
	host := fmt.Sprintf("localhost:%d", listener.Addr().(*net.TCPAddr).Port)
	session := artifact.Random()
	url := "http://" + host + "/#" + session
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	const idle = 15 * time.Minute
	expire := time.AfterFunc(idle, stop)
	defer expire.Stop()
	server := &http.Server{Handler: handler(host, session, stop, func() { expire.Reset(idle) }), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	if *proef {
		// Alleen een anonieme pijp naar de testbesturing, geen sessie in een log.
		info, err := os.Stdout.Stat()
		if err != nil || info.Mode().IsRegular() || info.Mode()&os.ModeCharDevice != 0 {
			return refused
		}
		if e = json.NewEncoder(os.Stdout).Encode(map[string]string{"url": url}); e != nil {
			return e
		}
	} else if e = show(url); e != nil {
		return e
	}
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	case e = <-done:
		return e
	}
}
func main() {
	if serve() != nil {
		fmt.Fprintln(os.Stderr, "De lokale mediaproef kon niet worden geopend.")
		os.Exit(1)
	}
}
