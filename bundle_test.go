// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func fixtureFiles(t *testing.T) payload {
	t.Helper()
	files, err := workstationFiles([]byte("synthetic non-executable test data\n"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestPayloadAllowlist(t *testing.T) {
	if _, err := workstationFiles(nil); err == nil {
		t.Fatal("no executable")
	}
	files := fixtureFiles(t)
	allowed := []string{
		"/usr/bin/workstation-installer",
		"/etc/os-release",
		"/usr/share/doc/trinity-workstation/copyright",
		"/usr/share/applications/workstation-installer.desktop",
		"/usr/share/themes/Trinity/index.theme",
		"/usr/share/themes/Trinity/gtk-2.0/gtkrc",
		"/usr/share/themes/Trinity/gtk-3.0/gtk.css",
		"/usr/share/themes/Trinity/metacity-1/metacity-theme-1.xml",
		"/usr/share/icons/Trinity/index.theme",
		"/usr/share/icons/Trinity/scalable/places/start-here.svg",
		"/usr/share/icons/Trinity/scalable/places/distributor-logo.svg",
		"/usr/share/icons/Trinity/scalable/apps/trinity.svg",
		"/usr/share/pixmaps/trinity.svg",
		"/usr/share/icons/Trinity/scalable/apps/desktop-hub.svg",
		"/usr/share/icons/Trinity/scalable/apps/system-console.svg",
		"/usr/share/icons/Trinity/scalable/apps/utilities-terminal.svg",
		"/usr/share/icons/Trinity/scalable/places/folder.svg",
		"/usr/share/icons/Trinity/scalable/places/user-home.svg",
		"/usr/share/backgrounds/trinity/morning-ridge.svg",
		"/usr/share/mate-background-properties/trinity.xml",
		"/usr/bin/system-console",
		"/usr/bin/system-coordinator",
		"/usr/share/applications/system-console.desktop",
		"/etc/xdg/autostart/system-coordinator.desktop",
		"/usr/lib/trinity/system-console/catalog.json",
		"/usr/lib/trinity/system-console/decision_engine.py",
		"/usr/lib/trinity/system-console/event_matrix.py",
		"/usr/lib/trinity/system-console/observations.py",
		"/usr/lib/trinity/system-console/coordinator.py",
		"/usr/lib/trinity/system-console/records.py",
		"/usr/lib/trinity/system-console/self_repair.py",
		"/usr/lib/trinity/system-console/tuning.py",
		"/usr/lib/trinity/system-console/rehearsal.py",
		"/usr/lib/trinity/system-console/wires.py",
		"/usr/lib/trinity/system-console/playback.py",
		"/usr/lib/trinity/system-console/layout.py",
		"/usr/lib/trinity/system-console/console.py",
		"/usr/lib/trinity/system-console/security_patcher.py",
		"/usr/lib/trinity/system-console/release_monitor.py",
		"/usr/bin/desktop-terminal",
		"/usr/share/applications/desktop-terminal.desktop",
		"/usr/lib/trinity/desktop-terminal/desktop_surface.py",
		"/usr/lib/trinity/desktop-terminal/shell_workspace.py",
		"/usr/lib/trinity/desktop-terminal/surface.css",
		"/usr/bin/desktop-hub",
		"/usr/share/applications/desktop-hub.desktop",
		"/usr/lib/trinity/desktop-hub/workspace_planner.py",
		"/usr/lib/trinity/desktop-hub/hub.css",
		"/usr/lib/trinity/system-console/fault_tester.py",
		"/etc/xdg/autostart/desktop-session.desktop",
		"/usr/lib/trinity/desktop-hub/desktop_profile.py",
		"/usr/lib/trinity/desktop-terminal/desktop.bash",
		"/usr/lib/trinity/desktop-terminal/landscape.py",
		"/usr/share/trinity-workstation/files.sha256",
	}
	if len(files) != len(allowed) {
		t.Fatalf("unexpected file count %d", len(files))
	}
	var sums strings.Builder
	for i, f := range files {
		mode := os.FileMode(0644)
		if strings.HasPrefix(allowed[i], "/usr/bin/") {
			mode = 0755
		}
		if f.name != allowed[i] || len(f.data) == 0 || f.mode != mode {
			t.Errorf("unexpected entry %d %s %v", i, f.name, f.mode)
		}
		if f.name == identity && (!releaseMatches(string(f.data)) || !bytes.Contains(f.data, []byte("VARIANT_ID=trinity\n"))) {
			t.Error("Ecne compatibility fields or Trinity variant missing")
		}
		if f.name != manifest {
			fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(f.data), f.name[1:])
		}
	}
	if string(files[len(files)-1].data) != sums.String() {
		t.Fatal("manifest mismatch")
	}
}

func checkArchive(t *testing.T, deb, part string, files payload) {
	t.Helper()
	body, err := exec.Command("/usr/bin/dpkg-deb", part, deb).Output()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]installedFile{}
	for _, f := range files {
		want["."+f.name] = f
	}
	archive := tar.NewReader(bytes.NewReader(body))
	for {
		h, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Uid != 0 || h.Gid != 0 || h.Linkname != "" {
			t.Fatalf("unexpected owner or link %q", h.Name)
		}
		if h.Typeflag == tar.TypeDir {
			if h.Mode != 0755 {
				t.Fatalf("directory %s has mode %o", h.Name, h.Mode)
			}
			if h.Name != "./" {
				found := false
				for _, f := range files {
					if strings.HasPrefix("."+f.name, h.Name) {
						found = true
					}
				}
				if !found {
					t.Fatalf("unexpected directory %s", h.Name)
				}
			}
			continue
		}
		f, ok := want[h.Name]
		if !ok || h.Typeflag != tar.TypeReg || h.Mode != int64(f.mode) {
			t.Fatalf("unexpected archive member %q (%o)", h.Name, h.Mode)
		}
		data, err := io.ReadAll(archive)
		if err != nil || !bytes.Equal(data, f.data) {
			t.Fatal("wrong bytes", h.Name)
		}
		delete(want, h.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing %d files in %s", len(want), part)
	}
}

func TestOfflineDeb(t *testing.T) {
	if _, err := os.Stat("/usr/bin/dpkg-deb"); os.IsNotExist(err) {
		t.Skip("dpkg-deb unavailable")
	}
	files := fixtureFiles(t)
	// No sudo, unpacking, maintainer scripts, package database or network.
	// Restoring the mask before returning also keeps the other tests independent.
	first := t.TempDir()
	old := syscall.Umask(0077)
	deb, err := files.build(first)
	syscall.Umask(old)
	if err != nil {
		t.Fatal(err)
	}
	checkArchive(t, deb, "--ctrl-tarfile", payload{{"/control", 0644, files.control()}})
	checkArchive(t, deb, "--fsys-tarfile", files)
	check, err := files.build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, err := os.ReadFile(deb)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(check)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal("package build depends on umask or directory")
	}
	if _, err := files.build(first); err == nil {
		t.Fatal("reused staging tree")
	}
}

func TestTreeRefusesConflictsAndAlterations(t *testing.T) {
	uid := uint32(os.Getuid())
	root := t.TempDir()
	files := fixtureFiles(t)
	if err := files.checkTree(root, false, uid); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := filepath.Join(root, f.name)
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, f.data, f.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(name, f.mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := files.checkTree(root, false, uid); err == nil {
		t.Fatal("would replace existing files")
	}
	if err := files.checkTree(root, true, uid); err != nil {
		t.Fatal(err)
	}
	if err := files.checkTree(root, true, uid+1); err == nil {
		t.Fatal("accepted wrong owner")
	}
	exe := filepath.Join(root, program)
	if err := os.Chmod(exe, 0777); err != nil {
		t.Fatal(err)
	}
	if err := files.checkTree(root, true, uid); err == nil {
		t.Fatal("accepted altered mode")
	}
	if err := os.Chmod(exe, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, bytes.Repeat([]byte{'x'}, len(files[0].data)), 0755); err != nil {
		t.Fatal(err)
	}
	if err := files.checkTree(root, true, uid); err == nil {
		t.Fatal("accepted same-length substitution")
	}
}

func TestRejectLinkAndWritableParent(t *testing.T) {
	uid := uint32(os.Getuid())
	for _, kind := range []string{"link", "writable", "link-file"} {
		t.Run(kind, func(t *testing.T) {
			files := fixtureFiles(t)
			root := t.TempDir()
			target := filepath.Join(root, "usr")
			if kind == "writable" {
				if err := os.Mkdir(target, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(target, 0777); err != nil {
					t.Fatal(err)
				}
			} else {
				if kind == "link-file" {
					target = filepath.Join(root, program)
					if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink("missing", target); err != nil {
					t.Fatal(err)
				}
			}
			if err := files.checkTree(root, false, uid); err == nil {
				t.Fatalf("accepted %s destination", kind)
			}
		})
	}
}

func TestPackageOwnsExactPaths(t *testing.T) {
	files := fixtureFiles(t)
	var listing strings.Builder
	listing.WriteString("/.\n/usr\n")
	for _, f := range files {
		listing.WriteString(f.name + "\n")
	}
	if !files.registered(listing.String()) {
		t.Fatal("complete package rejected")
	}
	for _, f := range files {
		if files.registered(strings.Replace(listing.String(), f.name+"\n", f.name+".old\n", 1)) {
			t.Fatalf("accepted wrong registration of %s", f.name)
		}
	}
}
