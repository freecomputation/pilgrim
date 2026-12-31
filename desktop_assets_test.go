// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"path"
	"strings"
	"testing"
)

func TestInstalledEntryPoints(t *testing.T) {
	files := fixtureFiles(t)
	expected := map[string]string{
		"workstation-installer": " welcome",
		"system-coordinator":    " session",
		"system-console":        "",
	}
	programs := make(map[string]bool)
	entries := make(map[string]bool)
	for _, file := range files {
		if strings.HasPrefix(file.name, "/usr/bin/") {
			name := path.Base(file.name)
			if _, ok := expected[name]; !ok || programs[name] || file.mode != 0755 {
				t.Fatalf("unexpected program %s", file.name)
			}
			programs[name] = true
		}
		if !strings.HasSuffix(file.name, ".desktop") {
			continue
		}
		name := strings.TrimSuffix(path.Base(file.name), ".desktop")
		args, ok := expected[name]
		if !ok || entries[name] {
			t.Fatalf("unexpected launcher %s", file.name)
		}
		entries[name] = true
		text := "\n" + string(file.data)
		if name == "system-coordinator" && (!strings.Contains(text, "\nOnlyShowIn=MATE;\n") || !strings.Contains(text, "\nNoDisplay=true\n")) {
			t.Fatal("unexpected coordinator scope")
		}
		for _, line := range []string{"Name=" + name, "TryExec=/usr/bin/" + name, "Exec=/usr/bin/" + name + args} {
			if strings.Count(text, "\n"+line+"\n") != 1 {
				t.Fatalf("%s does not match %s", file.name, line)
			}
		}
		if strings.HasPrefix(file.name, "/etc/xdg/autostart/") != (name == "system-coordinator") {
			t.Fatalf("unexpected startup behavior for %s", name)
		}
	}
	if len(entries) != len(expected) || len(programs) != len(expected) {
		t.Fatal("incomplete workstation entry points")
	}
}

func TestPreserveNativeDesktop(t *testing.T) {
	for _, file := range fixtureFiles(t) {
		for _, prefix := range []string{"/usr/share/icons/", "/usr/share/themes/", "/usr/share/backgrounds/",
			"/usr/share/mate-background-properties/", "/usr/share/pixmaps/"} {
			if strings.HasPrefix(file.name, prefix) {
				t.Fatalf("unexpected appearance file %s", file.name)
			}
		}
		if strings.Contains(file.name, "desktop-hub") || strings.Contains(file.name, "desktop-terminal") || strings.HasSuffix(file.name, ".css") ||
			(strings.HasPrefix(file.name, "/etc/xdg/autostart/") && file.name != "/etc/xdg/autostart/system-coordinator.desktop") {
			t.Fatalf("unexpected desktop integration %s", file.name)
		}
	}
	for _, name := range required {
		if name == "greybird-gtk-theme" || name == "trisquel-icon-theme" || name == "gir1.2-vte-2.91" {
			t.Fatalf("unnecessary dependency %s", name)
		}
	}
}
