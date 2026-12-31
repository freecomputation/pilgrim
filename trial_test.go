// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestExactConfirmation(t *testing.T) {
	for _, s := range []string{"", "y\n", "TRINITY TRIAL", "trinity trial\n", " TRINITY TRIAL\n", "TRINITY TRIAL \n", "TRINITY TRIAL\000\n", strings.Repeat("A", 80) + "\n"} {
		if confirm(io.Discard, strings.NewReader(s), "TRINITY TRIAL") {
			t.Errorf("accepted %q", s)
		}
	}
	if !confirm(io.Discard, strings.NewReader("TRINITY TRIAL\n"), "TRINITY TRIAL") {
		t.Fatal("explicit confirmation failed")
	}
}

func TestInitFromKit(t *testing.T) {
	for _, tc := range []struct {
		path            string
		args            []string
		guest, hardware bool
	}{
		{"/opt/trial/workstation-installer", nil, true, false},
		{kitProgram, nil, false, true},
		{kitProgram, []string{"--plain"}, false, true},
		{program, nil, false, false},
		{"/tmp/workstation-installer", nil, false, false},
		{"/tmp/opt/trial/workstation-installer", nil, false, false},
		{kitProgram, []string{"--x200=false"}, false, false},
		{kitProgram, []string{"--trial=false"}, false, false},
		{kitProgram, []string{"--trial"}, true, false},
		{"/opt/trial/workstation-installer", []string{"--x200"}, false, true},
		{kitProgram, []string{"--trial", "--x200"}, true, true},
	} {
		flags := flag.NewFlagSet("init", flag.ContinueOnError)
		guest := flags.Bool("trial", false, "")
		hardware := flags.Bool("x200", false, "")
		flags.Bool("plain", false, "")
		if err := flags.Parse(tc.args); err != nil {
			t.Fatal(err)
		}
		g, h := initTarget(flags, tc.path, *guest, *hardware)
		if g != tc.guest || h != tc.hardware || validTarget("init", g, h) != (tc.guest != tc.hardware) {
			t.Fatalf("unexpected target for %s %v", tc.path, tc.args)
		}
	}
}

func TestBackupWarningBeforeOneConfirmation(t *testing.T) {
	const warning = "Make sure you have backed up your files\n"
	for _, phrase := range []string{"TRINITY TRIAL", "CONVERT X200"} {
		for _, input := range []string{"\n", "yes\n", phrase + "\n"} {
			var out bytes.Buffer
			ok := confirm(&out, strings.NewReader(input), phrase)
			if ok != (input == phrase+"\n") || strings.Count(out.String(), warning) != 1 ||
				!strings.HasPrefix(out.String(), warning+"Type "+phrase) {
				t.Fatalf("unexpected prompt for %q", phrase)
			}
		}
	}
}

type failedPrompt struct{ writes int }

func (p *failedPrompt) Write(b []byte) (int, error) {
	if p.writes == 0 {
		return 0, io.ErrClosedPipe
	}
	p.writes--
	return len(b), nil
}

func TestFailedPromptNeverReadsConsent(t *testing.T) {
	for _, writes := range []int{0, 1} {
		input := strings.NewReader("CONVERT X200\n")
		before := input.Len()
		if confirm(&failedPrompt{writes}, input, "CONVERT X200") || input.Len() != before {
			t.Fatal("accepted or consumed consent after a failed prompt")
		}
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
	reads    int
	failRead bool
}

func (s *fakeDesktop) call(schema, key string) (string, error) {
	s.reads++
	if s.failRead {
		return "", errors.New("cannot read session")
	}
	switch schema {
	case "org.mate.background":
		i := slices.Index([]string{"picture-filename", "picture-options", "picture-opacity"}, key)
		if i >= 0 {
			return s.wallpaper[i], nil
		}
	case "org.mate.interface":
		switch key {
		case "gtk-theme":
			return s.gtk, nil
		case "icon-theme":
			return s.icons, nil
		}
	case "org.mate.Marco.general":
		if key == "theme" {
			return s.windows, nil
		}
	}
	return "", errors.New("unexpected setting")
}

func TestDesktopPreservationAndResume(t *testing.T) {
	before := desktop{"'Original'", "'Icons'", "'Window'", [3]string{"'/private/example.jpg'", "'scaled'", "100"}}
	s := fakeDesktop{desktop: before}
	got, err := readDesktop(s.call)
	if err != nil || got != before || s.reads != 6 {
		t.Fatal("incomplete desktop snapshot", err)
	}
	if err := verifyDesktop(s.call, &before); err != nil || s.desktop != before {
		t.Fatal("mixed user preferences rejected", err)
	}
	s.icons = "'Another choice'"
	if err := verifyDesktop(s.call, nil); err != nil {
		t.Fatal("later user choice rejected", err)
	}
}

func TestDesktopRefusals(t *testing.T) {
	original := desktop{"'Original'", "'Icons'", "'Window'", [3]string{"'/private/example.jpg'", "'scaled'", "100"}}
	for i := 0; i < 6; i++ {
		s := fakeDesktop{desktop: original}
		fields := []*string{&s.gtk, &s.icons, &s.windows, &s.wallpaper[0], &s.wallpaper[1], &s.wallpaper[2]}
		*fields[i] = "'changed'"
		if err := verifyDesktop(s.call, &original); err == nil || strings.Contains(err.Error(), "example.jpg") {
			t.Fatalf("missed change or disclosed private data for field %d", i)
		}
		*fields[i] = ""
		if err := verifyDesktop(s.call, nil); err == nil {
			t.Fatalf("accepted missing field %d", i)
		}
	}
	s := fakeDesktop{desktop: original, failRead: true}
	if err := verifyDesktop(s.call, &original); err == nil {
		t.Fatal("accepted a failed read")
	}
}

func TestCLIRefusesUnexpectedModes(t *testing.T) {
	for _, args := range [][]string{{"init"}, {"init", "--trial=false"}, {"init", "--trial", "--yes"}, {"init", "--trial", "unexpected"}, {"preview", "--trial"}, {"preview", "--unknown"}, {"apply"}, {"verify", "--trial"}} {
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

func TestIdentityHoldReasons(t *testing.T) {
	for _, tc := range []struct {
		owner, destination                        string
		present, original, missing, backupMissing bool
		reason                                    string
	}{
		{"private-owner", "private-target", false, false, false, true, "another package"},
		{workstation, "private-target", false, true, false, true, "diversion destination"},
		{"", identity, true, true, false, true, "without its identity diversion"},
		{"", identity, false, true, false, false, "matching diversion"},
		{"", identity, false, false, true, true, "is missing"},
		{workstation, previousIdentity, true, false, false, true, "saved vendor link"},
		{"", identity, false, false, false, true, "root-owned"},
	} {
		_, err := identityState(tc.present, tc.owner, tc.destination, tc.original, false, tc.missing, tc.backupMissing)
		if err == nil || !strings.Contains(err.Error(), tc.reason) ||
			strings.Contains(err.Error(), "private-") || strings.Contains(err.Error(), "guest") {
			t.Fatalf("missing or unsafe identity explanation for %s", tc.reason)
		}
	}
}

func TestWorkstationStatusReportsPreviousTrialsWithoutAuthorizingThem(t *testing.T) {
	for _, prefix := range []string{"install ok installed amd64 ", "hold ok installed amd64 "} {
		if ok, err := workstationStatus(prefix + version); !ok || err != nil {
			t.Fatal("current package rejected", err)
		}
		const older = "0.1~trial2+x200.2"
		ok, err := workstationStatus(prefix + older)
		if ok || err == nil || !strings.Contains(err.Error(), older) || !strings.Contains(err.Error(), version) ||
			!strings.Contains(err.Error(), "cannot upgrade") {
			t.Fatal("older package not identified and held", err)
		}
	}
	for _, status := range []string{"install ok installed i386 " + version, "install ok unpacked amd64 " + version,
		"install ok installed amd64 0.1~trial2+x200.2\nprivate", "install ok installed amd64 private", ""} {
		if ok, err := workstationStatus(status); ok || err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("accepted or printed unexpected package fields")
		}
	}
}
