// Alleen init van de schijfloze QEMU-proef. De host start dit programma nooit rechtstreeks.
// Het virtuele kanaal draagt een eenmalige code en daarna één ongewijzigde TLS-verbinding.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"studio.local/lds/internal/artifact"
)

const machine = "LDS-WORKER-LAB"

var console *os.File

func text(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func status(name string) { fmt.Fprintln(console, "LDS", name) }

func loopback(port string) (net.Listener, error) {
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "lo" {
		return nil, errors.New("onverwachte interface")
	}
	fd, err := unix.Socket(unix.AF_INET6, unix.SOCK_DGRAM, 0)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	ifr, err := unix.NewIfreq("lo")
	if err != nil {
		return nil, err
	}
	ifr.SetUint16(unix.IFF_UP)
	if err = unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, ifr); err != nil {
		return nil, err
	}
	host := net.IPv6loopback.String()
	if err = os.WriteFile("/etc/hosts", []byte(host+" localhost\n"), 0644); err != nil {
		return nil, err
	}
	return net.Listen("tcp6", net.JoinHostPort(host, port))
}

func channel() (*os.File, error) {
	for i := 0; i < 150; i++ {
		ports, _ := filepath.Glob("/sys/class/virtio-ports/vport*p*/name")
		for _, p := range ports {
			if text(p) == "lab.lds.studio" {
				return os.OpenFile("/dev/"+filepath.Base(filepath.Dir(p)), os.O_RDWR, 0)
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, errors.New("poort ontbreekt")
}

func task() error {
	doel := strings.Split(text("/doel"), "\n")
	if len(doel) != 3 || doel[1] != "ci" || !regexp.MustCompile("^[a-f0-9]{24}$").MatchString(doel[2]) {
		return errors.New("uitnodiging")
	}
	u, err := url.Parse(doel[0])
	if err != nil || u.Scheme != "https" || u.Hostname() != "localhost" || u.Port() == "" || u.String() != "https://localhost:"+u.Port() {
		return errors.New("adres")
	}
	listener, err := loopback(u.Port())
	if err != nil {
		return errors.New("lus")
	}
	defer listener.Close()
	status("ALLEEN_LOOPBACK")
	line, err := channel()
	if err != nil {
		return errors.New("kanaal")
	}
	defer line.Close()
	code := make([]byte, 44)
	if _, err = line.Write([]byte("LDS-V1\n")); err != nil {
		return errors.New("groet")
	}
	if _, err = io.ReadFull(line, code); err != nil || code[43] != '\n' {
		return errors.New("code")
	}
	if err = os.Mkdir("/privé", 0700); err != nil {
		return errors.New("map")
	}
	if err = os.Chown("/privé", 16323, 16323); err != nil {
		return errors.New("uid")
	}
	bin, err := os.ReadFile("/lds-worker")
	if err != nil || artifact.Hash(bin) != text("/sha256") {
		return errors.New("digest")
	}
	status("ZELFDE_PROGRAMMA")
	go func() {
		client, err := listener.Accept()
		if err != nil {
			return
		}
		_ = listener.Close()
		defer client.Close()
		status("VERBONDEN")
		go func() { _, _ = io.Copy(line, client) }()
		_, _ = io.Copy(client, line)
	}()
	cmd := exec.Command("/lds-worker", "-role", "ci", "-url", doel[0], "-state", "/privé/identiteit", "-ca", "/tls.crt", "-code-file", "-", "-invitation", doel[2])
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 16323, Gid: 16323}}
	cmd.Dir = "/privé"
	cmd.Env = []string{"GOMAXPROCS=1", "HOME=/privé", "TMPDIR=/privé", "GODEBUG=netdns=go"}
	cmd.Stdin = bytes.NewReader(code)
	var logs bytes.Buffer
	cmd.Stderr = &logs
	runtime.LockOSThread()
	if unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != nil {
		return errors.New("rechten")
	}
	if err = cmd.Start(); err != nil {
		var fout syscall.Errno
		if errors.As(err, &fout) {
			return fmt.Errorf("programma_%d", fout)
		}
		return errors.New("programma")
	}
	info := text(fmt.Sprintf("/proc/%d/status", cmd.Process.Pid))
	if !strings.Contains(info, "Uid:\t16323\t16323\t16323\t16323") || !strings.Contains(info, "CapEff:\t0000000000000000") || !strings.Contains(info, "NoNewPrivs:\t1") {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return errors.New("rechtencontrole")
	}
	status("GEBRUIKER_16323")
	err = cmd.Wait()
	clear(code)
	identiteit, e := os.Lstat("/privé/identiteit")
	if e != nil || !identiteit.Mode().IsRegular() || identiteit.Mode().Perm() != 0600 {
		return errors.New("identiteit")
	}
	status("IDENTITEIT_0600")
	s := logs.String()
	if strings.Count(s, "Worker gekoppeld") != 1 || strings.Count(s, "Taak verwerkt") != 7 ||
		!strings.Contains(s, "soort=bouw ") || !strings.Contains(s, "soort=verificatie ") {
		return errors.New("taken")
	}
	status("BOUW_EN_VERIFICATIE")
	if strings.Count(s, "soort=inspectie ") != 5 {
		return errors.New("leesopdrachten")
	}
	status("VIJF_LEESOPDRACHTEN")
	if err == nil || !strings.Contains(s, "worker of lease geweigerd") {
		return errors.New("intrekking")
	}
	status("INGETROKKEN")
	return nil
}

// De netwerkproef krijgt precies twee tijdelijke adressen uit het eigen
// simulatiesegment. Ze worden alleen binnen deze gast zonder netwerkkaart gebruikt.
func begrensdeProef() bool {
	if os.Geteuid() != 16323 || os.Getegid() != 16323 || os.Getppid() != 1 || text("/sys/class/dmi/id/product_name") != machine {
		return false
	}
	info := text("/proc/self/status")
	if !strings.Contains(info, "CapEff:\t0000000000000000") || !strings.Contains(info, "NoNewPrivs:\t1") {
		return false
	}
	doelen, err := os.ReadFile("/grens")
	if err != nil || len(doelen) != 8 || bytes.Equal(doelen[:4], doelen[4:]) {
		return false
	}
	ifaces, err := net.Interfaces()
	if err != nil || len(ifaces) != 1 || ifaces[0].Name != "lo" {
		return false
	}
	// Positieve controle op de enige lokale interface in de gast.
	l, err := net.Listen("tcp6", net.JoinHostPort(net.IPv6loopback.String(), "0"))
	if err != nil {
		return false
	}
	client, err := net.DialTimeout("tcp6", l.Addr().String(), time.Second)
	_ = l.Close()
	if err != nil {
		return false
	}
	_ = client.Close()
	for _, groep := range [][]byte{doelen[:4], doelen[4:]} {
		addr := net.IP(groep)
		if !addr.IsPrivate() {
			return false
		}
		conn, err := net.DialTimeout("tcp4", net.JoinHostPort(addr.String(), "8080"), time.Second)
		if err == nil {
			_ = conn.Close()
			return false
		}
		if !errors.Is(err, syscall.ENETUNREACH) {
			return false
		}
	}
	return true
}
func testSegment() error {
	l, err := loopback("0")
	if err != nil {
		return errors.New("lus")
	}
	_ = l.Close()
	status("ALLEEN_LOOPBACK")
	cmd := exec.Command("/init", "grens")
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 16323, Gid: 16323}}
	cmd.Env = []string{"GOMAXPROCS=1"}
	runtime.LockOSThread()
	if unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != nil {
		return errors.New("rechten")
	}
	if cmd.Run() != nil {
		return errors.New("segment")
	}
	status("GEBRUIKER_16323")
	status("EIGEN_LUS_BEREIKBAAR")
	status("BEHEER_EN_LAN_ZONDER_ROUTE")
	return nil
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "grens" {
		if !begrensdeProef() {
			os.Exit(1)
		}
		return
	}
	if os.Getpid() != 1 || os.Getuid() != 0 || len(os.Args) != 2 || os.Args[1] != machine {
		return
	}
	if unix.Mount("sysfs", "/sys", "sysfs", 0, "") != nil || text("/sys/class/dmi/id/product_name") != machine {
		return
	}
	if unix.Mount("proc", "/proc", "proc", 0, "") != nil || unix.Mount("devtmpfs", "/dev", "devtmpfs", 0, "") != nil {
		return
	}
	var err error
	console, err = os.OpenFile("/dev/ttyS0", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	status("GAST_GESTART")
	if _, statErr := os.Stat("/grens"); statErr == nil {
		err = testSegment()
	} else {
		err = task()
	}
	if err != nil {
		status("FOUT_" + err.Error())
	} else {
		status("PROEF_AFGEROND")
	}
	_ = console.Close()
	if os.Getpid() == 1 && text("/sys/class/dmi/id/product_name") == machine {
		_ = unix.Reboot(unix.LINUX_REBOOT_CMD_POWER_OFF)
	}
}
