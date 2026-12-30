// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"errors"
	"os"
	"strings"
)

const (
	mateInterface  = "org.mate.interface"
	marcoGeneral   = "org.mate.Marco.general"
	mateBackground = "org.mate.background"
	theme          = "'Trinity'"
)

type desktop struct {
	gtk, icons, windows string
	wallpaper           [3]string
}

// These names are derived from this build's GTK, Marco and icon inputs.
// TestEmbeddedSystemConsoleOffline checks them against desktop_profile.py.
func (d desktop) active() bool {
	if d.gtk != d.icons || d.gtk != d.windows {
		return false
	}
	switch d.gtk {
	case theme, "'Trinity-black-e77cb4412fad2ac5'",
		"'Trinity-white-adee0e7455e1b628'", "'Trinity-blue-5a21d54f491719b5'":
		return true
	default:
		return false
	}
}

type appearanceKey struct {
	schema, key string
	dst         *string
}

func (d *desktop) appearance() []appearanceKey {
	return []appearanceKey{
		{mateInterface, "gtk-theme", &d.gtk},
		{mateInterface, "icon-theme", &d.icons},
		{marcoGeneral, "theme", &d.windows},
	}
}

func mateSession() bool {
	if os.Getuid() == 0 || os.Geteuid() != os.Getuid() || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" || os.Getenv("DISPLAY") == "" {
		return false
	}
	for _, name := range strings.Split(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		if strings.EqualFold(name, "MATE") {
			return true
		}
	}
	return false
}

// Only the desktop user's own dconf session receives settings. Nothing
// from this environment is passed to administrator commands.
func setting(args ...string) (string, error) {
	env := []string{"PATH=/usr/bin:/bin", "LC_ALL=C.UTF-8", "GSETTINGS_BACKEND=dconf"}
	for _, key := range []string{"HOME", "USER", "DISPLAY", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XAUTHORITY"} {
		if v := os.Getenv(key); v != "" {
			env = append(env, key+"="+v)
		}
	}
	return probe(env, "/usr/bin/gsettings", args...)
}

type settingsCommand func(...string) (string, error)

func readDesktop(call settingsCommand, writing bool) (desktop, error) {
	var d desktop
	for _, s := range d.appearance() {
		v, err := call("get", s.schema, s.key)
		if err != nil || v == "" {
			return d, errors.New("cannot read the MATE appearance")
		}
		*s.dst = v
	}
	if writing && !d.active() {
		for _, s := range d.appearance() {
			if *s.dst == theme {
				continue
			}
			allowed, err := call("writable", s.schema, s.key)
			if err != nil || allowed != "true" {
				return d, errors.New("the MATE appearance is locked")
			}
		}
	}
	for i, key := range []string{"picture-filename", "picture-options", "picture-opacity"} {
		v, err := call("get", mateBackground, key)
		if err != nil || v == "" {
			return d, errors.New("cannot check the wallpaper settings")
		}
		d.wallpaper[i] = v
	}
	return d, nil
}

func activate(call settingsCommand, original desktop) error {
	d, err := readDesktop(call, true)
	if err != nil {
		return err
	}
	if d != original {
		return errors.New("desktop settings changed during installation. Check them before resuming")
	}
	if d.active() {
		return verifyDesktop(call, &original)
	}
	for _, s := range d.appearance() {
		if *s.dst == theme {
			continue
		}
		if _, err := call("set", s.schema, s.key, theme); err != nil {
			return errors.New("MATE could not apply the theme. Check the session and resume")
		}
	}
	return verifyDesktop(call, &original)
}

func verifyDesktop(call settingsCommand, original *desktop) error {
	after, err := readDesktop(call, false)
	if err != nil {
		return err
	}
	if !after.active() {
		return errors.New("check the Trinity GTK, icon and window themes")
	}
	if original != nil && after.wallpaper != original.wallpaper {
		return errors.New("the wallpaper settings changed. Review them in MATE")
	}
	return nil
}
