// Package privatefile bindt toegang tot geheimen aan geopende Linux-descriptors.
package privatefile

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

var unsafeFile = errors.New("onveilige toegang tot privébestand")

type Dir struct{ *os.File }

// Open elk padonderdeel zonder symbolische koppelingen, ook boven de eigen map.
func directory(path string) (*Dir, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	const flags = unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_RDONLY
	fd, err := unix.Open("/", flags, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(strings.TrimPrefix(path, "/"), "/") {
		if part == "" {
			continue
		}
		next, e := unix.Openat(fd, part, flags, 0)
		unix.Close(fd)
		if e != nil {
			return nil, e
		}
		fd = next
	}
	return &Dir{os.NewFile(uintptr(fd), path)}, nil
}

func owner(st *unix.Stat_t) bool {
	return st.Uid == uint32(os.Geteuid()) && (os.Geteuid() != 568 || st.Gid == 568)
}

func Open(path string) (*Dir, error) {
	d, err := directory(path)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if unix.Fstat(int(d.Fd()), &st) != nil || !owner(&st) || (st.Mode&07777 != 0700 && !(path == "/data" && os.Geteuid() == 0 && st.Mode&0022 == 0)) {
		d.Close()
		return nil, unsafeFile
	}
	return d, nil
}

func Ensure(path string) error {
	parent, err := directory(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer parent.Close()
	if err = unix.Mkdirat(int(parent.Fd()), filepath.Base(path), 0700); err != nil && !errors.Is(err, unix.EEXIST) {
		return err
	}
	d, err := Open(path)
	if err != nil {
		return err
	}
	return d.Close()
}

func (d *Dir) file(name string, flags int, public bool) (*os.File, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return nil, unsafeFile
	}
	fd, err := unix.Openat(int(d.Fd()), name, flags|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK|unix.O_NOCTTY, 0600)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 ||
		(!public && (!owner(&st) || st.Mode&07777 != 0600)) || (public && st.Mode&0022 != 0) {
		unix.Close(fd)
		return nil, unsafeFile
	}
	return os.NewFile(uintptr(fd), name), nil
}
func (d *Dir) Reader(name string) (*os.File, error) { return d.file(name, unix.O_RDONLY, false) }

func read(f *os.File) ([]byte, error) {
	defer f.Close()
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if len(b) > limit {
		return nil, unsafeFile
	}
	return b, err
}

func (d *Dir) Read(name string) ([]byte, error) {
	f, err := d.Reader(name)
	if err != nil {
		return nil, err
	}
	return read(f)
}

// Ook door de beheerder gemounte bestanden mogen geen koppelingen zijn.
func Read(path string, public bool) ([]byte, error) {
	d, err := directory(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer d.Close()
	f, err := d.file(filepath.Base(path), unix.O_RDONLY, public)
	if err != nil {
		return nil, err
	}
	return read(f)
}

func (d *Dir) Lock(name string) (*os.File, error) {
	f, err := d.file(name, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL, false)
	if errors.Is(err, unix.EEXIST) {
		f, err = d.file(name, unix.O_RDWR, false)
	}
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Nieuwe bestanden krijgen hun naam pas na de volledige schrijfoperatie.
// Bij vervanging wordt nooit door een bestaande naam heen geschreven.
func (d *Dir) Write(name string, body []byte, replace bool) error {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return unsafeFile
	}
	flags := uint(unix.RENAME_NOREPLACE)
	if replace {
		old, err := d.Reader(name)
		if err == nil {
			old.Close()
			flags = 0
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	tmp := ".nieuw-" + rand.Text()
	f, err := d.file(tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL, false)
	if err != nil {
		return err
	}
	fd := int(d.Fd())
	defer unix.Unlinkat(fd, tmp, 0)
	if _, err = f.Write(body); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = unix.Renameat2(fd, tmp, fd, name, flags); err != nil {
		return err
	}
	return d.Sync()
}

func Write(path string, body []byte, replace bool) error {
	d, err := Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Write(filepath.Base(path), body, replace)
}

func Random(path string, n int) ([]byte, error) {
	d, err := Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer d.Close()
	name := filepath.Base(path)
	b, err := d.Read(name)
	if errors.Is(err, os.ErrNotExist) {
		b = make([]byte, n)
		rand.Read(b)
		err = d.Write(name, b, false)
	}
	if err != nil {
		return nil, err
	}
	if len(b) != n {
		return nil, errors.New("ongeldige sleutellengte")
	}
	return b, nil
}
