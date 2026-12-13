package studio

import (
	"context"
	"net/http"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/capacity"
)

type LocalQuestion struct {
	Project string `json:"project"`
	Commit  string `json:"commit"`
	Text    string `json:"text"`
}

func (p *integrations) detect(ctx context.Context, base, key string) (string, error) {
	var catalog struct{ Data []struct{ ID string } }
	code, err := p.call(ctx, "GET", base+"/v1/models", key, nil, &catalog)
	if err != nil || code != 200 || len(catalog.Data) == 0 || !artifact.SafeText(catalog.Data[0].ID, 256) {
		return "", denied
	}
	return catalog.Data[0].ID, nil
}

// Optioneel rekenprofiel van een lokale adapter. Geen apparaatrecht of
// tv-reservering van de Hub. Een weigering blokkeert uitsluitend deze vraag.
type computeLease struct {
	ID    string    `json:"id"`
	Until time.Time `json:"expires_at"`
}

func (p *integrations) reserve(ctx context.Context, base string) (time.Time, func(), error) {
	if base == "" {
		return time.Time{}, func() {}, nil
	}
	var lease computeLease
	url := base + "/v1/leases"
	body := Result{"app_id": appID, "workload": "text", "ttl": 30}
	code, err := p.call(ctx, "POST", url, "", body, &lease)
	if err != nil || code != 201 || !uuid.MatchString(lease.ID) {
		return time.Time{}, nil, conflict("Geen rekenruimte toegewezen. Controleer het hardwarebeheer.")
	}
	release := func() {
		finish, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = p.call(finish, "DELETE", url+"/"+lease.ID, "", nil, nil)
	}
	// Eén begrensde beurt past volledig in de reservering, ook zonder verlenging.
	remaining := time.Until(lease.Until)
	if remaining < 20*time.Second || remaining > 31*time.Second {
		release()
		return time.Time{}, nil, conflict("De reservering is te kort of ongeldig.")
	}
	return lease.Until, release, nil
}
func (a *API) question(r *http.Request, u session, b []byte) (Result, error) {
	var q LocalQuestion
	if strict(b, &q) != nil || !artifact.SafeText(q.Text, 500) {
		return nil, invalid("Stel een korte tekstvraag tot 500 bytes zonder gevoelige gegevens.")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	p := &a.platform
	p.mu.Lock()
	cfg, key := p.cfg, p.engineKey
	if cfg.Engine == "" || p.active != nil {
		p.mu.Unlock()
		return nil, conflict("Controleer de lokale teksthulp of wacht op de lopende vraag.")
	}
	p.active = cancel
	p.mu.Unlock()
	defer func() { p.mu.Lock(); p.active = nil; p.mu.Unlock() }()
	allowed := func() bool {
		current, err := a.auth(r)
		if err != nil || !current.Owner() || current.ID != u.ID || ctx.Err() != nil {
			return false
		}
		state, _, err := a.read(ctx)
		if err != nil || state.Stopped || a.pressure(state.Pressure, a.Now()).Mode != capacity.Healthy {
			return false
		}
		project := state.Projects[q.Project]
		return project != nil && project.SHA == q.Commit && project.Target == "web" && project.Source == "nieuw"
	}
	if !allowed() {
		return nil, denied
	}
	id, err := p.detect(ctx, cfg.Engine, key)
	if err != nil {
		return nil, conflict("Geen lokale teksthulp beschikbaar. De webrecepten blijven bruikbaar.")
	}
	until, release, err := p.reserve(ctx, cfg.Manager)
	if err != nil {
		return nil, err
	}
	defer release()
	if !until.IsZero() {
		var stop context.CancelFunc
		ctx, stop = context.WithDeadline(ctx, until)
		defer stop()
	}
	if !allowed() {
		return nil, denied
	}
	body := Result{"model": id, "stream": false, "max_tokens": 512, "messages": []Result{{"role": "user", "content": q.Text}}}
	var result struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct{ Role, Content string }
		}
	}
	code, err := p.call(ctx, "POST", cfg.Engine+"/v1/chat/completions", key, body, &result)
	if err != nil || code != 200 || len(result.Choices) != 1 {
		return nil, conflict("Geen volledig antwoord van de lokale teksthulp.")
	}
	choice := result.Choices[0]
	if choice.Finish != "stop" || choice.Message.Role != "assistant" || !artifact.SafeText(choice.Message.Content, 8192) || (key != "" && strings.Contains(choice.Message.Content, key)) || !allowed() {
		return nil, conflict("Antwoord geweigerd. Controleer de projectversie, toegang en capaciteit.")
	}
	return Result{"reply": choice.Message.Content}, nil
}
