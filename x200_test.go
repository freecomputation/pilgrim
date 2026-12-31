// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestX200Target(t *testing.T) {
	for _, tt := range []struct {
		model, kind string
		exit        int
		fs, cmd     string
		want        bool
	}{
		{x200Model, "none", 1, "ext4", "ro root=/dev/fixture", true},
		{x200Model, "none", 1, "btrfs", "ro", true},
		{"other", "none", 1, "ext4", "ro", false},
		{x200Model, "none", 0, "ext4", "ro", false},
		{x200Model, "", 1, "ext4", "ro", false},
		{x200Model, "kvm", 0, "ext4", "ro", false},
		{x200Model, "docker", 0, "ext4", "ro", false},
		{x200Model, "none", 1, "", "ro", false},
		{x200Model, "none", 1, "overlay", "ro", false},
		{x200Model, "none", 1, "squashfs", "ro", false},
		{x200Model, "none", 1, "ext4", "boot=casper", false},
		{x200Model, "none", 1, "ext4", "ro boot=live", false},
		{x200Model, "none", 1, "ext4", "only-ubiquity", false},
		{x200Model, "none", 1, "ext4", "maybe-ubiquity", false},
		{x200Model, "none", 1, "ext4", "toram", false},
		{x200Model, "none", 1, "ext4", "", false},
	} {
		if got := physicalTarget(tt.model, tt.kind, tt.exit, tt.fs, tt.cmd); got != tt.want {
			t.Errorf("target %+v", tt)
		}
	}
}

func TestX200SeparateCommands(t *testing.T) {
	for _, action := range []string{"plan", "preview", "welcome", "verify", "version", "init", "candidate"} {
		for _, guest := range []bool{true, false} {
			for _, hardware := range []bool{true, false} {
				want := action == "init" && (guest != hardware) || action != "init" && !guest &&
					(action == "plan" || (action == "candidate") == hardware)
				if validTarget(action, guest, hardware) != want {
					t.Errorf("%s trial=%t x200=%t", action, guest, hardware)
				}
			}
		}
	}
	for _, argv := range [][]string{{"init", "--x200", "--trial"}, {"init", "--x200", "--yes"}, {"init", "--x200", "--force"}, {"preview", "--x200"}, {"candidate"}, {"candidate", "--trial"}, {"verify", "--x200"}} {
		if run(argv) != 2 {
			t.Fatal("ambiguous or unsupported arguments", argv)
		}
	}
}

// Use the real conversion sequence with a synthetic package database,
// desktop, runtime and sudo transcript. No subprocess is executed here.
type fakeX200 struct {
	x200Plan
	desktop *fakeDesktop
	reads   int
	calls   []string
	failAt  int
	onRead  func(*fakeX200)
}

func x200Fixture(state installState) *fakeX200 {
	d := desktop{"'Orig'", "'Icons'", "'Marco'", [3]string{"'/synthetic/private.png'", "'scaled'", "100"}}
	return &fakeX200{
		x200Plan: x200Plan{state: state, appearance: d, profile: protection{installedGuardian, runtimeValues{2, 1, 1, 2, 2}}, digest: sha256.Sum256([]byte("approved fixture"))},
		desktop:  &fakeDesktop{desktop: d},
	}
}

func (f *fakeX200) actions() x200Actions {
	return x200Actions{
		inspect: func() (x200Plan, error) {
			f.reads++
			f.appearance = f.desktop.desktop
			if f.onRead != nil {
				f.onRead(f)
			}
			return f.x200Plan, nil
		},
		sudo: func(args ...string) error {
			f.calls = append(f.calls, strings.Join(args, " "))
			if f.failAt == len(f.calls) {
				return errors.New("denied")
			}
			if !slices.Equal(args, []string{"-v"}) {
				f.state++
			}
			return nil
		},
		settings: f.desktop.call,
	}
}

func (f *fakeX200) run(t *testing.T, input string) (bool, error) {
	t.Helper()
	var out bytes.Buffer
	changed, err := f.x200Plan.convert(&term{out: &out}, strings.NewReader(input), f.actions())
	if strings.Contains(out.String(), "private.png") || strings.Contains(out.String(), success) {
		t.Fatal("private data or premature completion")
	}
	return changed, err
}

func TestX200ConsentAndNoOp(t *testing.T) {
	for _, input := range []string{"", "\n", "yes\n", "TRINITY TRIAL\n", "CONVERT X200", "convert x200\n", "CONVERT X200 \n", " CONVERT X200\n", "CONVERT X200\x00\n"} {
		f := x200Fixture(fresh)
		changed, err := f.run(t, input)
		if changed || err != nil || len(f.calls) != 0 || f.desktop.reads != 0 || f.reads != 0 {
			t.Fatal("consent failed", input)
		}
	}
	f := x200Fixture(installed)
	changed, err := f.run(t, "CONVERT X200\n")
	if changed || err != nil || len(f.calls) != 0 || f.desktop.reads != 6 {
		t.Fatal("matching installation changed")
	}
	f.desktop.gtk = "'Changed after inspection'"
	if changed, err := f.run(t, "CONVERT X200\n"); changed || err == nil || len(f.calls) != 0 {
		t.Fatal("missed a change after inspection")
	}
}

func TestX200ConversionAndResume(t *testing.T) {
	reserve := "-n -- /usr/bin/dpkg-divert --package trinity-workstation --add --no-rename --divert /etc/os-release.trisquel /etc/os-release"
	save := "-n -- /usr/bin/ln --symbolic --no-target-directory -- ../usr/lib/os-release /etc/os-release.trisquel"
	install := "-n -- /usr/bin/dpkg --install /opt/trinity/x200/trinity-workstation.deb"
	for _, tc := range []struct {
		start installState
		want  []string
	}{
		{fresh, []string{"-v", reserve, save, install}},
		{reserved, []string{"-v", save, install}},
		{diverted, []string{"-v", install}},
		{installed, nil},
	} {
		f := x200Fixture(tc.start)
		before := f.appearance
		changed, err := f.run(t, "CONVERT X200\n")
		if changed != (tc.start != installed) || err != nil || f.state != installed || f.desktop.desktop != before || !slices.Equal(f.calls, tc.want) {
			t.Fatalf("state %d calls %v err %v", tc.start, f.calls, err)
		}
		for stop := 1; stop <= len(tc.want); stop++ {
			f := x200Fixture(tc.start)
			f.failAt = stop
			changed, err := f.run(t, "CONVERT X200\n")
			if changed || err == nil || !slices.Equal(f.calls, tc.want[:stop]) || f.desktop.reads > 0 {
				t.Fatalf("continued after failure at %d in %d", stop, tc.start)
			}
		}
	}
}

func TestX200RejectsDriftBeforeEveryChange(t *testing.T) {
	// Before authorization, diversion, link, package, appearance and success.
	for step, allowedCalls := range []int{0, 1, 2, 3, 4, 4} {
		for _, what := range []string{"source", "weak", "lower", "digest", "state", "wallpaper", "theme", "missing"} {
			t.Run(fmt.Sprintf("%d-%s", step, what), func(t *testing.T) {
				f := x200Fixture(fresh)
				f.onRead = func(g *fakeX200) {
					if g.reads != step+1 {
						return
					}
					switch what {
					case "source":
						g.profile.source = mediaGuardian
					case "weak":
						g.profile.values[0] = 1
					case "lower":
						g.profile.values[4] = 1
					case "digest":
						g.digest[0] ^= 1
					case "state":
						g.state = 99
					case "wallpaper":
						g.appearance.wallpaper[0] = "changed"
					case "theme":
						g.appearance.icons = "changed"
					case "missing":
						g.profile = protection{}
					}
				}
				changed, err := f.run(t, "CONVERT X200\n")
				if changed || err == nil || len(f.calls) != allowedCalls || (step < 5 && f.desktop.reads != 0) {
					t.Fatalf("calls %v, settings reads %d, err %v", f.calls, f.desktop.reads, err)
				}
			})
		}
	}
}

func TestX200IncompleteEvidence(t *testing.T) {
	for _, what := range []string{"kit", "weak", "missing", "unapproved", "state", "inspect", "settings"} {
		f := x200Fixture(fresh)
		switch what {
		case "kit":
			f.profile.source = mediaGuardian
		case "weak":
			f.profile.values[1] = 0
		case "missing":
			f.profile = protection{}
		case "unapproved":
			f.digest = [32]byte{}
		case "state":
			f.state = 42
		case "settings":
			f.desktop.failRead = true
		}
		ops := f.actions()
		if what == "inspect" {
			ops.inspect = func() (x200Plan, error) { return x200Plan{}, errApproval }
		}
		var out bytes.Buffer
		changed, err := f.x200Plan.convert(&term{out: &out}, strings.NewReader("CONVERT X200\n"), ops)
		if changed || err == nil || (what != "settings" && len(f.calls) > 0) {
			t.Fatal(what, err)
		}
	}
}
