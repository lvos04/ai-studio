package studio

import (
	"context"
	"fmt"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/checkedjson"
)

// De lokale starter beheert precies drie vaste processen in het bewaarlab.
// De beheerdienst krijgt geen opdrachtregel, bestandsnaam of luisteradres.
// Een gekoppeld paar anonieme sockets bestaat alleen tijdens deze sessie.
type workbench struct {
	conn    net.Conn
	command sync.Mutex
	mu      sync.RWMutex
	slots   map[string]string
}

type renewal struct {
	Role     string `json:"role"`
	Previous string `json:"previous"`
	ID       string `json:"id"`
	Code     string `json:"code"`
}

var localID = regexp.MustCompile("^[0-9a-f]{24}$")

func (s *Service) AttachWorkbench(fd string) (func(), error) {
	n, err := strconv.ParseUint(fd, 10, 16)
	if err != nil || n < 3 || !s.Lab || s.workbench != nil {
		return nil, denied
	}
	f := os.NewFile(uintptr(n), "lokale-werkplaats")
	if f == nil {
		return nil, denied
	}
	defer f.Close()
	conn, err := net.FileConn(f)
	if err != nil {
		return nil, denied
	}
	if conn.LocalAddr().Network() != "unixpacket" || conn.RemoteAddr() == nil {
		conn.Close()
		return nil, denied
	}
	b := &workbench{conn: conn}
	s.workbench = b
	go b.initialize()
	return func() { conn.Close() }, nil
}

func (b *workbench) receive(v any) error {
	var buf [1024]byte
	n, err := b.conn.Read(buf[:])
	if err != nil || n < 2 || n == len(buf) {
		return denied
	}
	return checkedjson.Decode(buf[:n], v)
}

func (b *workbench) initialize() {
	var slots map[string]string
	if b.conn.SetReadDeadline(time.Now().Add(2*time.Minute)) != nil || b.receive(&slots) != nil || len(slots) != 3 {
		b.conn.Close()
		return
	}
	seen := map[string]bool{}
	for _, role := range []string{"ci", "maker", "audit"} {
		id := slots[role]
		if !localID.MatchString(id) || seen[id] {
			b.conn.Close()
			return
		}
		seen[id] = true
	}
	b.mu.Lock()
	b.slots = slots
	b.mu.Unlock()
}

func (b *workbench) localIDs() []string {
	if b == nil {
		return []string{}
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	ids := make([]string, 0, len(b.slots))
	for _, id := range b.slots {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (b *workbench) matches(n *Node) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return n != nil && n.ID != "" && b.slots[n.Role] == n.ID
}

func (b *workbench) deliver(r renewal) bool {
	var reply struct {
		ID string `json:"id"`
		OK bool   `json:"ok"`
	}
	var err error
	if err = b.conn.SetDeadline(time.Now().Add(18 * time.Second)); err == nil {
		_, err = b.conn.Write(artifact.JSON(r))
	}
	bad := err != nil || b.receive(&reply) != nil || reply.ID != r.ID
	b.mu.Lock()
	defer b.mu.Unlock()
	if bad {
		// De bevestiging kan verloren zijn. Lees de werkplaats pas na een
		// nieuwe start weer in en probeer geen tweede proces te registreren.
		b.slots = nil
		b.conn.Close()
		return false
	}
	if reply.OK {
		b.slots[r.Role] = r.ID
	}
	return reply.OK
}

func (m *change) renewal(id, name string) (renewal, error) {
	n := m.Nodes[id]
	b := m.service.workbench
	if !m.service.Lab || m.Stopped || b == nil || !b.matches(n) || n.Name != name || n.State != "REVOKED" || n.Program != nil || n.Project != "" || n.Native != "" {
		return renewal{}, denied
	}
	base := map[string]string{"ci": "Bouw", "maker": "Ontwerp", "audit": "Controle"}[n.Role]
	count := 1
	for _, v := range m.Nodes {
		if v.Role == n.Role {
			count++
		}
	}
	invite, err := m.Invite(InviteRequest{Role: n.Role, Name: fmt.Sprintf("%s %02d", base, count)})
	if err != nil {
		return renewal{}, err
	}
	r := renewal{n.Role, id, invite["id"].(string), invite["code"].(string)}
	m.emit("", r.ID, "worker.local.requested", "Nieuwe lokale worker voor een eerder ingetrokken koppeling")
	return r, nil
}

// De eenmalige code gaat na de databasecommit uitsluitend naar de starter.
// De herhaaltabel en de browser krijgen alleen het nummer van de aanvraag.
func (s *Service) replaceLocal(ctx context.Context, u session, op once, id, name string) (Result, error) {
	b := s.workbench
	if !s.Lab || !u.Owner() || op.Key == "" || b == nil {
		return nil, denied
	}
	if !b.command.TryLock() {
		return nil, conflict("Wacht tot de andere lokale worker is gekoppeld")
	}
	defer b.command.Unlock()
	var r renewal
	result, err := s.scopedChange(ctx, u.ID, op, u.current, func(m *change) (Result, error) {
		var err error
		r, err = m.renewal(id, name)
		if err != nil {
			return nil, err
		}
		return Result{"id": r.ID}, nil
	})
	if err != nil {
		return nil, err
	}
	afgewezen := conflict("De koppeling is niet bevestigd. Start de bewaarde werkplaats opnieuw en controleer de worker.")
	if r.ID == "" {
		// Een opgeslagen aanvraag is nog geen bewijs van een geslaagde
		// overdracht. Een eerder geweigerde herhaling mag niet alsnog slagen.
		var ok bool
		err = s.DB.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM events WHERE aggregate_id=$1 AND type='worker.local.confirmed')", result["id"]).Scan(&ok)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, afgewezen
		}
		return result, nil
	}
	confirmed := b.deliver(r)
	// Ook als de browser de verbinding verbreekt blijft een afgewezen
	// aanvraag niet als actieve uitnodiging bestaan.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.change(finish, u.ID, once{}, func(m *change) (Result, error) {
		n := m.Nodes[r.ID]
		if confirmed && n != nil && !n.LastSeen.IsZero() && n.State != "REVOKED" && !m.Stopped {
			m.emit("", r.ID, "worker.local.confirmed", "Lokale identiteit en koppeling bevestigd")
			return Result{}, nil
		}
		confirmed = false
		if n != nil {
			m.revoke(n)
			m.emit("", r.ID, "worker.local.failed", "De lokale starter bevestigde de nieuwe identiteit niet")
		}
		return Result{}, nil
	}); err != nil {
		return nil, err
	}
	if !confirmed {
		return nil, afgewezen
	}
	return result, nil
}
