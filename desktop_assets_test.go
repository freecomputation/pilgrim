// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"encoding/xml"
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
		"desktop-hub":           "",
		"desktop-terminal":      "",
		"desktop-session":       " --session",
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
		binary := name
		if name == "desktop-session" {
			binary = "desktop-hub"
			if !strings.Contains(text, "\nOnlyShowIn=MATE;\n") || !strings.Contains(text, "\nNoDisplay=true\n") {
				t.Fatal("unexpected desktop-session scope")
			}
		}
		for _, line := range []string{"Name=" + name, "TryExec=/usr/bin/" + binary, "Exec=/usr/bin/" + binary + args} {
			if strings.Count(text, "\n"+line+"\n") != 1 {
				t.Fatalf("%s does not match %s", file.name, line)
			}
		}
		if strings.HasPrefix(file.name, "/etc/xdg/autostart/") != (name == "system-coordinator" || name == "desktop-session") {
			t.Fatalf("unexpected startup behavior for %s", name)
		}
	}
	if len(entries) != len(expected) || len(programs) != len(expected)-1 {
		t.Fatal("incomplete workstation entry points")
	}
}

func TestThemeDocuments(t *testing.T) {
	files := fixtureFiles(t)
	present := map[string]bool{}
	for _, file := range files {
		present[file.name] = true
		if !strings.HasSuffix(file.name, ".svg") && !strings.HasSuffix(file.name, ".xml") {
			continue
		}
		var document struct{ XMLName xml.Name }
		if err := xml.Unmarshal(file.data, &document); err != nil {
			t.Fatalf("%s cannot be parsed: %v", file.name, err)
		}
		if strings.HasSuffix(file.name, ".svg") && document.XMLName.Local != "svg" {
			t.Fatal("invalid SVG root", file.name)
		}
	}
	registry := "/usr/share/mate-background-properties/trinity.xml"
	if !present[registry] {
		t.Fatal("missing backgrounds")
	}
	for _, file := range files {
		if file.name == registry {
			var entry struct {
				Filename string `xml:"wallpaper>filename"`
			}
			if err := xml.Unmarshal(file.data, &entry); err != nil || !present[entry.Filename] {
				t.Fatal("background reference", err)
			}
		}
	}
}
