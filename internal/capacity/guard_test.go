package capacity

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestContainerEnGezondheidsalarm(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("cpu.max", "150000 100000")
	write("cpu.stat", "usage_usec 0\nuser_usec 0\n")
	write("memory.max", "1073741824")
	write("memory.current", "268435456")
	write("memory.stat", "file 200000000\ninactive_file 134217728\n")
	g := New(dir, filepath.Join(dir, "bericht"))
	g.cgroup = dir
	now := time.Now().UTC()
	update := func(value string) {
		write("bericht", fmt.Sprintf(`{"schema":"lds.health/v1","measured_at":%q,"health":%q}`, now.Format(time.RFC3339Nano), value))
	}
	update("ok")
	if g.Read(now).Mode != Stop {
		t.Fatal("Ten onrechte voor eerste meting vrijgegeven")
	}
	if s, changed := g.Measure(now); !s.Valid || !changed || s.Mode != Healthy || s.Cores != 1500 || s.Free != 896 || s.Limit != 1024 || s.External != "OK" {
		t.Fatal(s)
	}
	cpu := 0
	tick := func(pct int, status, mode string) {
		t.Helper()
		cpu += pct * 75000
		write("cpu.stat", fmt.Sprintf("usage_usec %d", cpu))
		now = now.Add(5 * time.Second)
		if status != "" {
			update(status)
		}
		s, _ := g.Measure(now)
		if s.Mode != mode || s.CPU != pct {
			t.Fatal(s)
		}
	}
	for range 24 {
		tick(76, "ok", Healthy)
	}
	tick(76, "ok", Slow)
	tick(90, "ok", Slow)
	tick(91, "ok", Stop)
	for range 12 {
		tick(60, "ok", Stop)
	}
	tick(50, "ok", Healthy)
	tick(10, "alarm", Stop)
	for range 12 {
		tick(30, "ok", Stop)
	}
	tick(60, "ok", Healthy)
	for range 6 {
		tick(60, "", Healthy)
	}
	tick(40, "", Stop)
	if g.Read(now).External != "UNKNOWN" || g.Read(now.Add(21*time.Second)).Valid {
		t.Fatal("Verouderde meting toegelaten")
	}
	for range 12 {
		tick(20, "ok", Stop)
	}
	tick(0, "ok", Healthy)
	write("memory.current", "1048576000")
	tick(0, "ok", Slow)
	write("memory.current", "1216348160")
	tick(0, "ok", Stop)
	write("cpu.max", "max 100000")
	s, _ := g.Measure(now.Add(time.Second))
	if s.Valid || s.Mode != Stop {
		t.Fatal("Ontbrekende begrenzing niet geweigerd", s)
	}
}

func TestOngeldigSignaal(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	if external("", now) != "UNCONFIGURED" {
		t.Fatal("Geen bron geconfigureerd")
	}
	path := filepath.Join(dir, "invoer")
	for _, spec := range []string{"", `{}`, "[]", `{"health":"ok"}`, `{"schema":"lds.health/v1","measured_at":"2000-01-01T00:00:00Z","health":"ok"}`,
		fmt.Sprintf(`{"schema":"lds.health/v1","measured_at":%q,"health":"ok","extra":false}`, now.Format(time.RFC3339Nano)),
		fmt.Sprintf(`{"schema":"lds.health/v1","measured_at":%q,"health":"ok"}{}`, now.Format(time.RFC3339Nano))} {
		if e := os.WriteFile(path, []byte(spec), 0600); e != nil {
			t.Fatal(e)
		}
		if external(path, now) != "UNKNOWN" {
			t.Fatal("Onvertrouwde status gebruikt")
		}
	}
	g := New(dir, "")
	g.cgroup = dir
	if s, _ := g.Measure(now); s.Valid || s.Mode != Stop || s.External != "UNCONFIGURED" {
		t.Fatal(s)
	}
	for _, disk := range []int64{0, 1023, 1760} {
		s := Sample{Valid: true, Mode: Healthy, Measured: now, Limit: 2048, Free: 1512, Disk: disk, External: "OK"}
		g.decide(&s)
		if disk < 1024 && s.Mode != Stop || disk >= 1024 && s.Mode != Slow {
			t.Fatal(s)
		}
	}
}
