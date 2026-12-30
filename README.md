<div align="center">

<img src="assets/seal.svg" width="100" height="100" alt="Trinity seal">

# workstation-installer

**Pilgrim · From Trisquel to [Trinity GNU/Linux](https://github.com/freecomputation/trinity)**

[Guest rehearsal](TRIAL.md) · [X200 release guide](X200.md) · [Recovery](RECOVERY.md) · [Noqed](https://github.com/freecomputation/security-guardian)

</div>

Pilgrim prepares the Trinity workstation inside an installed Trisquel 12
Ecne amd64 MATE desktop. It checks the machine, verifies Noqed, prepares
the package, applies the desktop changes and verifies the result.

## Start in a prepared guest

> **Make sure you have backed up your files**

In the local MATE Terminal of a prepared disposable guest, run

```sh
/opt/trial/pilgrim init
```

The kit identifies its target. Read the proposed changes. Enter alone
cancels. A single confirmation starts the change, and the system handles
any administrator authentication. Pilgrim verifies the result automatically.
Trinity Workbench and **Gilead** are available in the applications menu.
The user coordinator starts at the next MATE sign-in.

A separate plan, rehearsal or second verification is optional. The approved
X200 kit uses the same `init` command at its own location. See the
[release requirements](X200.md) before a physical trial. An arbitrary build
has no default target.

**Source preview. The unsigned build is for disposable guests only.** The
[physical X200 path](X200.md) requires a separately authenticated release and
tested recovery on the laptop. A source checkout cannot authorize a physical
installation. This trial keeps the Trisquel kernel, repositories, application
packages and update tools. It does not install King, Guix or a new boot chain,
encrypt a disk, or claim FSF endorsement.

## Build as your desktop user

Use a reviewed checkout on GNU/Linux with Go 1.22 or newer, GNU Make, coreutils and dpkg. No Go modules are downloaded. The source, drawings and terminal lettering are included. The binary targets the baseline amd64 instruction set and uses no cgo.

```sh
GOMAXPROCS=1 make check build
./workstation-installer plan
./workstation-installer preview
```

The checkout launcher uses the same local binary as `./build/pilgrim`.
The installed commands `workstation-installer` and `pilgrim` also reach
the same reviewed program. Use `pilgrim preview` for the read-only film.

## Included with Trinity

[Gilead](GILEAD.md) opens with `system-console`. It can step through a
proposed change, compare the result of disconnecting a wire and rehearse
recovery without modifying a workstation. The packaged `system-coordinator`
uses current observations in a regular MATE session. It has no installer or
administrator privileges. Noqed remains independent.

## Reading the plan

The readiness report checks the release, installed boot, available space, battery, reported thermal limits, memory, package status and MATE dependencies. It reports incomplete evidence explicitly. A visible LUKS layer under root and home cannot prove the status of swap, boot files or backups. No report is uploaded. The plan exits with status 1 on a hold, and 0 otherwise. On the X200 the default plan includes release and recovery checks. Run `./build/pilgrim plan --x200 --plain` for that assessment explicitly. A hold on an unsigned development system is expected.

## Automatic Noqed checks

Pilgrim runs six stages in order. It inspects the system, verifies Noqed,
checks or assembles the package, installs it, applies the desktop settings
and verifies the result. It checks the [independent Noqed 0.5.0
bundle](https://github.com/freecomputation/security-guardian/commit/7b7f5dde3c927615da89e7c332482abfe50fac18112c17916127be006ed8979e)
against the pinned size of 319705 bytes and SHA-256
`1ef3f44c95287537959861605bb93fd1591f8f01a7f617c48da418efb776ae6e`.
Noqed requires the distribution's Python 3 interpreter. Pilgrim itself is Go.

Use the installed, root-owned `/usr/local/lib/noqed/noqed`. A guest without
an installation can use the separate bundle at `/opt/trial/noqed` on
read-only executable media. A partial installation blocks fallback. Pilgrim
never packages Noqed, copies its records, enrolls users or changes startup
policy, firewall rules or services.

The five settings cover address randomization, hard links, symlinks, regular
files and FIFOs. Pilgrim compares Noqed's user-scope `harden --json` report
with live readings during conversion. The physical plan only reads the pin
and kernel settings. On physical hardware, resolve any shortfall with the
existing coordinator before conversion. In a disposable guest, a single
explicit confirmation can also authorize Noqed to raise only the displayed
shortfalls for this boot, provided its coordinator is inactive. A changed
plan, weaker setting, failed repair or inconsistent report stops the trial.
After restart `pilgrim verify` checks the live values without the kit.

## The live conversion

Maximize a UTF-8 terminal before starting. Rehearsal is optional.
The default presentation follows the work in six illustrated chapters.
Use `--details` on `init` for a closer view of the approved runtime
readings, package measurements and checks. Both views keep the plan,
consent, warnings, system password prompt and package output visible.
The installer records no terminal session or desktop image.

**Motion notice** • The first change is announced with one red pulse,
brief horizontal distortion and a liquid transition. Use `--still` for
static color, `--plain` for ASCII or `TRINITY_REDUCE_MOTION=1` to disable
motion. Redirection, `NO_COLOR`, a non-UTF-8 locale or a basic terminal
select plain output. A cancellation or matching rerun skips the cue.
After approval, a final recheck can still stop the operation.

The installer advances when each operation returns. A display resize
ends the current drawing and leaves the checks running. Only successful
verification leads to the closing film and restart instructions.
Press Enter to skip the film. Never enter a password into the artwork.

For a read-only rehearsal, `./build/pilgrim preview` shows the complete
64-second sequence with a persistent label. `preview --details` shows
reference minimums and measurements of the local build. The rehearsal
does not inspect an installation or authorize any system changes.

The live drawings use Unicode cells, true color when advertised and the
indexed palette otherwise. The rehearsal and closing film also support
the [Kitty graphics protocol](https://sw.kovidgoyal.net/kitty/graphics-protocol/).
Use `--graphics cells` to force the portable film renderer. Reserve
`--graphics kitty` for a terminal that supports direct RGB transmission.
Pilgrim does not send terminal queries or point a terminal at local files.

## Test a guest conversion

Follow the [acceptance and recovery checks](TRIAL.md) for repeatable testing.

1. Make a **disposable** Ecne amd64 MATE guest with an ordinary desktop administrator. Boot from its installed disk. Keep the network disconnected, with no host disks, credential forwarding or personal folders attached. Prove that you can restore a clean snapshot. The VM check cannot determine whether a guest is safe to discard.
2. Provide the reviewed executable and the separate verified Noqed bundle on read-only test media, or use the installed reference above. Run as the ordinary MATE user in MATE Terminal. Never run the checkout or Pilgrim as root. If `plan` reports a hold, address it before proceeding. The trial expects the standard Ecne desktop, including Greybird, the Trisquel icons, dconf and sudo.
3. Run `/opt/trial/pilgrim init` from the prepared kit or `./build/pilgrim init --trial` from a guest development build. Read the proposed changes. An empty line cancels. Only the exact interactive confirmation proceeds. Authenticate at the guest's own sudo prompt. No confirmation or password is accepted as a command-line argument.
4. After verification, check the current desktop. Save work and test a new MATE sign-in in the guest. For acceptance testing, run `pilgrim verify` in MATE again. You can also open **Trinity Workbench** from the applications menu. Repeating the same installation verifies the matching installation without reinstalling it. Keep the original reviewed executable for a second independent byte comparison with `./build/pilgrim verify`.

When needed, Pilgrim asks sudo to validate once after consent and uses
noninteractive sudo for the actual operations. Guest-only repair uses the
verified Noqed `harden --apply`. Package work uses the distribution's
`dpkg-divert --no-rename`, `ln --symbolic --no-target-directory` and
`dpkg --install`. Pilgrim checks the original base-files symlink before
saving it at `/etc/os-release.trisquel`. It leaves that original link in
place for dpkg to replace. The [os-release lookup order](https://www.freedesktop.org/software/systemd/man/latest/os-release.html)
keeps `/usr/lib/os-release` available as the vendor fallback. Pilgrim
maintains the original Trisquel ID and gives the trial a Trinity display
name, `VARIANT_ID=trinity` and the original Ecne compatibility fields.
It assembles `trinity-workstation` from the running program and explicitly
embedded assets using `dpkg-deb` without maintainer scripts. Existing
destination files, unexpected diversions and unknown package versions
block the operation.

The appearance change sets three keys in the current desktop account. These are the GTK and icon themes under `org.mate.interface` and the window theme under `org.mate.Marco.general`. Pilgrim compares the wallpaper filename, placement and opacity before and after activation. It never needs to read a Codex configuration, copy sign-in credentials, enroll a security baseline, restart a service or reboot. The package manifest helps diagnose accidental changes. It cannot authenticate a compromised machine or substitute for a signed release.

### If interrupted

If only the vendor link was diverted, repeat the same reviewed command. Pilgrim recognizes its own diversion and the exact vendor link, even if creation of the backup link was interrupted. If the complete package is installed but appearance activation stopped, rerun from the same MATE session to finish applying the three settings. Stop on an unexpected identity, changed file, partial package, lock or failed audit. Check `dpkg --audit` in the guest. For a known-good recovery, power off and restore the **entire guest snapshot**, including its desktop account. Removing the package alone leaves the diversion and cannot restore the earlier desktop settings.

The project is licensed under the [GNU Affero General Public License version 3](LICENSE).
