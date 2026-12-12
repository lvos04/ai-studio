//go:build linux && amd64

package main

// Alleen voor de virtuele VGA-kaart met één uitgang. De indeling volgt de
// Linux UAPI voor drm_mode.h (amd64). Het virtuele beeld heeft geen netwerkpad.
import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

type middelen struct {
	beeld, buis, aansluiting, encoder        unsafe.Pointer
	beelden, buizen, aansluitingen, encoders uint32
	grenzen                                  [4]uint32
}
type videoMode struct {
	clock                        uint32
	x, a, b, c, d, y, e, f, g, h uint16
	refresh, flags, kind         uint32
	name                         [32]byte
}
type connector struct {
	encoder, mode, props, values                                   unsafe.Pointer
	modes, properties, encoders, encoderID, id, typ, nr, verbonden uint32
	mmX, mmY, sub, pad                                             uint32
}
type uitgang struct {
	connectors                          unsafe.Pointer
	aantal, id, fb, x, y, gamma, geldig uint32
	mode                                videoMode
}
type buffer struct {
	hoogte, breedte, bits, flags, id, stap uint32
	grootte                                uint64
}
type frame struct{ id, breedte, hoogte, stap, bits, diepte, object uint32 }
type mapping struct {
	id, pad uint32
	pos     uint64
}
type screen struct {
	width, height, stride int
	card                  *os.File
	pixels                []byte
	out                   uitgang
}

func stuur[T any](ka *os.File, code uintptr, waarde *T) error {
	id := uintptr(0xc0006400) | (unsafe.Sizeof(*waarde) << 16) | code
	_, _, err := unix.Syscall(unix.SYS_IOCTL, ka.Fd(), id, uintptr(unsafe.Pointer(waarde)))
	runtime.KeepAlive(waarde)
	runtime.KeepAlive(ka)
	if err != 0 {
		return fmt.Errorf("virtuele grafische kaart %x: %v", code, err)
	}
	return nil
}
func device() (screen, error) {
	var s screen
	fd, err := os.OpenFile("/dev/dri/card0", os.O_RDWR, 0)
	if err != nil {
		return s, errors.New("geen virtuele grafische kaart")
	}
	s.card = fd
	var m middelen
	if err = stuur(fd, 0xa0, &m); err != nil {
		return s, err
	}
	if m.aansluitingen != 1 || m.buizen != 1 {
		return s, errors.New("één scherm vereist")
	}
	var cid, rid uint32
	m.aansluiting = unsafe.Pointer(&cid)
	m.buis = unsafe.Pointer(&rid)
	m.beelden = 0
	m.encoders = 0
	if err = stuur(fd, 0xa0, &m); err != nil {
		return s, err
	}
	c := connector{id: cid}
	if err = stuur(fd, 0xa7, &c); err != nil {
		return s, err
	}
	if c.verbonden != 1 || c.modes < 1 || c.modes > 64 {
		return s, errors.New("ongeldig scherm")
	}
	modes := make([]videoMode, c.modes)
	c.mode = unsafe.Pointer(&modes[0])
	c.encoders = 0
	c.properties = 0
	if err = stuur(fd, 0xa7, &c); err != nil {
		return s, err
	}
	mode := modes[0]
	if mode.x < 640 || mode.x > 4096 || mode.y < 400 || mode.y > 2400 {
		return s, errors.New("onbekende resolutie")
	}
	buf := buffer{breedte: uint32(mode.x), hoogte: uint32(mode.y), bits: 32}
	if err = stuur(fd, 0xb2, &buf); err != nil {
		return s, err
	}
	if buf.grootte > 64<<20 || buf.stap < buf.breedte*4 || uint64(buf.stap)*uint64(buf.hoogte) > buf.grootte {
		return s, errors.New("ongeldige schermopslag")
	}
	fb := frame{breedte: buf.breedte, hoogte: buf.hoogte, stap: buf.stap, bits: 32, diepte: 24, object: buf.id}
	if err = stuur(fd, 0xae, &fb); err != nil {
		return s, err
	}
	kaart := mapping{id: buf.id}
	if err = stuur(fd, 0xb3, &kaart); err != nil {
		return s, err
	}
	s.pixels, err = unix.Mmap(int(fd.Fd()), int64(kaart.pos), int(buf.grootte), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return s, err
	}
	s.width, s.height, s.stride = int(mode.x), int(mode.y), int(buf.stap)
	s.out = uitgang{connectors: unsafe.Pointer(&cid), aantal: 1, id: rid, fb: fb.id, geldig: 1, mode: mode}
	return s, nil
}

func (s screen) draw(data []byte) error {
	copy(s.pixels, data)
	if err := stuur(s.card, 0xa2, &s.out); err != nil {
		return err
	}
	// Meld schade ook wanneer de volgende focus op dezelfde buffer staat.
	wijziging := struct {
		id, flags, kleur, n uint32
		lijst               uint64
	}{id: s.out.fb}
	return stuur(s.card, 0xb1, &wijziging)
}
