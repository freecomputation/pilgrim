// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	workstation      = "trinity-workstation"
	identity         = "/etc/os-release"
	baseIdentity     = "/usr/lib/os-release"
	previousIdentity = "/etc/os-release.trisquel"
	vendorLink       = "../usr/lib/os-release"
	program          = "/usr/bin/workstation-installer"
	manifest         = "/usr/share/trinity-workstation/files.sha256"
)

// Keep this list explicit. No workspace directory or personal state is packed.
//
//go:embed LICENSE assets/seal.svg assets/os-release assets/workstation-installer.desktop
//go:embed assets/interface.theme assets/icons.theme assets/metacity-theme-1.xml assets/gtkrc assets/gtk.css
//go:embed assets/icons/apps/desktop-hub.svg
//go:embed assets/icons/apps/system-console.svg
//go:embed assets/icons/apps/utilities-terminal.svg
//go:embed assets/icons/places/folder.svg
//go:embed assets/icons/places/user-home.svg
//go:embed assets/morning-ridge.svg
//go:embed assets/backgrounds.xml
var resources embed.FS

type installedFile struct {
	name string
	mode fs.FileMode
	data []byte
}

type payload []installedFile

func workstationFiles(binary []byte) (payload, error) {
	if len(binary) == 0 {
		return nil, errors.New("empty program")
	}
	files := payload{{program, 0755, binary}}
	for _, asset := range []struct{ dst, src string }{
		{identity, "assets/os-release"},
		{"/usr/share/doc/trinity-workstation/copyright", "LICENSE"},
		{"/usr/share/applications/workstation-installer.desktop", "assets/workstation-installer.desktop"},
		{"/usr/share/themes/Trinity/index.theme", "assets/interface.theme"},
		{"/usr/share/themes/Trinity/gtk-2.0/gtkrc", "assets/gtkrc"},
		{"/usr/share/themes/Trinity/gtk-3.0/gtk.css", "assets/gtk.css"},
		{"/usr/share/themes/Trinity/metacity-1/metacity-theme-1.xml", "assets/metacity-theme-1.xml"},
		{"/usr/share/icons/Trinity/index.theme", "assets/icons.theme"},
		{"/usr/share/icons/Trinity/scalable/places/start-here.svg", "assets/seal.svg"},
		{"/usr/share/icons/Trinity/scalable/places/distributor-logo.svg", "assets/seal.svg"},
		{"/usr/share/icons/Trinity/scalable/apps/trinity.svg", "assets/seal.svg"},
		{"/usr/share/pixmaps/trinity.svg", "assets/seal.svg"},
		{"/usr/share/icons/Trinity/scalable/apps/desktop-hub.svg", "assets/icons/apps/desktop-hub.svg"},
		{"/usr/share/icons/Trinity/scalable/apps/system-console.svg", "assets/icons/apps/system-console.svg"},
		{"/usr/share/icons/Trinity/scalable/apps/utilities-terminal.svg", "assets/icons/apps/utilities-terminal.svg"},
		{"/usr/share/icons/Trinity/scalable/places/folder.svg", "assets/icons/places/folder.svg"},
		{"/usr/share/icons/Trinity/scalable/places/user-home.svg", "assets/icons/places/user-home.svg"},
		{"/usr/share/backgrounds/trinity/morning-ridge.svg", "assets/morning-ridge.svg"},
		{"/usr/share/mate-background-properties/trinity.xml", "assets/backgrounds.xml"},
	} {
		data, err := resources.ReadFile(asset.src)
		if err != nil || len(data) == 0 {
			return nil, errors.New("missing built-in workstation asset")
		}
		files = append(files, installedFile{asset.dst, 0644, data})
	}
	extra, err := componentFiles(consoleAssets)
	if err != nil {
		return nil, err
	}
	files = append(files, extra...)
	var sums bytes.Buffer
	for _, f := range files {
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(f.data), strings.TrimPrefix(f.name, "/"))
	}
	return append(files, installedFile{manifest, 0644, sums.Bytes()}), nil
}

func runningFiles() (payload, error) {
	// Read the running executable, even if the checkout has since moved.
	const maximum = 32 << 20
	f, err := os.Open("/proc/self/exe")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maximum+1))
	if err != nil || len(b) > maximum {
		return nil, errors.New("cannot read this copy of workstation-installer")
	}
	return workstationFiles(b)
}

func (files payload) control() []byte {
	kb := 0
	for _, f := range files {
		kb += (len(f.data) + 1023) / 1024
	}
	return []byte(fmt.Sprintf(`Package: %s
Version: %s
Architecture: amd64
Section: x11
Priority: optional
Maintainer: Trinity development <trial@example.invalid>
Installed-Size: %d
Depends: %s
Description: Trinity GNU/Linux workstation trial for Trisquel Ecne
 workstation-installer, desktop-hub, desktop-terminal, system-console,
 system-coordinator and MATE themes.
`, workstation, version, kb, strings.Join(required, ", ")))
}

// dir is a newly created private directory. Nothing generated is executed
// during the build. dpkg-deb records root ownership without using sudo.
func (files payload) build(dir string) (string, error) {
	root := filepath.Join(dir, "root")
	if err := os.Mkdir(root, 0755); err != nil {
		return "", err
	}
	stage := func(name string, mode fs.FileMode, data []byte) error {
		dst := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if err == nil {
			err = f.Chmod(mode)
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		return err
	}
	if err := stage("DEBIAN/control", 0644, files.control()); err != nil {
		return "", err
	}
	for _, f := range files {
		if err := stage(f.name, f.mode, f.data); err != nil {
			return "", err
		}
	}
	// A restrictive caller umask must not turn installed system directories
	// into 0700 directories. Only the staging tree gets these permissions.
	if err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return os.Chmod(path, 0755)
		}
		return nil
	}); err != nil {
		return "", err
	}
	deb := filepath.Join(dir, workstation+".deb")
	cmd := exec.Command("/usr/bin/dpkg-deb", "--root-owner-group", "-Zgzip", "-z1", "--build", root, deb)
	cmd.Env = append(systemEnv(), "SOURCE_DATE_EPOCH=1704067200", "TMPDIR="+dir)
	if err := cmd.Run(); err != nil {
		return "", errors.New("could not assemble the workstation package")
	}
	return deb, nil
}

func systemOwner(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == 0 && st.Gid == 0
}

// Check each parent using Lstat, so a link cannot redirect a destination.
func (files payload) checkTree(root string, installed bool, owner uint32) error {
	seen := map[string]bool{}
	for _, f := range files {
		if !filepath.IsAbs(f.name) || f.name != filepath.Clean(f.name) || seen[f.name] {
			return errors.New("invalid file list")
		}
		seen[f.name] = true
		for dir := filepath.Dir(f.name); dir != "/"; dir = filepath.Dir(dir) {
			path := filepath.Join(root, dir)
			info, err := os.Lstat(path)
			if !installed && errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != owner {
				return fmt.Errorf("check the directory %s", dir)
			}
		}
		name := filepath.Join(root, f.name)
		info, err := os.Lstat(name)
		if !installed {
			// The vendor link is checked separately, including any diversion.
			if f.name != identity && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("destination in use or unreadable at %s", f.name)
			}
			continue
		}
		if err != nil || info.Mode() != f.mode || info.Size() != int64(len(f.data)) || info.Sys().(*syscall.Stat_t).Uid != owner ||
			(owner == 0 && !systemOwner(info)) {
			return fmt.Errorf("check file type, ownership, mode or size at %s", f.name)
		}
		h, err := os.Open(name)
		if err != nil {
			return fmt.Errorf("cannot open %s", f.name)
		}
		got, err := io.ReadAll(io.LimitReader(h, int64(len(f.data))+1))
		h.Close()
		if err != nil || !bytes.Equal(got, f.data) {
			return fmt.Errorf("contents differ at %s", f.name)
		}
	}
	return nil
}
