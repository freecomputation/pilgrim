// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
)

// Explicit inputs from the Trinity integration revision in GILEAD.md.
// A local manifest detects drift. The existing release signature and
// workstation verification continue to cover the complete built payload.
//
//go:embed assets/gilead/workstation.lock
//go:embed assets/gilead/system-console
//go:embed assets/gilead/system-coordinator
//go:embed assets/gilead/desktop/gilead.desktop
//go:embed assets/gilead/desktop/system-coordinator.desktop
//go:embed assets/gilead/gilead_core/catalog.json
//go:embed assets/gilead/gilead_core/mind.py
//go:embed assets/gilead/gilead_core/trinity_matrix.py
//go:embed assets/gilead/gilead_core/observations.py
//go:embed assets/gilead/gilead_core/coordinator.py
//go:embed assets/gilead/gilead_core/records.py
//go:embed assets/gilead/gilead_core/self_repair.py
//go:embed assets/gilead/gilead_core/tuning.py
//go:embed assets/gilead/gilead_core/rehearsal.py
//go:embed assets/gilead/gilead_core/wires.py
//go:embed assets/gilead/gilead_core/playback.py
//go:embed assets/gilead/gilead_core/layout.py
//go:embed assets/gilead/gilead_core/console.py
//go:embed assets/gilead/gilead_core/patches.py
//go:embed assets/gilead/gilead_core/release_monitor.py
var gileadAssets embed.FS

type componentPath struct {
	source, target, mode string
}

var components = [...]componentPath{
	{"system-console", "usr/bin/system-console", "0755"},
	{"system-coordinator", "usr/bin/system-coordinator", "0755"},
	{"desktop/gilead.desktop", "usr/share/applications/gilead.desktop", "0644"},
	{"desktop/system-coordinator.desktop", "etc/xdg/autostart/system-coordinator.desktop", "0644"},
	{"gilead_core/catalog.json", "usr/lib/trinity/gilead/catalog.json", "0644"},
	{"gilead_core/mind.py", "usr/lib/trinity/gilead/mind.py", "0644"},
	{"gilead_core/trinity_matrix.py", "usr/lib/trinity/gilead/trinity_matrix.py", "0644"},
	{"gilead_core/observations.py", "usr/lib/trinity/gilead/observations.py", "0644"},
	{"gilead_core/coordinator.py", "usr/lib/trinity/gilead/coordinator.py", "0644"},
	{"gilead_core/records.py", "usr/lib/trinity/gilead/records.py", "0644"},
	{"gilead_core/self_repair.py", "usr/lib/trinity/gilead/self_repair.py", "0644"},
	{"gilead_core/tuning.py", "usr/lib/trinity/gilead/tuning.py", "0644"},
	{"gilead_core/rehearsal.py", "usr/lib/trinity/gilead/rehearsal.py", "0644"},
	{"gilead_core/wires.py", "usr/lib/trinity/gilead/wires.py", "0644"},
	{"gilead_core/playback.py", "usr/lib/trinity/gilead/playback.py", "0644"},
	{"gilead_core/layout.py", "usr/lib/trinity/gilead/layout.py", "0644"},
	{"gilead_core/console.py", "usr/lib/trinity/gilead/console.py", "0644"},
	{"gilead_core/patches.py", "usr/lib/trinity/gilead/patches.py", "0644"},
	{"gilead_core/release_monitor.py", "usr/lib/trinity/gilead/release_monitor.py", "0644"},
}

func componentFiles(media fs.FS) (payload, error) {
	var lock struct {
		Format  int
		Package string
		Files   []struct{ Source, Path, Mode, SHA256 string }
	}
	data, err := fs.ReadFile(media, "assets/gilead/workstation.lock")
	if err != nil || json.Unmarshal(data, &lock) != nil || lock.Format != 1 ||
		lock.Package != workstation || len(lock.Files) != len(components) {
		return nil, errors.New("invalid Trinity workstation input record")
	}
	files := make(payload, 0, len(components))
	for index, component := range components {
		pin := lock.Files[index]
		if pin.Source != component.source || pin.Path != component.target || pin.Mode != component.mode {
			return nil, errors.New("unexpected Trinity workstation input")
		}
		data, err := fs.ReadFile(media, "assets/gilead/"+component.source)
		if err != nil || len(data) == 0 || fmt.Sprintf("%x", sha256.Sum256(data)) != pin.SHA256 {
			return nil, errors.New("Trinity workstation input differs from its pin")
		}
		var mode fs.FileMode = 0644
		if component.mode == "0755" {
			mode = 0755
		}
		files = append(files, installedFile{"/" + component.target, mode, data})
	}
	return files, nil
}
