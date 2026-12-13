package studio

import (
	"net/http/httptest"
	"testing"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/webimage"
	"studio.local/lds/internal/worker"
)

func TestBegrensdeWebuitgave(t *testing.T) {
	if !webimage.Available() {
		t.Skip("bouw eerst de webdienst met npm run build")
	}
	l := startLab(t, false)
	l.setup()
	l.runner(false)
	l.do(func(m *change) (Result, error) {
		if _, e := m.CancelGoal(l.goal, "Kies een OCI-recept"); e != nil {
			return nil, e
		}
		r, e := m.Goal(GoalRequest{Project: l.project, Prompt: "Lokaal scorebord", Recipe: "teller", BuildImage: true})
		if e == nil {
			l.goal = r["id"].(string)
		}
		return r, e
	})
	l.step("maker")
	l.step("maker")
	c := l.claim("ci")
	if !c.BuildImage {
		t.Fatal("image ontbreekt in bouwopdracht")
	}
	forged := worker.Run(c)
	if forged.Image == nil || forged.Fault != "" {
		t.Fatal("image niet gebouwd")
	}
	forged.Image.Config = artifact.Hash(nil)
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["ci"], forged) })
	forged.Image = nil
	l.refuse(func(m *change) (Result, error) { return m.Finish(l.keys["ci"], forged) })
	l.finish("ci", c)
	verify := l.claim("ci")
	changed := *verify.Image
	changed.SBOM = artifact.Hash(nil)
	original := verify.Image
	verify.Image = &changed
	if worker.Run(verify).Fault != "TEST_FAILED" {
		t.Fatal("gewijzigde softwarelijst geaccepteerd")
	}
	verify.Image = original
	l.finish("ci", verify)
	l.step("audit")
	state := l.read()
	approval := state.Approvals[state.Goals[l.goal].Approval]
	l.refuse(func(m *change) (Result, error) {
		m.Goals[l.goal].Image.Digest = "sha256:" + artifact.Hash(nil)
		return m.Decision(approval.ID, Decision{Approve: true, Hash: approval.Hash, Reason: "Andere digest"})
	})
	r := l.publishGoal()
	api := &API{Service: l.s, limits: map[string]bucket{}}
	req := httptest.NewRequest("GET", "/v1/releases/"+r.ID+"/image", nil)
	req = req.WithContext(l.ctx)
	bad := session{Actor: Actor{ID: artifact.ID(), Role: "reader", Project: artifact.ID()}}
	if api.releaseImage(httptest.NewRecorder(), req, bad, r, "image") != missing {
		t.Fatal("geen projectafscherming")
	}
	good := session{Actor: Actor{ID: artifact.ID(), Role: "reader", Project: l.project}}
	for _, kind := range []string{"image", "image-sbom", "image-manual", "image-profile"} {
		w := httptest.NewRecorder()
		if e := api.releaseImage(w, req, good, r, kind); e != nil || w.Code != 200 || artifact.Hash(w.Body.Bytes()) != w.Header().Get("X-Content-SHA256") {
			t.Fatal("download", kind, e)
		}
	}
	if r.Install == nil || r.Install.Commit != r.SHA || r.Install.Digest != r.Image.Digest || r.Install.CPUs != 1 || r.Install.Published {
		t.Fatal("Verkeerd wizardprofiel")
	}
	if api.releaseImage(httptest.NewRecorder(), req, bad, r, "image-profile") != missing {
		t.Fatal("Andere projectbevoegdheid geaccepteerd")
	}
	origineel := r.Install
	r.Install = nil
	if api.releaseImage(httptest.NewRecorder(), req, good, r, "image-profile") == nil {
		t.Fatal("Ontbrekend wizardprofiel niet opgemerkt")
	}
	ander := *origineel
	ander.User++
	r.Install = &ander
	if api.releaseImage(httptest.NewRecorder(), req, good, r, "image-profile") == nil {
		t.Fatal("Gewijzigde gebruiker geaccepteerd")
	}
	r.Install = origineel
	r.Image.Archive = artifact.Hash(nil)
	if api.releaseImage(httptest.NewRecorder(), req, good, r, "image") == nil {
		t.Fatal("onjuiste koppeling met bewijs")
	}
	t.Log("Afwijkende workeruitvoer, vervangen digest, andermans project en afwijkende metadata geweigerd.")
}
