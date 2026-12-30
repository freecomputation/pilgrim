// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func fixtureComponents(t *testing.T) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	err := fs.WalkDir(consoleAssets, "assets/system-console", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := consoleAssets.ReadFile(path)
		if err == nil {
			files[path] = &fstest.MapFile{Data: data}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestSystemConsoleManifestAndInputs(t *testing.T) {
	if _, err := componentFiles(consoleAssets); err != nil {
		t.Fatal(err)
	}
	for _, item := range components {
		files := fixtureComponents(t)
		path := "assets/system-console/" + item.source
		files[path] = &fstest.MapFile{Data: []byte("different\n")}
		if _, err := componentFiles(files); err == nil {
			t.Fatalf("accepted a change to %s", path)
		}
		delete(files, path)
		if _, err := componentFiles(files); err == nil {
			t.Fatalf("accepted missing %s", path)
		}
	}
	for _, pair := range [][2]string{{"usr/bin/system-console", "usr/bin/other"}, {"0755", "0777"}, {"trinity-workstation", "other"}} {
		files := fixtureComponents(t)
		config := files["assets/system-console/workstation.lock"]
		config.Data = bytes.ReplaceAll(config.Data, []byte(pair[0]), []byte(pair[1]))
		if _, err := componentFiles(files); err == nil {
			t.Fatalf("accepted modified record %s", pair[0])
		}
	}
}

func TestEmbeddedSystemConsoleOffline(t *testing.T) {
	interpreter, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("needs Python 3")
	}
	root := t.TempDir()
	for _, file := range fixtureFiles(t) {
		path := filepath.Join(root, file.name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.data, file.mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, check := range []struct {
		program  string
		args     []string
		expected string
	}{
		{"system-console", []string{"simulate", "all"}, "Rehearsal only."},
		{"system-console", []string{"simulate", "kernel-trial", "--wire", "security-guardian", "--at", "22"}, "Simulated outcome    held"},
		{"system-coordinator", []string{"--help"}, "session"},
		{"system-console", []string{"fault-test", "fallback"}, "simulated faults."},
		{"system-console", []string{"security-patcher", "--help"}, "--open"},
		{"desktop-hub", []string{"--help"}, "combine tasks"},
		{"desktop-terminal", []string{"--help"}, "--check"},
	} {
		args := append([]string{"-I", filepath.Join(root, "usr/bin", check.program)}, check.args...)
		cmd := exec.Command(interpreter, args...)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "HOME=" + root}
		output, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(output), check.expected) || bytes.Contains(output, []byte("FAIL")) {
			t.Fatalf("offline %s check failed: %v\n%s", check.program, err, output)
		}
	}
	// Rebuild the three names from the packaged files with no GTK or live session.
	const lookup = `
from pathlib import Path
import sys
root = Path(sys.argv[1])
core = root / 'usr/lib/trinity/desktop-hub'
sys.path.insert(0, str(core))
import desktop_profile as p
p.Path = lambda name: root / name.lstrip('/')
for color in p.TONES:
    gtk, icons = p.theme_sources(core, color)
    bundle = {**gtk, **{'icons/' + k: v for k, v in icons.items()}}
    print('Trinity-' + color + '-' + p.revision(bundle))
`
	cmd := exec.Command(interpreter, "-I", "-B", "-c", lookup, root)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "HOME=" + root}
	output, err := cmd.CombinedOutput()
	names := strings.Fields(string(output))
	if err != nil || len(names) != 3 {
		t.Fatalf("cannot read packaged palettes: %v\n%s", err, output)
	}
	for _, name := range names {
		id := "'" + name + "'"
		s := fakeDesktop{desktop: desktop{gtk: id, icons: id, windows: id, wallpaper: [3]string{"''", "'none'", "100"}}, locked: true}
		if !s.active() || activate(s.call, s.desktop) != nil || len(s.written) != 0 {
			t.Fatalf("selected palette was changed or rejected: %s", name)
		}
		s.icons = theme
		if s.active() {
			t.Fatal("mixed palette accepted")
		}
		bad := "'" + name + "-other'"
		s.gtk, s.icons, s.windows = bad, bad, bad
		if s.active() {
			t.Fatal("unrecognized palette accepted")
		}
	}
	if _, err := os.Lstat(filepath.Join(root, ".local")); !os.IsNotExist(err) {
		t.Fatal("rehearsal wrote user state")
	}
}
