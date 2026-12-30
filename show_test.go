// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

const success = "You are now using Trinity GNU/Linux."

func TestPlainRehearsal(t *testing.T) {
	var out bytes.Buffer
	screen := term{out: &out}
	screen.preview()
	lines := out.String()
	for _, stage := range append(slices.Clone(stages), "VISUAL REHEARSAL ONLY", "Your system has not changed.") {
		if !strings.Contains(lines, stage) {
			t.Errorf("missing %q", stage)
		}
	}
	if strings.ContainsAny(lines, "\033\r") || strings.Contains(lines, success) {
		t.Fatal("misleading preview")
	}
	for _, r := range lines {
		if r > 127 {
			t.Fatal("plain output must be ASCII")
		}
	}
	out.Reset()
	screen.panel(len(stages), false)
	if !strings.Contains(out.String(), success) || !strings.Contains(out.String(), "Gilead is ready") || strings.Contains(out.String(), "reboot when ready") {
		t.Fatal("missing final instructions")
	}
}

func TestEveryPanel(t *testing.T) {
	for phase := 0; phase <= len(stages); phase++ {
		for _, preview := range []bool{true, false} {
			p := scene(phase, 24, preview)
			var s strings.Builder
			for _, row := range p {
				if row[0].ch == 0 || row[cols-1].ch == 0 {
					t.Fatal("open frame")
				}
				for _, v := range row {
					if v.ch == 0 {
						s.WriteByte(' ')
					} else {
						s.WriteRune(v.ch)
					}
				}
				s.WriteByte('\n')
			}
			if strings.Contains(s.String(), success) != (!preview && phase == len(stages)) {
				t.Fatalf("incorrect completion at %d (preview %t)", phase, preview)
			}
			if preview && !strings.Contains(s.String(), "PREVIEW ONLY") {
				t.Fatal("no rehearsal label")
			}
			if phase < len(stages) && !strings.Contains(s.String(), descriptions[phase]) {
				t.Fatal("clipped stage")
			}
		}
	}
}

func TestFramesAndCellSampling(t *testing.T) {
	a, b := newCanvas(208, 112), newCanvas(208, 112)
	var prev []rgb
	for _, sec := range []float64{0, 3.5, 8.75, 12, 14, 17, 20.6, 24, 27, 31.5, duration} {
		a.render(sec, true, true)
		b.render(sec, true, true)
		if !slices.Equal(a.pixels, b.pixels) {
			t.Fatal("non-deterministic render", sec)
		}
		if slices.Equal(prev, a.pixels) {
			t.Fatal("no motion", sec)
		}
		prev = slices.Clone(a.pixels)
		b.render(sec, false, true)
		if slices.Equal(a.pixels, b.pixels) {
			t.Fatal("no visible preview label", sec)
		}
	}
	for i, want := range []rune{1, 8, 2, 16, 4, 32, 64, 128} {
		c := newCanvas(2, 4)
		c.set(i%2, i/2, 0xffffff)
		if got := sample(c, 0, 0); got.symbol != 0x2800+want || got.ink != 0xffffff || got.paper != 0 {
			t.Errorf("dot %d gave %+v", i, got)
		}
	}
}

func TestTerminalSizesAndDirtyRuns(t *testing.T) {
	var p theater
	for _, size := range [][2]int{{52, 24}, {128, 17}, {513, 80}, {-1, -2}, {80, 181}, {1 << 27, 1 << 27}} {
		if p.resize(size[0], size[1]) {
			t.Fatal(size)
		}
	}
	for _, size := range [][2]int{{53, 18}, {80, 24}, {136, 38}, {70, 55}, {260, 21}} {
		if !p.resize(size[0], size[1]) {
			t.Fatal(size)
		}
		frame := p.cells(3, true, true)
		if !utf8.Valid(frame) || !bytes.Contains(frame, []byte("\033[48;2;")) || bytes.ContainsAny(frame, "\n\r") {
			t.Fatal("invalid truecolor output", size)
		}
		var grid strings.Builder
		for _, v := range p.old {
			grid.WriteRune(v.symbol)
		}
		if !strings.Contains(grid.String(), "PREVIEW ONLY") || !strings.Contains(grid.String(), "Thy word is a lamp") {
			t.Fatal("native lettering", size)
		}
		if len(p.cells(3, true, true)) != 0 {
			t.Fatal("redrew unmodified cells")
		}
		frame = p.cells(29, true, false)
		if !bytes.Contains(frame, []byte("\033[48;5;")) || bytes.Contains(frame, []byte("\033[48;2;")) {
			t.Fatal("256 color fallback")
		}
	}
}

func TestKittyDirectTransmission(t *testing.T) {
	p := theater{bitmap: true, imageID: 37}
	if !p.resize(82, 26) {
		t.Fatal("unsupported dimensions")
	}
	frame := string(p.kitty(17, true))
	chunks := strings.Split(strings.TrimSuffix(frame, "\033\\"), "\033\\\033_G")
	if len(chunks) < 2 {
		t.Fatal("expected multiple chunks")
	}
	var payload strings.Builder
	for i, chunk := range chunks {
		flags, part, ok := strings.Cut(chunk, ";")
		more := 1
		if i == len(chunks)-1 {
			more = 0
		}
		want := fmt.Sprintf("m=%d", more)
		if i == 0 {
			want = fmt.Sprintf("\033[H\033_Ga=T,f=24,t=d,o=z,i=37,s=%d,v=%d,c=82,r=26,C=1,q=2,", p.canvas.w, p.canvas.h) + want
		}
		if !ok || flags != want || len(part) > 4096 || len(part)%4 != 0 || (more == 1 && len(part) != 4096) {
			t.Fatalf("invalid chunk %d", i)
		}
		payload.WriteString(part)
	}
	zr, err := zlib.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(payload.String())))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	zr.Close()
	if len(raw) != 3*len(p.canvas.pixels) {
		t.Fatal("wrong RGB byte count")
	}
	for i, c := range p.canvas.pixels {
		if colorOf(int(raw[3*i]), int(raw[3*i+1]), int(raw[3*i+2])) != c {
			t.Fatal("wrong pixel", i)
		}
	}
	if !p.resize(512, 180) || p.canvas.w > 1600 || p.canvas.h > 960 {
		t.Fatal("bitmap bound")
	}
}

func TestQuietTerminal(t *testing.T) {
	for _, name := range []string{"", "dumb", "linux"} {
		t.Setenv("TERM", name)
		screen := terminal(false, false)
		if screen.rich || screen.motion {
			t.Error(name)
		}
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if s := terminal(false, false); s.rich || s.motion {
		t.Fatal("NO_COLOR ignored")
	}
	if s := terminal(true, false); s.rich || s.motion {
		t.Fatal("--plain ignored")
	}
}

func TestWorkBenchFitsDefaultTerminal(t *testing.T) {
	var out bytes.Buffer
	term := term{out: &out, width: 80, height: 24, rich: true}
	term.welcomeCard()
	if !strings.Contains(out.String(), "TRINITY WORKBENCH") || strings.Contains(out.String(), success) || term.previous != 0 {
		t.Fatal("wrong workbench header")
	}
	if bytes.Count(out.Bytes(), []byte{'\n'}) > 14 {
		t.Fatal("no room for the verification report")
	}
	out.Reset()
	term.width = 120
	term.draw(scene(len(stages), 24, true), rows)
	if !strings.HasPrefix(out.String(), strings.Repeat(" ", 22)) {
		t.Fatal("wide panel not centered")
	}
}
