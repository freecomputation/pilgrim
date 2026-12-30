// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	okLevel = "OK"
	warn    = "WARN"
	hold    = "HOLD"
	note    = "NOTE"
)

type finding struct{ level, area, text string }
type report []finding

func (r report) blocked() bool {
	for _, v := range r {
		if v.level == hold {
			return true
		}
	}
	return false
}

func readSmall(name string) string {
	f, err := os.Open(name)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 32769))
	if err != nil || len(b) > 32768 {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func number(path string) (int, bool) {
	value, err := strconv.Atoi(readSmall(path))
	return value, err == nil
}

// Subprocess diagnostics may contain private machine information. A read-only
// probe only returns a bounded answer to its caller, never raw stderr.
type limited struct {
	buf bytes.Buffer
	max int
}

func (w *limited) Write(p []byte) (int, error) {
	if len(p) > w.max-w.buf.Len() {
		return 0, fmt.Errorf("query output too long")
	}
	return w.buf.Write(p)
}
func systemEnv() []string {
	return []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
}

func query(path string, args ...string) (string, bool) {
	text, err := probe(systemEnv(), path, args...)
	return text, err == nil
}

func probe(env []string, path string, args ...string) (string, error) {
	out, err := probeOutput(env, path, args...)
	if err != nil {
		return "", err
	}
	return out, nil
}

// systemd-detect-virt reports "none" with status 1. Retain that answer
// only for callers checking the exact exit status and the output together.
func probeOutput(env []string, path string, args ...string) (string, error) {
	return probeWithin(15*time.Second, env, path, args...)
}

func probeWithin(timeout time.Duration, env []string, path string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = env
	cmd.WaitDelay = time.Second
	out := &limited{max: 65536}
	cmd.Stdout = out
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return strings.TrimSpace(out.buf.String()), err
}

func releaseMatches(text string) bool {
	expected := map[string]string{"ID": "trisquel", "VERSION_ID": "12.0", "VERSION_CODENAME": "ecne"}
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		k, v, has := strings.Cut(line, "=")
		if want, relevant := expected[k]; relevant {
			if seen[k] || !has || (v != want && v != "\""+want+"\"" && v != "'"+want+"'") {
				return false
			}
			seen[k] = true
		}
	}
	return len(seen) == len(expected)
}

func installedBoot(command string) bool {
	if command == "" {
		return false
	}
	for _, part := range strings.Fields(command) {
		if part == "boot=casper" || part == "boot=live" || part == "only-ubiquity" {
			return false
		}
	}
	return true
}

func platform(release, arch, machine, command string) finding {
	if !releaseMatches(release) || arch != "amd64" || machine != "amd64" {
		return finding{hold, "Platform", "Requires Trisquel 12 Ecne on amd64."}
	}
	if !installedBoot(command) {
		return finding{hold, "Boot", "Start an installed system, outside the live installer."}
	}
	return finding{okLevel, "Platform", "Trisquel GNU/Linux 12.0 Ecne  /  amd64"}
}

func power(root string) finding {
	devices, _ := filepath.Glob(filepath.Join(root, "*"))
	level := 101
	for _, dev := range devices {
		if readSmall(dev+"/scope") == "Device" {
			continue
		}
		switch readSmall(dev + "/type") {
		case "Battery":
			if readSmall(dev+"/present") == "0" {
				continue
			}
			percent, found := number(dev + "/capacity")
			if !found || percent < 0 || percent > 100 {
				level = -1
			} else if percent < level {
				level = percent
			}
		case "Mains", "USB", "USB_C", "USB_PD", "Wireless":
			if readSmall(dev+"/online") == "1" {
				return finding{okLevel, "Power", "External power connected."}
			}
		}
	}
	if level == 101 {
		return finding{warn, "Power", "No supply reading. Confirm stable power."}
	}
	if level < 0 {
		return finding{hold, "Power", "Battery level unknown. Connect external power."}
	}
	flag := warn
	if level <= 20 {
		flag = hold
	}
	return finding{flag, "Power", fmt.Sprintf("Battery at %d%%. Connect external power.", level)}
}

func cooling(root string) finding {
	nearest, temp := 1000000, 0
	zones, _ := filepath.Glob(filepath.Join(root, "thermal_zone[0-9]*"))
	for _, zone := range zones {
		current, valid := number(zone + "/temp")
		if !valid || current < -40000 || current > 200000 {
			continue
		}
		paths, _ := filepath.Glob(zone + "/trip_point_*_type")
		for _, path := range paths {
			switch readSmall(path) {
			case "hot", "passive", "critical":
			default:
				continue
			}
			limit, valid := number(strings.TrimSuffix(path, "type") + "temp")
			if valid && limit > 0 && limit <= 200000 && limit-current < nearest {
				nearest = limit - current
				temp = current
			}
		}
	}
	switch {
	case nearest == 1000000:
		return finding{warn, "Cooling", "No thermal limits visible. Check the host."}
	case nearest <= 0:
		return finding{hold, "Cooling", "Thermal limit reached. Let the machine cool."}
	case nearest <= 5000:
		return finding{warn, "Cooling", "Near a thermal limit. Allow time to cool."}
	default:
		return finding{okLevel, "Cooling", fmt.Sprintf("%d C at the sensor closest to its limit.", temp/1000)}
	}
}

func memory(data string) finding {
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "MemAvailable:" && f[2] == "kB" {
			kb, err := strconv.ParseUint(f[1], 10, 64)
			if err != nil {
				break
			}
			level := okLevel
			if kb < 128*1024 {
				level = hold
			} else if kb < 512*1024 {
				level = warn
			}
			return finding{level, "Memory", fmt.Sprintf("%d MiB available.", kb/1024)}
		}
	}
	return finding{warn, "Memory", "Available memory unknown."}
}

func space(path string, required uint64) finding {
	var fs syscall.Statfs_t
	if syscall.Statfs(path, &fs) != nil || fs.Bsize < 1 || fs.Flags&1 != 0 {
		return finding{hold, "Storage", path + " unavailable or read-only."}
	}
	mib := fs.Bavail * uint64(fs.Bsize) / (1 << 20)
	if mib < required || (fs.Files != 0 && fs.Ffree < 128) {
		return finding{hold, "Storage", fmt.Sprintf("%s needs %d MiB and 128 file entries.", path, required)}
	}
	return finding{okLevel, "Storage", fmt.Sprintf("%s has %d MiB available.", path, mib)}
}

func luks(device string, depth int) bool {
	if depth > 12 {
		return false
	}
	tag := readSmall(device + "/dm/uuid")
	if strings.HasPrefix(tag, "CRYPT-LUKS1-") || strings.HasPrefix(tag, "CRYPT-LUKS2-") {
		return true
	}
	entries, err := os.ReadDir(device + "/slaves")
	if err != nil || len(entries) == 0 {
		return false
	}
	for _, child := range entries {
		if !luks(device+"/slaves/"+child.Name(), depth+1) {
			return false
		}
	}
	return true
}

func encrypted(path string) bool {
	var st syscall.Stat_t
	if syscall.Stat(path, &st) != nil {
		return false
	}
	major := ((st.Dev >> 8) & 0xfff) | ((st.Dev >> 32) & 0xfffff000)
	minor := (st.Dev & 0xff) | ((st.Dev >> 12) & 0xffffff00)
	return luks(fmt.Sprintf("/sys/dev/block/%d:%d", major, minor), 0)
}

func database() finding {
	locksKnown := true
	for _, path := range []string{"/var/lib/dpkg/lock", "/var/lib/dpkg/lock-frontend"} {
		f, err := os.Open(path)
		if err != nil {
			locksKnown = false
			continue
		}
		l := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: 0, Start: 0, Len: 0}
		err = syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &l)
		f.Close()
		if err != nil {
			locksKnown = false
		} else if l.Type != syscall.F_UNLCK {
			return finding{hold, "Packages", "A package manager is busy. Wait for it to finish."}
		}
	}
	audit, valid := query("/usr/bin/dpkg", "--audit")
	if !valid || audit != "" {
		return finding{hold, "Packages", "Inspect dpkg --audit before continuing."}
	}
	if !locksKnown {
		return finding{warn, "Packages", "Audit passed. Lock visibility limited. dpkg will recheck."}
	}
	return finding{okLevel, "Packages", "dpkg audit passed. No busy lock observed."}
}

var required = []string{"mate-session-manager", "mate-panel", "mate-terminal", "marco", "greybird-gtk-theme",
	"trisquel-icon-theme", "libglib2.0-bin", "dconf-gsettings-backend", "sudo", "python3",
	"python3-gi", "gir1.2-gtk-3.0", "gir1.2-vte-2.91", "bash"}
var optional = []string{"build-essential", "git", "gdb", "pkg-config", "guix", "qemu-system-x86"}

func packages(r io.Reader) (map[string]bool, error) {
	wanted := map[string]bool{}
	for _, group := range [][]string{required, optional} {
		for _, name := range group {
			wanted[name] = true
		}
	}
	found := map[string]bool{}
	name, status, arch := "", "", ""
	record := func() {
		if wanted[name] && (arch == "amd64" || arch == "all") &&
			(status == "install ok installed" || status == "hold ok installed") {
			found[name] = true
		}
		name, status, arch = "", "", ""
	}
	scan := bufio.NewScanner(r)
	for scan.Scan() {
		line := scan.Text()
		if line == "" {
			record()
			continue
		}
		key, value, _ := strings.Cut(line, ": ")
		switch key {
		case "Package":
			name = value
		case "Architecture":
			arch = value
		case "Status":
			status = value
		}
	}
	record()
	return found, scan.Err()
}

func missing(found map[string]bool, list []string) []string {
	var result []string
	for _, name := range list {
		if !found[name] {
			result = append(result, name)
		}
	}
	return result
}

func inspect() report {
	arch, _ := query("/usr/bin/dpkg", "--print-architecture")
	release := readSmall(identity)
	if _, e := os.Lstat(identity); os.IsNotExist(e) {
		release = readSmall(baseIdentity)
	}
	r := report{platform(release, arch, runtime.GOARCH, readSmall("/proc/cmdline"))}
	if trialGuest() {
		r = append(r, finding{okLevel, "Target", "QEMU virtual machine. Confirm it is disposable."})
	} else if readSmall("/sys/class/dmi/id/product_version") == x200Model {
		r = append(r, finding{note, "Target", "ThinkPad X200. Physical conversion requires an approved release."})
	} else {
		r = append(r, finding{warn, "Target", "Unqualified hardware. Keep boot and drivers unchanged."})
	}
	r = append(r, power("/sys/class/power_supply"), cooling("/sys/class/thermal"), memory(readSmall("/proc/meminfo")),
		space("/usr", 128), space("/var", 128), space("/tmp", 128), database())
	f, err := os.Open("/var/lib/dpkg/status")
	if err == nil {
		found, e := packages(f)
		f.Close()
		if e == nil {
			if absent := missing(found, required); len(absent) > 0 {
				r = append(r, finding{hold, "Desktop", "Missing " + strings.Join(absent, ", ")})
			} else {
				r = append(r, finding{okLevel, "Desktop", "MATE and theme dependencies installed."})
			}
			if extra := missing(found, optional); len(extra) > 0 {
				r = append(r, finding{note, "Optional", "Deferred  " + strings.Join(extra, ", ")})
			}
		} else {
			err = e
		}
	}
	if err != nil {
		r = append(r, finding{hold, "Packages", "Cannot verify installed dependencies."})
	}
	home, _ := os.UserHomeDir()
	if encrypted("/") && encrypted(home) {
		r = append(r, finding{note, "Encryption", "LUKS visible under root and home. Swap unverified."})
	} else {
		r = append(r, finding{warn, "Encryption", "LUKS coverage unconfirmed. No storage changes."})
	}
	if syscall.Access("/dev/kvm", 6) == nil {
		r = append(r, finding{note, "KVM", "Available to this account."})
	}
	if _, e := os.Stat("/run/reboot-required"); e == nil {
		r = append(r, finding{warn, "Restart", "A system update already requests a restart."})
	}
	return r
}
