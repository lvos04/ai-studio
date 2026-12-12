// Package capacity bewaakt alleen de eigen container en een optioneel,
// expliciet geconfigureerd gezondheidssignaal. Er is geen hostbeheer nodig.
package capacity

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"studio.local/lds/internal/checkedjson"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

const Healthy = "NORMAL"
const Slow = "DRAIN"
const Stop = "STOP"

type Sample struct {
	Measured time.Time `json:"measured_at"`
	CPU      int       `json:"cpu_percent"`
	Cores    int64     `json:"cpu_milli"`
	Free     int64     `json:"memory_free_mib"`
	Limit    int64     `json:"memory_limit_mib"`
	Disk     int64     `json:"disk_free_mib"`
	External string    `json:"external"`
	Mode     string    `json:"mode"`
	Reason   string    `json:"reason,omitempty"`
	Valid    bool      `json:"valid"`
}
type Gauge struct {
	current              atomic.Pointer[Sample]
	cgroup, data, signal string
	high, cool           time.Time
	lastCPU              int64
}

func New(data, signal string) *Gauge {
	return &Gauge{cgroup: "/sys/fs/cgroup", data: data, signal: signal}
}

// De planner gebruikt dezelfde grens als het beheerscherm. Een verlopen
// meting kan nooit stilzwijgend als groen worden geïnterpreteerd.
func (g *Gauge) Read(now time.Time) *Sample {
	if g == nil {
		return nil
	}
	p := g.current.Load()
	if p == nil || p.Measured.After(now.Add(time.Second)) || now.Sub(p.Measured) > 20*time.Second {
		return &Sample{Mode: Stop, Reason: "Actuele containermeting ontbreekt. Nieuwe taken wachten.", External: "UNKNOWN"}
	}
	copy := *p
	return &copy
}

func (g *Gauge) fields(name string) ([]string, error) {
	raw, e := os.ReadFile(filepath.Join(g.cgroup, name))
	if e != nil {
		return nil, e
	}
	return strings.Fields(string(raw)), nil
}

var invalid = errors.New("onvolledige capaciteitsmeting")

func number(s string) (int64, error) {
	v, e := strconv.ParseInt(s, 10, 64)
	if e != nil || v < 0 {
		return 0, invalid
	}
	return v, nil
}
func (g *Gauge) single(name string) (int64, error) {
	fields, e := g.fields(name)
	if e != nil || len(fields) != 1 {
		return 0, invalid
	}
	return number(fields[0])
}
func (g *Gauge) value(name, key string) (int64, error) {
	fields, e := g.fields(name)
	if e != nil || len(fields)%2 != 0 {
		return 0, invalid
	}
	for i := 0; i < len(fields); i += 2 {
		if fields[i] == key {
			return number(fields[i+1])
		}
	}
	return 0, invalid
}

func (g *Gauge) measure(s *Sample, prev *Sample) error {
	fields, e := g.fields("cpu.max")
	if e != nil || len(fields) != 2 {
		return invalid
	}
	quota, e := number(fields[0])
	if e != nil || quota <= 0 || quota > 1<<50 {
		return invalid
	}
	period, e := number(fields[1])
	if e != nil || period < 1 {
		return invalid
	}
	s.Cores = quota * 1000 / period
	if s.Cores == 0 {
		return invalid
	}
	limit, e := g.single("memory.max")
	if e != nil || limit == 0 {
		return invalid
	}
	used, e := g.single("memory.current")
	if e != nil {
		return invalid
	}
	inactive, e := g.value("memory.stat", "inactive_file")
	if e != nil {
		return invalid
	}
	s.Limit = limit >> 20
	// Herbruikbare inactieve bestandscache wordt apart door de kernel geteld.
	s.Free = max(0, limit-max(0, used-inactive)) >> 20
	var fs unix.Statfs_t
	if unix.Statfs(g.data, &fs) != nil || fs.Bsize <= 0 {
		return invalid
	}
	s.Disk = int64(fs.Bavail * uint64(fs.Bsize) >> 20)
	t, e := g.value("cpu.stat", "usage_usec")
	if e != nil {
		return invalid
	}
	if prev != nil && prev.Valid && prev.Cores == s.Cores {
		dt := s.Measured.Sub(prev.Measured).Microseconds()
		if dt <= 0 || t < g.lastCPU {
			return invalid
		}
		s.CPU = min(100, int(100_000*float64(t-g.lastCPU)/(float64(dt)*float64(s.Cores))+0.5))
	}
	g.lastCPU = t
	return nil
}

// Een waarnemer kan alleen een gezondheidsalarm doorgeven. Het bestand kan
// lokale limieten nooit verruimen. Aanlevering via atomair hernoemen.
func external(path string, now time.Time) string {
	if path == "" {
		return "UNCONFIGURED"
	}
	fd, e := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if e != nil {
		return "UNKNOWN"
	}
	f := os.NewFile(uintptr(fd), "gezondheid")
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0022 != 0 || st.Size() > 1024 {
		return "UNKNOWN"
	}
	raw, e := io.ReadAll(io.LimitReader(f, 1025))
	if e != nil || len(raw) > 1024 {
		return "UNKNOWN"
	}
	var msg struct {
		Version string    `json:"schema"`
		At      time.Time `json:"measured_at"`
		State   string    `json:"health"`
	}
	if checkedjson.Decode(raw, &msg) != nil || msg.Version != "lds.health/v1" ||
		msg.At.After(now.Add(time.Second)) || now.Sub(msg.At) > 30*time.Second {
		return "UNKNOWN"
	}
	switch msg.State {
	case "ok":
		return "OK"
	case "alarm":
		return "ALARM"
	default:
		return "UNKNOWN"
	}
}
func (g *Gauge) decide(s *Sample) {
	critical := max(int64(64), min(s.Limit/8, int64(1024)))
	reserve := max(int64(128), min(s.Limit/4, int64(4096)))
	reason := ""
	switch {
	case !s.Valid:
		reason = "Stel meetbare CPU- en geheugenlimieten in en controleer de gegevensopslag."
	case s.External == "ALARM":
		reason = "Gezondheidsalarm van de ingestelde waarnemer."
	case s.External == "UNKNOWN":
		reason = "Het ingestelde gezondheidssignaal ontbreekt of is verouderd."
	case s.Disk < 1024:
		reason = "Minder dan 1 GiB vrije ruimte in het gegevensvolume."
	case s.Free < critical:
		reason = "Te weinig vrije geheugenruimte in de beheercontainer."
	case s.CPU > 90:
		reason = "CPU-belasting van de beheercontainer boven 90%."
	}
	if reason != "" {
		g.cool = time.Time{}
		g.high = time.Time{}
		s.Mode = Stop
		s.Reason = reason + " Nieuwe taken wachten."
		return
	}
	if s.CPU > 75 {
		if g.high.IsZero() {
			g.high = s.Measured
		}
	} else {
		g.high = time.Time{}
	}
	if s.Disk < 4096 || s.Free < reserve || !g.high.IsZero() && s.Measured.Sub(g.high) >= 2*time.Minute {
		g.cool = time.Time{}
		if s.Mode != Stop {
			s.Mode = Slow
			s.Reason = "Weinig capaciteit. Nieuwe builds en lokale tekstprogramma’s wachten."
		}
		return
	}
	if s.Mode == Healthy {
		return
	}
	if s.CPU >= 65 || s.Disk < 5120 || s.Free < reserve+reserve/4 {
		g.cool = time.Time{}
		return
	}
	if g.cool.IsZero() {
		g.cool = s.Measured
	}
	if s.Measured.Sub(g.cool) >= time.Minute {
		s.Mode = Healthy
		s.Reason = ""
		g.cool = time.Time{}
	} else {
		s.Reason = "De capaciteit herstelt. De planner wacht op een minuut stabiele metingen."
	}
}

// Measure heeft één schrijver. Lezers krijgen uitsluitend voltooide momentopnamen.
func (g *Gauge) Measure(now time.Time) (Sample, bool) {
	old := g.current.Load()
	s := Sample{Measured: now.UTC(), Mode: Healthy, External: external(g.signal, now)}
	if old != nil {
		s.Mode, s.Reason = old.Mode, old.Reason
		if now.Sub(old.Measured) > 20*time.Second || now.Before(old.Measured) {
			s.Mode = Stop
			g.cool = time.Time{}
			g.high = time.Time{}
		}
	}
	s.Valid = g.measure(&s, old) == nil
	g.decide(&s)
	g.current.Store(&s)
	return s, old == nil || old.Mode != s.Mode || old.External != s.External
}
