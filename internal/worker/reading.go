package worker

import (
	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
)

// De worker verwerkt een gesloten set bewerkingen. De bron blijft in het
// geheugen. Bij herbouw wordt het eerder vastgelegde webpakket opnieuw gemaakt.
func readTask(in contract.Claim) contract.Result {
	res := contract.Result{Lease: in.Lease, Fault: "TEST_FAILED", Summary: "De leesopdracht of versie is ongeldig"}
	if in.Reading == nil || in.Program != nil || in.BuildImage || in.Delegate || len(in.Artifact) > 0 || in.Browser != "" ||
		in.Prompt != "" || in.Reading.SourceJob == in.Job || in.Files.Validate() != nil || !in.Reading.Allowed(in.Files.Names()) {
		return res
	}
	digest := in.Digest
	if in.Reading.Command == "herbouw" {
		body, err := Build(in.Files)
		if err != nil || artifact.Hash(body) != in.Digest {
			return res
		}
		digest = artifact.Hash(body)
	}
	antwoord, ok := in.Reading.Expected(in.Files, in.SHA, digest)
	if !ok {
		return res
	}
	res.Readback = &antwoord
	res.Fault = ""
	res.Summary = "Leesopdracht op de getoetste versie verwerkt"
	return res
}
