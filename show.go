// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

// Work at the actual terminal size. A glyph carries two solid half-cells or
// eight individual dots. Preserve low-contrast gradients as solid colors.
type tile struct {
	symbol     rune
	ink, paper rgb
}

var dots = [8]rune{1, 8, 2, 16, 4, 32, 64, 128}

func mean(group []rgb) rgb {
	var r, g, b int
	for _, c := range group {
		r += c.red()
		g += c.green()
		b += c.blue()
	}
	return colorOf(r/len(group), g/len(group), b/len(group))
}
func sample(b *canvas, x, y int) tile {
	var a [8]rgb
	low, high := 2041, -1
	for i := range a {
		c := b.at(x*2+(i&1), y*4+i/2)
		a[i] = c
		low = min(low, c.value())
		high = max(high, c.value())
	}
	if high-low < 130 {
		top, bottom := mean(a[:4]), mean(a[4:])
		if top == bottom {
			return tile{' ', 0, top}
		}
		return tile{'▀', top, bottom}
	}
	var fg, bg [8]rgb
	n, m := 0, 0
	mask := rune(0)
	for i, c := range a {
		if c.value() > (high+low)/2 {
			fg[n] = c
			n++
			mask |= dots[i]
		} else {
			bg[m] = c
			m++
		}
	}
	// Preserve solid strokes across boundaries between terminal rows.
	if mask == 0x1b || mask == 0xe4 {
		return tile{'▀', mean(a[:4]), mean(a[4:])}
	}
	return tile{rune(0x2800) + mask, mean(fg[:n]), mean(bg[:m])}
}

func indexedColor(c rgb) int {
	// Use the fixed xterm palette, independent of the first 16 user colors.
	cube := func(n int) int {
		if n < 48 {
			return 0
		}
		return min(5, max(1, (n-35)/40))
	}
	r, g, b := c.red(), c.green(), c.blue()
	if max(r, g, b)-min(r, g, b) < 14 || max(r, g, b) < 48 {
		return 232 + min(23, (r+g+b)/30)
	}
	return 16 + 36*cube(r) + 6*cube(g) + cube(b)
}
func ansiColor(buf *bytes.Buffer, c rgb, background, full bool) {
	buf.WriteString("\x1b[")
	if background {
		buf.WriteString("48;")
	} else {
		buf.WriteString("38;")
	}
	var tmp [4]byte
	number := func(x int) { buf.Write(strconv.AppendInt(tmp[:0], int64(x), 10)) }
	if full {
		buf.WriteString("2;")
		number(c.red())
		buf.WriteByte(';')
		number(c.green())
		buf.WriteByte(';')
		number(c.blue())
	} else {
		buf.WriteString("5;")
		number(indexedColor(c))
	}
	buf.WriteByte('m')
}

type theater struct {
	w, h       int
	canvas     *canvas
	outgoing   *canvas
	tiles, old []tile
	buf        bytes.Buffer
	bitmap     bool
	imageID    int
}

func (p *theater) resize(w, h int) bool {
	if w < 53 || h < 18 || w > 512 || h > 180 {
		return false
	}
	p.w, p.h = w, h
	if p.bitmap {
		// Direct RGB is bounded even if a terminal reports an enormous window.
		scale := min(9., min(1600/float64(w), 960/float64(2*h)))
		p.canvas = newCanvas(max(260, int(float64(w)*scale)), max(156, int(float64(h*2)*scale)))
	} else {
		p.canvas = newCanvas(2*w, 4*h)
		p.tiles = make([]tile, w*h)
		p.old = make([]tile, w*h)
	}
	return true
}
func (p *theater) caption(y int, s string, fg rgb, f float64) {
	chars := []rune(s)
	if len(chars) > p.w || y < 0 || y >= p.h || f <= 0 {
		return
	}
	start := y*p.w + (p.w-len(chars))/2
	for i, r := range chars {
		c := &p.tiles[start+i]
		c.symbol = r
		c.paper = blend(c.paper, black, .62*f)
		c.ink = blend(c.paper, fg, f)
	}
}
func (p *theater) lettering(t float64, preview bool) {
	y := p.h / 4
	opacity := fade(t, .5, 1.95) * (1 - fade(t, 6, 7.6))
	p.caption(y, " Thy word is a lamp unto my feet, ", parchment, opacity)
	p.caption(y+1, " and a light unto my path. ", star, opacity)
	p.caption(y+3, " P S A L M   1 1 9 : 1 0 5    /    K J V ", sun, opacity)
	p.caption(y, " T R I S Q U E L   ·   G N U / L I N U X ", parchment, fade(t, 7.9, 9)*(1-fade(t, 10, 11.3)))
	if t > 23.5 {
		top := p.h * 61 / 100
		for i, s := range wordmark {
			p.caption(top+i, " "+s+" ", []rgb{parchment, 0xffffff, sun}[i], fade(t, 23.5+.18*float64(i), 25.5))
		}
		p.caption(top+4, " ────   G N U   /   L I N U X   ──── ", star, fade(t, 25, 26.8))
	}
	label := "TRINITY GNU/LINUX"
	if preview {
		label = "PREVIEW ONLY"
	}
	p.caption(p.h-1, " PILGRIM   /   "+label+"    ·    ENTER TO SKIP ", frost, .94)
}
func (p *theater) cells(t float64, preview, full bool) []byte {
	p.canvas.render(t, preview, false)
	p.sampleCanvas()
	p.lettering(t, preview)
	return p.flushCells(full, false)
}

func (p *theater) sampleCanvas() {
	for i := range p.tiles {
		p.tiles[i] = sample(p.canvas, i%p.w, i/p.w)
	}
}
func (p *theater) flushCells(full, inline bool) []byte {
	buf := &p.buf
	buf.Reset()
	// Emit dirty runs, never clear the primary screen or scroll history.
	pen, paper := rgb(1<<24), rgb(1<<24)
	last, row := -2, p.h
	for i, v := range p.tiles {
		if v == p.old[i] {
			continue
		}
		if last+1 != i || i%p.w == 0 {
			if inline {
				// Stay inside the rows reserved for this one live stage.
				y := i / p.w
				if y < row {
					fmt.Fprintf(buf, "\x1b[%dF", row-y)
				} else if y > row {
					fmt.Fprintf(buf, "\x1b[%dE", y-row)
				}
				fmt.Fprintf(buf, "\x1b[%dG", 1+i%p.w)
				row = y
			} else {
				fmt.Fprintf(buf, "\x1b[%d;%dH", 1+i/p.w, 1+i%p.w)
			}
		}
		if v.paper != paper {
			ansiColor(buf, v.paper, true, full)
			paper = v.paper
		}
		if v.symbol != ' ' && v.ink != pen {
			ansiColor(buf, v.ink, false, full)
			pen = v.ink
		}
		buf.WriteRune(v.symbol)
		last = i
	}
	if inline && row < p.h {
		fmt.Fprintf(buf, "\x1b[0m\x1b[%dE", p.h-row)
	}
	p.old, p.tiles = p.tiles, p.old
	return buf.Bytes()
}

// Kitty direct transmission uses only pixels generated by Pilgrim. No file,
// shared memory, terminal query, network or global image deletion is needed.
func (p *theater) kitty(t float64, preview bool) []byte {
	p.canvas.render(t, preview, true)
	return p.sendPixels()
}
func (p *theater) sendPixels() []byte {
	var data bytes.Buffer
	compressor, _ := zlib.NewWriterLevel(&data, zlib.BestSpeed)
	row := make([]byte, p.canvas.w*3)
	for y := 0; y < p.canvas.h; y++ {
		for x := 0; x < p.canvas.w; x++ {
			c := p.canvas.at(x, y)
			row[x*3] = byte(c.red())
			row[x*3+1] = byte(c.green())
			row[x*3+2] = byte(c.blue())
		}
		compressor.Write(row)
	}
	compressor.Close()
	code := base64.StdEncoding.EncodeToString(data.Bytes())
	b := &p.buf
	b.Reset()
	fmt.Fprintf(b, "\x1b[H\x1b_Ga=T,f=24,t=d,o=z,i=%d,s=%d,v=%d,c=%d,r=%d,C=1,q=2,", p.imageID, p.canvas.w, p.canvas.h, p.w, p.h)
	for len(code) > 4096 {
		b.WriteString("m=1;")
		b.WriteString(code[:4096])
		b.WriteString("\x1b\\\x1b_G")
		code = code[4096:]
	}
	b.WriteString("m=0;")
	b.WriteString(code)
	b.WriteString("\x1b\\")
	return b.Bytes()
}

func enterReady() bool {
	var read syscall.FdSet
	read.Bits[0] = 1
	delay := syscall.Timeval{}
	count, err := syscall.Select(1, &read, nil, nil, &delay)
	if err != nil || count != 1 {
		return false
	}
	var buf [128]byte
	n, _ := syscall.Read(0, buf[:])
	return n > 0
}

// The rehearsal has a timed middle section. Live installation never
// consults this clock. It starts each chapter from the corresponding work.
const rehearsalStart = 10.8
const rehearsalMiddle = 32.0

func rehearsalAt(seconds float64, m measurements) (drawing, bool) {
	m.preview = true
	t := seconds - rehearsalStart
	if t < 0 || t >= rehearsalMiddle {
		return drawing{}, false
	}
	for phase, span := range [...]float64{4, 5.4, 4.5, 4.5, 3.8, 4} {
		if phase == 3 {
			if t < mutationSeconds {
				return drawing{phase, t, true, m}, true
			}
			t -= mutationSeconds
		}
		if t < span || phase == len(stages)-1 {
			return drawing{phase, t, false, m}, true
		}
		t -= span
	}
	return drawing{}, false
}

func (p *theater) compose(t float64, preview bool, m measurements) {
	if preview {
		if frame, ok := rehearsalAt(t, m); ok {
			p.drawPlate(frame)
			return
		}
		if t >= rehearsalStart+rehearsalMiddle {
			t -= rehearsalMiddle
		}
	}
	p.canvas.render(t, preview, p.bitmap)
	if !p.bitmap {
		p.sampleCanvas()
		p.lettering(t, preview)
	}
}

func (t *term) film(preview bool, mode string) error {
	if !t.motion {
		return nil
	}
	bitmap := mode == "kitty" || (mode == "auto" && os.Getenv("TERM") == "xterm-kitty" && os.Getenv("TMUX") == "")
	p := theater{bitmap: bitmap, imageID: os.Getpid()}
	if !p.resize(t.width, t.height) {
		return nil
	}
	interrupt := make(chan os.Signal, 1)
	resize := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	signal.Notify(resize, syscall.SIGWINCH)
	defer signal.Stop(interrupt)
	defer signal.Stop(resize)
	input, err := os.Stdin.Stat()
	allowEnter := err == nil && input.Mode()&os.ModeCharDevice != 0
	if _, err = io.WriteString(t.out, "\x1b[?1049h\x1b[?25l\x1b[2J"); err != nil {
		return err
	}
	defer func() {
		if bitmap {
			fmt.Fprintf(t.out, "\x1b_Ga=d,d=I,i=%d,q=2;\x1b\\", p.imageID)
		}
		io.WriteString(t.out, "\x1b[0m\x1b[?25h\x1b[?1049l")
	}()
	var m measurements
	limit := duration
	if preview {
		if t.details {
			m = example()
			m.details = true
		}
		limit += rehearsalMiddle
	}
	start := time.Now()
	interval := time.Second / 14
	if bitmap {
		interval = time.Second / 10
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		seconds := time.Since(start).Seconds()
		if seconds >= limit {
			return nil
		}
		if allowEnter && enterReady() {
			return nil
		}
		var frame []byte
		p.compose(seconds, preview, m)
		if bitmap {
			frame = p.sendPixels()
		} else {
			frame = p.flushCells(t.rgb, false)
		}
		if _, err = t.out.Write(frame); err != nil {
			return err
		}
		select {
		case <-interrupt:
			return nil
		case <-resize:
			if !t.measure() || !p.resize(t.width, t.height) {
				return nil
			}
			io.WriteString(t.out, "\x1b[2J")
		case <-ticker.C:
		}
	}
}
