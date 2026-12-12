package gitstore

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"studio.local/lds/internal/artifact"
)

// Combine voert een driewegvergelijking uit zonder refs, index of werkboom te
// veranderen. De drie vaste bestandsnamen bevatten nooit invoer van de gebruiker.
func Combine(ctx context.Context, draft, base, current string) (string, int, error) {
	tmp := os.Getenv("TMPDIR")
	if !filepath.IsAbs(tmp) {
		return "", 0, errors.New("eigen tijdelijke map ontbreekt")
	}
	dir, e := os.MkdirTemp(tmp, "lds-vergelijk-")
	if e != nil {
		return "", 0, e
	}
	defer os.RemoveAll(dir)
	for file, content := range map[string]string{"concept": draft, "basis": base, "huidig": current} {
		if len(content) > artifact.MaxFile || strings.IndexByte(content, 0) != -1 {
			return "", 0, errors.New("onverwacht bestandstype")
		}
		if e = os.WriteFile(filepath.Join(dir, file), []byte(content), 0600); e != nil {
			return "", 0, e
		}
	}
	c, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, "git", "-c", "core.hooksPath=/dev/null", "merge-file", "--stdout", "--diff3", "--quiet",
		"-L", "Mijn concept", "-L", "Oorspronkelijk", "-L", "Huidige versie", "concept", "basis", "huidig")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_CEILING_DIRECTORIES=" + tmp, "LC_ALL=C"}
	raw, err := cmd.Output()
	collisions := 0
	if err != nil {
		var ex *exec.ExitError
		if !errors.As(err, &ex) || ex.ExitCode() < 1 || ex.ExitCode() > 127 || !HasMarkers(string(raw)) {
			return "", 0, errors.New("git kon deze tekst niet samenvoegen")
		}
		collisions = ex.ExitCode()
	}
	if len(raw) > artifact.MaxFile {
		return "", 0, errors.New("het samengevoegde bestand past niet binnen het maximum")
	}
	return string(raw), collisions, nil
}

func HasMarkers(s string) bool {
	for _, part := range strings.Split(s, "\n") {
		switch strings.TrimSpace(part) {
		case "<<<<<<< Mijn concept", "||||||| Oorspronkelijk", ">>>>>>> Huidige versie":
			return true
		}
	}
	return false
}
