//go:build linux

// Eenmalige herstelproef in de eigen QEMU-gast. De gast heeft geen netwerkkaart,
// geen toegang tot hostopslag en geen geconfigureerde beheersessie.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const machine = "LDS-HERSTEL-LAB"
const product = "/sys/class/dmi/id/product_name"
const origin = "https://studio.test:8443"
const pad = "/usr/local/bin:/usr/lib/postgresql/18/bin:/usr/sbin:/usr/bin:/sbin:/bin"

var terminal *os.File

func tekst(p string) string {
	d, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(d))
}
func meld(s string) { fmt.Fprintln(terminal, "LDS", s) }

func bereidVoor() error {
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "lo" {
		return errors.New("NETWERK")
	}
	fd, e := unix.Socket(unix.AF_INET6, unix.SOCK_DGRAM, 0)
	if e != nil {
		return errors.New("LOKAAL")
	}
	defer unix.Close(fd)
	cfg, e := unix.NewIfreq("lo")
	if e != nil {
		return errors.New("LOKAAL")
	}
	cfg.SetUint16(unix.IFF_UP)
	if unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, cfg) != nil || unix.Sethostname([]byte("studio.test")) != nil {
		return errors.New("LOKAAL")
	}
	// Dezelfde lokale naam voor de databaseclient, Git-dienst en webhooks.
	// Gebruik het door de gastkernel toegekende lusadres, zonder gastnetwerk.
	addrs, e := interfaces[0].Addrs()
	if e != nil {
		return errors.New("LUS")
	}
	var lus net.IP
	for _, adres := range addrs {
		if n, ok := adres.(*net.IPNet); ok && n.IP.IsLoopback() && n.IP.To4() != nil {
			lus = n.IP.To4()
		}
	}
	if lus == nil {
		return errors.New("LUS")
	}
	hosts := lus.String() + " localhost studio.test\n" + net.IPv6loopback.String() + " ip6-localhost\n"
	if os.WriteFile("/etc/hosts", []byte(hosts), 0644) != nil {
		return errors.New("NAMEN")
	}
	for _, p := range []string{"/dev/shm", "/run", "/data"} {
		if os.MkdirAll(p, 0755) != nil {
			return errors.New("MAP")
		}
		flags := "size=96m,mode=0755"
		if p == "/data" {
			// De drie niet-bevoorrechte diensten moeten hun eigen afgeschermde submap kunnen bereiken.
			flags = "size=1400m,mode=0711"
		}
		if p == "/dev/shm" {
			flags = "size=96m,mode=1777"
		}
		if unix.Mount("tmpfs", p, "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, flags) != nil {
			return errors.New("LEGE_OPSLAG")
		}
	}
	bestanden, e := os.ReadDir("/data")
	if e != nil || len(bestanden) != 0 {
		return errors.New("NIET_LEEG")
	}
	meld("LEGE_OPSLAG")
	return nil
}

func kanaal() (*os.File, error) {
	for range 180 {
		ports, _ := filepath.Glob("/sys/class/virtio-ports/vport*p*/name")
		for _, p := range ports {
			if tekst(p) == "lab.lds.kopie" {
				return os.OpenFile("/dev/"+filepath.Base(filepath.Dir(p)), os.O_RDWR, 0)
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, errors.New("geen kopiekanaal")
}

type proef struct {
	Login, Password, Session, Project, Commit, Release, Ticket, Digest, Image, SBOM, TLS string
	Length                                                                               int64
}

// Het bericht en het versleutelde archief lopen door een vluchtige stroom.
// Het sleutelmateriaal gaat alleen via stdin naar het bestaande herstelprogramma.
func herstel() (proef, error) {
	var p proef
	c, e := kanaal()
	if e != nil {
		return p, errors.New("KANAAL")
	}
	defer c.Close()
	if _, e = io.WriteString(c, "LDS-HERSTEL-V1\n"); e != nil {
		return p, errors.New("OPENEN")
	}
	var size uint32
	if binary.Read(c, binary.BigEndian, &size) != nil || size > 8192 || size == 0 {
		return p, errors.New("KOP")
	}
	raw := make([]byte, size)
	if _, err := io.ReadFull(c, raw); err != nil || json.Unmarshal(raw, &p) != nil || p.Length < 64 || p.Length > 512<<20 {
		return p, errors.New("VERWACHTING")
	}
	meld("KOPIE_ONTVANGEN")
	in := &io.LimitedReader{R: c, N: p.Length}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/local/bin/lds-kluis", "herstel")
	cmd.Env = []string{"PATH=" + pad, "HOME=/root", "GOMAXPROCS=1"}
	cmd.Stdin = in
	if e = cmd.Run(); e != nil || in.N != 0 {
		return p, errors.New("KLUIS")
	}
	meld("KLUIS_HERSTELD")
	return p, nil
}

func dienst() {
	if os.Getpid() != 1 || os.Getuid() != 0 || tekst(product) != machine {
		return
	}
	if unix.Mount("proc", "/proc", "proc", 0, "") != nil {
		return
	}
	args := []string{"/usr/bin/setpriv", "--no-new-privs", "--clear-groups", "--bounding-set=-all,+chown,+dac_override,+kill,+setuid,+setgid,+fowner", "/usr/local/lib/lds/beperk.sh"}
	_ = syscall.Exec(args[0], args, []string{"PATH=" + pad, "LDS_ORIGIN=" + origin, "HOME=/root", "GOMAXPROCS=1", "LANG=C.UTF-8"})
}

func controle(p proef, klaar <-chan struct{}) error {
	cert, e := os.ReadFile("/data/studio/tls.crt")
	pool := x509.NewCertPool()
	if e != nil || !pool.AppendCertsFromPEM(cert) || fmt.Sprintf("%x", sha256.Sum256(cert)) != p.TLS {
		return errors.New("CERTIFICAAT")
	}
	jar, _ := cookiejar.New(nil)
	basis, _ := url.Parse(origin)
	jar.SetCookies(basis, []*http.Cookie{{Name: "__Host-lds", Value: p.Session, Path: "/", Secure: true, HttpOnly: true}})
	client := &http.Client{Timeout: 12 * time.Second, Jar: jar, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	vraag := func(route string, body any) []byte {
		method, input := "GET", ""
		if body != nil {
			method = "POST"
			b, _ := json.Marshal(body)
			input = string(b)
		}
		req, err := http.NewRequest(method, origin+route, strings.NewReader(input))
		if err != nil {
			return nil
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		reply, err := client.Do(req)
		if err != nil {
			return nil
		}
		defer reply.Body.Close()
		if reply.StatusCode != 200 {
			return nil
		}
		b, err := io.ReadAll(io.LimitReader(reply.Body, 16<<20))
		if err != nil {
			return nil
		}
		return b
	}
	ready := false
	for range 130 {
		select {
		case <-klaar:
			return errors.New("DIENST_STOP")
		default:
		}
		if b := vraag("/healthz", nil); len(b) > 0 {
			ready = true
			break
		}
		time.Sleep(1 * time.Second)
	}
	if !ready {
		return errors.New("OPSTART")
	}
	meld("HTTPS_ACTIEF")
	var sessie struct {
		User      json.RawMessage
		Bootstrap bool
	}
	if p.Session == "" || json.Unmarshal(vraag("/v1/session", nil), &sessie) != nil || len(sessie.User) > 0 || sessie.Bootstrap {
		return errors.New("SESSIE")
	}
	meld("SESSIE_VERVALLEN")
	login := map[string]string{"login": p.Login, "password": p.Password}
	var antwoord struct{ Authenticated bool }
	if json.Unmarshal(vraag("/v1/login", login), &antwoord) != nil || !antwoord.Authenticated {
		return errors.New("LOGIN")
	}
	var state struct {
		Studio struct {
			Stopped  bool
			Nodes    map[string]struct{ State string }
			Releases map[string]struct{ Digest, Artifact string }
			Tickets  map[string]struct{ Number int }
		}
	}
	if json.Unmarshal(vraag("/v1/state", nil), &state) != nil || !state.Studio.Stopped || len(state.Studio.Nodes) < 3 {
		return errors.New("STATUS")
	}
	for _, node := range state.Studio.Nodes {
		if node.State != "REVOKED" {
			return errors.New("WORKERS")
		}
	}
	meld("WERKERS_INGETROKKEN")
	var bron struct{ Commit string }
	var repo struct{ Tip string }
	var info struct{ Forgejo string }
	if json.Unmarshal(vraag("/v1/health", nil), &info) != nil || !strings.HasPrefix(info.Forgejo, "15.0.13") {
		return errors.New("GITDIENST")
	}
	if json.Unmarshal(vraag("/v1/projects/"+p.Project+"/source", nil), &bron) != nil || bron.Commit != p.Commit {
		return errors.New("BRON")
	}
	if json.Unmarshal(vraag("/v1/projects/"+p.Project+"/repository", nil), &repo) != nil || repo.Tip != p.Commit || state.Studio.Tickets[p.Ticket].Number < 1 {
		return errors.New("BRANCH")
	}
	meld("GIT_BEVESTIGD")
	uit := state.Studio.Releases[p.Release]
	if uit.Digest != p.Digest || uit.Artifact == "" {
		return errors.New("UITGAVE")
	}
	for route, digest := range map[string]string{
		"artifacts/" + uit.Artifact + "/download": p.Digest,
		"releases/" + p.Release + "/image":        p.Image,
		"releases/" + p.Release + "/image-sbom":   p.SBOM,
	} {
		body := vraag("/v1/"+route, nil)
		if len(body) < 64 || fmt.Sprintf("%x", sha256.Sum256(body)) != digest {
			return errors.New("HASH")
		}
	}
	meld("DRIE_HASHES_GELIJK")
	return nil
}

func uitvoeren() error {
	if e := bereidVoor(); e != nil {
		return e
	}
	p, err := herstel()
	if err != nil {
		return err
	}
	cmd := exec.Command("/init", "dienst")
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: unix.CLONE_NEWPID | unix.CLONE_NEWNS}
	cmd.Env = []string{"PATH=" + pad, "GOMAXPROCS=1"}
	var log bytes.Buffer
	cmd.Stdout = &log
	cmd.Stderr = &log
	if e := cmd.Start(); e != nil {
		return errors.New("START")
	}
	meld("BEHEERLAAG_GESTART")
	klaar := make(chan struct{})
	var status error
	go func() { status = cmd.Wait(); close(klaar) }()
	err = controle(p, klaar)
	select {
	case <-klaar:
	default:
		if e := cmd.Process.Signal(syscall.SIGTERM); e != nil && err == nil {
			return errors.New("AFSLUITEN")
		}
		select {
		case <-klaar:
		case <-time.After(45 * time.Second):
			return errors.New("TERMIJN")
		}
	}
	if err != nil || status != nil {
		for _, test := range [][2]string{
			{"database system is ready to accept connections", "DATABANK_BEREIKBAAR"},
			{"connection refused", "VERBINDING_GEWEIGERD"},
			{"dienstfout", "STUDIO"},
			{"failed to connect", "KOPPELING"},
			{"database connection", "DATABASECLIENT"},
			{"looking up", "NAAM"},
			{"Invalid", "ONGELDIG"},
			{"No route to host", "ROUTE"},
			{"Address family not supported", "ADRESFAMILIE"},
			{"could not bind", "LUISTEREN"},
			{"could not create", "AANMAKEN"},
			{"could not open", "OPENEN"},
			{"could not access", "TOEGANGSPAD"},
			{"invalid permissions", "BESTANDSRECHTEN"},
			{"shared memory", "GEDEELD_GEHEUGEN"},
			{"not found", "ONTBREEKT"},
			{"No space left", "RUIMTE"},
			{"error while loading shared libraries", "BIBLIOTHEEK"},
			{"FATAL:", "FATAAL"},
			{"PANIC:", "NOODSTOP"},
			{"killed", "BEEINDIGD"},
			{"Forgejo niet beschikbaar", "GITDIENST"},
			{"database system is shut down", "DATABANK_GESTOPT"},
		} {
			if strings.Contains(log.String(), test[0]) {
				meld("DIAGNOSE_" + test[1])
			}
		}
	}
	if status != nil {
		// Alleen vaste oorzaken naar het testlogboek. Geen uitvoer van de gegevensdiensten.
		for _, paar := range [][2]string{{"Permission denied", "TOEGANG"}, {"Onveilig of onvolledig", "RECHTEN"}, {"Operation not permitted", "BEVOEGDHEID"}, {"Forgejo niet beschikbaar", "FORGEJO"}, {"No such file", "BESTAND"}, {"No space left", "RUIMTE"}, {"kerndienst", "DIENST"}} {
			if strings.Contains(log.String(), paar[0]) {
				return errors.New(paar[1])
			}
		}
		return errors.New("EINDSTATUS")
	}
	return err
}
func main() {
	if os.Getuid() != 0 || os.Getpid() != 1 || len(os.Args) != 2 {
		return
	}
	if os.Args[1] == "dienst" {
		dienst()
		os.Exit(78)
	}
	if os.Args[1] != machine || unix.Mount("sysfs", "/sys", "sysfs", 0, "") != nil || tekst(product) != machine {
		return
	}
	if unix.Mount("proc", "/proc", "proc", 0, "") != nil || unix.Mount("devtmpfs", "/dev", "devtmpfs", 0, "") != nil {
		return
	}
	var err error
	terminal, err = os.OpenFile("/dev/ttyS0", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	meld("HERSTEL_GAST")
	if err = uitvoeren(); err != nil {
		meld("FOUT_" + err.Error())
	} else {
		meld("HERSTEL_AFGEROND")
	}
	_ = terminal.Close()
	if os.Getpid() == 1 && tekst(product) == machine {
		_ = unix.Reboot(unix.LINUX_REBOOT_CMD_POWER_OFF)
	}
}
