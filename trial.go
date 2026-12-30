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
	t.previous = 0
	for _, f := range r {
		t.say(f.level, f.area, f.text)
	}
}

func interactive(t *term) bool {
	in, e := os.Stdin.Stat()
	out, f := os.Stdout.Stat()
	return e == nil && f == nil && in.Mode()&os.ModeCharDevice != 0 && os.SameFile(in, out) && t.measure()
}

func confirm(r io.Reader) bool {
	answer, err := bufio.NewReader(io.LimitReader(r, 64)).ReadString('\n')
	return err == nil && answer == "TRINITY TRIAL\n"
}

func trial(t *term, graphics string) error {
	if os.Getuid() == 0 || os.Geteuid() != os.Getuid() {
		return errors.New("run Pilgrim as the ordinary desktop user")
	}
	if !trialGuest() {
		return errors.New("this trial only runs inside a disposable QEMU or KVM guest")
	}
	if !mateSession() || !interactive(t) {
		return errors.New("open a terminal in the guest's own MATE desktop")
	}
	fmt.Fprintln(t.out, "PILGRIM  /  TRINITY GNU/Linux  /  DISPOSABLE GUEST TRIAL")
	checks := inspect()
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
	if state == installed && before.active() {
		fmt.Fprintln(t.out, "Trinity is already installed and verified. No changes made.")
		return nil
	}
	fmt.Fprintln(t.out, "\nOnly continue on a disposable guest with a clean snapshot.")
	if state == fresh {
		fmt.Fprintln(t.out, "Preserve the vendor link as /etc/os-release.trisquel.")
	} else if state == reserved {
		fmt.Fprintln(t.out, "Resume with the Trisquel identity still in place.")
	} else if state == diverted {
		fmt.Fprintln(t.out, "Resume after the original Trisquel link was preserved.")
	}
	if state != installed {
		fmt.Fprintln(t.out, "Install the local trial package with sudo. It includes this executable,")
		fmt.Fprintln(t.out, "the Trinity identity, Workbench launcher, GTK, icons and window theme.")
	}
	fmt.Fprintln(t.out, "Apply the theme to this MATE account. Keep the existing wallpaper.")
	fmt.Fprintln(t.out, "No upgrades, partition changes, kernel switch or automatic restart.")
	fmt.Fprintln(t.out, "To recover, power off and restore your guest snapshot.")
	fmt.Fprint(t.out, "\nType TRINITY TRIAL to proceed, or press Enter to cancel  ")
	if !confirm(os.Stdin) {
		fmt.Fprintln(t.out, "Cancelled. No changes made.")
		return nil
	}

	t.panel(0, false)
	if !trialGuest() || !mateSession() {
		return errors.New("the session changed. Start again")
	}
	if recheck := inspect(); recheck.blocked() {
		displayReport(t, recheck)
		return errors.New("a new hold was found")
	}
	if err := files.install(t, state, files.state, administer); err != nil {
		return err
	}
	if state != installed {
		if err := files.verifySystem(); err != nil {
			return err
		}
	}
	t.panel(3, false)
	if err := activate(setting, before); err != nil {
		return err
	}
	t.panel(4, false)
	if err := files.verifySystem(); err != nil {
		return err
	}
	if err := verifyDesktop(setting, &before); err != nil {
		return err
	}

	// The film depicts a completed transition. It never masks a live
	// password prompt, package-manager output or an installation error.
	if err := t.film(false, graphics); err != nil {
		fmt.Fprintln(os.Stderr, "The trial verified, but the terminal could not display the film.")
	}
	t.motion = false
	t.panel(len(stages), false)
	fmt.Fprintln(t.out, "Trial verified. Run pilgrim verify after signing in again.")
	return nil
}

// Revalidate the observed state after consent and any package assembly.
// On a desktop-only resume, never stage a package or invoke sudo.
func (files payload) install(t *term, state installState, check func() (installState, error), admin adminCommand) error {
	deb := ""
	if state != installed {
		t.panel(1, false)
		dir, err := os.MkdirTemp("/tmp", "pilgrim-")
		if err != nil {
			return errors.New("cannot create a private package staging directory")
		}
		defer os.RemoveAll(dir)
		deb, err = files.build(dir)
		if err != nil {
			return errors.New("cannot assemble the offline workstation package")
		}
		t.panel(2, false)
	}
	current, err := check()
	if err != nil {
		return err
	}
	if current != state {
		return errors.New("the package or system identity changed. Check the guest")
	}
	t.previous = 0
	if state == installed {
		t.say(okLevel, "02-03/05", "Reusing the verified package. No build or reinstall.")
		return nil
	}
	fmt.Fprintln(t.out, "The guest's sudo program will handle any password prompt.")
	return register(admin, state, deb)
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
	fmt.Fprintln(t.out, "Trinity GNU/Linux  /  Ecne workstation trial verified.")
	return nil
}

func workbench(t *term) error {
	t.welcomeCard()
	err := verify(t)
	if err == nil {
		fmt.Fprintln(t.out)
		fmt.Fprintln(t.out, "  pilgrim plan       Check the machine and available developer tools")
		fmt.Fprintln(t.out, "  pilgrim preview    Play the Pilgrim film")
		fmt.Fprintln(t.out, "  pilgrim verify     Check the installed trial")
		fmt.Fprintln(t.out, "Trisquel still provides the kernel and package updates.")
	} else {
		t.say(hold, "Workbench", err.Error())
	}
	if interactive(t) {
		fmt.Fprint(t.out, "Press Enter to close  ")
		bufio.NewReader(io.LimitReader(os.Stdin, 128)).ReadString('\n')
	}
	return err
}
