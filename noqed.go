// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Match the Trinity reference for Noqed 0.5.0. The independent upstream
// executable and all enrollment state stay outside the workstation package.
const (
	installedNoqed = "/usr/local/lib/noqed/noqed"
	mediaNoqed     = "/opt/trial/noqed"
	noqedSize      = 319705
	noqedDigest    = "1ef3f44c95287537959861605bb93fd1591f8f01a7f617c48da418efb776ae6e"
)

type reference struct {
	size   int64
	sha256 string
	uid    uint32
}

var (
	errNoqedMissing  = errors.New("Noqed 0.5.0 is unavailable")
	errNoqedUnsafe   = errors.New("Noqed path, ownership or permissions are unsafe")
	errNoqedMismatch = errors.New("Noqed differs from the pinned 0.5.0 bundle. Check the source")
	errNoqedScan     = errors.New("cannot confirm all five Noqed runtime settings")
	errNoqedDrift    = errors.New("Noqed or the runtime settings changed. Review the plan again")
	errNoqedRepair   = errors.New("Noqed could not confirm the runtime profile. Check the guest before retrying")
)

// Only the fixed, root-owned installed location or read-only guest kit is
// eligible. An incomplete installation never falls back to the kit.
func (r reference) locate(root string) (string, error) {
	for _, marker := range []string{"/usr/local/lib/noqed", "/etc/systemd/system/noqed.service", "/var/lib/noqed"} {
		if !absent(filepath.Join(root, marker)) {
			return installedNoqed, r.check(root, installedNoqed)
		}
	}
	if absent(filepath.Join(root, mediaNoqed)) {
		return "", errNoqedMissing
	}
	return mediaNoqed, r.check(root, mediaNoqed)
}

func (r reference) check(root, name string) error {
	if name != installedNoqed && name != mediaNoqed {
		return errNoqedUnsafe
	}
	parent := root
	for _, part := range strings.Split(strings.TrimPrefix(filepath.Dir(name), "/"), "/") {
		parent = filepath.Join(parent, part)
		st, err := os.Lstat(parent)
		if err != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 || st.Sys().(*syscall.Stat_t).Uid != r.uid {
			return errNoqedUnsafe
		}
	}
	path := filepath.Join(root, name)
	st, err := os.Lstat(path)
	if err != nil || (st.Mode() != 0755 && st.Mode() != 0555) {
		return errNoqedUnsafe
	}
	meta := st.Sys().(*syscall.Stat_t)
	if meta.Uid != r.uid || (r.uid == 0 && meta.Gid != 0) || meta.Nlink != 1 {
		return errNoqedUnsafe
	}
	if st.Size() != r.size {
		return errNoqedMismatch
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return errNoqedUnsafe
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) || st.Mode() != opened.Mode() {
		return errNoqedUnsafe
	}
	var fs syscall.Statfs_t
	if syscall.Fstatfs(int(f.Fd()), &fs) != nil || !canRunNoqed(name, fs.Flags) {
		return errNoqedUnsafe
	}
	sum := sha256.New()
	n, err := io.Copy(sum, io.LimitReader(f, r.size+1))
	if err != nil || n != r.size || fmt.Sprintf("%x", sum.Sum(nil)) != r.sha256 {
		return errNoqedMismatch
	}
	return nil
}

func canRunNoqed(path string, flags int64) bool {
	const readOnly, noExec = 1, 8
	return flags&noExec == 0 && (path == installedNoqed || (path == mediaNoqed && flags&readOnly != 0))
}

func noqedSource() (string, error) {
	return (reference{noqedSize, noqedDigest, 0}).locate("/")
}

// These are the five runtime minimums and accepted ranges from the pinned
// upstream guard. Noqed alone performs changes. Pilgrim checks its results
// independently against the live controls and never writes a sysctl.
var runtimeControls = [...]struct {
	path             string
	minimum, maximum int
}{
	{"kernel/randomize_va_space", 2, 2},
	{"fs/protected_hardlinks", 1, 1},
	{"fs/protected_symlinks", 1, 1},
	{"fs/protected_regular", 1, 2},
	{"fs/protected_fifos", 1, 2},
}

type runtimeValues [len(runtimeControls)]int

func readRuntime(base string) (runtimeValues, error) {
	var v runtimeValues
	for i, rule := range runtimeControls {
		f, err := os.OpenFile(filepath.Join(base, rule.path), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return runtimeValues{}, errNoqedScan
		}
		raw, err := io.ReadAll(io.LimitReader(f, 3))
		f.Close()
		if err != nil || (len(raw) != 1 && (len(raw) != 2 || raw[1] != '\n')) || raw[0] < '0' || int(raw[0]-'0') > rule.maximum {
			return runtimeValues{}, errNoqedScan
		}
		v[i] = int(raw[0] - '0')
	}
	return v, nil
}

func (v runtimeValues) pending() int {
	n := 0
	for i, r := range runtimeControls {
		if v[i] < r.minimum {
			n++
		}
	}
	return n
}

func (v runtimeValues) meets(before runtimeValues) bool {
	for i, r := range runtimeControls {
		if v[i] < max(before[i], r.minimum) || v[i] > r.maximum {
			return false
		}
	}
	return true
}

// A successful Noqed exit alone says nothing about the findings. Require a
// complete user-scope report consistent with the independent kernel readings.
// Evidence and advice may contain private text. Neither is logged or shown.
func checkNoqedJSON(raw string, values runtimeValues) error {
	var report struct {
		Schema   int
		Scope    string
		Counts   map[string]int
		Findings []struct{ Code, Group, Level, Evidence string }
	}
	if len(raw) > 65536 || json.Unmarshal([]byte(raw), &report) != nil || report.Schema != 1 ||
		report.Scope != "user" || len(report.Findings) != len(runtimeControls) {
		return errNoqedScan
	}
	type result struct{ level, evidence string }
	expected := map[string]result{}
	for i, r := range runtimeControls {
		if values[i] < 0 || values[i] > r.maximum {
			return errNoqedScan
		}
		_, leaf, _ := strings.Cut(r.path, "/")
		level := "ok"
		if values[i] < r.minimum {
			level = "review"
			if r.path == "kernel/randomize_va_space" && values[i] == 0 {
				level = "high"
			}
		}
		// Match the pinned guard's numeric evidence as well as its level.
		// Levels alone cannot distinguish 1 from 2 on regular files and FIFOs.
		evidence := fmt.Sprintf("%s = %d  /  minimum %d", strings.ReplaceAll(r.path, "/", "."), values[i], r.minimum)
		expected["kernel."+leaf] = result{level, evidence}
	}
	totals := map[string]int{}
	for _, f := range report.Findings {
		want, ok := expected[f.Code]
		if !ok || f.Group != "Kernel" || f.Level != want.level || f.Evidence != want.evidence {
			return errNoqedScan
		}
		delete(expected, f.Code)
		totals[f.Level]++
	}
	if !maps.Equal(totals, report.Counts) {
		return errNoqedScan
	}
	return nil
}

type protection struct {
	source string
	values runtimeValues
}

// The pinned standalone bundle starts its own interpreter. Allow a cold
// start on a throttled guest, retaining the usual output limit.
func reportedRuntime(src string) (runtimeValues, error) {
	if (src != installedNoqed && src != mediaNoqed) || os.Getuid() == 0 || os.Getuid() != os.Geteuid() {
		return runtimeValues{}, errNoqedScan
	}
	raw, err := probeWithin(time.Minute, systemEnv(), src, "harden", "--json")
	if err != nil {
		return runtimeValues{}, errNoqedScan
	}
	values, err := readRuntime("/proc/sys")
	if err != nil || checkNoqedJSON(raw, values) != nil {
		return runtimeValues{}, errNoqedScan
	}
	return values, nil
}

// On physical hardware plan checks the reference and reads the kernel only.
// In a guest, also ask the verified upstream bundle for a read-only report.
func assessNoqed(guest bool) (protection, error) {
	src, err := noqedSource()
	if err != nil {
		return protection{}, err
	}
	if guest {
		if os.Getuid() == 0 || os.Getuid() != os.Geteuid() || !trialGuest() {
			return protection{}, errors.New("check Noqed as the ordinary user inside the trial guest")
		}
		values, err := reportedRuntime(src)
		return protection{src, values}, err
	}
	values, err := readRuntime("/proc/sys")
	return protection{src, values}, err
}

func guestProfile() (protection, error) { return assessNoqed(true) }

func (p protection) report() report {
	source := "installed"
	if p.source == mediaNoqed {
		source = "read-only kit"
	}
	r := report{{okLevel, "Noqed", "0.5.0 verified  /  " + source}}
	if p.values.pending() == 0 {
		return append(r, finding{okLevel, "Runtime", "All five Noqed settings meet the runtime profile."})
	}
	for i, c := range runtimeControls {
		if p.values[i] < c.minimum {
			r = append(r, finding{warn, "Runtime", fmt.Sprintf("%s  %d -> %d for this boot", strings.ReplaceAll(c.path, "/", "."), p.values[i], c.minimum)})
		}
	}
	return r
}

func readiness(guest bool) (report, protection) {
	r := inspect()
	if r.blocked() {
		return r, protection{}
	}
	profile, err := assessNoqed(guest)
	if err != nil {
		return append(r, finding{hold, "Noqed", err.Error()}), protection{}
	}
	return append(r, profile.report()...), profile
}

type profileReader func() (protection, error)

// Do not race the existing Noqed coordinator or interfere with its records.
// A running service can restore the settings itself. Recheck after it does.
func coordinatorStatus() (string, bool) {
	return query("/usr/bin/systemctl", "show", "--property=ActiveState", "--value", "noqed.service")
}

func checkRepairTarget() (protection, error) {
	if !trialGuest() || !mateSession() {
		return protection{}, errors.New("the guest or desktop session changed")
	}
	return assessNoqed(false)
}

func (p protection) applyNoqed(coordinator func() (string, bool), target profileReader, admin adminCommand) error {
	if p.values.pending() == 0 || (p.source != installedNoqed && p.source != mediaNoqed) {
		return errNoqedDrift
	}
	status, ok := coordinator()
	if !ok || status != "inactive" {
		return errors.New("check the Noqed coordinator before changing runtime settings")
	}
	verified, err := target()
	if err != nil || verified != p {
		return errNoqedDrift
	}
	if admin(p.source, "harden", "--apply") != nil {
		return errNoqedRepair
	}
	return nil
}

// The approval covers only the displayed changes. Stop before applying a
// different set, re-reading the profile after a repair even on a zero exit.
func (p protection) prepare(scan profileReader, apply func(string) error) error {
	now, err := scan()
	if err != nil {
		return err
	}
	if now != p || (p.source != installedNoqed && p.source != mediaNoqed) {
		return errNoqedDrift
	}
	if now.values.pending() == 0 {
		return nil
	}
	if err := apply(p.source); err != nil {
		return err
	}
	return p.verify(scan)
}

func (p protection) verify(scan profileReader) error {
	current, err := scan()
	if err != nil {
		return err
	}
	if current.source != p.source || !current.values.meets(p.values) {
		return errNoqedRepair
	}
	return nil
}
