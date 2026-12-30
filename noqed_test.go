// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// These are inert bytes under a temporary root. No test invokes Noqed,
// writes to /proc, or needs administrator permissions.
func referenceFixture(t *testing.T, root, name string) (reference, string) {
	t.Helper()
	path := filepath.Join(root, name)
	data := []byte("synthetic reference\n")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0755); err != nil {
		t.Fatal(err)
	}
	return reference{int64(len(data)), fmt.Sprintf("%x", sha256.Sum256(data)), uint32(os.Getuid())}, path
}

func TestNoqedSourceSelection(t *testing.T) {
	root := t.TempDir()
	if _, err := (reference{}).locate(root); err != errNoqedMissing {
		t.Fatal("missing reference", err)
	}
	ref, _ := referenceFixture(t, root, mediaNoqed)
	if name, err := ref.locate(root); name != mediaNoqed || err != errNoqedUnsafe {
		t.Fatal("accepted a kit on writable media", name, err)
	}
	for _, marker := range []string{"/usr/local/lib/noqed", "/etc/systemd/system/noqed.service", "/var/lib/noqed"} {
		base := t.TempDir()
		referenceFixture(t, base, mediaNoqed)
		fixture(t, base, map[string]string{marker: "incomplete"})
		if name, err := ref.locate(base); name != installedNoqed || err != errNoqedUnsafe {
			t.Fatalf("fell back to media despite %s", marker)
		}
	}
	_, path := referenceFixture(t, root, installedNoqed)
	for _, mode := range []os.FileMode{0555, 0755} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if name, err := ref.locate(root); name != installedNoqed || err != nil {
			t.Fatal("installed reference", name, err)
		}
	}
	ref.sha256 = strings.Repeat("0", 64)
	if name, err := ref.locate(root); name != installedNoqed || err != errNoqedMismatch {
		t.Fatal("fell back after digest mismatch", name, err)
	}
}

func TestNoqedReferenceRefusals(t *testing.T) {
	for _, test := range []string{"path", "length", "digest", "owner", "writable", "no-exec", "setuid", "directory", "parent", "parent-link", "link", "hardlink", "pipe"} {
		t.Run(test, func(t *testing.T) {
			root := t.TempDir()
			ref, path := referenceFixture(t, root, installedNoqed)
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			name, want := installedNoqed, errNoqedUnsafe
			switch test {
			case "path":
				name = "/tmp/noqed"
			case "length":
				ref.size++
				want = errNoqedMismatch
			case "digest":
				ref.sha256 = strings.Repeat("0", 64)
				want = errNoqedMismatch
			case "owner":
				ref.uid++
			case "writable":
				check(os.Chmod(path, 0775))
			case "no-exec":
				check(os.Chmod(path, 0644))
			case "setuid":
				check(os.Chmod(path, os.ModeSetuid|0755))
			case "directory":
				check(os.Remove(path))
				check(os.Mkdir(path, 0755))
			case "parent":
				check(os.Chmod(filepath.Dir(path), 0775))
			case "parent-link":
				dir := filepath.Dir(path)
				check(os.Rename(dir, dir+".moved"))
				check(os.Symlink(dir+".moved", dir))
			case "link":
				check(os.Rename(path, path+".moved"))
				check(os.Symlink(path+".moved", path))
			case "hardlink":
				check(os.Link(path, path+".alias"))
			case "pipe":
				check(os.Remove(path))
				check(syscall.Mkfifo(path, 0755))
			}
			if err := ref.check(root, name); err != want {
				t.Fatalf("got %v, expected %v", err, want)
			}
		})
	}
}

func TestNoqedMountFlags(t *testing.T) {
	for _, tc := range []struct {
		path  string
		flags int64
		want  bool
	}{
		{installedNoqed, 0, true}, {installedNoqed, 1, true}, {installedNoqed, 8, false},
		{mediaNoqed, 0, false}, {mediaNoqed, 1, true}, {mediaNoqed, 7, true},
		{mediaNoqed, 8, false}, {mediaNoqed, 9, false}, {"/tmp/noqed", 1, false},
	} {
		if canRunNoqed(tc.path, tc.flags) != tc.want {
			t.Errorf("unexpected mount decision for %+v", tc)
		}
	}
}

func TestNoqedRuntimeReadings(t *testing.T) {
	root := t.TempDir()
	if _, err := readRuntime(root); err != errNoqedScan {
		t.Fatal("accepted missing controls")
	}
	fixture(t, root, map[string]string{
		"kernel/randomize_va_space": "2", "fs/protected_hardlinks": "1", "fs/protected_symlinks": "1",
		"fs/protected_regular": "2", "fs/protected_fifos": "2",
	})
	got, err := readRuntime(root)
	if err != nil || got != (runtimeValues{2, 1, 1, 2, 2}) || got.pending() != 0 {
		t.Fatal(got, err)
	}
	for _, rule := range runtimeControls {
		for _, invalid := range []string{"", "-1", "01", "bad", "1 ", " 1", "1\n", fmt.Sprint(rule.maximum + 1)} {
			fixture(t, root, map[string]string{rule.path: invalid})
			if _, err := readRuntime(root); err != errNoqedScan {
				t.Errorf("invalid %s accepted", rule.path)
			}
		}
		fixture(t, root, map[string]string{rule.path: "0"})
	}
	if got, err := readRuntime(root); err != nil || got.pending() != 5 {
		t.Fatal(got, err)
	}
}

// Match the pinned guard's schema and allow its severity-sorted order.
const mixedReport = `{"schema":1,"scope":"user","counts":{"high":1,"review":1,"ok":3},"findings":[
{"code":"kernel.randomize_va_space","group":"Kernel","level":"high","evidence":"kernel.randomize_va_space = 0  /  minimum 2"},
{"code":"kernel.protected_symlinks","group":"Kernel","level":"review","evidence":"fs.protected_symlinks = 0  /  minimum 1"},
{"code":"kernel.protected_hardlinks","group":"Kernel","level":"ok","evidence":"fs.protected_hardlinks = 1  /  minimum 1"},
{"code":"kernel.protected_fifos","group":"Kernel","level":"ok","evidence":"fs.protected_fifos = 1  /  minimum 1"},
{"code":"kernel.protected_regular","group":"Kernel","level":"ok","evidence":"fs.protected_regular = 2  /  minimum 1","advice":"private text"}
]}`

func TestNoqedReport(t *testing.T) {
	values := runtimeValues{0, 1, 0, 2, 1}
	if err := checkNoqedJSON(mixedReport, values); err != nil {
		t.Fatal(err)
	}
	bad := []string{"", "null", mixedReport + "{}", mixedReport[:len(mixedReport)-1], strings.Repeat(" ", 65536) + mixedReport}
	for _, change := range [][2]string{
		{`"schema":1`, `"schema":2`}, {"user", "root"}, {`"ok":3`, `"ok":2`},
		{"Kernel", "Other"}, {"protected_regular", "protected_fifos"}, {"protected_fifos", "not_a_setting"},
		{`"level":"high"`, `"level":"review"`}, {`"level":"review"`, `"level":"unknown"`},
		{`"findings"`, `"missing"`}, {`"counts"`, `"missing"`},
		{"protected_regular = 2", "protected_regular = 1"}, {"minimum 2", "minimum 1"},
		{"evidence", "private"}, {"protected_fifos = 1", "protected_fifos = 2"},
	} {
		bad = append(bad, strings.Replace(mixedReport, change[0], change[1], 1))
	}
	for i, raw := range bad {
		if err := checkNoqedJSON(raw, values); err != errNoqedScan {
			t.Errorf("case %d accepted or exposed diagnostic data", i)
		}
	}
	if checkNoqedJSON(mixedReport, runtimeValues{2, 1, 1, 2, 1}) == nil {
		t.Fatal("trusted JSON over the runtime controls")
	}
}

func TestNoqedCoordinatorAndRepair(t *testing.T) {
	p := protection{mediaNoqed, runtimeValues{2, 1, 1, 0, 2}}
	for _, test := range []string{"inactive", "active", "activating", "failed", "unknown", "unreadable", "drift", "changed", "denied"} {
		t.Run(test, func(t *testing.T) {
			coordinator := func() (string, bool) {
				switch test {
				case "unreadable":
					return "inactive", false
				case "changed", "drift", "denied":
					return "inactive", true
				}
				return test, true
			}
			target := func() (protection, error) {
				now := p
				if test == "changed" {
					return protection{}, errNoqedScan
				}
				if test == "drift" {
					now.values[0] = 1
				}
				return now, nil
			}
			attempted := 0
			admin := func(path string, args ...string) error {
				attempted++
				if path != mediaNoqed || !slices.Equal(args, []string{"harden", "--apply"}) {
					t.Fatal("unapproved command")
				}
				if test == "denied" {
					return errors.New("private diagnostic")
				}
				return nil
			}
			err := p.applyNoqed(coordinator, target, admin)
			if (err == nil) != (test == "inactive") || (attempted == 1) != (test == "inactive" || test == "denied") || (test == "denied" && err != errNoqedRepair) {
				t.Fatal(test, attempted, err)
			}
		})
	}
	for _, state := range []installState{fresh, reserved, diverted, installed} {
		if !needsAdmin(state, p.values) || needsAdmin(state, runtimeValues{2, 1, 1, 2, 2}) != (state != installed) {
			t.Fatal("wrong sudo decision", state)
		}
	}
}

func TestNoqedPrepare(t *testing.T) {
	before := protection{mediaNoqed, runtimeValues{1, 1, 0, 2, 2}}
	after := protection{mediaNoqed, runtimeValues{2, 1, 1, 2, 2}}
	for _, test := range []string{"repair", "no-op", "scan-failed", "source-drift", "value-drift", "apply-failed", "still-low", "readback-failed", "weaker", "source-switched"} {
		t.Run(test, func(t *testing.T) {
			plan := before
			if test == "no-op" {
				plan = after
			}
			want := []string{"scan", "apply", "scan"}
			switch test {
			case "no-op", "scan-failed", "source-drift", "value-drift":
				want = want[:1]
			case "apply-failed":
				want = want[:2]
			}
			var calls []string
			scan := func() (protection, error) {
				calls = append(calls, "scan")
				if len(calls) == 1 {
					p := plan
					switch test {
					case "scan-failed":
						return protection{}, errNoqedScan
					case "source-drift":
						p.source = installedNoqed
					case "value-drift":
						p.values[1] = 0
					}
					return p, nil
				}
				p := after
				switch test {
				case "readback-failed":
					return protection{}, errNoqedScan
				case "still-low":
					return before, nil
				case "weaker":
					p.values[3] = 1
				case "source-switched":
					p.source = installedNoqed
				}
				return p, nil
			}
			apply := func(name string) error {
				calls = append(calls, "apply")
				if name != mediaNoqed {
					t.Fatal(name)
				}
				if test == "apply-failed" {
					return errors.New("fixture error")
				}
				return nil
			}
			err := plan.prepare(scan, apply)
			if (err == nil) != (test == "repair" || test == "no-op") || !slices.Equal(calls, want) {
				t.Fatalf("operations %v, error %v", calls, err)
			}
		})
	}
}
