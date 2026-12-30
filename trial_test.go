// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestExactConfirmation(t *testing.T) {
	for _, s := range []string{"", "y\n", "TRINITY TRIAL", "trinity trial\n", " TRINITY TRIAL\n", "TRINITY TRIAL \n", "TRINITY TRIAL\000\n", strings.Repeat("A", 80) + "\n"} {
		if confirm(strings.NewReader(s)) {
			t.Errorf("accepted %q", s)
		}
	}
	if !confirm(strings.NewReader("TRINITY TRIAL\n")) {
		t.Fatal("explicit confirmation failed")
	}
}

func TestIdentityTransitions(t *testing.T) {
	for _, tt := range []struct {
		name                                     string
		present                                  bool
		owner, target                            string
		original, backup, missing, backupMissing bool
		want                                     installState
	}{
		{"original", false, "", identity, true, false, false, true, fresh},
		{"diversion only", false, workstation, previousIdentity, true, false, false, true, reserved},
		{"both links", false, workstation, previousIdentity, true, true, false, false, diverted},
		{"unexpected destination", false, workstation, previousIdentity, true, false, false, false, -1},
		{"missing vendor link", false, workstation, previousIdentity, false, false, true, true, -1},
		{"preserved", false, workstation, previousIdentity, false, true, true, false, diverted},
		{"installed", true, workstation, previousIdentity, false, true, false, false, installed},
		{"lost backup", true, workstation, previousIdentity, false, false, false, true, -1},
		{"missing release", true, workstation, previousIdentity, false, true, true, false, -1},
		{"original with collision", false, "", identity, true, true, false, false, -1},
		{"foreign diversion", false, "LOCAL", previousIdentity, false, true, true, false, -1},
		{"wrong location", false, workstation, identity, false, true, true, false, -1},
		{"custom identity", false, "", identity, false, false, false, true, -1},
		{"unregistered files", false, workstation, previousIdentity, false, true, false, false, -1},
		{"unexpected package", true, "", identity, true, false, false, true, -1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := identityState(tt.present, tt.owner, tt.target, tt.original, tt.backup, tt.missing, tt.backupMissing)
			if err != nil {
				got = -1
			}
			if got != tt.want {
				t.Fatalf("wanted %v got %v", tt.want, got)
			}
		})
	}
}

func TestRegistrationIsBounded(t *testing.T) {
	deb := "/tmp/fixture/trinity-workstation.deb"
	reserve := "/usr/bin/dpkg-divert --package trinity-workstation --add --no-rename --divert /etc/os-release.trisquel /etc/os-release"
	save := "/usr/bin/ln --symbolic --no-target-directory -- ../usr/lib/os-release /etc/os-release.trisquel"
	install := "/usr/bin/dpkg --install " + deb
	for _, tt := range []struct {
		state installState
		fail  int
		want  []string
	}{
		{fresh, 0, []string{reserve, save, install}},
		{fresh, 1, []string{reserve}},
		{fresh, 2, []string{reserve, save}},
		{fresh, 3, []string{reserve, save, install}},
		{reserved, 0, []string{save, install}},
		{reserved, 1, []string{save}},
		{diverted, 0, []string{install}},
		{diverted, 1, []string{install}},
		{installed, 0, nil},
		{99, -1, nil},
	} {
		var calls []string
		run := func(path string, args ...string) error {
			calls = append(calls, path+" "+strings.Join(args, " "))
			if len(calls) == tt.fail {
				return errors.New("synthetic failure")
			}
			return nil
		}
		err := register(run, tt.state, deb)
		if (err != nil) != (tt.fail != 0) || !slices.Equal(calls, tt.want) {
			t.Errorf("case %+v, calls %v, err %v", tt, calls, err)
		}
	}
	if register(nil, fresh, "") == nil {
		t.Fatal("empty package allowed")
	}
}

type fakeDesktop struct {
	desktop
	locked, failWrite, noChange bool
	written                     []string
}

func (s *fakeDesktop) call(args ...string) (string, error) {
	if len(args) < 3 {
		return "", errors.New("incomplete settings call")
	}
	op, schema, key := args[0], args[1], args[2]
	if schema == "org.mate.background" && op == "get" {
		i := slices.Index([]string{"picture-filename", "picture-options", "picture-opacity"}, key)
		if i >= 0 {
			return s.wallpaper[i], nil
		}
	}
	var field *string
	switch {
	case schema == "org.mate.interface" && key == "gtk-theme":
		field = &s.gtk
	case schema == "org.mate.interface" && key == "icon-theme":
		field = &s.icons
	case schema == "org.mate.Marco.general" && key == "theme":
		field = &s.windows
	default:
		return "", errors.New("unexpected setting")
	}
	switch op {
	case "get":
		return *field, nil
	case "writable":
		if s.locked {
			return "false", nil
		}
		return "true", nil
	case "set":
		if s.failWrite || len(args) != 4 || args[3] != "'Trinity'" {
			return "", errors.New("write failed")
		}
		s.written = append(s.written, key)
		if !s.noChange {
			*field = args[3]
		}
		return "", nil
	default:
		return "", errors.New("unexpected operation")
	}
}

func TestDesktopPreservationAndResume(t *testing.T) {
	before := desktop{"'Original'", "'Icons'", "'Window'", [3]string{"'/private/example.jpg'", "'scaled'", "100"}}
	s := fakeDesktop{desktop: before}
	if err := activate(s.call, before); err != nil {
		t.Fatal(err)
	}
	if !s.active() || s.wallpaper != before.wallpaper || !slices.Equal(s.written, []string{"gtk-theme", "icon-theme", "theme"}) {
		t.Fatal("wrong desktop outcome")
	}
	if err := activate(s.call, s.desktop); err != nil || len(s.written) != 3 {
		t.Fatal("unnecessary write")
	}
	s.written = nil
	s.icons = before.icons
	if err := activate(s.call, s.desktop); err != nil || !slices.Equal(s.written, []string{"icon-theme"}) {
		t.Fatal("resume failed")
	}
	s.wallpaper[0] = "'changed'"
	if err := verifyDesktop(s.call, &before); err == nil || strings.Contains(err.Error(), "example.jpg") {
		t.Fatal("wallpaper verification or privacy")
	}
}

func TestDesktopRefusals(t *testing.T) {
	original := desktop{"'Original'", "'Icons'", "'Window'", [3]string{"''", "'none'", "100"}}
	for _, test := range []string{"locked", "settings-changed", "write-error", "not-applied", "missing-wallpaper"} {
		t.Run(test, func(t *testing.T) {
			s := fakeDesktop{desktop: original}
			switch test {
			case "locked":
				s.locked = true
			case "settings-changed":
				s.gtk = "'Changed'"
			case "write-error":
				s.failWrite = true
			case "not-applied":
				s.noChange = true
			case "missing-wallpaper":
				s.wallpaper[0] = ""
			}
			if err := activate(s.call, original); err == nil {
				t.Fatal("reported success")
			}
			if len(s.written) != 0 && test != "not-applied" {
				t.Fatal("unexpected write")
			}
		})
	}
}

func TestCLIRefusesUnexpectedModes(t *testing.T) {
	for _, args := range [][]string{{"init"}, {"init", "--trial=false"}, {"init", "--trial", "--yes"}, {"init", "--trial", "unexpected"}, {"preview", "--trial"}, {"preview", "--graphics", "invalid"}, {"apply"}, {"verify", "--trial"}} {
		if got := run(args); got != 2 {
			t.Errorf("arguments %v returned %d", args, got)
		}
	}
}

func TestDesktopOnlyResumeDoesNotInstall(t *testing.T) {
	for _, current := range []installState{installed, fresh, diverted} {
		var out bytes.Buffer
		screen := term{out: &out}
		checked := false
		check := func() (installState, error) { checked = true; return current, nil }
		noAdmin := func(exe string, args ...string) error {
			t.Fatalf("unexpected administrator command %s", exe)
			return nil
		}
		err := payload(nil).install(&screen, installed, check, noAdmin)
		if !checked || (err == nil) != (current == installed) {
			t.Fatalf("state %d, error %v", current, err)
		}
		if strings.Contains(out.String(), descriptions[2]) || strings.Contains(out.String(), descriptions[3]) || strings.Contains(out.String(), "sudo") {
			t.Fatal("claimed package work on a settings-only run")
		}
		if strings.Contains(out.String(), "Reusing the verified package") != (current == installed) {
			t.Fatal(out.String())
		}
	}
}
