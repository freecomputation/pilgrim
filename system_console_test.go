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
	} {
		args := append([]string{"-I", filepath.Join(root, "usr/bin", check.program)}, check.args...)
		cmd := exec.Command(interpreter, args...)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "HOME=" + root}
		output, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(output), check.expected) || bytes.Contains(output, []byte("FAIL")) {
			t.Fatalf("offline %s check failed: %v\n%s", check.program, err, output)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, ".config")); !os.IsNotExist(err) {
		t.Fatal("rehearsal wrote desktop configuration")
	}
	if _, err := os.Lstat(filepath.Join(root, ".local")); !os.IsNotExist(err) {
		t.Fatal("rehearsal wrote user state")
	}
}
