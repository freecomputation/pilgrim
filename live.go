// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// Live graphics occupy a block of ordinary scrollback. Leave the normal
// screen, cursor visibility, input modes and interrupt handling alone.
// Only this writer paints between start and join. Never hand it a password
// prompt, package manager or a command with output directed at the terminal.
type liveDisplay struct {
	screen  theater
	out     io.Writer
	rgb     bool
	resized chan os.Signal
	stopped bool
}

func (t *term) liveDisplay() *liveDisplay {
	if !t.motion || !t.measure() {
		return nil
	}
	d := &liveDisplay{out: t.out, rgb: t.rgb, resized: make(chan os.Signal, 1)}
	if !d.screen.resize(t.width-1, t.height-1) {
		return nil
	}
	signal.Notify(d.resized, syscall.SIGWINCH)
	if _, err := io.WriteString(d.out, strings.Repeat("\n", d.screen.h)); err != nil {
		signal.Stop(d.resized)
		return nil
	}
	return d
}

func (d *liveDisplay) close() {
	signal.Stop(d.resized)
	io.WriteString(d.out, plainReset)
}

func (d *liveDisplay) paint(f drawing) bool {
	if d.stopped {
		return false
	}
	d.screen.drawPlate(f)
	bytes := d.screen.flushCells(d.rgb, true)
	select {
	case <-d.resized:
		d.stopped = true
		return false
	default:
	}
	if _, err := d.out.Write(bytes); err != nil {
		d.stopped = true
		return false
	}
	return true
}

func (d *liveDisplay) animate(f drawing, work func() error) error {
	defer d.close()
	if !d.paint(f) {
		return work()
	}
	stop, joined := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(joined)
		clock := time.NewTicker(time.Second / 9)
		defer clock.Stop()
		start := time.Now()
		for {
			select {
			case <-stop:
				return
			case <-clock.C:
				f.seconds = time.Since(start).Seconds()
				if !d.paint(f) {
					return
				}
			}
		}
	}()
	defer func() { close(stop); <-joined }()
	return work()
}

func (t *term) stageStart(phase int) {
	t.previous = 0
	if t.motion && !t.details {
		fmt.Fprintf(t.out, "%02d/%02d  %s\n", phase+1, len(stages), chapters[phase])
		return
	}
	fmt.Fprintf(t.out, "%02d/%02d  %-8s %s\n", phase+1, len(stages), stages[phase], stageText(phase, t.hardware))
}

// A single synchronous call owns each check. Its actual return controls
// whether a receipt is printed. The animation cannot advance the phase.
func (t *term) quiet(phase int, work func() error) error {
	if d := t.liveDisplay(); d != nil {
		m := t.facts
		m.details = t.details
		return d.animate(drawing{phase: phase, data: m}, work)
	}
	return work()
}
func (t *term) follow(phase int, work func() error) error {
	t.stageStart(phase)
	start := time.Now()
	err := t.quiet(phase, work)
	if err != nil {
		return err
	}
	t.say(okLevel, stages[phase], fmt.Sprintf("%s  /  %.2f s", t.evidence(phase), time.Since(start).Seconds()))
	return nil
}

func (t *term) evidence(phase int) string {
	m := t.facts
	switch phase {
	case 0:
		return "Readiness checked. Review the warnings above."
	case 1:
		return "All five runtime settings verified before conversion."
	case 2:
		if m.kit != "" {
			return "Signed package SHA256 begins " + m.kit
		}
		if m.count > 0 {
			return fmt.Sprintf("%d payload files, %d bytes. Manifest SHA256 begins %s", m.count, m.bytes, m.manifest)
		}
		return "Local workstation package prepared."
	case 3:
		return "Package, identity and original link checked."
	case 4:
		return "GTK, icons and windows active. Wallpaper settings retained."
	case 5:
		return "Workstation files, runtime profile and MATE settings checked."
	}
	return ""
}

func (t *term) showPlan() {
	if t.motion {
		fmt.Fprintln(t.out, "One red pulse and melting graphics at the first change.")
		fmt.Fprintln(t.out, "For static output cancel, then rerun with --still.")
		if !t.details {
			return
		}
	}
	m := t.facts
	if m.count > 0 {
		t.say(note, "Payload", fmt.Sprintf("%d files  /  %d bytes  /  %s", m.count, m.bytes, version))
	}
	if m.manifest != "" {
		t.say(note, "Manifest", "SHA256 begins "+m.manifest)
	}
	for i, r := range runtimeControls {
		t.say(note, "Noqed", fmt.Sprintf("%-26s %d   minimum %d", strings.ReplaceAll(r.path, "/", "."), m.values[i], r.minimum))
	}
}

// One cue per approved invocation. Never read from stdin here. It still
// belongs to the user's terminal, including during package authentication.
// Call before the last safety recheck, never between it and a system write.
func (t *term) mutation(phase int) {
	if t.mutating {
		return
	}
	t.mutating = true
	if d := t.liveDisplay(); d != nil {
		func() {
			defer d.close()
			clock := time.NewTicker(time.Second / 14)
			defer clock.Stop()
			start := time.Now()
			for {
				sec := time.Since(start).Seconds()
				if sec >= mutationSeconds || !d.paint(drawing{phase, sec, true, t.facts}) {
					return
				}
				<-clock.C
			}
		}()
	}
	if t.rich {
		fmt.Fprintf(t.out, "\x1b[1;97;41m  NOW MUTATING  \x1b[0m  %s  /  final recheck\n", stages[phase])
	} else {
		fmt.Fprintf(t.out, "NOW MUTATING  /  %s  /  final recheck\n", stages[phase])
	}
}

// Emit fixed descriptions only. The package tools retain their own
// terminal and output. Never copy the guest's temporary paths or arguments.
func (t *term) packageSteps(admin adminCommand) adminCommand {
	return func(exe string, args ...string) error {
		what := "Install the workstation package"
		switch exe {
		case "/usr/bin/dpkg-divert":
			what = "Register the identity diversion without renaming the original"
		case "/usr/bin/ln":
			what = "Save the vendor link at " + previousIdentity
		}
		t.say(note, "Package", what)
		if err := admin(exe, args...); err != nil {
			return err
		}
		t.say(okLevel, "Package", what+"  /  done")
		return nil
	}
}
