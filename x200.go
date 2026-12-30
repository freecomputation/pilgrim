// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

const x200Model = "ThinkPad X200"

var (
	errTarget    = errors.New("use the installed Trisquel 12 Ecne system on a physical ThinkPad X200")
	errChanged   = errors.New("the X200 plan changed. Stop and check the system before resuming")
	errX200Noqed = errors.New("check installed Noqed and all five runtime settings. Leave the existing coordinator in control")
)

func physicalTarget(model, kind string, code int, filesystem, command string) bool {
	if model != x200Model || kind != "none" || code != 1 || !installedBoot(command) {
		return false
	}
	switch filesystem {
	case "", "overlay", "aufs", "squashfs", "iso9660", "tmpfs", "ramfs", "rootfs":
		return false
	}
	for _, arg := range strings.Fields(command) {
		if strings.HasPrefix(arg, "boot=casper") || strings.HasPrefix(arg, "boot=live") || arg == "toram" || arg == "maybe-ubiquity" {
			return false
		}
	}
	return true
}

func onX200() bool {
	// A missing utility or an error must never count as evidence of hardware.
	kind, err := probeOutput(systemEnv(), "/usr/bin/systemd-detect-virt")
	var exit *exec.ExitError
	if !errors.As(err, &exit) || !exit.Exited() {
		return false
	}
	fs, ok := query("/usr/bin/findmnt", "--noheadings", "--output", "FSTYPE", "--target", "/")
	return ok && physicalTarget(readSmall("/sys/class/dmi/id/product_version"), kind, exit.ExitCode(), fs, readSmall("/proc/cmdline")) &&
		absent("/run/live/medium") && absent("/run/casper") && absent("/cdrom/.disk/info")
}

type x200Plan struct {
	state      installState
	appearance desktop
	profile    protection
	digest     [32]byte
}

func x200Runtime(p protection) error {
	if p.source != installedNoqed || !p.values.meets(runtimeValues{}) {
		return errX200Noqed
	}
	return nil
}

func x200Readiness(files payload) (report, x200Plan) {
	checks, profile := readiness(false)
	plan := x200Plan{profile: profile}
	if !onX200() {
		return append(checks, finding{hold, "Target", errTarget.Error()}), plan
	}
	if !checks.blocked() && x200Runtime(profile) != nil {
		checks = append(checks, finding{hold, "Runtime", errX200Noqed.Error()})
	}
	if !mateSession() {
		checks = append(checks, finding{hold, "Desktop", "Use the ordinary local MATE desktop account."})
	} else {
		d, err := readDesktop(setting, true)
		if err != nil {
			checks = append(checks, finding{hold, "Desktop", err.Error()})
		} else {
			plan.appearance = d
		}
	}
	state, err := files.state()
	if err != nil || (state != installed && !vendorSymlink(identity)) {
		checks = append(checks, finding{hold, "Identity", "Check the vendor link, package files and diversions before proceeding."})
	} else {
		plan.state = state
		checks = append(checks, finding{okLevel, "Identity", "Vendor identity, package state and destinations checked."})
	}
	digest, err := x200Release(files)
	if err != nil {
		checks = append(checks, finding{hold, "Release", err.Error()})
		if err == errApproval && (absent(kitSignature) || absent(kitDeb) || absent(publicKeys)) {
			checks = append(checks, finding{hold, "Signature", "A signed X200 release and independent public key are required."})
		}
		checks = append(checks, finding{hold, "Recovery", "Verify an offline restore, rescue boot and console for this release."})
	} else {
		plan.digest = digest
		checks = append(checks, finding{okLevel, "Release", "Signed X200 kit matches the approved files."},
			finding{note, "Recovery", "Confirm the recorded recovery checks still apply to this machine."})
	}
	return checks, plan
}

func (p x200Plan) recheck(now x200Plan, state installState) error {
	if state != now.state || p.appearance != now.appearance || now.digest != p.digest || p.digest == ([32]byte{}) {
		return errChanged
	}
	if x200Runtime(p.profile) != nil || x200Runtime(now.profile) != nil || !now.profile.values.meets(p.profile.values) {
		return errX200Noqed
	}
	return nil
}

type x200Actions struct {
	inspect  func() (x200Plan, error)
	sudo     func(...string) error
	settings settingsCommand
}

// This path never builds a package for sudo or runs a program supplied
// by the desktop user as root. Keep one decision and the system sudo prompt.
func (p x200Plan) convert(t *term, input io.Reader, ops x200Actions) (bool, error) {
	if p.state < fresh || p.state > installed || p.recheck(p, p.state) != nil {
		return false, errChanged
	}
	if p.state == installed && p.appearance.active() {
		fmt.Fprintln(t.out, "Trinity is already installed and verified. No changes made.")
		return false, nil
	}
	if t.facts.count > 0 {
		t.showPlan()
	}
	fmt.Fprintln(t.out, "\nPhysical ThinkPad X200  /  installed Ecne desktop")
	if p.state != installed {
		fmt.Fprintln(t.out, "Preserve the Trisquel identity link and install the signed Trinity workstation package with sudo.")
		fmt.Fprintln(t.out, "The package provides the Trinity identity, Pilgrim, Workbench, icons and themes.")
	}
	if !p.appearance.active() {
		fmt.Fprintln(t.out, "Set this account's GTK, icon and window themes. Keep the wallpaper.")
	}
	fmt.Fprintln(t.out, "Keep the kernel, boot, disks, accounts, APT, AppArmor and Noqed policy unchanged.")
	fmt.Fprintln(t.out, "No automatic restart. Removing the package alone cannot restore Trisquel.")
	fmt.Fprintln(t.out, "Confirm your tested offline backup, rescue boot, local console and recovery instructions.")
	fmt.Fprint(t.out, "Type CONVERT X200 to confirm and proceed, or press Enter to cancel  ")
	if !confirmText(input, "CONVERT X200") {
		fmt.Fprintln(t.out, "Cancelled. No changes made.")
		return false, nil
	}
	check := func(state installState) error {
		now, err := ops.inspect()
		if err != nil {
			return err
		}
		return p.recheck(now, state)
	}
	t.stageStart(0)
	if err := t.follow(1, func() error { return check(p.state) }); err != nil {
		return false, err
	}
	if p.state != installed {
		t.stageStart(2)
		t.say(note, "Package", "Using the signed package checked against the local rebuild.")
		if ops.sudo("-v") != nil {
			return false, errors.New("authorization failed. No conversion started")
		}
		t.mutation(3)
		t.stageStart(3)
		expected := p.state
		call := func(exe string, args ...string) error {
			t.facts.state = expected
			if err := t.quiet(3, func() error { return check(expected) }); err != nil {
				return err
			}
			if err := ops.sudo(append([]string{"-n", "--", exe}, args...)...); err != nil {
				return err
			}
			expected++
			return nil
		}
		if err := register(t.packageSteps(call), p.state, kitDeb); err != nil {
			return false, err
		}
	} else {
		t.say(okLevel, "03-04/06", "Reusing the verified package. No build or reinstall.")
	}
	if !p.appearance.active() {
		t.mutation(4)
	}
	if err := check(installed); err != nil {
		return false, err
	}
	if p.state != installed {
		t.say(okLevel, stages[3], t.evidence(3))
	}
	if err := t.follow(4, func() error { return activate(ops.settings, p.appearance) }); err != nil {
		return false, err
	}
	if err := t.follow(5, func() error {
		now, err := ops.inspect()
		if err != nil {
			return err
		}
		p.appearance.gtk, p.appearance.icons, p.appearance.windows = theme, theme, theme
		if err := p.recheck(now, installed); err != nil {
			return err
		}
		return verifyDesktop(ops.settings, &p.appearance)
	}); err != nil {
		return false, err
	}
	return true, nil
}

func x200(t *term, graphics string, install bool) int {
	t.hardware = true
	files, err := runningFiles()
	if err != nil {
		t.say(hold, "X200", "Cannot read this Pilgrim build.")
		return 1
	}
	fmt.Fprintln(t.out, "PILGRIM  /  TRINITY GNU/Linux  /  PHYSICAL X200")
	var checks report
	var plan x200Plan
	if install {
		t.facts.hardware = true
		t.quiet(0, func() error { checks, plan = x200Readiness(files); return nil })
	} else {
		checks, plan = x200Readiness(files)
	}
	displayReport(t, checks)
	if !install {
		fmt.Fprintln(t.out, "Read-only assessment. No files or settings changed.")
	}
	if checks.blocked() {
		t.say(hold, "Init", "Do not initialize this X200. Resolve the holds above first.")
		return 1
	}
	if !install {
		t.say(note, "Init", "Review recovery and use the approved kit in MATE Terminal.")
		return 0
	}
	exe, e := os.Stat("/proc/self/exe")
	kit, k := os.Lstat(kitProgram)
	if e != nil || k != nil || !os.SameFile(exe, kit) || !interactive(t) {
		t.say(hold, "X200", "Use the verified kit executable in the local MATE terminal.")
		return 1
	}
	t.facts = measured(files, plan.profile, plan.appearance, plan.state, true)
	t.facts.kit = fmt.Sprintf("%X", plan.digest[:8])
	if err := t.quiet(2, func() error { return files.matchesRelease(plan.digest) }); err != nil {
		t.say(hold, "Package", err.Error())
		return 1
	}
	var held report
	inspect := func() (x200Plan, error) {
		again, now := x200Readiness(files)
		if again.blocked() {
			held = again
			return x200Plan{}, errChanged
		}
		// Only after the release, session and decision have been checked.
		// The coordinator owns any repairs on a physical workstation.
		live, err := reportedRuntime(installedNoqed)
		if err != nil || live != now.profile.values {
			return x200Plan{}, errX200Noqed
		}
		return now, nil
	}
	changed, err := plan.convert(t, os.Stdin, x200Actions{inspect, systemSudo, setting})
	if err != nil {
		if len(held) > 0 {
			displayReport(t, held)
		}
		t.say(hold, "X200", err.Error())
		t.say(note, "Recovery", "Check the installed state and the approved RECOVERY.md before retrying.")
		return 1
	}
	if changed {
		finish(t, graphics)
	}
	return 0
}
