package contract

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"studio.local/lds/internal/artifact"
)

// Reading is één vaste, niet-schrijvende opdracht op een kopie in het geheugen.
// De parser heeft geen shellsyntaxis, omgevingsvariabelen of toegang tot een besturingssysteem.
type Reading struct {
	SourceJob string `json:"source_job"`
	Command   string `json:"command"`
}

type Readback struct {
	SourceJob string `json:"source_job"`
	Command   string `json:"command"`
	SHA       string `json:"commit"`
	Output    string `json:"output"`
}

func (r Reading) Allowed(files []string) bool {
	if len(r.SourceJob) != 24 || !artifact.SafeText(r.Command, 200) || strings.ContainsAny(r.Command, "\n\r\t") {
		return false
	}
	switch r.Command {
	case "ls", "git rev-parse HEAD", "herbouw":
		return true
	}
	for _, prefix := range []string{"wc -c ", "sha256sum "} {
		if p, ok := strings.CutPrefix(r.Command, prefix); ok {
			return artifact.SafePath(p) && slices.Contains(files, p)
		}
	}
	return false
}

// Expected controleert het antwoord zonder programma's te starten. Bij
// herbouw komt de verwachte digest uit de eerdere onafhankelijke verificatie.
func (r Reading) Expected(f artifact.Files, sha, digest string) (Readback, bool) {
	if len(sha) != 40 || len(digest) != 64 || f.Validate() != nil || f.CheckManifest() != nil || !r.Allowed(f.Names()) {
		return Readback{}, false
	}
	out := Readback{SourceJob: r.SourceJob, Command: r.Command, SHA: sha}
	switch r.Command {
	case "ls":
		out.Output = strings.Join(f.Names(), "\n")
	case "git rev-parse HEAD":
		out.Output = sha
	case "herbouw":
		out.Output = fmt.Sprintf("%s  web.zip", digest)
	default:
		if p, ok := strings.CutPrefix(r.Command, "wc -c "); ok {
			out.Output = strconv.Itoa(len(f[p])) + "  " + p
		} else {
			p := strings.TrimPrefix(r.Command, "sha256sum ")
			out.Output = artifact.Hash([]byte(f[p])) + "  " + p
		}
	}
	if !artifact.SafeText(out.Output, 24<<10) {
		return Readback{}, false
	}
	return out, true
}
