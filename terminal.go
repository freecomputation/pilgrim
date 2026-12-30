// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type pigment uint8

const (
	night pigment = iota
	edge
	steel
	ice
	ivory
	gold
	amber
	mint
	coral
	electric
)

var palette = [...]string{"071728", "264967", "86aace", "9ddfff", "f6f5e7", "ffd582", "b78747", "84e6c1", "ff9c85", "36ace4"}
var indexed = [...]int{233, 24, 110, 117, 231, 222, 137, 121, 210, 39}

const plainReset = "\033[0m"
const cols, rows = 76, 21

type cell struct {
	ch rune
	fg pigment
}
type page [rows][cols]cell
type term struct {
	out                     io.Writer
	rich, motion, rgb       bool
	hardware                bool
	width, height, previous int
	facts                   measurements
	mutating                bool
	details                 bool
}

func terminal(plain, still bool) *term {
	t := &term{out: os.Stdout, width: 80, height: 24}
	env := os.Getenv("TERM")
	_, off := os.LookupEnv("NO_COLOR")
	if plain || off || env == "" || env == "dumb" || env == "linux" {
		return t
	}
	st, err := os.Stdout.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return t
	}
	locale := os.Getenv("LC_ALL")
	if locale == "" {
		locale = os.Getenv("LC_CTYPE")
	}
	if locale == "" {
		locale = os.Getenv("LANG")
	}
	if !strings.Contains(strings.ReplaceAll(strings.ToLower(locale), "-", ""), "utf8") {
		return t
	}
	if !t.measure() {
		return t
	}
	t.rich = t.width > cols && t.height >= rows+2
	t.motion = t.width >= 53 && t.height >= 18 && !still && os.Getenv("TRINITY_REDUCE_MOTION") != "1"
	t.rgb = os.Getenv("COLORTERM") == "truecolor" || os.Getenv("COLORTERM") == "24bit"
	return t
}

func (t *term) measure() bool {
	cmd := exec.Command("/usr/bin/stty", "size")
	cmd.Stdin = os.Stdout
	b, err := cmd.Output()
	if err != nil {
		return false
	}
	n, err := fmt.Sscan(string(b), &t.height, &t.width)
	return n == 2 && err == nil && t.height > 0 && t.width > 0
}
func (t *term) color(fg pigment, back bool) string {
	code := 38
	if back {
		code = 48
	}
	if !t.rgb {
		return fmt.Sprintf("\033[%d;5;%dm", code, indexed[fg])
	}
	v, _ := strconv.ParseInt(palette[fg], 16, 32)
	return fmt.Sprintf("\033[%d;2;%d;%d;%dm", code, v>>16, (v>>8)&255, v&255)
}
func (t *term) say(level, area, text string) {
	if !t.rich {
		fmt.Fprintf(t.out, "%-5s %-12s %s\n", level, area, text)
		return
	}
	color := ice
	switch level {
	case hold:
		color = coral
	case warn:
		color = gold
	case okLevel:
		color = mint
	}
	fmt.Fprintf(t.out, "%s %-5s %s %-12s%s %s\n", t.color(color, false), level, t.color(ice, false), area, plainReset, text)
}

func (p *page) put(x, y int, fg pigment, s string) {
	for _, ch := range s {
		if x >= 0 && x < cols && y >= 0 && y < rows {
			p[y][x] = cell{ch, fg}
		}
		x++
	}
}
func (p *page) center(y int, fg pigment, s string) {
	p.put((cols-utf8.RuneCountInString(s))/2, y, fg, s)
}
func (p *page) line(y int, left, right string) {
	p.put(0, y, edge, left+strings.Repeat("─", cols-2)+right)
}

// The Trinity seal is rasterized at two by four dots per terminal cell.
// All animation is local and deterministic. No random machine data is used.
func (p *page) seal(tick int) {
	const w, h = 56, 48
	var dot [h][w]pigment
	set := func(x, y float64, fg pigment) {
		i, j := int(math.Floor(w/2+x)), int(math.Floor(h/2+y))
		if i >= 0 && i < w && j >= 0 && j < h {
			dot[j][i] = fg
		}
	}
	brush := func(x, y float64, fg pigment) {
		set(x, y, fg)
		set(x+1, y, fg)
		set(x-1, y, fg)
		set(x, y-1, fg)
		set(x, y+1, fg)
	}
	for i := 0; i < 720; i++ {
		a := float64(i) * 2 * math.Pi / 720
		x, y := math.Cos(a), math.Sin(a)
		fg := steel
		if (i+720-(tick*7)%720)%720 < 70 {
			fg = ice
		}
		if i%60 < 55 {
			set(x*20, y*20, fg)
		}
		if i%12 == 0 {
			set(x*22, y*22, electric)
		}
		if i%60 == 0 {
			set(x*23, y*23, ice)
		}
	}
	arcs := [][6]float64{{0, -16, 9, -11, 9, -5}, {9, -5, 16, -3, 16, 10}, {16, 10, 7, 13, 0, 9}}
	for k, a := range arcs {
		fg := gold
		if tick < 5+k*4 {
			fg = amber
		}
		for i := 0; i <= 100; i++ {
			t := float64(i) / 100
			u := 1 - t
			x := u*u*a[0] + 2*t*u*a[2] + t*t*a[4]
			y := u*u*a[1] + 2*t*u*a[3] + t*t*a[5]
			brush(x, y, fg)
			brush(-x, y, fg)
		}
	}
	for i := -9; i < 7; i++ {
		brush(0, float64(i), ivory)
	}
	for i := -5; i <= 5; i++ {
		brush(float64(i), -3, ivory)
	}
	for i := -2; i <= 2; i++ {
		set(float64(i), 15, gold)
		set(0, 15+float64(i), gold)
	}
	bits := [4][2]rune{{1, 8}, {2, 16}, {4, 32}, {64, 128}}
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 2 {
			var mask rune
			var fg pigment
			for j := 0; j < 4; j++ {
				for i := 0; i < 2; i++ {
					if color := dot[y+j][x+i]; color != 0 {
						mask |= bits[j][i]
						if fg == night || color == ivory || color == gold {
							fg = color
						}
					}
				}
			}
			distance := math.Hypot(float64(x-28), float64(y-24))
			if mask != 0 && float64(tick)*2 >= 23-distance {
				if float64(tick)*2 < 26-distance {
					fg = ice
				}
				p.put(2+x/2, 1+y/4, fg, string(0x2800+mask))
			}
		}
	}
}

var wordmark = []string{
	"▀▀█▀▀ █▀▀▀▄ ▀▀█▀▀ █▄  █ ▀▀█▀▀ ▀▀█▀▀ ▀▄ ▄▀",
	"  █   █▄▄▄▀   █   █▀▄ █   █     █     ▀█ ",
	"  █   █  ▀▄ ▄▄█▄▄ █  ▀█ ▄▄█▄▄   █      █ ",
}
var stages = []string{"INSPECT", "NOQED", "PACKAGE", "INSTALL", "DESKTOP", "VERIFY"}
var descriptions = []string{
	"Check the platform, power, cooling and available space",
	"Verify the five Noqed runtime protections before conversion",
	"Assemble Trinity from the embedded workstation files",
	"Register system identity, launchers and local tools",
	"Activate the MATE theme and retain the current wallpaper",
	"Check the installed files, package database and live settings",
}

func scene(phase, tick int, preview bool) page {
	return trialScene(phase, tick, preview, false)
}
func trialScene(phase, tick int, preview, hardware bool) page {
	var p page
	p.line(0, "╭", "╮")
	p.put(3, 0, gold, " ✦  PILGRIM ")
	if preview {
		p.put(48, 0, ice, " VISUAL REHEARSAL  /  0.1 ")
	} else if hardware {
		p.put(54, 0, ice, " TRINITY  /  X200 ")
	} else {
		p.put(54, 0, ice, " TRINITY  /  TRIAL ")
	}
	for y := 1; y < rows-1; y++ {
		p.put(0, y, edge, "│")
		p.put(cols-1, y, edge, "│")
	}
	for y := 1; y < 13; y++ {
		for x := 2; x < cols-2; x++ {
			if (x*37+y*11)%53 == 4 {
				p.put(x, y, edge, "·")
			}
			if (x*3+y*17+tick/3)%151 == 4 && x < 31 {
				p.put(x, y, ice, "✦")
			}
		}
	}
	p.seal(tick)
	for y, s := range wordmark {
		for x, ch := range []rune(s) {
			tone := ivory
			pulse := tick*3%84 - x
			if pulse < 0 && tick < 15 {
				tone = edge
			} else if pulse >= 0 && pulse < 6 {
				tone = gold
			}
			p.put(31+x, 3+y, tone, string(ch))
		}
	}
	p.put(42, 7, ice, "G N U   /   L I N U X")
	p.put(32, 9, edge, "───────────────  ◆  ───────────────────")
	p.put(32, 10, steel, "Thy word is a lamp unto my feet, and a")
	p.put(32, 11, steel, "light unto my path.")
	p.put(55, 11, gold, "PSALM 119:105  KJV")
	p.line(13, "├", "┤")
	p.put(3, 13, ice, " TRISQUEL  12 ")
	p.put(60, 13, gold, " TRINITY  0.1 ")
	for i, stage := range stages {
		col := 3 + i*12
		prefix := fmt.Sprintf("%02d", i+1)
		fg := steel
		if i < phase {
			prefix = "◆ "
			fg = mint
		} else if i == phase {
			fg = gold
		}
		p.put(col, 15, fg, prefix+" "+stage)
	}
	// Only completed stages light the progress rail. The moving point is decorative.
	lit := phase * 70 / len(stages)
	p.put(3, 16, edge, strings.Repeat("─", 70))
	p.put(3, 16, gold, strings.Repeat("━", lit))
	if phase < len(stages) {
		p.put(3+lit+tick%11, 16, ice, "✦")
		p.center(18, ivory, stageText(phase, hardware))
	} else if preview {
		p.center(18, gold, "Rehearsal complete. Your system has not changed.")
	} else {
		p.center(18, gold, "You are now using Trinity GNU/Linux.")
	}
	p.line(20, "╰", "╯")
	if preview {
		p.center(20, ice, " PREVIEW ONLY   /   NO SYSTEM CHANGES ")
	} else if phase == len(stages) {
		p.center(20, mint, " VERIFIED   /   TRINITY WORKBENCH AND GILEAD ARE READY ")
	} else if hardware {
		p.center(20, steel, " IN-PLACE INSTALLATION   /   PHYSICAL X200 ")
	} else {
		p.center(20, steel, " IN-PLACE INSTALLATION   /   DISPOSABLE GUEST ")
	}
	return p
}
func stageText(phase int, hardware bool) string {
	if hardware && phase == 2 {
		return "Check the signed package against the local build"
	}
	return descriptions[phase]
}
func (t *term) welcomeCard() {
	if !t.rich {
		fmt.Fprintln(t.out, "TRINITY GNU/Linux    /    WORKBENCH    /    ECNE TRIAL")
		return
	}
	p := scene(0, 24, false)
	p.line(0, "╭", "╮")
	p.put(3, 0, gold, " ✦  TRINITY WORKBENCH ")
	p.put(54, 0, ice, " 0.1   /   ECNE ")
	p.line(13, "╰", "╯")
	t.draw(p, 14)
	t.previous = 0
}

func (t *term) draw(p page, count int) {
	var b strings.Builder
	if t.previous > 0 {
		fmt.Fprintf(&b, "\033[%dF", t.previous)
	}
	colors := [len(palette)]string{}
	for i := range colors {
		colors[i] = t.color(pigment(i), false)
	}
	bg := t.color(night, true)
	padding := strings.Repeat(" ", max(0, (min(t.width, 512)-cols)/2))
	for _, line := range p[:count] {
		if t.previous > 0 {
			b.WriteString("\033[2K")
		}
		b.WriteString(padding)
		b.WriteString(bg)
		current := night
		for _, c := range line {
			if c.ch == 0 || c.ch == ' ' {
				b.WriteByte(' ')
				continue
			}
			if c.fg != current {
				b.WriteString(colors[c.fg])
				current = c.fg
			}
			b.WriteRune(c.ch)
		}
		b.WriteString(plainReset + "\n")
	}
	fmt.Fprint(t.out, b.String())
	t.previous = count
}
func (t *term) panel(phase int, preview bool) {
	if t.rich && (!t.measure() || t.width <= cols || t.height < rows+2) {
		t.rich = false
		t.motion = false
	}
	if !t.rich {
		if phase < len(stages) {
			fmt.Fprintf(t.out, "%02d/%02d  %-8s %s\n", phase+1, len(stages), stages[phase], stageText(phase, t.hardware))
		} else if preview {
			fmt.Fprintln(t.out, "Rehearsal complete. Your system has not changed.")
		} else {
			fmt.Fprintln(t.out, "You are now using Trinity GNU/Linux.\nGilead is ready. Session services start at the next sign-in.")
		}
		return
	}
	frames := 1
	if t.motion {
		frames = 6
		if preview {
			frames = 16
		}
		if phase == 0 {
			frames += 12
		}
	}
	for i := 0; i < frames; i++ {
		tick := 24
		if t.motion {
			tick = phase*16 + i
			if phase > 0 {
				tick += 12
			}
			if i%5 == 0 && (!t.measure() || t.width <= cols || t.height < rows+2) {
				t.rich = false
				t.motion = false
				t.previous = 0
				t.panel(phase, preview)
				return
			}
		}
		t.draw(trialScene(phase, tick, preview, t.hardware), rows)
		if t.motion {
			time.Sleep(70 * time.Millisecond)
		}
	}
}
func (t *term) preview() {
	if t.rich && !t.motion {
		t.panel(len(stages), true)
		return
	}
	if !t.rich {
		fmt.Fprintln(t.out, "TRINITY GNU/Linux  /  PILGRIM  /  VISUAL REHEARSAL ONLY")
		t.rehearsalNotes()
	}
	for phase := 0; phase <= len(stages); phase++ {
		t.panel(phase, true)
	}
}

func (t *term) rehearsalNotes() {
	fmt.Fprintln(t.out, "PREVIEW ONLY  /  No system commands or changes.")
	fmt.Fprintln(t.out, "The red NOW MUTATING cue marks the first change in an authorized run.")
	fmt.Fprintln(t.out, "The five Noqed minimums are ASLR 2, hard links 1, symlinks 1, regular files 1 and FIFOs 1.")
	fmt.Fprintln(t.out, "Pilgrim preserves the original identity link and compares the wallpaper.")
}
