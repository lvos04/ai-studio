package studio

import (
	"encoding/json"
	"net/http"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/contract"
	"studio.local/lds/internal/webimage"
)

func (a *API) releaseImage(w http.ResponseWriter, r *http.Request, u session, v *Release, kind string) error {
	if v == nil || v.Image == nil || !u.Can(v.Project) {
		return missing
	}
	if !a.rate("image:"+u.ID, 20) {
		return &Fault{429, "Wacht even voor de volgende download"}
	}
	// Het opgeslagen uitgiftebewijs legt alle hashes en de oorspronkelijke
	// configuratie vast. Een nieuwere webdienst vervangt de oude laag nooit.
	get := func(id, name, hash string) ([]byte, error) {
		var b []byte
		if e := a.DB.QueryRow(r.Context(), "SELECT content FROM objects WHERE id=$1 AND project=$2 AND sha=$3 AND kind=$4 AND digest=$5", id, v.Project, v.SHA, name, hash).Scan(&b); e != nil || artifact.Hash(b) != hash {
			return nil, conflict("Onderdeel van het image ontbreekt of wijkt af")
		}
		return b, nil
	}
	proof, e := get(v.Evidence, "release.json", v.EvidenceDigest)
	if e != nil {
		return e
	}
	var checked struct {
		Commit  string         `json:"commit"`
		Digest  string         `json:"digest"`
		Install string         `json:"install_profile_sha256"`
		Image   contract.Image `json:"image"`
	}
	if json.Unmarshal(proof, &checked) != nil || checked.Commit != v.SHA || checked.Digest != v.Digest || checked.Image != *v.Image {
		return conflict("Uitgiftebewijs en image verschillen")
	}
	if (v.Install != nil) != (checked.Install != "") || v.Install != nil && (*v.Install != webimage.Profile(checked.Image, v.SHA) || checked.Install != artifact.Hash(artifact.JSON(v.Install))) {
		return conflict("Het wizardprofiel hoort niet bij deze uitgave")
	}
	b, e := get(v.Artifact, "web.zip", v.Digest)
	if e != nil {
		return e
	}
	layer, e := get(v.Runtime, "webdienst.tar.gz", v.Image.Runtime)
	if e != nil {
		return e
	}
	pack, e := webimage.Restore(v.Project, v.SHA, b, layer, checked.Image)
	if e != nil {
		return conflict("Herbouw van het archief wijkt af")
	}
	base := "lds-web-" + v.SHA[:12]
	switch kind {
	case "image":
		download(w, base+".tar", "application/x-tar", pack.Archive)
	case "image-sbom":
		download(w, base+".cdx.json", "application/json", pack.SBOM)
	case "image-profile":
		if v.Install == nil {
			return missing
		}
		download(w, base+"-wizard.json", "application/json", artifact.JSON(v.Install))
	case "image-manual":
		download(w, base+"-installatie.md", "text/markdown; charset=utf-8", webimage.Instructions(pack.Identity, v.SHA))
	default:
		return missing
	}
	return nil
}
