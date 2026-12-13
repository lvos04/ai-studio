// Package vault bewaart een gesloten gegevensvolume als geauthenticeerde,
// opeenvolgende blokken. Geen plaintext archief of sleutel in de uitvoer.
package vault

import (
	"archive/tar"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const magic = "LDS-COLD-v1\n"
const block = 128 << 10
const MaxRestore = int64(16) << 30

var invalid = errors.New("onvolledige of ongeldige herstelkopie")

func crypt(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("aparte herstelsleutel van 32 bytes vereist")
	}
	c, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(c)
}

type stream struct {
	a     cipher.AEAD
	seq   uint64
	chain []byte
}

func (s *stream) aad() []byte {
	return append(binary.BigEndian.AppendUint64([]byte(magic), s.seq), s.chain...)
}
func (s *stream) step(b []byte) { s.chain = append(s.chain[:0], b[len(b)-16:]...); s.seq++ }

type writer struct {
	stream
	dest io.Writer
	buf  []byte
}

func (w *writer) flush() error {
	b := w.a.Seal(nil, nil, w.buf, w.aad())
	if _, e := w.dest.Write(binary.BigEndian.AppendUint32(nil, uint32(len(b)))); e != nil {
		return e
	}
	if _, e := w.dest.Write(b); e != nil {
		return e
	}
	w.step(b)
	w.buf = w.buf[:0]
	return nil
}
func (w *writer) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		k := min(block-len(w.buf), len(p))
		w.buf = append(w.buf, p[:k]...)
		p = p[k:]
		if len(w.buf) == block {
			if e := w.flush(); e != nil {
				return n - len(p), e
			}
		}
	}
	return n, nil
}

type reader struct {
	stream
	src io.Reader
	buf []byte
	end bool
}

func (r *reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.end {
		return 0, io.EOF
	}
	if len(r.buf) == 0 {
		var length [4]byte
		if _, e := io.ReadFull(r.src, length[:]); e != nil {
			return 0, invalid
		}
		n := binary.BigEndian.Uint32(length[:])
		if n < uint32(r.a.Overhead()) || n > block+uint32(r.a.Overhead()) {
			return 0, invalid
		}
		b := make([]byte, n)
		if _, e := io.ReadFull(r.src, b); e != nil {
			return 0, invalid
		}
		data, e := r.a.Open(nil, nil, b, r.aad())
		if e != nil {
			return 0, invalid
		}
		r.step(b)
		if len(data) == 0 {
			var extra [1]byte
			if _, e = io.ReadFull(r.src, extra[:]); !errors.Is(e, io.EOF) {
				return 0, invalid
			}
			r.end = true
			return 0, io.EOF
		}
		r.buf = data
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}
func safe(name string) bool {
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\\r\n") {
		return false
	}
	root, _, _ := strings.Cut(name, "/")
	if root != "studio" && root != "smid" && root != "db" && name != ".geconfigureerd" {
		return false
	}
	// Een teruggezette database mag geen oud Hub-vertrouwen activeren.
	for _, prefix := range []string{"studio/secrets", "studio/tmp", "smid/tmp", "db/postmaster.pid", "studio/startcode", "studio/nieuw-herstel"} {
		if name == prefix || strings.HasPrefix(name, prefix+"/") {
			return false
		}
	}
	return true
}

// Houd de twee volumetypen gescheiden. Het wizardprofiel mag uitsluitend
// bestanden van zijn eigen gebruiker herstellen. Geen impliciete omzetting.
func allowedEntry(h *tar.Header, wizard bool) bool {
	if wizard {
		if h.Uid != 568 || h.Gid != 568 {
			return false
		}
		if h.Name == "pgpass" {
			return h.Typeflag == tar.TypeReg && h.Mode == 0600
		}
	}
	return safe(h.Name)
}

func Cold(data string) error {
	if os.Geteuid() == 568 {
		info, err := os.Lstat(filepath.Join(data, "pgpass"))
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() == 0 {
			return errors.New("afgeschermd databasebestand ontbreekt")
		}
	}
	for _, file := range []string{"db/PG_VERSION", ".geconfigureerd", "smid/app.ini", "studio/db.url"} {
		fi, e := os.Lstat(filepath.Join(data, file))
		if e != nil || !fi.Mode().IsRegular() {
			return errors.New("incompleet gegevensvolume")
		}
	}
	if _, e := os.Lstat(filepath.Join(data, "db/postmaster.pid")); !errors.Is(e, fs.ErrNotExist) {
		return errors.New("databasedienst is mogelijk actief")
	}
	return nil
}
func Backup(data string, dest io.Writer, key []byte) error {
	if err := Cold(data); err != nil {
		return err
	}
	a, e := crypt(key)
	if e != nil {
		return e
	}
	if _, err := io.WriteString(dest, magic); err != nil {
		return err
	}
	bw := &writer{stream: stream{a: a}, dest: dest}
	gz, _ := gzip.NewWriterLevel(bw, gzip.BestSpeed)
	tw := tar.NewWriter(gz)
	size := int64(0)
	count := 0
	e = filepath.WalkDir(data, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, e := filepath.Rel(data, path)
		if e != nil {
			return e
		}
		if name == "." {
			return nil
		}
		name = filepath.ToSlash(name)
		if !safe(name) && !(name == "pgpass" && os.Geteuid() == 568) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return errors.New("bijzonder bestand in volume")
		}
		size += info.Size()
		count++
		if size > MaxRestore || count > 300000 {
			return errors.New("volumelimiet overschreden")
		}
		h, e := tar.FileInfoHeader(info, "")
		if e != nil {
			return e
		}
		h.Name = name
		if !allowedEntry(h, os.Geteuid() == 568) {
			return invalid
		}
		h.Uname = ""
		h.Gname = ""
		if e = tw.WriteHeader(h); e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		input, e := os.Open(path)
		if e != nil {
			return e
		}
		_, e = io.CopyN(tw, input, info.Size())
		input.Close()
		return e
	})
	if e != nil {
		return e
	}
	if e = tw.Close(); e != nil {
		return e
	}
	if e = gz.Close(); e != nil {
		return e
	}
	if len(bw.buf) > 0 {
		if e = bw.flush(); e != nil {
			return e
		}
	}
	return bw.flush()
}
func Restore(data string, src io.Reader, key []byte, maxBytes int64) error {
	a, e := crypt(key)
	if e != nil {
		return e
	}
	entries, err := os.ReadDir(data)
	if err != nil || len(entries) != 0 {
		return errors.New("herstel vereist een leeg doelvolume")
	}
	if maxBytes <= 0 || maxBytes > MaxRestore {
		return errors.New("ongeldig opslagquotum")
	}
	hdr := make([]byte, len(magic))
	if _, e = io.ReadFull(src, hdr); e != nil || string(hdr) != magic {
		return invalid
	}
	br := &reader{stream: stream{a: a}, src: src}
	gz, e := gzip.NewReader(br)
	if e != nil {
		return invalid
	}
	defer gz.Close()
	staging, e := os.MkdirTemp(data, ".herstel-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(staging)
	tr := tar.NewReader(gz)
	total := int64(0)
	count := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return invalid
		}
		count++
		if !allowedEntry(h, os.Geteuid() == 568) || h.Size < 0 || h.Size > maxBytes-total || count > 300000 || h.Mode&07000 != 0 {
			return invalid
		}
		total += h.Size
		path := filepath.Join(staging, h.Name)
		if os.Geteuid() == 0 && (h.Uid != 0 && h.Uid != 999 && h.Uid != 16321 && h.Uid != 16322 || h.Gid != 0 && h.Gid != 999 && h.Gid != 16321 && h.Gid != 16322) {
			return errors.New("onverwachte bestandseigenaar")
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if e = os.Mkdir(path, 0700); e != nil {
				return e
			}
		case tar.TypeReg:
			file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = io.CopyN(file, tr, h.Size)
			if cerr := file.Close(); cerr != nil {
				return cerr
			}
			if err != nil {
				return err
			}
		default:
			return invalid
		}
		if os.Geteuid() == 0 {
			if e = os.Chown(path, h.Uid, h.Gid); e != nil {
				return e
			}
		}
		if e = os.Chmod(path, os.FileMode(h.Mode)&0777); e != nil {
			return e
		}
	}
	if n, e := io.Copy(io.Discard, io.LimitReader(gz, 1)); e != nil || n != 0 || !br.end {
		return invalid
	}
	if err = Cold(staging); err != nil {
		return err
	}
	marker := filepath.Join(staging, "studio", "nieuw-herstel")
	if e = os.WriteFile(marker, []byte("Trek identiteiten in voor heropening.\n"), 0600); e != nil {
		return e
	}
	if os.Geteuid() == 0 {
		if st, err := os.Stat(filepath.Join(staging, "studio")); err == nil {
			owner := st.Sys().(*syscall.Stat_t)
			if e = os.Chown(marker, int(owner.Uid), int(owner.Gid)); e != nil {
				return e
			}
		}
	}
	// De markering van een volledige installatie wordt als laatste gepubliceerd.
	names := []string{"db", "smid", "studio"}
	if os.Geteuid() == 568 {
		names = append(names, "pgpass")
	}
	for _, name := range append(names, ".geconfigureerd") {
		if err = os.Rename(filepath.Join(staging, name), filepath.Join(data, name)); err != nil {
			return fmt.Errorf("herstel niet volledig, houd de dienst gestopt: %w", err)
		}
	}
	return nil
}
