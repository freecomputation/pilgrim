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
)

type desktop struct {
	gtk, icons, windows string
	wallpaper           [3]string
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

// Query only the logged-in user's settings. Callers can supply a schema
// and key. The operation is always a read.
func setting(schema, key string) (string, error) {
	env := []string{"PATH=/usr/bin:/bin", "LC_ALL=C.UTF-8", "GSETTINGS_BACKEND=dconf"}
	for _, name := range []string{"HOME", "USER", "DISPLAY", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XAUTHORITY"} {
		if v := os.Getenv(name); v != "" {
			env = append(env, name+"="+v)
		}
	}
	return probe(env, "/usr/bin/gsettings", "get", schema, key)
}

type settingsReader func(schema, key string) (string, error)

func readDesktop(call settingsReader) (desktop, error) {
	var d desktop
	for _, s := range d.appearance() {
		v, err := call(s.schema, s.key)
		if err != nil || v == "" {
			return d, errors.New("cannot read the MATE appearance")
		}
		*s.dst = v
	}
	for i, key := range []string{"picture-filename", "picture-options", "picture-opacity"} {
		v, err := call(mateBackground, key)
		if err != nil || v == "" {
			return d, errors.New("cannot check the wallpaper settings")
		}
		d.wallpaper[i] = v
	}
	return d, nil
}

// A later standalone verification has no saved preferences to compare.
// It only checks whether MATE can still report the six settings.
func verifyDesktop(call settingsReader, original *desktop) error {
	after, err := readDesktop(call)
	if err != nil {
		return err
	}
	if original != nil && after != *original {
		return errors.New("MATE settings changed during installation. Review them before resuming")
	}
	return nil
}
