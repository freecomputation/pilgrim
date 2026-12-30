// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// Only public package measurements and fixed numeric fields reach the art.
// Never pass it a command transcript, desktop values, home path or user input.
type measurements struct {
	hardware, preview, reuse bool
	details                  bool
	values                   runtimeValues
	count, bytes, changed    int
	manifest, kit            string
	state                    installState
}

func measured(files payload, profile protection, before desktop, state installState, hardware bool) measurements {
	m := measurements{hardware: hardware, values: profile.values, count: len(files), state: state, reuse: state == installed}
	for _, f := range files {
		m.bytes += len(f.data)
		if f.name == manifest {
			sum := sha256.Sum256(f.data)
			m.manifest = fmt.Sprintf("%X", sum[:8])
		}
	}
	for _, k := range before.appearance() {
		if *k.dst != theme {
			m.changed++
		}
	}
	return m
}

func example() measurements {
	files, _ := runningFiles()
	m := measured(files, protection{}, desktop{}, fresh, false)
	m.preview = true
	return m
}

type drawing struct {
	phase   int
	seconds float64
	change  bool
	data    measurements
}

type legend struct {
	heading, title, summary string
	lines                   [5]string
}

func (f drawing) legend() legend {
	m := f.data
	switch f.phase {
	case 0:
		return legend{"01 / BASE SYSTEM", "INSPECT", "TRISQUEL 12.0  /  ECNE", [5]string{
			"AMD64   /   MATE",
			"POWER AND THERMAL LIMITS",
			"MEMORY + FREE SPACE",
			"DPKG DATABASE AUDIT",
			"INSTALLED ROOT FILESYSTEM"}}
	case 1:
		a := legend{heading: "02 / NOQED 0.5.0", title: "NOQED", summary: "PLAN  /  MINIMUM"}
		names := [5]string{"ASLR", "HARD LINKS", "SYMLINKS", "REGULAR FILES", "FIFOS"}
		if m.preview {
			a.summary = "REFERENCE MINIMUMS"
		}
		for i, n := range names {
			if m.preview {
				a.lines[i] = fmt.Sprintf("%-15s >= %d", n, runtimeControls[i].minimum)
			} else {
				a.lines[i] = fmt.Sprintf("%-15s %d  /  %d", n, m.values[i], runtimeControls[i].minimum)
			}
		}
		return a
	case 2:
		header := "03 / LOCAL BUILD"
		if m.hardware {
			header = "03 / SIGNED KIT"
		}
		lines := [5]string{version, fmt.Sprintf("%d FILES", m.count), fmt.Sprintf("%d PAYLOAD BYTES", m.bytes), "MANIFEST SHA256 PREFIX", m.manifest}
		if m.kit != "" {
			lines[3] = "PACKAGE SHA256 PREFIX"
			lines[4] = m.kit
		}
		if m.count == 0 || m.manifest == "" {
			lines = [5]string{version, "WORKBENCH + PILGRIM", "THEME + ICONS", "IDENTITY + LICENSE", "SHA256 FILE MANIFEST"}
		}
		return legend{header, "PACKAGE", workstation, lines}
	case 3:
		first := "DPKG-DIVERT  /  NO RENAME"
		if m.state == reserved || m.state == diverted {
			first = "RESUME EXISTING DIVERSION"
		}
		return legend{"04 / SYSTEM IDENTITY", "INSTALL", "TRISQUEL  >  TRINITY", [5]string{
			first, identity, previousIdentity, "DPKG  /  INSTALL", workstation}}
	case 4:
		n := fmt.Sprintf("%d APPEARANCE CHANGES", m.changed)
		if m.preview {
			n = "THREE APPEARANCE KEYS"
		}
		return legend{"05 / MATE SESSION", "DESKTOP", n, [5]string{
			"GTK THEME       TRINITY", "ICON THEME      TRINITY", "MARCO FRAME     TRINITY", "COMPARE WALLPAPER",
			"FILE + PLACEMENT + OPACITY"}}
	default:
		count := "PAYLOAD BYTES + MODES"
		if m.count > 0 {
			count = fmt.Sprintf("%d FILES  /  BYTES + MODES", m.count)
		}
		return legend{"06 / READBACK", "VERIFY", "CROSS-CHECK THE RESULT", [5]string{
			count, "OWNERSHIP + PACKAGE AUDIT", "ORIGINAL TRISQUEL LINK", "FIVE KERNEL SETTINGS", "MATE + WALLPAPER"}}
	}
}

func (f drawing) mark() string {
	switch {
	case f.data.preview:
		return "PREVIEW ONLY"
	case f.data.hardware:
		return "LIVE  /  X200"
	default:
		return "LIVE  /  GUEST"
	}
}
func (f drawing) status() string {
	if f.data.preview {
		return "NO SYSTEM CHANGES"
	}
	if f.change {
		return "NOW MUTATING"
	}
	return fmt.Sprintf("ELAPSED %02d:%02d", int(f.seconds)/60, int(f.seconds)%60)
}

func (f drawing) footer() string {
	if f.data.preview {
		return "ENTER TO SKIP"
	}
	if f.data.hardware {
		return "RECOVERY.MD  /  X200"
	}
	return "WHOLE GUEST SNAPSHOT"
}

// Both renderers use the same headings, numeric evidence and order.
func (p *theater) drawPlate(f drawing) {
	b := p.canvas
	if f.change {
		p.mutation(f.seconds)
	} else if !f.data.details {
		p.chapter(f)
		return
	} else {
		b.blueprint(f.phase, f.seconds, p.w >= 71 || p.bitmap)
	}
	if p.bitmap {
		b.letterPlate(f)
	} else {
		p.sampleCanvas()
		p.typePlate(f)
	}
}

func (b *canvas) letterPlate(f drawing) {
	w, h := b.w, b.h
	small := max(1, min(w/338, h/206))
	band := max(small*11, h/12)
	margin := max(3, w/28)
	label := func(x, y int, s string, size int, c rgb) {
		b.text(x+(len(s)*6-1)*size/2, y, size, size, s, c, 1)
	}
	right := func(y int, s string, c rgb) { label(w-margin-(len(s)*6-1)*small, y, s, small, c) }
	base := (band - 7*small) / 2
	b.box(0, 0, w, band, 0x030e1c)
	b.box(0, band, w, 1, 0x386184)
	b.box(0, h-band, w, band, 0x030e1c)
	b.box(0, h-band, w, 1, 0x386184)
	label(margin, base, "PILGRIM", small, parchment)
	if w > small*295 {
		b.text(w/2, base, small, small, "TRINITY GNU/LINUX", frost, 1)
	}
	right(base, f.mark(), sun)
	label(margin, h-band+base, f.status(), small, star)
	right(h-band+base, f.footer(), frost)
	if f.change {
		return
	}
	a := f.legend()
	x := w * 49 / 100
	size := max(1, min((w-x-margin)/max(1, 6*longest(a)), h/93))
	// In tall narrow pixel terminals put the details over an opaque field.
	x = min(x, w-margin-6*size*longest(a))
	if x < w*42/100 {
		b.box(max(x-3, 0), band+1, w-x+3, h-2*band-2, 0x07172a)
	}
	large := max(1, min((w-x-margin)/(len(a.title)*6), h/52))
	label(x, h*18/100, a.heading, size, sun)
	label(x, h*26/100, a.title, large, parchment)
	label(x, h*44/100, a.summary, size, star)
	b.box(x, h*51/100, w-margin-x, 1, 0x497290)
	for i, s := range a.lines {
		label(x, h*(55+6*i)/100, s, size, []rgb{star, frost, frost, frost, parchment}[i])
	}
	for i := 0; i < len(stages); i++ {
		c := rgb(0x224362)
		if i < f.phase {
			c = 0x4496ae
		}
		if i == f.phase {
			c = sun
		}
		sw := (w - 2*margin) / len(stages)
		b.box(margin+i*sw, h-band-4*small, sw-2*small, small, c)
	}
}

func longest(a legend) int {
	n := max(len(a.heading), len(a.summary))
	for _, s := range a.lines {
		n = max(n, len(s))
	}
	return n
}

func (p *theater) typePlate(f drawing) {
	w, h := p.w, p.h
	// Technical copy uses single-column characters. Only the drawings
	// beneath it can be displaced by the glitch or liquid effects.
	word := func(x, y int, s string, fg rgb) {
		if x < 0 || y < 0 || y >= h || x+len(s) > w {
			return
		}
		for i, c := range s {
			p.tiles[y*w+x+i] = tile{c, fg, 0x061629}
		}
	}
	for i := 0; i < w; i++ {
		p.tiles[i] = tile{' ', 0, 0x061629}
		p.tiles[(h-1)*w+i] = tile{' ', 0, 0x061629}
	}
	word(2, 0, "PILGRIM", parchment)
	if w > 59 {
		word((w-17)/2, 0, "TRINITY GNU/LINUX", frost)
	}
	word(w-2-len(f.mark()), 0, f.mark(), sun)
	word(2, h-1, f.status(), star)
	word(w-2-len(f.footer()), h-1, f.footer(), frost)
	if f.change {
		if f.seconds < 1.7 && f.data.preview {
			// Pixel text can collapse when sampled at 2 by 4 dots per
			// glyph. Retain a native label on the smallest terminals.
			p.caption(h-3, " NOW MUTATING ", parchment, 1)
		}
		return
	}
	a := f.legend()
	x := w * 49 / 100
	if w < 71 {
		x = 2
	}
	step := 1
	if h >= 26 {
		step = 2
	}
	y := (h - 7 - 4*step) / 2
	if w >= 94 && h >= 23 {
		y = (h - 11 - 4*step) / 2
		x = w * 51 / 100
		word(x, y, " "+a.heading+" ", sun)
		p.blockTitle(x+1, y+2, a.title)
		word(x, y+7, " "+a.summary+" ", star)
		for j := 0; j < min(w-x-3, 44); j++ {
			p.tiles[(y+8)*w+x+j] = tile{'─', 0x447599, 0x061629}
		}
		y += 10
	} else {
		word(x, y, " "+a.heading+" ", sun)
		title := strings.Join(strings.Split(a.title, ""), " ")
		word(x, y+2, " "+title+" ", parchment)
		word(x, y+4, " "+a.summary+" ", star)
		y += 6
	}
	for i, line := range a.lines {
		word(x, y+i*step, " "+line+" ", []rgb{star, frost, frost, frost, parchment}[i])
	}
	if f.data.reuse && f.phase >= 4 && w >= 94 {
		word(13, 0, "03-04 REUSED", frost)
	}
	for i := range stages {
		n := (w - 4) / len(stages)
		c := rgb(0x264664)
		if i < f.phase {
			c = 0x4496ae
		}
		if f.data.reuse && (i == 2 || i == 3) {
			c = 0x476274
		}
		if i == f.phase {
			c = sun
		}
		for j := 0; j < n-1; j++ {
			p.tiles[(h-2)*w+2+i*n+j] = tile{'━', c, 0x061629}
		}
	}
}

// A five-by-seven glyph takes four native rows. Solid half-blocks avoid
// the stippling of braille at the edges of the large chapter headings.
func (p *theater) blockTitle(x, y int, title string) {
	for i, ch := range title {
		g := glyphs[ch]
		for j := 0; j < 4; j++ {
			for k := 0; k < 5; k++ {
				dot := byte(16 >> k)
				mask := 0
				if g[2*j]&dot != 0 {
					mask = 1
				}
				if j < 3 && g[2*j+1]&dot != 0 {
					mask += 2
				}
				shade := []rgb{parchment, 0xfffdf8, 0xffdf94, 0xffc36b}[j]
				p.tiles[(y+j)*p.w+x+6*i+k] = tile{[4]rune{' ', '▀', '▄', '█'}[mask], shade, 0x061629}
			}
		}
	}
}
