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

// Explicit inputs from the Trinity integration revision in SYSTEM-CONSOLE.md.
// A local manifest detects drift. The existing release signature and
// workstation verification continue to cover the complete built payload.
//
//go:embed assets/system-console/workstation.lock
//go:embed assets/system-console/system-console
//go:embed assets/system-console/system-coordinator
//go:embed assets/system-console/desktop/system-console.desktop
//go:embed assets/system-console/desktop/system-coordinator.desktop
//go:embed assets/system-console/console_core/catalog.json
//go:embed assets/system-console/console_core/decision_engine.py
//go:embed assets/system-console/console_core/event_matrix.py
//go:embed assets/system-console/console_core/observations.py
//go:embed assets/system-console/console_core/coordinator.py
//go:embed assets/system-console/console_core/records.py
//go:embed assets/system-console/console_core/self_repair.py
//go:embed assets/system-console/console_core/tuning.py
//go:embed assets/system-console/console_core/rehearsal.py
//go:embed assets/system-console/console_core/wires.py
//go:embed assets/system-console/console_core/playback.py
//go:embed assets/system-console/console_core/layout.py
//go:embed assets/system-console/console_core/console.py
//go:embed assets/system-console/console_core/security_patcher.py
//go:embed assets/system-console/console_core/release_monitor.py
//go:embed assets/system-console/desktop-terminal
//go:embed assets/system-console/desktop/desktop-terminal.desktop
//go:embed assets/system-console/terminal_core/desktop_surface.py
//go:embed assets/system-console/terminal_core/shell_workspace.py
//go:embed assets/system-console/terminal_core/surface.css
//go:embed assets/system-console/desktop-hub
//go:embed assets/system-console/desktop/desktop-hub.desktop
//go:embed assets/system-console/desktop/workspace_planner.py
//go:embed assets/system-console/desktop/hub.css
//go:embed assets/system-console/console_core/fault_tester.py
//go:embed assets/system-console/desktop/desktop-session.desktop
//go:embed assets/system-console/desktop/desktop_profile.py
//go:embed assets/system-console/terminal_core/desktop.bash
//go:embed assets/system-console/terminal_core/landscape.py
var consoleAssets embed.FS

type componentPath struct {
	source, target, mode string
}

var components = [...]componentPath{
	{"system-console", "usr/bin/system-console", "0755"},
	{"system-coordinator", "usr/bin/system-coordinator", "0755"},
	{"desktop/system-console.desktop", "usr/share/applications/system-console.desktop", "0644"},
	{"desktop/system-coordinator.desktop", "etc/xdg/autostart/system-coordinator.desktop", "0644"},
	{"console_core/catalog.json", "usr/lib/trinity/system-console/catalog.json", "0644"},
	{"console_core/decision_engine.py", "usr/lib/trinity/system-console/decision_engine.py", "0644"},
	{"console_core/event_matrix.py", "usr/lib/trinity/system-console/event_matrix.py", "0644"},
	{"console_core/observations.py", "usr/lib/trinity/system-console/observations.py", "0644"},
	{"console_core/coordinator.py", "usr/lib/trinity/system-console/coordinator.py", "0644"},
	{"console_core/records.py", "usr/lib/trinity/system-console/records.py", "0644"},
	{"console_core/self_repair.py", "usr/lib/trinity/system-console/self_repair.py", "0644"},
	{"console_core/tuning.py", "usr/lib/trinity/system-console/tuning.py", "0644"},
	{"console_core/rehearsal.py", "usr/lib/trinity/system-console/rehearsal.py", "0644"},
	{"console_core/wires.py", "usr/lib/trinity/system-console/wires.py", "0644"},
	{"console_core/playback.py", "usr/lib/trinity/system-console/playback.py", "0644"},
	{"console_core/layout.py", "usr/lib/trinity/system-console/layout.py", "0644"},
	{"console_core/console.py", "usr/lib/trinity/system-console/console.py", "0644"},
	{"console_core/security_patcher.py", "usr/lib/trinity/system-console/security_patcher.py", "0644"},
	{"console_core/release_monitor.py", "usr/lib/trinity/system-console/release_monitor.py", "0644"},
	{"desktop-terminal", "usr/bin/desktop-terminal", "0755"},
	{"desktop/desktop-terminal.desktop", "usr/share/applications/desktop-terminal.desktop", "0644"},
	{"terminal_core/desktop_surface.py", "usr/lib/trinity/desktop-terminal/desktop_surface.py", "0644"},
	{"terminal_core/shell_workspace.py", "usr/lib/trinity/desktop-terminal/shell_workspace.py", "0644"},
	{"terminal_core/surface.css", "usr/lib/trinity/desktop-terminal/surface.css", "0644"},
	{"desktop-hub", "usr/bin/desktop-hub", "0755"},
	{"desktop/desktop-hub.desktop", "usr/share/applications/desktop-hub.desktop", "0644"},
	{"desktop/workspace_planner.py", "usr/lib/trinity/desktop-hub/workspace_planner.py", "0644"},
	{"desktop/hub.css", "usr/lib/trinity/desktop-hub/hub.css", "0644"},
	{"console_core/fault_tester.py", "usr/lib/trinity/system-console/fault_tester.py", "0644"},
	{"desktop/desktop-session.desktop", "etc/xdg/autostart/desktop-session.desktop", "0644"},
	{"desktop/desktop_profile.py", "usr/lib/trinity/desktop-hub/desktop_profile.py", "0644"},
	{"terminal_core/desktop.bash", "usr/lib/trinity/desktop-terminal/desktop.bash", "0644"},
	{"terminal_core/landscape.py", "usr/lib/trinity/desktop-terminal/landscape.py", "0644"},
}

func componentFiles(media fs.FS) (payload, error) {
	var lock struct {
		Format  int
		Package string
		Files   []struct{ Source, Path, Mode, SHA256 string }
	}
	data, err := fs.ReadFile(media, "assets/system-console/workstation.lock")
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
		data, err := fs.ReadFile(media, "assets/system-console/"+component.source)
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
