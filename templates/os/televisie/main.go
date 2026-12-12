//go:build linux && amd64

// Alleen PID 1 binnen de virtuele proef. Dit programma voert geen hostbewerkingen uit.
package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/sys/unix"
)

var normal, bold *opentype.Font
var serial io.Writer = os.Stdout
var labels = []string{"Verder kijken", "Mijn favorieten", "Instellingen"}

func status(msg string) { fmt.Fprintln(serial, "LDS-TV "+msg) }
func halt() {
	_ = unix.Reboot(unix.LINUX_REBOOT_CMD_POWER_OFF)
	for {
		time.Sleep(time.Second)
	}
}
func read(name string) string { b, _ := os.ReadFile(name); return strings.TrimSpace(string(b)) }
func fill(im *image.RGBA, r image.Rectangle, col color.RGBA) {
	draw.Draw(im, r, image.NewUniform(col), image.Point{}, draw.Src)
}
func text(im *image.RGBA, x, y int, size float64, col color.RGBA, strong bool, s string) {
	f := normal
	if strong {
		f = bold
	}
	face, e := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if e != nil {
		return
	}
	defer face.Close()
	d := font.Drawer{Dst: im, Src: image.NewUniform(col), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(s)
}

var ink = color.RGBA{16, 28, 40, 255}
var lime = color.RGBA{193, 237, 133, 255}
var white = color.RGBA{241, 247, 251, 255}
var grey = color.RGBA{171, 191, 207, 255}

func scene(focus int, open bool, slot string) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	fill(im, im.Bounds(), ink)
	// Een eigen berglandschap zonder externe assets of netwerkverbinding.
	for x := 310; x < 1280; x++ {
		t := float64(x) / 1280
		var lagen [4]float64
		for k := range lagen {
			z := float64(k)
			lagen[k] = 292 + z*48 + 48*math.Sin(t*(12+z*2)+z) + 22*math.Cos(t*35-z) + 7*math.Sin(t*116+z)
		}
		for y := 0; y < 478; y++ {
			u := float64(y) / 478
			col := color.RGBA{uint8(20 + 118*u), uint8(48 + 112*u), uint8(75 + 87*u), 255}
			if (x-997)*(x-997)+(y-187)*(y-187) < 66*66 {
				col = color.RGBA{242, 232, 181, 255}
			}
			for k, boundary := range lagen {
				if float64(y) > boundary {
					col = color.RGBA{uint8(43 - 7*k), uint8(90 - 17*k), uint8(109 - 20*k), 255}
				}
			}
			a := min(1.0, math.Max(0, (float64(x)-390)/500)) * min(1.0, (478-float64(y))/85)
			mix := func(i, j uint8) uint8 { return uint8(float64(i)*(1-a) + float64(j)*a) }
			im.SetRGBA(x, y, color.RGBA{mix(ink.R, col.R), mix(ink.G, col.G), mix(ink.B, col.B), 255})
		}
	}
	fill(im, image.Rect(72, 52, 82, 82), lime)
	fill(im, image.Rect(72, 74, 103, 82), lime)
	text(im, 120, 78, 26, white, true, "House TV")
	text(im, 310, 78, 19, lime, true, "Start")
	text(im, 402, 78, 19, grey, false, "Bibliotheek")
	text(im, 1040, 78, 17, white, true, "VIRTUEEL   /   "+slot)
	text(im, 72, 187, 17, lime, true, "LOKALE PROEF   /   NACHTGLAS")
	title := "Een avond in de bergen"
	sub := "Kies met de pijltjestoetsen. Bevestig met Enter."
	if open {
		title = labels[focus]
		sub = []string{"Synthetische kijklijst. Geen mediaserver gekoppeld.", "Je lokale favorieten zijn nog leeg.", "Testbeeld en focus. Geen toegang tot echte apparaten."}[focus]
	}
	text(im, 69, 258, 51, white, true, title)
	text(im, 73, 305, 21, grey, false, sub)
	text(im, 73, 426, 22, white, true, "Snel naar")
	for i, name := range labels {
		x := 72 + 384*i
		c := color.RGBA{34, 54, 70, 255}
		fg := white
		dim := grey
		if i == focus {
			c = lime
			fg = ink
			dim = color.RGBA{50, 81, 56, 255}
		}
		fill(im, image.Rect(x, 459, x+362, 604), c)
		text(im, x+24, 502, 16, dim, true, fmt.Sprintf("0%d", i+1))
		text(im, x+24, 562, 25, fg, true, name)
	}
	text(im, 72, 670, 16, grey, false, "Links / rechts   Navigeren         Enter   Openen         Esc   Terug         Q   Afsluiten")
	text(im, 1070, 670, 16, lime, true, "TESTVERSIE")
	return im
}
func (s screen) show(focus int, open bool, slot string) {
	im := scene(focus, open, slot)
	b := make([]byte, s.stride*s.height)
	for y := range s.height {
		for x := range s.width {
			k := im.PixOffset(x*1280/s.width, y*720/s.height)
			idx := y*s.stride + x*4
			b[idx] = im.Pix[k+2]
			b[idx+1] = im.Pix[k+1]
			b[idx+2] = im.Pix[k]
			b[idx+3] = 255
		}
	}
	if err := s.draw(b); err != nil {
		status("FOUT " + err.Error())
		halt()
	}
	// Een virtuele DRM-driver kan de overdracht op de volgende verversing afmaken.
	time.Sleep(180 * time.Millisecond)
	status(fmt.Sprintf("BEELD %dx%d SLOT=%s FOCUS=%d OPEN=%t", s.width, s.height, slot, focus, open))
}
func toetsen(keys chan<- uint16) {
	for range 90 {
		matches, _ := filepath.Glob("/sys/class/input/event*/device/name")
		for _, p := range matches {
			if !strings.Contains(strings.ToLower(read(p)), "keyboard") {
				continue
			}
			f, e := os.Open("/dev/input/" + filepath.Base(filepath.Dir(filepath.Dir(p))))
			if e != nil {
				continue
			}
			defer f.Close()
			status("INVOER")
			var b [24]byte
			for {
				if _, e = io.ReadFull(f, b[:]); e != nil {
					return
				}
				if binary.LittleEndian.Uint16(b[16:18]) == 1 && binary.LittleEndian.Uint32(b[20:]) == 1 {
					keys <- binary.LittleEndian.Uint16(b[18:20])
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	status("FOUT invoer")
}
func main() {
	if os.Getpid() != 1 {
		fmt.Println("Alleen bestemd voor de virtuele proefomgeving.")
		os.Exit(64)
	}
	_ = unix.Mount("proc", "/proc", "proc", 0, "")
	if !strings.Contains(read("/proc/cmdline"), "lds.virtueel=ja") {
		halt()
	}
	_ = unix.Mount("sysfs", "/sys", "sysfs", 0, "")
	if read("/sys/class/dmi/id/product_name") != "LDS-LAB" {
		fmt.Println("Deze proef start alleen in de LDS-testmachine.")
		for {
			time.Sleep(time.Second)
		}
	}
	_ = unix.Mount("devtmpfs", "/dev", "devtmpfs", 0, "")
	if out, e := os.OpenFile("/dev/ttyS0", os.O_WRONLY, 0); e == nil {
		serial = out
	}
	version := read("/versie")
	status("START " + version)
	if version == "B" {
		status("TESTFOUT bij controle van kandidaat B")
		status("TERUGVAL naar A")
		time.Sleep(350 * time.Millisecond)
		_ = unix.Reboot(unix.LINUX_REBOOT_CMD_RESTART)
		halt()
	}
	normal, _ = opentype.Parse(goregular.TTF)
	bold, _ = opentype.Parse(gobold.TTF)
	// Houd de virtuele tekstconsole en de knippercursor weg van het beeld.
	if tty, err := os.OpenFile("/dev/tty1", os.O_RDWR, 0); err == nil {
		if unix.IoctlSetInt(int(tty.Fd()), 0x4B3A, 1) != nil {
			status("CONSOLE geen grafische modus")
		}
		defer tty.Close()
	}
	status("DRIVER " + read("/sys/class/graphics/fb0/name"))
	s, e := device()
	if e != nil {
		status("FOUT " + e.Error())
		halt()
	}
	keys := make(chan uint16, 8)
	go toetsen(keys)
	focus, open := 0, false
	s.show(focus, open, version)
	timer := time.NewTimer(15 * time.Minute)
	for {
		select {
		case <-timer.C:
			halt()
		case key := <-keys:
			switch key {
			case 105:
				focus = (focus + 2) % 3
				open = false
			case 106:
				focus = (focus + 1) % 3
				open = false
			case 28:
				open = true
			case 1:
				open = false
			case 16:
				status("UIT")
				halt()
			default:
				continue
			}
			s.show(focus, open, version)
		}
	}
}
