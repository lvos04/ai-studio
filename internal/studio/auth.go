package studio

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/argon2"
	"studio.local/lds/internal/artifact"
)

const cookieName = "__Host-lds"
const sessionTime = 8 * time.Hour

var loginPattern = regexp.MustCompile(`^[a-z][a-z0-9._-]{2,39}$`)
var hashSlots = make(chan struct{}, 2)

func password(pass string, salt []byte) string {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	if salt == nil {
		salt = make([]byte, 16)
		rand.Read(salt)
	}
	digest := argon2.IDKey([]byte(pass), salt, 3, 32768, 1, 32)
	return "argon2id-v1." + base64.RawStdEncoding.EncodeToString(salt) + "." + base64.RawStdEncoding.EncodeToString(digest)
}
func verifyPassword(pass, hash string) bool {
	parts := strings.Split(hash, ".")
	if len(parts) != 3 || parts[0] != "argon2id-v1" {
		password(pass, nil)
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(parts[1])
	if e != nil || len(salt) != 16 {
		return false
	}
	return same(password(pass, salt), hash)
}
func authCookie(w http.ResponseWriter, raw string) {
	seconds := int(sessionTime / time.Second)
	if raw == "" {
		seconds = -1
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: raw, Secure: true, HttpOnly: true, Path: "/", SameSite: http.SameSiteStrictMode, MaxAge: seconds})
}
func (s *Service) Bootstrap(ctx context.Context) error {
	file := filepath.Join(s.Data, "startcode")
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(7114233)"); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM accounts WHERE role='owner')").Scan(&exists); e != nil {
		return e
	}
	if exists {
		os.Remove(file)
		return nil
	}
	if s.Wizard {
		// De browser bewaart de eenmalige code. Alleen de controlewaarde komt uit het formulier.
		digest := os.Getenv("LDS_ACTIVATION_SHA256")
		if digest == "" {
			_, e = tx.Exec(ctx, "DELETE FROM bootstrap WHERE id=1")
		} else if regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(digest) {
			_, e = tx.Exec(ctx, `INSERT INTO bootstrap(id,digest,expires_at) VALUES(1,$1,now()+interval '30 minutes')
              ON CONFLICT(id) DO UPDATE SET digest=excluded.digest,expires_at=excluded.expires_at
              WHERE bootstrap.digest<>excluded.digest`, digest)
		} else {
			return errors.New("ongeldige controlewaarde voor activering")
		}
		if e != nil {
			return e
		}
		return tx.Commit(ctx)
	}
	var digest string
	e = tx.QueryRow(ctx, "SELECT digest FROM bootstrap WHERE id=1 AND expires_at>now()").Scan(&digest)
	if e == nil {
		if current, err := ReadFile(file); err == nil && same(digest, scopeHash("start", current)) {
			return nil
		}
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	raw := artifact.Random()
	if e = atomicFile(file, []byte(raw+"\n")); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO bootstrap(id,digest,expires_at) VALUES(1,$1,now()+interval '30 minutes')
 ON CONFLICT(id) DO UPDATE SET digest=excluded.digest,expires_at=excluded.expires_at`, scopeHash("start", raw))
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func atomicFile(path string, body []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".nieuw-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(body); err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

type Login struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	Code     string `json:"code"`
	OTP      string `json:"otp"`
}

func validLogin(l Login) bool {
	return loginPattern.MatchString(l.Login) && len(l.Password) >= 14 && len(l.Password) <= 256
}
func (s *Service) createFirst(ctx context.Context, in Login) error {
	if !validLogin(in) {
		return invalid("Gebruik 3–40 kleine letters of cijfers voor de naam en minstens 14 tekens voor het wachtwoord")
	}
	if len(in.Code) < 32 {
		return denied
	}
	_, e := s.change(ctx, "eerste-start", once{}, func(m *change) (Result, error) {
		code := strings.TrimSpace(in.Code)
		digest := scopeHash("start", code)
		if s.Wizard {
			digest = scopeHash("start", s.Installation, code)
		}
		tag, e := m.tx.Exec(ctx, `DELETE FROM bootstrap WHERE id=1 AND digest=$1 AND expires_at>now() AND NOT EXISTS(SELECT 1 FROM accounts)`, digest)
		if e != nil {
			return nil, e
		}
		if tag.RowsAffected() != 1 {
			return nil, denied
		}
		id := artifact.ID()
		_, e = m.tx.Exec(ctx, `INSERT INTO accounts(id,login,password_hash,role,project) VALUES($1,$2,$3,'owner','')`, id, in.Login, password(in.Password, nil))
		if e != nil {
			return nil, e
		}
		m.emit("", id, "account.bootstrapped", "Beheerdersaccount aangemaakt. Startcode verbruikt.")
		return nil, nil
	})
	if e == nil {
		os.Remove(filepath.Join(s.Data, "startcode"))
	}
	return e
}
func (s *Service) signin(ctx context.Context, in Login) (string, error) {
	if !validLogin(in) {
		return "", loginRequired
	}
	var id, hash string
	var sealed []byte
	var last int64
	e := s.DB.QueryRow(ctx, `SELECT a.id,a.password_hash,k.sealed,coalesce(k.last_step,0) FROM accounts a LEFT JOIN second_factor k ON k.account=a.id WHERE a.login=$1 AND NOT a.revoked`, in.Login).Scan(&id, &hash, &sealed, &last)
	if !verifyPassword(in.Password, hash) || e != nil {
		return "", loginRequired
	}
	raw := artifact.Random()
	_, e = s.change(ctx, id, once{}, func(m *change) (Result, error) {
		if len(sealed) > 0 {
			if s.Seal == nil {
				return nil, loginRequired
			}
			seed, err := s.Seal.Open(nil, nil, sealed, []byte(id))
			if err != nil {
				return nil, loginRequired
			}
			step, valid := otpStep(seed, in.OTP, m.now)
			if !valid || step <= last {
				return nil, loginRequired
			}
			tag, err := m.tx.Exec(ctx, "UPDATE second_factor SET last_step=$1 WHERE account=$2 AND last_step<$1", step, id)
			if err != nil || tag.RowsAffected() != 1 {
				return nil, loginRequired
			}
		}
		if _, err := m.tx.Exec(ctx, "DELETE FROM sessions WHERE expires_at<now()"); err != nil {
			return nil, err
		}
		tag, err := m.tx.Exec(ctx, `INSERT INTO sessions(digest,account,csrf,expires_at)
 SELECT $1,id,$3,$4 FROM accounts WHERE id=$2 AND NOT revoked AND password_hash=$5 AND
 (EXISTS(SELECT 1 FROM second_factor WHERE account=$2))=$6`, scopeHash("sessie", raw), id, artifact.Random(), m.now.Add(sessionTime), hash, len(sealed) > 0)
		if err != nil || tag.RowsAffected() != 1 {
			return nil, loginRequired
		}
		m.emit("", id, "session.started", "Lokaal aangemeld")
		return nil, nil
	})
	if e != nil {
		return "", e
	}
	return raw, nil
}

type session struct {
	Actor
	CSRF   string `json:"csrf"`
	MFA    bool   `json:"mfa"`
	Digest string `json:"-"`
}

func (s *Service) auth(r *http.Request) (session, error) {
	var user session
	c, e := r.Cookie(cookieName)
	if e != nil || len(c.Value) != 43 {
		return user, loginRequired
	}
	user.Digest = scopeHash("sessie", c.Value)
	e = s.DB.QueryRow(r.Context(), `SELECT a.id,a.login,a.role,a.project,s.csrf,
 EXISTS(SELECT 1 FROM second_factor WHERE account=a.id)
 FROM sessions s JOIN accounts a ON a.id=s.account WHERE s.digest=$1 AND s.expires_at>now() AND NOT a.revoked`, user.Digest).Scan(&user.ID, &user.Name, &user.Role, &user.Project, &user.CSRF, &user.MFA)
	if e != nil {
		return user, loginRequired
	}
	if r.Method != "GET" && r.Method != "HEAD" && !same(user.CSRF, r.Header.Get("X-LDS-CSRF")) {
		return user, denied
	}
	return user, nil
}
func (m *change) addReader(login, pass, project, role string) (Result, error) {
	if !validLogin(Login{Login: login, Password: pass}) || m.Projects[project] == nil || role != "viewer" && role != "reviewer" {
		return nil, invalid("Ongeldige lezer, rol of project")
	}
	id := artifact.ID()
	tag, err := m.tx.Exec(m.ctx, "INSERT INTO accounts(id,login,password_hash,role,project) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", id, login, password(pass, nil), role, project)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, conflict("Deze accountnaam is in gebruik")
	}
	m.emit(project, id, "account.invited", "Projecttoegang aangemaakt")
	return Result{"id": id}, nil
}
func (m *change) removeReader(id string) (Result, error) {
	var project string
	if e := m.tx.QueryRow(m.ctx, "UPDATE accounts SET revoked=true WHERE id=$1 AND role<>'owner' RETURNING project", id).Scan(&project); e != nil {
		return nil, missing
	}
	if _, e := m.tx.Exec(m.ctx, "DELETE FROM sessions WHERE account=$1", id); e != nil {
		return nil, e
	}
	m.emit(project, id, "account.revoked", "Projecttoegang ingetrokken")
	return Result{"id": id}, nil
}
func (s *Service) LoadMaster(file string) error {
	v, e := ReadFile(file)
	if e != nil {
		return e
	}
	key, e := base64.RawURLEncoding.DecodeString(v)
	if e != nil || len(key) != 32 {
		return errors.New("mastersleutel moet uit 32 bytes bestaan")
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return e
	}
	s.Seal, e = cipher.NewGCMWithRandomNonce(block)
	return e
}
func otpStep(seed []byte, otp string, now time.Time) (int64, bool) {
	for _, delta := range []int64{0, -1, 1} {
		step := now.Unix()/30 + delta
		h := hmac.New(sha1.New, seed)
		h.Write(binary.BigEndian.AppendUint64(nil, uint64(step)))
		sum := h.Sum(nil)
		offset := sum[len(sum)-1] & 15
		code := (binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff) % 1000000
		if same(fmt.Sprintf("%06d", code), otp) {
			return step, true
		}
	}
	return 0, false
}
func (s *Service) factorStart(u session) (Result, error) {
	if s.Seal == nil || u.MFA {
		return nil, denied
	}
	b := make([]byte, 20)
	rand.Read(b)
	challenge := s.Seal.Seal(nil, nil, append(binary.BigEndian.AppendUint64(nil, uint64(s.Now().Add(5*time.Minute).Unix())), b...), []byte(u.Digest))
	return Result{"seed": base32.StdEncoding.EncodeToString(b), "challenge": base64.RawURLEncoding.EncodeToString(challenge)}, nil
}
func (m *change) factorActivate(u session, challenge, otp string) (Result, error) {
	if m.service.Seal == nil || u.MFA {
		return nil, denied
	}
	b, e := base64.RawURLEncoding.DecodeString(challenge)
	if e != nil {
		return nil, denied
	}
	raw, e := m.service.Seal.Open(nil, nil, b, []byte(u.Digest))
	if e != nil || len(raw) != 28 || int64(binary.BigEndian.Uint64(raw[:8])) <= m.now.Unix() {
		return nil, denied
	}
	seed := raw[8:]
	step, ok := otpStep(seed, otp, m.now)
	if !ok {
		return nil, denied
	}
	sealed := m.service.Seal.Seal(nil, nil, seed, []byte(u.ID))
	_, e = m.tx.Exec(m.ctx, "INSERT INTO second_factor(account,sealed,last_step) VALUES($1,$2,$3)", u.ID, sealed, step)
	if e != nil {
		return nil, e
	}
	_, e = m.tx.Exec(m.ctx, "DELETE FROM sessions WHERE account=$1 AND digest<>$2", u.ID, u.Digest)
	m.emit("", u.ID, "account.mfa", "Tweede factor geactiveerd")
	return Result{"mfa": true}, e
}
