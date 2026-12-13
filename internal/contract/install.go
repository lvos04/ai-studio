package contract

// InstallProfile beschrijft de vaste velden van een afzonderlijk proefproject.
// Het is een invulhulp. Het geeft geen opdracht aan een gastheer of beheer-API.
type InstallProfile struct {
	Schema     string `json:"schema"`
	System     string `json:"system"`
	Catalog    string `json:"catalog"`
	Commit     string `json:"commit"`
	Digest     string `json:"digest"`
	Archive    string `json:"archive_sha256"`
	Name       string `json:"app_name"`
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Platform   string `json:"platform"`
	User       int    `json:"user"`
	Group      int    `json:"group"`
	Protocol   string `json:"protocol"`
	HostPort   int    `json:"host_port"`
	Port       int    `json:"container_port"`
	Timezone   string `json:"timezone"`
	Restart    string `json:"restart"`
	Health     string `json:"health"`
	CPUs       int    `json:"cpus"`
	Memory     int    `json:"memory_mb"`
	Storage    string `json:"storage"`
	Published  bool   `json:"published"`
}
