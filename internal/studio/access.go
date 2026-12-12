package studio

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
)

// Herlees de sessie nadat eventuele andere schrijvers hun transactie hebben
// afgesloten. De eerste controle vond al bij het begin van de aanvraag plaats.
func (u session) current(m *change) error {
	var present bool
	if err := m.tx.QueryRow(m.ctx, `SELECT EXISTS(
 SELECT 1 FROM sessions s JOIN accounts a ON a.id=s.account
 WHERE s.digest=$1 AND s.csrf=$2 AND s.expires_at>now() AND NOT a.revoked
 AND a.id=$3 AND a.role=$4 AND a.project=$5
 AND (EXISTS(SELECT 1 FROM second_factor WHERE account=a.id))=$6)`,
		u.Digest, u.CSRF, u.ID, u.Role, u.Project, u.MFA).Scan(&present); err != nil {
		return err
	}
	if !present {
		return loginRequired
	}
	return nil
}

// Bewaar alleen een vaste categorie. Geen pad, opgegeven account, werkersleutel,
// herstelcode of inhoud van een geweigerde opdracht komt in het logboek.
func (a *API) recordDenial(r *http.Request, path, peer string, err error) {
	var f *Fault
	if !errors.As(err, &f) || (f.Code != 403 && f.Code != 401 && !(f.Code == 404 && strings.HasPrefix(path, "artifacts/"))) || !a.rate("audit:"+peer, 24) {
		return
	}
	kind, _, _ := strings.Cut(path, "/")
	category := "opdracht"
	switch kind {
	case "bootstrap", "login", "mfa", "logout":
		category = "aanmelding"
	case "workers", "runners", "jobs", "tools":
		category = "worker"
	case "artifacts", "projects", "events":
		category = "project"
	case "approvals", "releases", "deployments":
		category = "uitgifte"
	case "accounts", "emergency":
		category = "beheer"
	}
	actor := "onbekend"
	if u, e := a.auth(r); e == nil {
		actor = u.ID
	}
	if _, e := a.change(r.Context(), actor, once{}, func(m *change) (Result, error) {
		m.emit("", "studio", "access.denied", "Toegang geweigerd voor "+category)
		return nil, nil
	}); e != nil {
		slog.Warn("Weigering kon niet in het logboek worden vastgelegd")
	}
}
