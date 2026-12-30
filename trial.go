// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
)

func displayReport(t *term, r report) {
	for _, f := range r {
		t.say(f.level, f.area, f.text)
	}
}

func interactive(t *term) bool {
	in, e := os.Stdin.Stat()
	out, f := os.Stdout.Stat()
	return e == nil && f == nil && in.Mode()&os.ModeCharDevice != 0 && os.SameFile(in, out) && t.measure()
}

func confirm(out io.Writer, r io.Reader, phrase string) bool {
	if _, err := fmt.Fprintln(out, "Make sure you have backed up your files"); err != nil {
		return false
	}
	if _, err := fmt.Fprintf(out, "Type %s to proceed, or press Enter to cancel  ", phrase); err != nil {
		return false
	}
	answer, err := bufio.NewReader(io.LimitReader(r, 64)).ReadString('\n')
	return err == nil && answer == phrase+"\n"
}

func needsAdmin(state installState, values runtimeValues) bool {
	return state != installed || values.pending() != 0
}

func trial(t *term) error {
	if os.Getuid() == 0 || os.Geteuid() != os.Getuid() {
		return errors.New("run workstation-installer as the ordinary desktop user")
	}
	if !trialGuest() {
		return errors.New("this trial only runs inside a disposable QEMU or KVM guest")
	}
	if !mateSession() || !interactive(t) {
		return errors.New("open a terminal in the guest's own MATE desktop")
	}
	fmt.Fprintln(t.out, "workstation-installer  /  TRINITY GNU/Linux  /  DISPOSABLE GUEST TRIAL")
	checks, profile := readiness(true)
	displayReport(t, checks)
	if checks.blocked() {
		return errors.New("resolve all holds before starting the trial")
	}
	files, err := runningFiles()
	if err != nil {
		return err
	}
	t.say(note, "Checking", "Reading package ownership and MATE settings.")
	state, err := files.state()
	if err != nil {
		return err
	}
	before, err := readDesktop(setting, true)
	if err != nil {
		return err
	}
	if state == installed && before.active() && profile.values.pending() == 0 {
		if err := profile.verify(guestProfile); err != nil {
			return err
		}
		fmt.Fprintln(t.out, "Trinity is already installed and verified. No changes made.")
		return nil
	}
	t.facts = measured(files, profile)
	t.showPlan()
	fmt.Fprintln(t.out, "\nOnly continue on a disposable guest with a clean snapshot.")
	if profile.values.pending() > 0 {
		fmt.Fprintln(t.out, "security-guardian will use sudo to raise the listed settings for this boot.")
		fmt.Fprintln(t.out, "This can affect programs sharing temporary files or using fixed addresses.")
	} else {
		fmt.Fprintln(t.out, "security-guardian will verify the five runtime settings. No change is needed.")
	}
	fmt.Fprintln(t.out, "Leave the firewall, services, startup policy and trusted references unchanged.")
	if state == fresh {
		fmt.Fprintln(t.out, "Preserve the vendor link as /etc/os-release.trisquel.")
	} else if state == reserved {
		fmt.Fprintln(t.out, "Resume with the Trisquel identity still in place.")
	} else if state == diverted {
		fmt.Fprintln(t.out, "Resume after the original Trisquel link was preserved.")
	}
	if state != installed {
		fmt.Fprintln(t.out, "Install the local trial package with sudo. It includes this executable,")
		fmt.Fprintln(t.out, "Trinity identity, system-console, system-coordinator and MATE themes.")
	}
	if !before.active() {
		fmt.Fprintln(t.out, "Apply the theme to this MATE account. Keep the existing wallpaper.")
	}
	fmt.Fprintln(t.out, "No upgrades, partition changes, kernel switch or automatic restart.")
	fmt.Fprintln(t.out, "To recover, power off and restore your guest snapshot.")
	if !confirm(t.out, os.Stdin, "TRINITY TRIAL") {
		fmt.Fprintln(t.out, "Cancelled. No changes made.")
		return nil
	}

	if needsAdmin(state, profile.values) {
		fmt.Fprintln(t.out, "The guest's sudo program will handle authentication.")
		if !trialGuest() || !mateSession() || systemSudo("-v") != nil {
			return errors.New("guest authorization failed. No conversion started")
		}
	}
	var recheck report
	if err := t.follow(0, func() error {
		if !trialGuest() || !mateSession() {
			return errors.New("the session changed. Start again")
		}
		recheck = inspect()
		if recheck.blocked() {
			return errors.New("a new hold was found")
		}
		return nil
	}); err != nil {
		if recheck.blocked() {
			displayReport(t, recheck)
		}
		return err
	}
	if profile.values.pending() != 0 {
		t.stageStart(1)
		// Before a runtime repair, recheck the target that was approved.
		current, err := files.state()
		if err != nil {
			return err
		}
		latest, err := readDesktop(setting, true)
		if err != nil || latest != before || current != state {
			return errors.New("the guest changed during confirmation. Review the plan again")
		}
		t.say(note, "security-guardian", "Raising the listed runtime settings for this boot.")
		if err := profile.prepare(guestProfile, func(string) error {
			return profile.applyGuardian(coordinatorStatus, checkRepairTarget, administer)
		}); err != nil {
			return err
		}
		t.say(okLevel, "security-guardian", t.evidence(1))
	} else if err := t.follow(1, func() error {
		// Never turn a changed profile into an unapproved repair.
		return profile.prepare(guestProfile, func(string) error { return errGuardianDrift })
	}); err != nil {
		return err
	}
	check := func() (installState, error) {
		current, err := files.state()
		if err != nil {
			return fresh, err
		}
		return current, profile.verify(guestProfile)
	}
	if err := files.install(t, state, check, administer); err != nil {
		return err
	}
	if state != installed {
		if err := files.verifySystem(); err != nil {
			return err
		}
		if err := profile.verify(guestProfile); err != nil {
			return err
		}
		t.say(okLevel, stages[3], t.evidence(3))
	}
	if err := t.follow(4, func() error { return activate(setting, before) }); err != nil {
		return err
	}
	if err := t.follow(5, func() error {
		if err := files.verifySystem(); err != nil {
			return err
		}
		if err := profile.verify(guestProfile); err != nil {
			return err
		}
		return verifyDesktop(setting, &before)
	}); err != nil {
		return err
	}

	finish(t)
	return nil
}

// Revalidate the observed state after consent and any package assembly.
// On a desktop-only resume, never stage a package or invoke sudo.
func (files payload) install(t *term, state installState, check func() (installState, error), admin adminCommand) error {
	deb := ""
	if state != installed {
		dir, err := os.MkdirTemp("/tmp", "workstation-installer-")
		if err != nil {
			return errors.New("cannot create a private package staging directory")
		}
		defer os.RemoveAll(dir)
		if err := t.follow(2, func() error {
			var buildErr error
			deb, buildErr = files.build(dir)
			if buildErr != nil {
				return errors.New("cannot assemble the offline workstation package")
			}
			return nil
		}); err != nil {
			return err
		}
		t.stageStart(3)
	}
	current, err := check()
	if err != nil {
		return err
	}
	if current != state {
		return errors.New("the package or system identity changed. Check the guest")
	}
	if state == installed {
		t.say(okLevel, "03-04/06", "Reusing the verified package. No build or reinstall.")
		return nil
	}
	return register(t.packageSteps(admin), state, deb)
}

func verify(t *term) error {
	files, err := runningFiles()
	if err != nil {
		return err
	}
	if err = files.verifySystem(); err != nil {
		return err
	}
	t.say(okLevel, "Workstation", "Package, identity, files and original link verified.")
	if !mateSession() {
		return errors.New("check your appearance inside the MATE desktop session")
	}
	if err = verifyDesktop(setting, nil); err != nil {
		return err
	}
	t.say(okLevel, "Appearance", "Trinity GTK, icon and window themes active.")
	// Verification remains read-only even after the installation media is gone.
	current, err := readRuntime("/proc/sys")
	if err != nil {
		return err
	}
	if current.pending() != 0 {
		return errors.New("runtime settings are below the security-guardian profile. Review workstation-installer plan")
	}
	t.say(okLevel, "Runtime", "Five live settings meet the security-guardian profile for this boot.")
	fmt.Fprintln(t.out, "Trinity GNU/Linux  /  Ecne workstation trial verified.")
	return nil
}

func welcome(t *term) error {
	fmt.Fprintln(t.out, "Trinity GNU/Linux  /  workstation verification")
	err := verify(t)
	if err == nil {
		fmt.Fprintln(t.out)
		fmt.Fprintln(t.out, "  workstation-installer plan       Check the machine and available developer tools")
		fmt.Fprintln(t.out, "  workstation-installer preview    Review the six conversion stages")
		fmt.Fprintln(t.out, "  workstation-installer verify     Check the installed trial")
		fmt.Fprintln(t.out, "  system-console              Inspect or rehearse changes")
		fmt.Fprintln(t.out, "  desktop-hub                 Find applications or combine tasks")
		fmt.Fprintln(t.out, "  desktop-terminal            Start a Bash workspace on demand")
		fmt.Fprintln(t.out, "Trisquel still provides the kernel and package updates.")
	} else {
		t.say(hold, "workstation-installer", err.Error())
	}
	if interactive(t) {
		fmt.Fprint(t.out, "Press Enter to close  ")
		bufio.NewReader(io.LimitReader(os.Stdin, 128)).ReadString('\n')
	}
	return err
}
