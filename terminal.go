// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Output is append-only. A prompt, failure or package-manager message always
// stays in scrollback. There is no background writer or terminal mode change.
type term struct {
	out      io.Writer
	hardware bool
	details  bool
	facts    measurements
}

type measurements struct {
	values        runtimeValues
	count, bytes  int
	manifest, kit string
}

// Only derived package metadata and numeric control readings enter the log.
// Never include the desktop configuration, home directory or command output.
func measured(files payload, profile protection) measurements {
	m := measurements{values: profile.values, count: len(files)}
	for _, f := range files {
		m.bytes += len(f.data)
		if f.name == manifest {
			m.manifest = fmt.Sprintf("%x", sha256.Sum256(f.data))
		}
	}
	return m
}

// Called only before a real prompt. A redirected preview needs no terminal.
func (t *term) measure() bool {
	cmd := exec.Command("/usr/bin/stty", "size")
	cmd.Stdin = os.Stdout
	b, err := cmd.Output()
	if err != nil {
		return false
	}
	var height, width int
	n, err := fmt.Sscan(string(b), &height, &width)
	return n == 2 && err == nil && height > 0 && width > 0
}

func (t *term) say(level, area, text string) {
	fmt.Fprintf(t.out, "%-5s %-17s %s\n", level, area, text)
}

var stages = [...]string{"inspect", "security-guardian", "package", "install", "desktop", "verify"}
var descriptions = [len(stages)]string{
	"Recheck the session, platform, power, space and package database.",
	"Verify the five runtime settings against the pinned build.",
	"Assemble the workstation package from embedded files.",
	"Preserve the vendor link and register the workstation package.",
	"Check that the MATE themes and wallpaper are unchanged.",
	"Verify installed files, identity, settings and runtime protections.",
}

func stageText(phase int, hardware bool) string {
	if hardware && phase == 2 {
		return "Compare the signed package with the local rebuild."
	}
	return descriptions[phase]
}

func (t *term) stageStart(phase int) {
	fmt.Fprintf(t.out, "%02d/%02d %-17s %s\n", phase+1, len(stages), stages[phase], stageText(phase, t.hardware))
}

func (t *term) follow(phase int, work func() error) error {
	t.stageStart(phase)
	start := time.Now()
	if err := work(); err != nil {
		return err
	}
	t.say(okLevel, stages[phase], fmt.Sprintf("%s (%.2f s)", t.evidence(phase), time.Since(start).Seconds()))
	return nil
}

func (t *term) evidence(phase int) string {
	switch phase {
	case 0:
		return "Readiness checked. Review any warnings above."
	case 1:
		return "Five runtime settings verified."
	case 2:
		if t.hardware {
			return "Signed package matches the local rebuild."
		}
		return "Local workstation package prepared."
	case 3:
		return "Package, identity and original link checked."
	case 4:
		return "MATE theme and wallpaper settings unchanged."
	case 5:
		return "Workstation files, runtime profile and MATE settings verified."
	}
	return ""
}

func (t *term) showPlan() {
	m := t.facts
	t.say(note, "Payload", fmt.Sprintf("%d files  /  %d bytes  /  %s", m.count, m.bytes, version))
	if t.details {
		if m.manifest != "" {
			fmt.Fprintln(t.out, "Manifest SHA-256", m.manifest)
		}
		if m.kit != "" {
			fmt.Fprintln(t.out, "Package SHA-256", m.kit)
		}
	}
	for i, rule := range runtimeControls {
		t.say(note, "security-guardian", fmt.Sprintf("%-26s %d   minimum %d", strings.ReplaceAll(rule.path, "/", "."), m.values[i], rule.minimum))
	}
}

// A static walkthrough uses the same stage names and limits as init. It does
// not probe the host, authenticate, read input or try to predict a result.
func (t *term) preview() error {
	var report strings.Builder
	fmt.Fprintln(&report, "workstation-installer", version, "/ Trinity GNU/Linux")
	fmt.Fprintln(&report, "PREVIEW ONLY   No system checks, authorization or changes.")
	fmt.Fprintln(&report, "Use workstation-installer plan for live, read-only checks.")
	fmt.Fprintln(&report)
	fmt.Fprintln(&report, "Target   Trisquel 12 Ecne amd64, local MATE desktop")
	fmt.Fprintln(&report, "Safety   Stop on any HOLD. Review the plan before consent.")
	fmt.Fprintln(&report, "Backup   Make sure you have backed up your files")
	fmt.Fprintln(&report)
	for i, stage := range stages {
		fmt.Fprintf(&report, "%02d/%02d %-17s %s\n", i+1, len(stages), stage, stageText(i, false))
		switch i {
		case 1:
			if t.details {
				fmt.Fprintln(&report, "      Bundle SHA-256", guardianDigest)
				for _, rule := range runtimeControls {
					fmt.Fprintf(&report, "      %-26s minimum %d\n", strings.ReplaceAll(rule.path, "/", "."), rule.minimum)
				}
			}
		case 2:
			fmt.Fprintln(&report, "      X200 only   "+stageText(i, true))
		case 3:
			if t.details {
				fmt.Fprintln(&report, "      Package     "+workstation)
				fmt.Fprintln(&report, "      Identity    "+identity+" -> "+previousIdentity)
				fmt.Fprintln(&report, "      Manifest    "+manifest)
				fmt.Fprintln(&report, "      Commands    workstation-installer, system-console, system-coordinator")
				fmt.Fprintln(&report, "      Desktop     Native MATE session and existing preferences")
			}
		}
	}
	fmt.Fprintln(&report)
	fmt.Fprintln(&report, "Preserve   Boot entries, kernel, disks, accounts, APT and user files.")
	fmt.Fprintln(&report, "Recovery   Restore the offline guest snapshot after a failed trial.")
	fmt.Fprintln(&report, "X200       Requires a signed kit and a separately approved restore drill.")
	fmt.Fprintln(&report, "Verify     workstation-installer verify in the installed MATE session.")
	n, err := io.WriteString(t.out, report.String())
	if err == nil && n != report.Len() {
		return io.ErrShortWrite
	}
	return err
}

const success = "Workstation verified. No automatic restart."

func finish(t *term) {
	fmt.Fprintln(t.out, success)
	fmt.Fprintln(t.out, "system-console is available now. system-coordinator starts at the next sign-in.")
}
