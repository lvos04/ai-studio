package studio

import (
	"context"
	"errors"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/forge"
	"studio.local/lds/internal/gitstore"
)

type TicketRequest struct {
	Project string `json:"project"`
	SHA     string `json:"commit"`
	Title   string `json:"title"`
	Body    string `json:"body"`
}
type Ticket struct {
	TicketRequest
	ID      string    `json:"id"`
	Number  int64     `json:"number"`
	Created time.Time `json:"created"`
	Closed  bool      `json:"closed"`
	Sync    string    `json:"sync"`
}

func (m *change) NewTicket(in TicketRequest) (Result, error) {
	p := m.Projects[in.Project]
	if p == nil {
		return nil, missing
	}
	if m.service.Forge == nil || m.Stopped {
		return nil, denied
	}
	if p.Git != "SYNCED" || p.SHA != in.SHA {
		return nil, conflict("Controleer de actuele versie in Forgejo")
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(in.Body)
	if !artifact.SafeText(in.Title, 100) || strings.ContainsAny(in.Title, "\n\r") || !artifact.SafeText(in.Body, 1500) || strings.ContainsAny(in.Title+in.Body, "@<>") {
		return nil, invalid("Gebruik een korte omschrijving zonder vermeldingen, opmaakcodes of geheimen")
	}
	count := 0
	for _, i := range m.Tickets {
		if i.Project == p.ID {
			count++
		}
	}
	if count >= 180 {
		return nil, conflict("Het maximale aantal meldingen in dit project is bereikt")
	}
	t := &Ticket{TicketRequest: in, ID: artifact.ID(), Created: m.now, Sync: "PENDING"}
	m.Tickets[t.ID] = t
	m.enqueue(p.ID, t.ID, "open", t.SHA, "issue.sync")
	return Result{"id": t.ID, "state": t.Sync}, nil
}

type TicketAction struct {
	Action  string `json:"action"`
	Confirm string `json:"confirm"`
}

func (m *change) TicketAction(id string, in TicketAction) (Result, error) {
	t := m.Tickets[id]
	if t == nil {
		return nil, missing
	}
	if m.service.Forge == nil || m.Stopped || t.Title != in.Confirm {
		return nil, denied
	}
	if t.Sync == "PENDING" {
		return nil, conflict("De melding wacht nog op bevestiging")
	}
	switch in.Action {
	case "close", "open":
		if t.Sync != "SYNCED" || t.Closed == (in.Action == "close") {
			return nil, conflict("De melding is al gewijzigd")
		}
		t.Closed = in.Action == "close"
	case "retry":
		if t.Sync != "BLOCKED" {
			return nil, denied
		}
	default:
		return nil, invalid("Onbekende actie")
	}
	t.Sync = "PENDING"
	m.enqueue(t.Project, t.ID, in.Action, t.SHA, "issue.sync")
	return Result{"id": t.ID, "state": t.Sync}, nil
}
func (s *Service) pushTicket(ctx context.Context, pid, id, sha string) (int64, error) {
	state, _, e := s.read(ctx)
	if e != nil {
		return 0, e
	}
	t := state.Tickets[id]
	if state.Stopped || t == nil || t.SHA != sha || t.Project != pid || t.Sync != "PENDING" {
		return 0, denied
	}
	return s.Forge.EnsureTicket(ctx, forge.Ticket{ID: id, Project: pid, SHA: t.SHA, Title: t.Title, Body: t.Body, Closed: t.Closed, Number: t.Number})
}
func (m *change) ticketResult(pid, id, event string, attempt int, num int64, err error) (Result, error) {
	t := m.Tickets[id]
	if t == nil || t.Project != pid {
		return nil, missing
	}
	if err != nil {
		msg := "Melding niet bevestigd. Controleer het lees- en schrijfrecht voor meldingen."
		if attempt < 4 && !errors.Is(err, gitstore.ErrConflict) {
			_, e := m.tx.Exec(m.ctx, "UPDATE outbox SET attempts=attempts+1,available_at=now()+make_interval(secs=>$2),last_error=$3 WHERE event_id=$1", event, 1<<attempt, msg)
			m.emit(pid, id, "issue.retry", msg)
			return nil, e
		}
		t.Sync = "BLOCKED"
		m.emit(pid, id, "issue.blocked", msg)
	} else {
		t.Number = num
		t.Sync = "SYNCED"
		m.emit(pid, id, "issue.confirmed", "Inhoud en status van de melding in Forgejo gecontroleerd")
	}
	_, e := m.tx.Exec(m.ctx, "UPDATE outbox SET done_at=now(),attempts=attempts+1 WHERE event_id=$1", event)
	return nil, e
}
