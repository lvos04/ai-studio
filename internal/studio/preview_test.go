package studio

import "testing"

func TestPreviewVereistOnafhankelijkeControleBijDezelfdeBron(t *testing.T) {
	s := fresh()
	g := &Goal{ID: "controle", Project: "agenda", SHA: "actueel", Artifact: "pakket", Digest: "digest"}
	for _, step := range plan {
		j := &Job{ID: step.kind, Kind: step.kind, Goal: g.ID, Project: g.Project, State: "SUCCEEDED", Worker: step.role, SHA: g.SHA, Evidence: "bewijs"}
		s.Jobs[j.ID] = j
		g.Plan = append(g.Plan, j.ID)
	}
	s.Jobs["analyse"].SHA = "begin"
	for _, g.State = range []string{"WAITING_REVIEW", "WAITING_APPROVAL", "SUCCEEDED"} {
		if !s.previewAllowed(g) {
			t.Fatal("preview ontbreekt", g.State)
		}
	}
	for _, g.State = range []string{"FAILED", "BLOCKED", "CANCELED", "RUNNING", "QUEUED"} {
		if s.previewAllowed(g) {
			t.Fatal("preview ondanks status", g.State)
		}
	}
	g.State = "SUCCEEDED"
	s.Stopped = true
	if s.previewAllowed(g) {
		t.Fatal("noodstop")
	}
	s.Stopped = false
	for i, id := range g.Plan {
		j := s.Jobs[id]
		delete(s.Jobs, id)
		if s.previewAllowed(g) {
			t.Fatal("ontbrekende stap", i)
		}
		s.Jobs[id] = j
		j.State = "FAILED"
		if s.previewAllowed(g) {
			t.Fatal("mislukte stap", i)
		}
		j.State = "SUCCEEDED"
		j.Evidence = ""
		if s.previewAllowed(g) {
			t.Fatal("ontbrekend bewijs", i)
		}
		j.Evidence = "bewijs"
	}
	review := s.Jobs["review"]
	for _, review.Worker = range []string{"", "maker", "ci"} {
		if s.previewAllowed(g) {
			t.Fatal("geen onafhankelijke controle")
		}
	}
	review.Worker = "audit"
	review.SHA = "vorig"
	if s.previewAllowed(g) {
		t.Fatal("controle van andere versie")
	}
	review.SHA = g.SHA
	review.Project = "ander"
	if s.previewAllowed(g) {
		t.Fatal("controle van ander project")
	}
}
