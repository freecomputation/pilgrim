// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func gridText(p *theater) string {
	var text strings.Builder
	for i, v := range p.tiles {
		text.WriteRune(v.symbol)
		if (i+1)%p.w == 0 {
			text.WriteByte('\n')
		}
	}
	return text.String()
}

func TestRehearsalTimeline(t *testing.T) {
	var phases []int
	last := -1
	for i := 0; i < 6400; i++ {
		seconds := float64(i) / 100
		f, ok := rehearsalAt(seconds, measurements{})
		if !ok {
			if seconds >= rehearsalStart && seconds < rehearsalStart+rehearsalMiddle {
				t.Fatal("gap", seconds)
			}
			continue
		}
		if !f.data.preview || f.seconds < 0 || !strings.Contains(f.mark(), "PREVIEW ONLY") {
			t.Fatal("unlabeled drawing", seconds)
		}
		stage := f.phase
		if f.change {
			stage = 9
		}
		if stage != last {
			phases = append(phases, stage)
			last = stage
		}
	}
	if !slices.Equal(phases, []int{0, 1, 2, 9, 3, 4, 5}) {
		t.Fatal(phases)
	}
	for _, preview := range []bool{true, false} {
		start, limit := filmTime(0, preview)
		end, _ := filmTime(duration, preview)
		if start != 0 || limit != end || (end == 64) != preview {
			t.Fatal("film clock")
		}
	}
}

func TestChaptersKeepTechnicalDetailsOptional(t *testing.T) {
	for _, size := range [][2]int{{53, 18}, {80, 24}, {121, 37}} {
		p := theater{}
		if !p.resize(size[0], size[1]) {
			t.Fatal("size")
		}
		for phase, title := range chapters {
			f := drawing{phase: phase, seconds: 1.25, data: measurements{manifest: "AABB112233445566", count: 14}}
			p.drawPlate(f)
			text := gridText(&p)
			if !strings.Contains(text, spaced(title)) || !strings.Contains(text, "LIVE  /  GUEST") ||
				strings.Contains(text, f.data.manifest) || strings.Contains(text, "DPKG") || strings.Contains(text, success) {
				t.Fatal("chapter disclosure", title, size)
			}
			f.data.preview = true
			p.drawPlate(f)
			if text := gridText(&p); !strings.Contains(text, "PREVIEW ONLY") || !strings.Contains(text, "NO SYSTEM CHANGES") {
				t.Fatal("missing notice", phase, size)
			}
			f.data.details = true
			p.drawPlate(f)
			if !strings.Contains(gridText(&p), f.legend().heading) {
				t.Fatal("detail mode")
			}
		}
	}
}

func TestPresentationOptionsCannotAuthorize(t *testing.T) {
	for _, args := range [][]string{{"init", "--details"}, {"init", "--x200", "--trial", "--details"}, {"plan", "--details"}, {"candidate", "--x200", "--details"}} {
		if run(args) != 2 {
			t.Fatal("unexpected authorization", args)
		}
	}
}

func TestTechnicalFramesAndNativeLabels(t *testing.T) {
	for _, wh := range [][2]int{{53, 18}, {70, 19}, {71, 23}, {80, 24}, {103, 26}, {140, 44}} {
		p := theater{}
		if !p.resize(wh[0], wh[1]) {
			t.Fatal("size", wh)
		}
		for i := range stages {
			f := drawing{phase: i, seconds: 2.5, data: measurements{details: true, preview: true, count: 14, manifest: "0123456789ABCDEF"}}
			p.drawPlate(f)
			s := gridText(&p)
			a := f.legend()
			for _, part := range append([]string{"PREVIEW ONLY", "NO SYSTEM CHANGES", "ENTER TO SKIP", a.heading, a.summary}, a.lines[:]...) {
				if !strings.Contains(s, part) {
					t.Fatalf("%v missing %q in %s", wh, part, s)
				}
			}
			if strings.Contains(s, success) || strings.Contains(s, "LIVE  /") {
				t.Fatal("false activation")
			}
			p.flushCells(true, false)
			p.drawPlate(f)
			if len(p.flushCells(true, false)) != 0 {
				t.Fatal("repeated frame was redrawn")
			}
		}
	}
}

func TestMeltingAlertAndSeal(t *testing.T) {
	for _, size := range [][2]int{{106, 72}, {320, 180}, {720, 432}} {
		w, h := size[0], size[1]
		p := theater{canvas: newCanvas(w, h)}
		p.mutation(.4)
		red := 0
		for _, c := range p.canvas.pixels {
			if c.red() > 160 && c.red() > 3*c.blue() {
				red++
			}
		}
		if red < w*h/3 {
			t.Fatal("red exposure missing", size)
		}
		old := slices.Clone(p.canvas.pixels)
		p.mutation(3.5)
		if slices.Equal(old, p.canvas.pixels) {
			t.Fatal("no motion")
		}
		midway := slices.Clone(p.canvas.pixels)
		p.mutation(5.7)
		if slices.Equal(midway, p.canvas.pixels) || p.canvas.at(0, 0).red() >= 100 {
			t.Fatal("melt not finished")
		}
		p.mutation(3.5)
		if !slices.Equal(midway, p.canvas.pixels) {
			t.Fatal("nondeterministic melt")
		}
		for _, q := range []float64{0, 1} {
			dst := newCanvas(w, h)
			src := newCanvas(w, h)
			src.box(0, 0, w, h, sun)
			dst.liquefy(src, q)
			want := sun
			if q == 1 {
				want = 0
			}
			for _, c := range dst.pixels {
				if c != want {
					t.Fatal("discontinuous endpoint")
				}
			}
		}
	}
}

func TestEvidenceIsMeasuredAndPrivate(t *testing.T) {
	files, err := workstationFiles([]byte("synthetic"))
	if err != nil {
		t.Fatal(err)
	}
	m := measured(files, protection{installedNoqed, runtimeValues{2, 1, 1, 2, 1}}, desktop{theme, "'custom'", theme, [3]string{"private.png", "secret", "file"}}, fresh, true)
	size := 0
	for _, f := range files {
		size += len(f.data)
	}
	sum := sha256.Sum256(files[len(files)-1].data)
	if m.bytes != size || m.count != len(files) || m.manifest != fmt.Sprintf("%X", sum[:8]) || m.changed != 1 {
		t.Fatal("inaccurate measurements")
	}
	var out bytes.Buffer
	s := term{out: &out, facts: m}
	s.showPlan()
	text := out.String()
	for _, v := range []string{"private.png", "secret", "custom", "NOW MUTATING", success, "\x1b"} {
		if strings.Contains(text, v) {
			t.Fatal("unexpected plan output", v)
		}
	}
	for _, rule := range runtimeControls {
		if !strings.Contains(text, strings.ReplaceAll(rule.path, "/", ".")) {
			t.Fatal("missing control", rule.path)
		}
	}
	f := drawing{phase: 1, data: m}
	if !strings.Contains(f.legend().lines[3], "2  /  1") || !strings.Contains(f.mark(), "X200") {
		t.Fatal("missing live readings")
	}
	f.data.preview = true
	if strings.Contains(f.legend().lines[3], "2  /  1") {
		t.Fatal("rehearsal exposed live setting")
	}
}

func TestMutationCueFollowsConsentAndAuthentication(t *testing.T) {
	for _, tc := range []struct {
		name, input            string
		state                  installState
		denied, unchanged, cue bool
	}{
		{"cancel", "\n", fresh, false, false, false},
		{"denied", "CONVERT X200\n", fresh, true, false, false},
		{"fresh", "CONVERT X200\n", fresh, false, false, true},
		{"resume", "CONVERT X200\n", reserved, false, false, true},
		{"appearance", "CONVERT X200\n", installed, false, false, true},
		{"verified", "CONVERT X200\n", installed, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			f := x200Fixture(tc.state)
			if tc.unchanged {
				f.appearance.gtk, f.appearance.icons, f.appearance.windows = theme, theme, theme
				f.desktop.desktop = f.appearance
			}
			if tc.denied {
				f.failAt = 1
			}
			ops := f.actions()
			original := ops.sudo
			ops.sudo = func(args ...string) error {
				cue := strings.Contains(out.String(), "NOW MUTATING")
				if (args[0] == "-v") == cue {
					t.Fatal("alert out of order", args[0])
				}
				return original(args...)
			}
			apply := ops.settings
			ops.settings = func(args ...string) (string, error) {
				if args[0] == "set" && !strings.Contains(out.String(), "NOW MUTATING") {
					t.Fatal("late cue")
				}
				return apply(args...)
			}
			screen := term{out: &out, hardware: true}
			changed, err := f.x200Plan.convert(&screen, strings.NewReader(tc.input), ops)
			if (err != nil) != tc.denied || changed != tc.cue || (strings.Count(out.String(), "NOW MUTATING") == 1) != tc.cue || screen.mutating != tc.cue {
				t.Fatal("incorrect cue", err)
			}
			if strings.ContainsAny(out.String(), "\x1b\r") || strings.Contains(out.String(), success) {
				t.Fatal("unexpected control sequence or success")
			}
		})
	}
}

func TestLiveFailureInterruptsReceipt(t *testing.T) {
	var out bytes.Buffer
	screen := term{out: &out}
	fail := errors.New("failed")
	for i := range stages {
		out.Reset()
		called := 0
		if screen.follow(i, func() error { called++; return fail }) != fail || called != 1 {
			t.Fatal("check not propagated")
		}
		if strings.Contains(out.String(), screen.evidence(i)) || strings.Contains(out.String(), "OK ") || strings.Contains(out.String(), success) {
			t.Fatal("false positive")
		}
	}
	for i := 0; i < 3; i++ {
		screen.mutation(1 + i)
	}
	if strings.Count(out.String(), "NOW MUTATING") != 1 {
		t.Fatal("multiple pulses")
	}
	out.Reset()
	screen.rich = true
	screen.mutating = false
	screen.mutation(4)
	if !strings.Contains(out.String(), "\x1b[1;97;41m  NOW MUTATING  \x1b[0m") || strings.Contains(out.String(), "\x1b[?1049") {
		t.Fatal("static mode")
	}
}

// The painter is the only writer during the operation. Force a real
// update and ensure it has stopped before simulated package output.
type watchedFrames struct {
	bytes.Buffer
	ready chan struct{}
	count int
}

func (w *watchedFrames) Write(b []byte) (int, error) {
	w.count++
	if w.count == 2 {
		close(w.ready)
	}
	return w.Buffer.Write(b)
}

func TestLivePainterStopsBeforeCommandOutput(t *testing.T) {
	frames := &watchedFrames{ready: make(chan struct{})}
	d := &liveDisplay{out: frames, rgb: true, resized: make(chan os.Signal, 1)}
	if !d.screen.resize(79, 23) {
		t.Fatal("resize")
	}
	fail := errors.New("held")
	err := d.animate(drawing{phase: 1, data: measurements{details: true, values: runtimeValues{2, 1, 1, 1, 1}}}, func() error {
		select {
		case <-frames.ready:
			return fail
		case <-time.After(4 * time.Second):
			return errors.New("stalled")
		}
	})
	if err != fail {
		t.Fatal(err)
	}
	io.WriteString(frames, "PACKAGE OUTPUT\n")
	s := frames.String()
	if !strings.HasSuffix(s, plainReset+"PACKAGE OUTPUT\n") || !strings.Contains(s, "NOQED") || !strings.Contains(s, "LIVE  /  GUEST") || strings.Contains(s, "\x1b[?") || strings.Contains(s, "\x1b[2J") || strings.Contains(s, "NOW MUTATING") {
		t.Fatal("corrupted command boundary")
	}
	n := frames.Len()
	d.resized <- syscall.SIGWINCH
	if d.paint(drawing{phase: 3}) || d.paint(drawing{phase: 4}) || frames.Len() != n {
		t.Fatal("drew outside reserved rows")
	}
}

func TestInlineMutationAndIndexedColors(t *testing.T) {
	p := theater{}
	for _, size := range [][2]int{{53, 18}, {80, 24}, {128, 36}} {
		if !p.resize(size[0], size[1]) {
			t.Fatal("resize")
		}
		m := measurements{hardware: true}
		p.drawPlate(drawing{phase: 3, seconds: .36, change: true, data: m})
		if !strings.Contains(gridText(&p), "NOW MUTATING") {
			t.Fatal("lost native cue")
		}
		frame := p.flushCells(false, true)
		if !bytes.Contains(frame, []byte("\x1b[48;5;")) || bytes.Contains(frame, []byte("\x1b[48;2;")) || bytes.ContainsAny(frame, "\r\n") {
			t.Fatal("bad inline output")
		}
		if !bytes.HasPrefix(frame, []byte(fmt.Sprintf("\x1b[%dF", p.h))) || !bytes.HasSuffix(frame, []byte("\x1b[0m\x1b[1E")) {
			t.Fatal("cursor placement")
		}
	}
}
