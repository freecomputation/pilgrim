<div align="center">

<img src="assets/seal.svg" width="92" height="92" alt="Trinity seal">

# workstation-installer

**The in-place workstation installer for Trinity GNU/Linux**

[Preview](#preview-the-conversion) · [Guest trial](TRIAL.md) · [Desktop](SYSTEM-CONSOLE.md) · [X200](X200.md) · [Recovery](RECOVERY.md)

</div>

The installer prepares a Trinity workstation on an installed Trisquel 12
Ecne amd64 MATE system. One initialization command takes the guest through
inspection, security checks, package assembly, installation, desktop
activation and verification. Each stage leaves its result in the terminal.

**Development preview.** Test conversion only in a disposable offline
guest. This repository supplies source code. No signed public release or
hardware deployment is available. Existing installations require their own
upgrade review. Keep their original tools and recovery material.

## Preview the conversion

Use a regular account on GNU/Linux with Go 1.22 or newer and Make.
The build uses the standard library and local assets. No Go dependencies
are fetched.

```sh
git clone https://github.com/freecomputation/workstation-installer.git
cd workstation-installer
make build
./workstation-installer preview --details
```

The preview prints six stages and the control values. It reads no machine
state, requests no input and performs no installation. Omit `--details` for
a compact summary. Output is plain text, including when redirected.
`./workstation-installer` runs the local build from this checkout.

For offline tests and an optional live assessment, use

```sh
GOMAXPROCS=1 make check build
./workstation-installer plan
```

Use dpkg, util-linux, coreutils and Python 3 for the complete test suite.
The plan reads actual local conditions. A HOLD prevents conversion.
A WARN identifies a condition to review. A successful plan cannot qualify
a machine for deployment.

## What the package includes

| Command | Purpose |
| --- | --- |
| `workstation-installer` | Inspect, initialize or verify the workstation. |
| `desktop-hub` | Search installed applications or open a group such as `research + write`. |
| `desktop-terminal` | Use the MATE wallpaper for Bash, split panes and local readings. |
| `system-console` | Step through a change, explain a hold and test wire failures. |
| `system-coordinator` | Observe the MATE session and recover its own damaged journal when eligible. |

The [workstation inputs](SYSTEM-CONSOLE.md) come from a pinned Trinity
revision. MATE starts the coordinator and the terminal wallpaper separately
at login. One interactive Bash session opens behind restored applications.
The installer preserves the boot configuration, running kernel, package
sources, accounts and saved wallpaper.

## Desktop appearance

The desktop starts in graphite. Choose paper or navy with **theme** in
desktop-hub. The terminal uses the same colors as GTK, Marco and the panel.
Writable color settings on the default MATE Terminal profile follow that
choice. Other profiles, commands, fonts and key bindings stay unchanged.
Ctrl+Shift+P brings application search and shell actions into the workspace.
Ctrl+Shift+G shows the live freecomputation gauge and shell activity.
Ctrl+Shift+Enter branches in the current directory. Ctrl+Shift+I toggles
plain Bash. The illustrated background is generated locally.

On first login desktop-hub adds its launcher to an available bottom panel.
It compacts panels between 33 and 48 pixels to 32 pixels and keeps existing
applets and other panels. A compatible XEmbed notification area displays
three shell controls with unseen output markers. The optional `gir1.2-wnck-3.0` package enables
window reuse and return. In the installed session, `desktop-hub --restore`
removes managed user changes and disables wallpaper startup for that account.
Use `exit` in each shell before `desktop-terminal --stop`.

The [Morning Ridge background](assets/morning-ridge.svg) is an optional
selection in MATE. The installer leaves the existing wallpaper selected.

## Automatic security-guardian checks

The installer checks the [independent security-guardian 0.5.0
bundle](https://github.com/freecomputation/security-guardian/commit/1d89f43e64b914f1805a9613a5c23706151638ac02d12b185d1bc5ee3eade6c3)
against the pinned size of 322,629 bytes and SHA-256
`99cf3827da424e333154429d428c395e5dc62f7cd36f82975fe9536b6848da81`.
security-guardian requires the distribution's Python 3 interpreter. workstation-installer itself is Go.

Use the installed, root-owned `/usr/local/lib/security-guardian/security-guardian`. A guest without
an installation can use the separate bundle at `/opt/trial/security-guardian` on
read-only executable media. A partial installation blocks fallback. workstation-installer
never packages security-guardian, copies its records, enrolls users or changes startup
policy, firewall rules or services.

The five settings cover address randomization, hard links, symlinks, regular
files and FIFOs. workstation-installer compares security-guardian's user-scope `harden --json` report
with live readings during conversion. The physical plan only reads the pin
and kernel settings. On physical hardware, resolve any shortfall with the
existing coordinator before conversion. In a disposable guest, a single
explicit confirmation can also authorize security-guardian to raise only the displayed
shortfalls for this boot, provided its coordinator is inactive. A changed
plan, weaker setting, failed repair or inconsistent report stops the trial.
After restart `workstation-installer verify` checks the live values without the kit.

## Initialize a disposable guest

> **Make sure you have backed up your files**

Follow the [full trial guide](TRIAL.md) before changing the guest.

1. Make a **disposable** Ecne amd64 MATE guest with an ordinary desktop administrator. Boot from its installed disk. Keep the network disconnected, with no host disks, credential forwarding or personal folders attached. Prove that you can restore a clean snapshot. The VM check cannot determine whether a guest is safe to discard.
2. Provide the reviewed executable and the separate verified security-guardian bundle on read-only test media, or use the installed reference above. Run as the ordinary MATE user in MATE Terminal. Never run the checkout or workstation-installer as root. If `plan` reports a hold, address it before proceeding. The trial expects the standard Ecne desktop, including Greybird, the Trisquel icons, dconf, sudo, Bash, Python 3, python3-gi, gir1.2-gtk-3.0 and gir1.2-vte-2.91.
3. Run `/opt/trial/workstation-installer init` from the prepared kit or `./build/workstation-installer init --trial` from a guest development build. Read the proposed changes. An empty line cancels. Only the exact interactive confirmation proceeds. Authenticate at the guest's own sudo prompt. No confirmation or password is accepted as a command-line argument.
4. After verification, check the current desktop. Save work and test a new MATE sign-in in the guest. For acceptance testing, run `workstation-installer verify` in MATE again. You can also open **workstation-installer** from the applications menu. Repeating the same installation verifies the matching installation without reinstalling it. Keep the original reviewed executable for a second independent byte comparison with `./build/workstation-installer verify`.

When needed, workstation-installer asks sudo to validate once after consent and uses
noninteractive sudo for the actual operations. Guest-only repair uses the
verified security-guardian `harden --apply`. Package work uses the distribution's
`dpkg-divert --no-rename`, `ln --symbolic --no-target-directory` and
`dpkg --install`. workstation-installer checks the original base-files symlink before
saving it at `/etc/os-release.trisquel`. It leaves that original link in
place for dpkg to replace. The [os-release lookup order](https://www.freedesktop.org/software/systemd/man/latest/os-release.html)
keeps `/usr/lib/os-release` available as the vendor fallback. workstation-installer
maintains the original Trisquel ID and gives the trial a Trinity display
name, `VARIANT_ID=trinity` and the original Ecne compatibility fields.
It assembles `trinity-workstation` from the running program and explicitly
embedded assets using `dpkg-deb` without maintainer scripts. Existing
destination files, unexpected diversions and unknown package versions
block the operation.

The appearance change sets three keys in the current desktop account. These are the GTK and icon themes under `org.mate.interface` and the window theme under `org.mate.Marco.general`. workstation-installer compares the wallpaper filename, placement and opacity before and after activation. It never needs to copy sign-in credentials, enroll a security baseline, restart a service or reboot. The package manifest helps diagnose accidental changes. It cannot authenticate a compromised machine or substitute for a signed release.

## If interrupted

If only the vendor link was diverted, repeat the same reviewed command. workstation-installer recognizes its own diversion and the exact vendor link, even if creation of the backup link was interrupted. If the complete package is installed but appearance activation stopped, rerun from the same MATE session to finish applying the three settings. Stop on an unexpected identity, changed file, partial package, lock or failed audit. Check `dpkg --audit` in the guest. For a known-good recovery, power off and restore the **entire guest snapshot**, including its desktop account. Removing the package alone leaves the diversion and cannot restore the earlier desktop settings.

The project is licensed under the [GNU Affero General Public License version 3](LICENSE).

## Trinity projects

[trinity](https://github.com/freecomputation/trinity) · **workstation-installer** · [desktop-terminal](https://github.com/freecomputation/desktop-terminal) · [system-kernel](https://github.com/freecomputation/system-kernel) · [system-coordinator](https://github.com/freecomputation/system-coordinator) · [security-guardian](https://github.com/freecomputation/security-guardian)
