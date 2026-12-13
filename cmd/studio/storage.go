package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
	"studio.local/lds/internal/privatefile"
)

// Alleen de startlaag gebruikt deze bewerkingen. De shell opent geen geheim
// op naam en ontvangt uitsluitend de tijdelijke invoer voor initdb en psql.
func storage(args []string) error {
	if len(args) < 2 {
		return os.ErrInvalid
	}
	op, path := args[0], args[1]
	name := filepath.Base(path)
	d, err := privatefile.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer d.Close()
	switch op {
	case "maak":
		b, e := io.ReadAll(io.LimitReader(os.Stdin, 65537))
		if e != nil || len(b) == 0 || len(b) > 65536 {
			return os.ErrInvalid
		}
		return d.Write(name, b, false)
	case "verwijder":
		if name != ".instelling" {
			return os.ErrInvalid
		}
		return unix.Unlinkat(int(d.Fd()), name, 0)
	case "database", "git":
		// Geef het geopende bestand door aan de dienst via een geërfde descriptor.
		if len(args) < 3 {
			return os.ErrInvalid
		}
		f, e := d.Reader(name)
		if e != nil {
			return e
		}
		defer f.Close()
		if _, e = unix.FcntlInt(f.Fd(), unix.F_SETFD, 0); e != nil {
			return e
		}
		fd := fmt.Sprintf("/proc/self/fd/%d", f.Fd())
		if op == "git" {
			return syscall.Exec("/usr/local/bin/forgejo", append([]string{"forgejo", "-w", filepath.Dir(path), "-c", fd}, args[2:]...), os.Environ())
		}
		switch args[2] {
		case "pg_isready", "psql", "pg_ctl", "initdb":
		default:
			return os.ErrInvalid
		}
		return syscall.Exec("/usr/lib/postgresql/18/bin/"+args[2], args[2:], append(os.Environ(), "PGPASSFILE="+fd))
	case "bestaat", "lees":
		b, e := d.Read(name)
		if op == "bestaat" && errors.Is(e, os.ErrNotExist) {
			fmt.Println("nee")
			return nil
		}
		if e != nil || len(b) == 0 {
			return os.ErrInvalid
		}
		if op == "bestaat" {
			fmt.Println("ja")
			return nil
		}
		if name != ".instelling" && name != "pgpass" {
			return os.ErrInvalid
		}
		_, err = os.Stdout.Write(b)
		return err
	}
	return os.ErrInvalid
}
