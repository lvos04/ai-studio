package studio

import (
	"context"
	"log/slog"
	"time"

	"studio.local/lds/internal/capacity"
)

// StartGuard wordt één keer uitgevoerd voor het openen van de TLS-poort.
// Meetwaarden worden niet telkens in de transactietoestand geschreven.
func (s *Service) StartGuard(ctx context.Context, signal string) {
	s.Guard = capacity.New(s.Data, signal)
	measure := func() {
		value, changed := s.Guard.Measure(s.Now())
		if !changed {
			return
		}
		_, e := s.change(ctx, "capaciteitscontrole", once{}, func(m *change) (Result, error) {
			m.emit("", "studio", "capacity.changed", "Capaciteit beheercontainer · "+value.Mode+" · extern signaal "+value.External)
			return Result{}, nil
		})
		if e != nil && ctx.Err() == nil {
			slog.Warn("Capaciteitsstatus kon niet worden vastgelegd")
		}
	}
	measure()
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				measure()
			}
		}
	}()
}

func (s *Service) pressure(p Pressure, now time.Time) Pressure {
	sample := s.Guard.Read(now)
	if sample == nil {
		return p
	}
	if sample.Mode == capacity.Stop || sample.Mode == capacity.Slow && p.Mode != capacity.Stop {
		p.Mode = sample.Mode
		p.Reason = sample.Reason
		p.Last = sample.Measured
	}
	return p
}
func (m *change) dispatch(role string, program bool) bool {
	mode := m.service.pressure(m.Pressure, m.now).Mode
	return mode == capacity.Healthy || mode == capacity.Slow && role != "ci" && !program
}
