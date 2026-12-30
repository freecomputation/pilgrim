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

// Match the Trinity reference for security-guardian 0.5.0. The independent upstream
// executable and all enrollment state stay outside the workstation package.
const (
	installedGuardian = "/usr/local/lib/security-guardian/security-guardian"
	mediaGuardian     = "/opt/trial/security-guardian"
	guardianSize      = 322629
	guardianDigest    = "99cf3827da424e333154429d428c395e5dc62f7cd36f82975fe9536b6848da81"
)

type reference struct {
	size   int64
	sha256 string
	uid    uint32
}

var (
	errGuardianMissing  = errors.New("security-guardian 0.5.0 is unavailable")
	errGuardianUnsafe   = errors.New("security-guardian path, ownership or permissions are unsafe")
	errGuardianMismatch = errors.New("security-guardian differs from the pinned 0.5.0 bundle. Check the source")
	errGuardianScan     = errors.New("cannot confirm all five security-guardian runtime settings")
	errGuardianDrift    = errors.New("security-guardian or the runtime settings changed. Review the plan again")
	errGuardianRepair   = errors.New("security-guardian could not confirm the runtime profile. Check the guest before retrying")
)

// Treat an earlier enrollment as a conflict. Never substitute trial media.
var previousGuardianLayout = [...]string{"/usr/local/lib/noqed", "/etc/systemd/system/noqed.service", "/var/lib/noqed", "/run/noqed-enforce", "/etc/sysctl.d/90-noqed.conf"}
var errGuardianPrevious = errors.New("earlier security installation detected. Preserve the original build and references")

// Only the fixed, root-owned installed location or read-only guest kit is
// eligible. An incomplete installation never falls back to the kit.
func (r reference) locate(root string) (string, error) {
	for _, marker := range previousGuardianLayout {
		if !absent(filepath.Join(root, marker)) {
			return "", errGuardianPrevious
		}
	}
	for _, marker := range []string{"/usr/local/lib/security-guardian", "/etc/systemd/system/security-guardian.service", "/var/lib/security-guardian"} {
		if !absent(filepath.Join(root, marker)) {
			return installedGuardian, r.check(root, installedGuardian)
		}
	}
	if absent(filepath.Join(root, mediaGuardian)) {
		return "", errGuardianMissing
	}
	return mediaGuardian, r.check(root, mediaGuardian)
}

func (r reference) check(root, name string) error {
	if name != installedGuardian && name != mediaGuardian {
		return errGuardianUnsafe
	}
	parent := root
	for _, part := range strings.Split(strings.TrimPrefix(filepath.Dir(name), "/"), "/") {
		parent = filepath.Join(parent, part)
		st, err := os.Lstat(parent)
		if err != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 || st.Sys().(*syscall.Stat_t).Uid != r.uid {
			return errGuardianUnsafe
		}
	}
	path := filepath.Join(root, name)
	st, err := os.Lstat(path)
	if err != nil || (st.Mode() != 0755 && st.Mode() != 0555) {
		return errGuardianUnsafe
	}
	meta := st.Sys().(*syscall.Stat_t)
	if meta.Uid != r.uid || (r.uid == 0 && meta.Gid != 0) || meta.Nlink != 1 {
		return errGuardianUnsafe
	}
	if st.Size() != r.size {
		return errGuardianMismatch
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return errGuardianUnsafe
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) || st.Mode() != opened.Mode() {
		return errGuardianUnsafe
	}
	var fs syscall.Statfs_t
	if syscall.Fstatfs(int(f.Fd()), &fs) != nil || !canRunGuardian(name, fs.Flags) {
		return errGuardianUnsafe
	}
	sum := sha256.New()
	n, err := io.Copy(sum, io.LimitReader(f, r.size+1))
	if err != nil || n != r.size || fmt.Sprintf("%x", sum.Sum(nil)) != r.sha256 {
		return errGuardianMismatch
	}
	return nil
}

func canRunGuardian(path string, flags int64) bool {
	const readOnly, noExec = 1, 8
	return flags&noExec == 0 && (path == installedGuardian || (path == mediaGuardian && flags&readOnly != 0))
}

func guardianSource() (string, error) {
	return (reference{guardianSize, guardianDigest, 0}).locate("/")
}

// These are the five runtime minimums and accepted ranges from the pinned
// upstream guard. security-guardian alone performs changes. workstation-installer checks its results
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
			return runtimeValues{}, errGuardianScan
		}
		raw, err := io.ReadAll(io.LimitReader(f, 3))
		f.Close()
		if err != nil || (len(raw) != 1 && (len(raw) != 2 || raw[1] != '\n')) || raw[0] < '0' || int(raw[0]-'0') > rule.maximum {
			return runtimeValues{}, errGuardianScan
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

// A successful security-guardian exit alone says nothing about the findings. Require a
// complete user-scope report consistent with the independent kernel readings.
// Evidence and advice may contain private text. Neither is logged or shown.
func checkGuardianJSON(raw string, values runtimeValues) error {
	var report struct {
		Schema   int
		Scope    string
		Counts   map[string]int
		Findings []struct{ Code, Group, Level, Evidence string }
	}
	if len(raw) > 65536 || json.Unmarshal([]byte(raw), &report) != nil || report.Schema != 1 ||
		report.Scope != "user" || len(report.Findings) != len(runtimeControls) {
		return errGuardianScan
	}
	type result struct{ level, evidence string }
	expected := map[string]result{}
	for i, r := range runtimeControls {
		if values[i] < 0 || values[i] > r.maximum {
			return errGuardianScan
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
			return errGuardianScan
		}
		delete(expected, f.Code)
		totals[f.Level]++
	}
	if !maps.Equal(totals, report.Counts) {
		return errGuardianScan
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
	if (src != installedGuardian && src != mediaGuardian) || os.Getuid() == 0 || os.Getuid() != os.Geteuid() {
		return runtimeValues{}, errGuardianScan
	}
	raw, err := probeWithin(time.Minute, systemEnv(), src, "harden", "--json")
	if err != nil {
		return runtimeValues{}, errGuardianScan
	}
	values, err := readRuntime("/proc/sys")
	if err != nil || checkGuardianJSON(raw, values) != nil {
		return runtimeValues{}, errGuardianScan
	}
	return values, nil
}

// On physical hardware plan checks the reference and reads the kernel only.
// In a guest, also ask the verified upstream bundle for a read-only report.
func assessGuardian(guest bool) (protection, error) {
	src, err := guardianSource()
	if err != nil {
		return protection{}, err
	}
	if guest {
		if os.Getuid() == 0 || os.Getuid() != os.Geteuid() || !trialGuest() {
			return protection{}, errors.New("check security-guardian as the ordinary user inside the trial guest")
		}
		values, err := reportedRuntime(src)
		return protection{src, values}, err
	}
	values, err := readRuntime("/proc/sys")
	return protection{src, values}, err
}

func guestProfile() (protection, error) { return assessGuardian(true) }

func (p protection) report() report {
	source := "installed"
	if p.source == mediaGuardian {
		source = "read-only kit"
	}
	r := report{{okLevel, "security-guardian", "0.5.0 verified  /  " + source}}
	if p.values.pending() == 0 {
		return append(r, finding{okLevel, "Runtime", "All five security-guardian settings meet the runtime profile."})
	}
	for i, c := range runtimeControls {
		if p.values[i] < c.minimum {
			r = append(r, finding{warn, "Runtime", fmt.Sprintf("%s  %d -> %d for this boot", strings.ReplaceAll(c.path, "/", "."), p.values[i], c.minimum)})
		}
	}
	return r
}

func earlierGuardianEvidence(root string) string {
	// Describe fixed marker types only. Never open enrollment or service data.
	categories := [len(previousGuardianLayout)]string{"program directory", "service entry", "state directory", "runtime marker", "system control file"}
	var present, unknown []string
	for i, marker := range previousGuardianLayout {
		_, err := os.Lstat(filepath.Join(root, marker))
		switch {
		case err == nil:
			present = append(present, categories[i])
		case !errors.Is(err, os.ErrNotExist):
			unknown = append(unknown, categories[i])
		}
	}
	var parts []string
	if len(present) > 0 {
		parts = append(parts, "Earlier installation markers found ("+strings.Join(present, ", ")+").")
	}
	if len(unknown) > 0 {
		parts = append(parts, "Cannot inspect earlier markers ("+strings.Join(unknown, ", ")+").")
	}
	if len(parts) == 0 {
		parts = append(parts, "Earlier installation markers changed during inspection.")
	}
	return strings.Join(parts, " ") + " Preserve the original build and references."
}

func readiness(guest bool) (report, protection) {
	r := inspect()
	if r.blocked() {
		return r, protection{}
	}
	profile, err := assessGuardian(guest)
	if err != nil {
		reason := err.Error()
		if !guest && err == errGuardianPrevious {
			reason = earlierGuardianEvidence("/")
		}
		return append(r, finding{hold, "security-guardian", reason}), protection{}
	}
	return append(r, profile.report()...), profile
}

type profileReader func() (protection, error)

// Do not race the existing security-guardian coordinator or interfere with its records.
// A running service can restore the settings itself. Recheck after it does.
func coordinatorStatus() (string, bool) {
	return query("/usr/bin/systemctl", "show", "--property=ActiveState", "--value", "security-guardian.service")
}

func checkRepairTarget() (protection, error) {
	if !trialGuest() || !mateSession() {
		return protection{}, errors.New("the guest or desktop session changed")
	}
	return assessGuardian(false)
}

func (p protection) applyGuardian(coordinator func() (string, bool), target profileReader, admin adminCommand) error {
	if p.values.pending() == 0 || (p.source != installedGuardian && p.source != mediaGuardian) {
		return errGuardianDrift
	}
	status, ok := coordinator()
	if !ok || status != "inactive" {
		return errors.New("check the security-guardian coordinator before changing runtime settings")
	}
	verified, err := target()
	if err != nil || verified != p {
		return errGuardianDrift
	}
	if admin(p.source, "harden", "--apply") != nil {
		return errGuardianRepair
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
	if now != p || (p.source != installedGuardian && p.source != mediaGuardian) {
		return errGuardianDrift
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
		return errGuardianRepair
	}
	return nil
}
