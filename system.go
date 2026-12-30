// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// These safeguards limit accidents in a trial. Virtualization detection
// cannot establish that a particular guest is disposable.
func trialGuest() bool {
	kind, ok := query("/usr/bin/systemd-detect-virt")
	if !ok || (kind != "kvm" && kind != "qemu") {
		return false
	}
	vm, ok := query("/usr/bin/systemd-detect-virt", "--vm")
	return ok && vm == kind
}

type installState int

const (
	fresh installState = iota
	reserved
	diverted
	installed
)

func packagePresent() (bool, error) {
	status, err := probe(systemEnv(), "/usr/bin/dpkg-query", "-W", "-f="+
		"${Status} ${Architecture} ${Version}", workstation)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return false, nil
		}
		return false, errors.New("cannot inspect the workstation package")
	}
	return workstationStatus(status)
}

func workstationStatus(status string) (bool, error) {
	if status == "install ok installed amd64 "+version || status == "hold ok installed amd64 "+version {
		return true, nil
	}
	for _, prefix := range []string{"install ok installed amd64 ", "hold ok installed amd64 "} {
		current, found := strings.CutPrefix(status, prefix)
		if !found {
			continue
		}
		// Only print recognized trial versions. Suppress untrusted package fields.
		number, known := strings.CutPrefix(current, "0.1~trial2+x200.")
		if known && len(number) > 0 && len(number) <= 6 && strings.Trim(number, "0123456789") == "" {
			return false, fmt.Errorf("%s %s is installed. This build (%s) cannot upgrade it", workstation, current, version)
		}
		return false, errors.New("a different trinity-workstation version is recorded. This build cannot upgrade it")
	}
	return false, errors.New("trinity-workstation has an unexpected package status or architecture")
}

func vendorSymlink(path string) bool {
	link, err := os.Readlink(path)
	info, e := os.Lstat(path)
	return err == nil && link == vendorLink && e == nil && systemOwner(info)
}

func absent(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}

func vendorBase() error {
	info, err := os.Lstat(baseIdentity)
	if err != nil || !info.Mode().IsRegular() || !systemOwner(info) || info.Mode().Perm()&0022 != 0 ||
		!releaseMatches(readSmall(baseIdentity)) {
		return errors.New("the vendor Ecne identity could not be verified")
	}
	listing, ok := query("/usr/bin/dpkg-query", "-L", "base-files")
	paths := strings.Split(listing, "\n")
	if !ok || !slices.Contains(paths, baseIdentity) || !slices.Contains(paths, identity) {
		return errors.New("unexpected vendor identity owner")
	}
	list, ok := query("/usr/bin/dpkg-query", "-W", "-f=${Conffiles}", "base-files")
	if !ok || list == "" || strings.Contains(list, identity+" ") {
		return errors.New("cannot establish that the original identity link is outside the conffile list")
	}
	return nil
}

func identityState(present bool, owner, target string, original, backup, missing, backupMissing bool) (installState, error) {
	switch {
	case !present && owner == "" && target == identity && original && backupMissing:
		return fresh, nil
	case owner == workstation && target == previousIdentity:
		if present && backup && !missing && !original {
			return installed, nil
		}
		if !present && original && backupMissing {
			return reserved, nil
		}
		if !present && backup && (original || missing) {
			return diverted, nil
		}
	}
	// Report only fixed descriptions. Do not echo diversion owners or link targets.
	switch {
	case owner != "" && owner != workstation:
		return fresh, errors.New("another package or a local rule diverts /etc/os-release")
	case owner == workstation && target != previousIdentity, owner == "" && target != identity:
		return fresh, errors.New("unexpected diversion destination for /etc/os-release")
	case present && owner != workstation:
		return fresh, errors.New("workstation package is present without its identity diversion")
	case owner == "" && !backupMissing:
		return fresh, errors.New("/etc/os-release.trisquel exists or is inaccessible without a matching diversion")
	case missing:
		return fresh, errors.New("/etc/os-release is missing")
	case owner == workstation && !backup:
		return fresh, errors.New("cannot verify the saved vendor link at /etc/os-release.trisquel")
	case present:
		return fresh, errors.New("installed workstation identity still uses the original vendor link")
	default:
		return fresh, errors.New("expected the root-owned /etc/os-release link to ../usr/lib/os-release")
	}
}

func (files payload) registered(listing string) bool {
	paths := strings.Split(listing, "\n")
	for _, f := range files {
		if !slices.Contains(paths, f.name) {
			return false
		}
	}
	return true
}

func (files payload) state() (installState, error) {
	if err := vendorBase(); err != nil {
		return fresh, err
	}
	present, err := packagePresent()
	if err != nil {
		return fresh, err
	}
	owner, known := query("/usr/bin/dpkg-divert", "--listpackage", identity)
	target, ok := query("/usr/bin/dpkg-divert", "--truename", identity)
	if !ok || !known {
		return fresh, errors.New("cannot inspect package diversions")
	}
	state, err := identityState(present, owner, target, vendorSymlink(identity), vendorSymlink(previousIdentity), absent(identity), absent(previousIdentity))
	if err != nil {
		return fresh, err
	}
	if present {
		listing, ok := query("/usr/bin/dpkg-query", "-L", workstation)
		if !ok || !files.registered(listing) {
			return fresh, errors.New("the package file list is incomplete")
		}
	} else {
		for _, dir := range []string{"/usr/share/themes/Trinity", "/usr/share/icons/Trinity", "/usr/share/doc/trinity-workstation", "/usr/share/trinity-workstation"} {
			if !absent(dir) {
				return fresh, fmt.Errorf("will not replace %s", dir)
			}
		}
	}
	for _, f := range files {
		if f.name == identity {
			continue
		}
		name, ok := query("/usr/bin/dpkg-divert", "--truename", f.name)
		if !ok || name != f.name {
			return fresh, fmt.Errorf("check the diversion for %s", f.name)
		}
	}
	if err := files.checkTree("/", present, 0); err != nil {
		return fresh, err
	}
	return state, nil
}

// Validate on the local terminal once after consent. All actual work is
// noninteractive so a password prompt cannot pause it after the last checks.
// Never collect credentials or change the guest's authentication policy.
func systemSudo(args ...string) error {
	cmd := exec.Command("/usr/bin/sudo", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = systemEnv()
	return cmd.Run()
}

func administer(exe string, args ...string) error {
	return systemSudo(append([]string{"-n", "--", exe}, args...)...)
}

type adminCommand func(string, ...string) error

func register(call adminCommand, state installState, deb string) error {
	if state == installed {
		return nil
	}
	if deb == "" || (state != fresh && state != reserved && state != diverted) {
		return errors.New("no package ready")
	}
	// base-files is Essential. Never move its identity link out of the
	// way, even briefly. Register the diversion, keep a separate copy of
	// the known vendor link, then let dpkg replace the original in place.
	if state == fresh {
		if err := call("/usr/bin/dpkg-divert", "--package", workstation, "--add", "--no-rename", "--divert", previousIdentity, identity); err != nil {
			return errors.New("cannot register the identity diversion. Check the system before resuming")
		}
		state = reserved
	}
	if state == reserved {
		if err := call("/usr/bin/ln", "--symbolic", "--no-target-directory", "--", vendorLink, previousIdentity); err != nil {
			return errors.New("cannot save the Trisquel link. Check the system before resuming")
		}
	}
	if err := call("/usr/bin/dpkg", "--install", deb); err != nil {
		return errors.New("package installation did not complete. Inspect dpkg --audit before recovery")
	}
	return nil
}

func (files payload) verifySystem() error {
	if f := database(); f.level == hold {
		return errors.New(f.text)
	}
	current, err := files.state()
	if err != nil {
		return err
	}
	if current != installed {
		return errors.New("Trinity Workstation is not installed")
	}
	return nil
}
