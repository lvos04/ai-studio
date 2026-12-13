package studio

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/privatefile"
)

// De ontvanger deelt geen poort of routes met het beheerscherm en accepteert
// uitsluitend de eigen, ingebouwde Git-dienst. Geen opdrachten uit webhooks.
func (s *Service) EnableHooks(port string) (func(), error) {
	n, e := strconv.ParseUint(port, 10, 16)
	if s.Forge == nil || !strings.HasPrefix(s.Forge.Base, "http://localhost:") || e != nil || n < 1024 || strconv.Itoa(int(n)) != port {
		return nil, errors.New("ongeldig intern poortnummer")
	}
	path := filepath.Join(s.Data, "lokale-berichten")
	raw, e := privatefile.Read(path, false)
	if errors.Is(e, os.ErrNotExist) {
		raw = []byte(artifact.Random())
		e = privatefile.Write(path, raw, false)
	}
	secret := string(raw)
	if e != nil || len(secret) != 43 {
		return nil, errors.New("sleutel van de berichtendienst ontbreekt")
	}
	listener, e := net.Listen("tcp4", "localhost:"+port)
	if e != nil {
		return nil, errors.New("interne poort niet beschikbaar")
	}
	s.hookOrigin = "http://localhost:" + port
	s.hookKey = []byte(secret)
	server := &http.Server{Handler: http.HandlerFunc(s.receiveHook), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, MaxHeaderBytes: 16384}
	go func() { _ = server.Serve(listener) }()
	return func() { _ = server.Close() }, nil
}
func sign(key []byte, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}
func (s *Service) hookSecret(pid string) string {
	return hex.EncodeToString(sign(s.hookKey, []byte("forgejo/"+pid)))
}

var projectPattern = regexp.MustCompile(`^[0-9a-f]{24}$`)
var deliveryPattern = regexp.MustCompile(`^[0-9a-fA-F-]{32,40}$`)
var tipPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (s *Service) receiveHook(w http.ResponseWriter, r *http.Request) {
	reject := func() { w.WriteHeader(http.StatusForbidden) }
	pid, ok := strings.CutPrefix(r.URL.Path, "/v1/hooks/forgejo/")
	did := r.Header.Get("X-Forgejo-Delivery")
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !ok || s.Forge == nil || len(s.hookKey) == 0 || r.Method != "POST" || s.hookOrigin != "http://"+r.Host || r.URL.RawQuery != "" || !net.ParseIP(peer).IsLoopback() || r.Header.Get("Origin") != "" || !projectPattern.MatchString(pid) || !deliveryPattern.MatchString(did) || r.Header.Get("X-Forgejo-Event") != "push" {
		reject()
		return
	}
	digest, e := hex.DecodeString(r.Header.Get("X-Forgejo-Signature"))
	if e != nil || len(digest) != 32 {
		reject()
		return
	}
	body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if e != nil || !hmac.Equal(digest, sign([]byte(s.hookSecret(pid)), body)) {
		reject()
		return
	}
	var push struct {
		Ref, After string
		Repository struct {
			FullName string `json:"full_name"`
			Private  bool
		}
	}
	if json.Unmarshal(body, &push) != nil || !tipPattern.MatchString(push.After) || push.Repository.FullName != s.Forge.User+"/lds-"+pid || !push.Repository.Private {
		reject()
		return
	}
	_, e = s.change(r.Context(), "forgejo", once{}, func(m *change) (Result, error) {
		p := m.Projects[pid]
		if p == nil {
			return nil, denied
		}
		hash := artifact.Hash(body)
		tag, err := m.tx.Exec(m.ctx, "INSERT INTO deliveries(project,delivery,digest) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", pid, did, hash)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			var prev string
			if err = m.tx.QueryRow(m.ctx, "SELECT digest FROM deliveries WHERE project=$1 AND delivery=$2", pid, did).Scan(&prev); err != nil || prev != hash {
				return nil, denied
			}
			return nil, unchanged
		}
		// Het bericht is een signaal. De periodieke controle gebruikt de Forgejo-API
		// voor de werkelijke positie van de branch. Een bericht wijzigt geen SHA.
		if push.Ref == "refs/heads/"+p.Branch || push.Ref == "refs/heads/main" {
			p.LastPush = m.now
			m.emit(pid, pid, "git.received", "Ondertekend pushbericht ontvangen voor een gevolgde branch")
		}
		return nil, nil
	})
	if e != nil {
		reject()
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ReconcileRepo controleert per beurt hooguit één bestaande privérepository.
// Een uitblijvende callback opent geen gate en een afwijking leidt nooit tot push.
func (s *Service) ReconcileRepo(ctx context.Context, after string) (string, error) {
	if s.Forge == nil {
		return "", nil
	}
	state, _, e := s.read(ctx)
	if e != nil || state.Stopped {
		return "", e
	}
	ids := slices.Sorted(maps.Keys(state.Projects))
	if len(ids) == 0 {
		return "", nil
	}
	start := 0
	for i, id := range ids {
		if id == after {
			start = (i + 1) % len(ids)
			break
		}
	}
	for k := range ids {
		id := ids[(start+k)%len(ids)]
		p := state.Projects[id]
		if p.Git != "SYNCED" && p.Git != "DIVERGED" {
			continue
		}
		overview, err := s.Forge.Overview(ctx, id, p.Branch)
		if err != nil {
			return id, err
		}
		agrees := overview.Main == p.Base && overview.Tip == p.SHA && overview.Protected
		if agrees == (p.Git == "SYNCED") {
			return id, nil
		}
		_, err = s.change(ctx, "verificatie", once{}, func(m *change) (Result, error) {
			now := m.Projects[id]
			if now == nil || now.Git != p.Git || now.SHA != p.SHA || m.Stopped {
				return nil, unchanged
			}
			if agrees {
				now.Git = "SYNCED"
				m.emit(id, id, "git.confirmed", "Hercontrole bevestigt de opgeslagen versie")
			} else {
				now.Git = "DIVERGED"
				m.emit(id, id, "git.diverged", "De hoofdbranch, bescherming of taakbranch wijkt af. Controleer de repository.")
			}
			return nil, nil
		})
		return id, err
	}
	return "", nil
}
