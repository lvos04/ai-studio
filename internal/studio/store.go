package studio

import (
	"context"
	"crypto/cipher"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/capacity"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/examples"
	"studio.local/lds/internal/forge"
	"studio.local/lds/internal/gitstore"
	"studio.local/lds/internal/upstream"
	"studio.local/lds/internal/webimage"
	"studio.local/lds/internal/workerkit"
	"studio.local/lds/migrations"
)

type Service struct {
	Wizard       bool
	Installation string
	platform     integrations
	workbench    *workbench
	WorkerKit    *workerkit.Kit
	Guard        *capacity.Gauge
	Programs     map[string]contract.Program
	hookKey      []byte
	hookOrigin   string
	Examples     examples.Catalog
	Imports      upstream.Catalog
	Trust        ed25519.PublicKey
	Seal         cipher.AEAD
	DB           *pgxpool.Pool
	Git          gitstore.Store
	Forge        *forge.Client
	Data         string
	Now          func() time.Time
	Lab          bool
}

func Open(ctx context.Context, dsn, data string, c *forge.Client, lab bool) (*Service, error) {
	if !filepath.IsAbs(data) || data == "/" {
		return nil, errors.New("kies een absolute eigen gegevensmap")
	}
	if e := os.MkdirAll(filepath.Join(data, "git"), 0700); e != nil {
		return nil, errors.New("geen schrijftoegang tot de gegevensmap")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		return nil, errors.New("ongeldig databasebestand")
	}
	cfg.MaxConns = 6
	cfg.ConnConfig.ConnectTimeout = 4 * time.Second
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "35000"
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		return nil, errors.New("databaseconfiguratie geweigerd")
	}
	s := &Service{DB: pool, Git: gitstore.Store{Root: filepath.Join(data, "git")}, Forge: c, Data: data, Now: func() time.Time { return time.Now().UTC() }, Lab: lab}
	if e = s.Migrate(ctx); e != nil {
		pool.Close()
		return nil, fmt.Errorf("migratie niet mogelijk (%T)", e)
	}
	return s, nil
}
func (s *Service) Migrate(ctx context.Context) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7114231)`); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS migrations(name text PRIMARY KEY, digest text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`); e != nil {
		return e
	}
	entries, e := migrations.FS.ReadDir(".")
	if e != nil {
		return e
	}
	var count int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM migrations`).Scan(&count); e != nil {
		return e
	}
	var unknown int
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	if e = tx.QueryRow(ctx, "SELECT count(*) FROM migrations WHERE NOT(name=ANY($1))", names).Scan(&unknown); e != nil {
		return e
	}
	if unknown != 0 || count > len(entries) {
		return errors.New("nieuwere databaseversie aangetroffen")
	}
	for _, entry := range entries {
		name := entry.Name()
		b, err := migrations.FS.ReadFile(name)
		if err != nil {
			return err
		}
		digest := artifact.Hash(b)
		var old string
		err = tx.QueryRow(ctx, `SELECT digest FROM migrations WHERE name=$1`, name).Scan(&old)
		if err == nil {
			if old != digest {
				return errors.New("reeds uitgevoerde migratie is gewijzigd")
			}
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err = tx.Exec(ctx, string(b)); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO migrations(name,digest) VALUES ($1,$2)`, name, digest); err != nil {
			return err
		}
	}
	if _, e = tx.Exec(ctx, "INSERT INTO lds_state(id,body) VALUES(1,$1) ON CONFLICT DO NOTHING", artifact.JSON(fresh())); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

type change struct {
	*State
	tx          pgx.Tx
	ctx         context.Context
	service     *Service
	now         time.Time
	actor       string
	correlation string
	cause       string
	err         error
}
type once struct{ Key, InputHash string }
type Result = map[string]any

func (s *Service) read(ctx context.Context) (*State, int64, error) {
	var v int64
	var b []byte
	if e := s.DB.QueryRow(ctx, `SELECT revision,body FROM lds_state WHERE id=1`).Scan(&v, &b); e != nil {
		return nil, 0, e
	}
	state := fresh()
	return state, v, json.Unmarshal(b, state)
}
func (s *Service) change(ctx context.Context, actor string, op once, apply func(*change) (Result, error)) (Result, error) {
	return s.scopedChange(ctx, actor, op, nil, apply)
}

// Ook bij herhaling wordt de actuele bevoegdheid onder dezelfde vergrendeling
// gecontroleerd. Intrekken en teruglezen van een oud antwoord kunnen niet kruisen.
func (s *Service) scopedChange(ctx context.Context, actor string, op once, authorize func(*change) error, apply func(*change) (Result, error)) (Result, error) {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	var b []byte
	if e = tx.QueryRow(ctx, "SELECT body FROM lds_state WHERE id=1 FOR UPDATE").Scan(&b); e != nil {
		return nil, e
	}
	m := &change{State: fresh(), tx: tx, ctx: ctx, actor: actor, correlation: artifact.ID(), now: s.Now(), service: s}
	if e = json.Unmarshal(b, m.State); e != nil {
		return nil, e
	}
	if authorize != nil {
		if e = authorize(m); e != nil {
			return nil, e
		}
	}
	if op.Key != "" {
		if len(op.Key) < 8 || len(op.Key) > 100 || artifact.Sensitive(op.Key) {
			return nil, invalid("Ongeldige herhaalsleutel")
		}
		var prev string
		var res Result
		err := tx.QueryRow(ctx, "SELECT input_hash,response FROM replay WHERE principal=$1 AND key=$2", actor, op.Key).Scan(&prev, &res)
		if err == nil {
			if prev != op.InputHash {
				return nil, conflict("Herhaalsleutel hoort bij andere argumenten")
			}
			return res, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	result, e := apply(m)
	if errors.Is(e, unchanged) {
		return result, nil
	}
	if e != nil {
		return nil, e
	}
	if m.err != nil {
		return nil, m.err
	}
	if op.Key != "" {
		if _, e = tx.Exec(ctx, "INSERT INTO replay(principal,key,input_hash,response) VALUES($1,$2,$3,$4)", actor, op.Key, op.InputHash, artifact.JSON(result)); e != nil {
			return nil, e
		}
	}
	if _, e = tx.Exec(ctx, "UPDATE lds_state SET revision=revision+1,body=$1,updated_at=now() WHERE id=1", artifact.JSON(m.State)); e != nil {
		return nil, e
	}
	return result, tx.Commit(ctx)
}
func (m *change) emit(project, id, topic, msg string) string {
	event := artifact.ID()
	if m.err != nil {
		return event
	}
	if len(msg) > 900 || artifact.Sensitive(msg) {
		msg = "Inhoud weggelaten"
	}
	_, m.err = m.tx.Exec(m.ctx, `INSERT INTO events(event_id,project,aggregate_id,type,occurred_at,actor_ref,correlation_id,causation_id,payload)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, event, project, id, topic, m.now, m.actor, m.correlation, m.cause, artifact.JSON(Result{"message": msg}))
	m.cause = event
	return event
}
func (m *change) enqueue(pid, job, ref, sha, op string) {
	event := m.emit(pid, job, op+".queued", "In de wachtrij")
	if m.err != nil {
		return
	}
	_, m.err = m.tx.Exec(m.ctx, "INSERT INTO outbox(event_id,operation,project,job,target,sha) VALUES($1,$2,$3,$4,$5,$6)", event, op, pid, job, ref, sha)
}
func (m *change) put(project, job, sha, kind string, data []byte) string {
	return m.putLinked(project, job, sha, kind, func(string) []byte { return data })
}

// Reserveer een nieuwe verwijzing vóór het serialiseren van een zelfbeschrijvend bewijs.
func (m *change) putLinked(project, job, sha, kind string, inhoud func(string) []byte) string {
	id := artifact.ID()
	data := inhoud(id)
	if m.err != nil {
		return ""
	}
	_, m.err = m.tx.Exec(m.ctx, "INSERT INTO objects(id,project,job,sha,digest,kind,content) VALUES($1,$2,$3,$4,$5,$6,$7)", id, project, job, sha, artifact.Hash(data), kind, data)
	return id
}
func (m *change) blob(project, id string) ([]byte, error) {
	var b []byte
	var d string
	if e := m.tx.QueryRow(m.ctx, "SELECT content,digest FROM objects WHERE project=$1 AND id=$2", project, id).Scan(&b, &d); e != nil {
		return nil, e
	}
	if d != artifact.Hash(b) {
		return nil, conflict("Inhoud en bewaarde digest verschillen")
	}
	return b, nil
}

type Event struct {
	Sequence    int64     `json:"sequence"`
	ID          string    `json:"event_id"`
	Schema      int       `json:"schema_version"`
	Project     string    `json:"project"`
	Aggregate   string    `json:"aggregate_id"`
	Type        string    `json:"type"`
	At          time.Time `json:"occurred_at"`
	Actor       string    `json:"actor_ref"`
	Correlation string    `json:"correlation_id"`
	Cause       string    `json:"causation_id"`
	Payload     Result    `json:"payload"`
}

func (s *Service) Events(ctx context.Context, a Actor, cursor int64, project string, recent bool) ([]Event, error) {
	if !a.Owner() {
		if project != "" && !a.Can(project) {
			return nil, denied
		}
		project = a.Project
		if project == "" {
			return nil, denied
		}
	}
	dir := "ASC"
	if recent {
		dir = "DESC"
	}
	rows, e := s.DB.Query(ctx, `SELECT sequence,event_id,schema_version,project,aggregate_id,type,occurred_at,actor_ref,correlation_id,causation_id,payload FROM events WHERE sequence>$1 AND ($2='' OR project=$2) ORDER BY sequence `+dir+" LIMIT 100", cursor, project)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	events := []Event{}
	for rows.Next() {
		var ev Event
		if e = rows.Scan(&ev.Sequence, &ev.ID, &ev.Schema, &ev.Project, &ev.Aggregate, &ev.Type, &ev.At, &ev.Actor, &ev.Correlation, &ev.Cause, &ev.Payload); e != nil {
			return nil, e
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}
func (s *Service) Pump(ctx context.Context) (bool, error) {
	if s.Forge == nil {
		return false, nil
	}
	// De advisory lock vervalt ook bij procesuitval. Git wordt buiten de planningslock verwerkt.
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return false, e
	}
	defer tx.Rollback(ctx)
	var locked bool
	if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(7114232)").Scan(&locked); err != nil || !locked {
		return false, err
	}
	var id, op, pid, job, target, sha string
	var attempt int
	e = tx.QueryRow(ctx, "SELECT event_id,operation,project,job,target,sha,attempts FROM outbox WHERE done_at IS NULL AND NOT (SELECT (body->>'stopped')::boolean FROM lds_state WHERE id=1) AND available_at<=now() ORDER BY available_at,event_id LIMIT 1").Scan(&id, &op, &pid, &job, &target, &sha, &attempt)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	var failure error
	var external int64
	switch op {
	case "issue.sync":
		external, failure = s.pushTicket(ctx, pid, job, sha)
	case "release.sync":
		external, failure = s.publishCopy(ctx, pid, job, sha, target)
	case "git.sync":
		failure = s.Forge.Sync(ctx, s.Git, pid, target, sha)
		if failure == nil && s.hookOrigin != "" {
			failure = s.Forge.EnsureHook(ctx, pid, s.hookOrigin, s.hookSecret(pid))
		}
	default:
		failure = errors.New("onbekend outboxbericht")
	}
	if s.Lab && failure != nil {
		slog.Warn("Lokale synchronisatie uitgesteld", "actie", op, "categorie", forge.Diagnosis(failure))
	}
	_, e = s.change(ctx, "git", once{}, func(m *change) (Result, error) {
		m.cause = id
		p := m.Projects[pid]
		if p == nil {
			return nil, missing
		}
		if op == "issue.sync" {
			return m.ticketResult(pid, job, id, attempt, external, failure)
		}
		if op == "release.sync" {
			r := m.Releases[job]
			if r == nil || r.Project != pid || r.SHA != sha || r.Version != target {
				return nil, missing
			}
			if failure != nil {
				msg := "Forgejo-kopie niet bevestigd. Controleer versie en toegang tot de opslag."
				if errors.Is(failure, gitstore.ErrConflict) {
					msg = "Bestaande tag of bijlage wijkt af. Controleer de privé-repository."
				}
				if attempt < 4 && !errors.Is(failure, gitstore.ErrConflict) {
					_, err := m.tx.Exec(ctx, "UPDATE outbox SET attempts=attempts+1,available_at=now()+make_interval(secs=>$2),last_error=$3 WHERE event_id=$1", id, 1<<attempt, msg)
					m.emit(pid, job, "release.retry", msg)
					return nil, err
				}
				r.ForgeStatus = "BLOCKED"
				m.emit(pid, job, "release.blocked", msg)
			} else {
				r.ForgeID = external
				r.ForgeStatus = "SYNCED"
				m.emit(pid, job, "release.confirmed", "Tag, webpakket, stuklijst en bewijs in Forgejo gecontroleerd")
			}
			_, err := m.tx.Exec(ctx, "UPDATE outbox SET done_at=now(),attempts=attempts+1 WHERE event_id=$1", id)
			return nil, err
		}
		j := m.Jobs[job]
		if failure != nil {
			msg := "Forgejo niet bevestigd. Controleer versie, rechten en bereikbaarheid."
			if errors.Is(failure, gitstore.ErrConflict) {
				msg = "Afwijkende Git-referentie. Nieuwe integratie nodig."
			}
			if attempt >= 4 || errors.Is(failure, gitstore.ErrConflict) {
				if p.SHA == sha {
					p.Git = "BLOCKED"
				}
				if j != nil && !j.Terminal() {
					m.block(j, msg)
				}
			} else {
				_, e := m.tx.Exec(ctx, "UPDATE outbox SET attempts=attempts+1,available_at=now()+make_interval(secs=>$2),last_error=$3 WHERE event_id=$1", id, 1<<attempt, msg)
				m.emit(pid, job, "git.retry", msg)
				return nil, e
			}
			m.emit(pid, job, "git.blocked", msg)
		} else {
			if p.SHA == sha {
				p.Git = "SYNCED"
			}
			if j != nil && j.State == "VERIFYING" {
				m.succeed(j, "Taakcommit bevestigd door Forgejo")
			}
			m.emit(pid, job, "git.confirmed", "Exacte Git-referentie en branchbescherming bevestigd")
		}
		_, e := m.tx.Exec(ctx, "UPDATE outbox SET done_at=now(),attempts=attempts+1 WHERE event_id=$1", id)
		return nil, e
	})
	if e != nil {
		return true, e
	}
	return true, tx.Commit(ctx)
}
func (s *Service) Loop(ctx context.Context) {
	lastGit := s.Now()
	cursor := ""
	ticker := time.NewTicker(650 * time.Millisecond)
	defer ticker.Stop()
	last := s.Now().Add(-1 * time.Minute)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if _, err := s.Pump(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("Uitgaande actie uitgesteld", "type", fmt.Sprintf("%T", err))
		}
		if s.Now().Sub(lastGit) >= 30*time.Second {
			lastGit = s.Now()
			verify, cancel := context.WithTimeout(ctx, 6*time.Second)
			var err error
			cursor, err = s.ReconcileRepo(verify, cursor)
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.Warn("Periodieke hercontrole van de repository uitgesteld")
			}
		}
		if s.Now().Sub(last) > 3*time.Second {
			last = s.Now()
			_, e := s.change(ctx, "planner", once{}, func(m *change) (Result, error) {
				if !m.reconcile() {
					return nil, unchanged
				}
				return nil, nil
			})
			if e != nil && ctx.Err() == nil {
				slog.Warn("Herstel uitgesteld", "type", fmt.Sprintf("%T", e))
			}
		}
	}
}
func ReadFile(path string) (string, error) {
	info, e := os.Stat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0007 != 0 {
		return "", errors.New("beschermd configuratiebestand ontbreekt of is voor iedereen leesbaar")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return "", errors.New("configuratiebestand niet leesbaar")
	}
	return strings.TrimSpace(string(b)), nil
}

// Recovery sluit de oude sessies en stopt open opdrachten voordat de UI wordt aangeboden.
// Bij een onderbreking blijft het bestand staan en wordt dezelfde veilige toestand herhaald.
func (s *Service) Recovery(ctx context.Context) error {
	marker := filepath.Join(s.Data, "nieuw-herstel")
	if _, e := os.Lstat(marker); errors.Is(e, os.ErrNotExist) {
		return nil
	} else if e != nil {
		return e
	}
	_, e := s.change(ctx, "herstel", once{}, func(m *change) (Result, error) {
		if _, e := m.tx.Exec(ctx, "DELETE FROM sessions"); e != nil {
			return nil, e
		}
		if _, e := m.tx.Exec(ctx, "DELETE FROM bootstrap"); e != nil {
			return nil, e
		}
		if _, e := m.Emergency(true); e != nil {
			return nil, e
		}
		for _, p := range m.Projects {
			sha, err := s.Git.Tip(ctx, p.ID, p.Branch)
			if err != nil || sha != p.SHA {
				return nil, errors.New("Git-herstelcontrole mislukt")
			}
		}
		for _, r := range m.Releases {
			b, err := m.blob(r.Project, r.Artifact)
			if err != nil || artifact.Hash(b) != r.Digest {
				return nil, errors.New("uitgiftebewijs wijkt af")
			}
			if r.Image != nil {
				layer, e := m.blob(r.Project, r.Runtime)
				if e != nil {
					return nil, e
				}
				if _, e = webimage.Restore(r.Project, r.SHA, b, layer, *r.Image); e != nil {
					return nil, errors.New("OCI-laag kon niet worden hersteld")
				}
			}
			if r.Signature != "" && !m.signatureValid(r) {
				return nil, errors.New("ondertekening wijkt af")
			}
			for _, id := range []string{r.SBOM, r.Evidence} {
				if _, err = m.blob(r.Project, id); err != nil {
					return nil, err
				}
			}
		}
		m.emit("", "studio", "recovery.checked", "Herstel gecontroleerd. Hervatten en opnieuw koppelen vereist.")
		return nil, nil
	})
	if e != nil {
		return e
	}
	return os.Remove(marker)
}

func (s *Service) publishCopy(ctx context.Context, project, id, sha, target string) (int64, error) {
	state, _, e := s.read(ctx)
	if e != nil {
		return 0, e
	}
	r := state.Releases[id]
	if state.Stopped || r == nil || r.Project != project || r.SHA != sha || r.Version != target || r.ForgeStatus != "PENDING" {
		return 0, denied
	}
	d := forge.Distribution{Project: project, Version: target, SHA: sha, Digest: r.Digest}
	for _, obj := range []struct {
		id, kind string
		dest     *[]byte
	}{
		{r.Artifact, "web.zip", &d.Archive}, {r.SBOM, "sbom.json", &d.SBOM}, {r.Evidence, "release.json", &d.Evidence},
	} {
		var digest string
		if err := s.DB.QueryRow(ctx, "SELECT content,digest FROM objects WHERE id=$1 AND project=$2 AND sha=$3 AND kind=$4", obj.id, project, sha, obj.kind).Scan(obj.dest, &digest); err != nil {
			return 0, err
		}
		if digest != artifact.Hash(*obj.dest) {
			return 0, gitstore.ErrConflict
		}
	}
	return s.Forge.Publish(ctx, d)
}
