# Pilgrim

Pilgrim is the Go installer for the [Trinity GNU/Linux](https://github.com/freecomputation/trinity) workstation trial. It starts inside an installed Trisquel 12 Ecne amd64 MATE desktop. You can check readiness and watch the film without changing your system.

**Use installation mode only on a disposable offline QEMU or KVM guest with a restorable snapshot.** The workstation package is a local, unsigned development build. This trial keeps the Trisquel kernel, repositories, application packages and update tools. It does not install King, Guix or a new boot chain, encrypt a disk, or claim FSF endorsement.

## Build as your desktop user

Use a reviewed checkout on GNU/Linux with Go 1.22 or newer, GNU Make, coreutils and dpkg. No Go modules are downloaded. The source, drawings and terminal lettering are included. The binary targets the baseline amd64 instruction set and uses no cgo.

```sh
GOMAXPROCS=1 make check build
./build/pilgrim plan
./build/pilgrim preview
```

The readiness report checks the release, installed boot, available space, battery, reported thermal limits, memory, package status and MATE dependencies. It reports incomplete evidence explicitly. A visible LUKS layer under root and home cannot prove the status of swap, boot files or backups. No report is uploaded. The plan exits with status 1 on a hold, and 0 otherwise. A passing plan does not qualify physical hardware for installation.

## Watch the rehearsal

Maximize a UTF-8 terminal and run `./build/pilgrim preview`. The 32-second film follows Psalm 119:105 (KJV), a sunrise, and the drawing of the Trinity seal. Press Enter to skip. The rehearsal is always labeled. Use `--still` for the static panel or `--plain` for an ASCII transcript. Setting `TRINITY_REDUCE_MOTION=1` disables animation. Redirection, `NO_COLOR`, non-UTF-8 locales and dumb terminals select plain output.

The default renderer draws to the size of the terminal in Unicode cells. It uses true color when advertised and the indexed palette otherwise. A direct Kitty terminal can show individual pixels using the [Kitty graphics protocol](https://sw.kovidgoyal.net/kitty/graphics-protocol/). Use `--graphics cells` to force the portable renderer. Reserve `--graphics kitty` for a terminal that supports direct RGB transmission. Pilgrim does not send terminal queries or point a terminal at local files.

## Test a guest conversion

Follow the [acceptance and recovery checks](TRIAL.md) for repeatable testing.

1. Make a **disposable** Ecne amd64 MATE guest with an ordinary desktop administrator. Boot from its installed disk. Keep the network disconnected, with no host disks, credential forwarding or personal folders attached. Prove that you can restore a clean snapshot. The VM check cannot determine whether a guest is safe to discard.
2. Build inside the guest or provide the reviewed executable on read-only test media. Run as the ordinary MATE user in MATE Terminal. Never run the checkout or Pilgrim as root. If `plan` reports a hold, address it before proceeding. The trial expects the standard Ecne desktop, including Greybird, the Trisquel icons, dconf and sudo.
3. Run `./build/pilgrim init --trial`. Read the proposed changes. An empty line cancels. Only the exact interactive confirmation proceeds. Authenticate at the guest's own sudo prompt. No confirmation or password is accepted as a command-line argument.
4. After verification, save your work and restart the guest when ready. Run `pilgrim verify` in MATE again. You can also open **Trinity Workbench** from the applications menu. Repeating the same installation verifies the matching installation without reinstalling it. Keep the original reviewed executable for a second independent byte comparison with `./build/pilgrim verify`.

The only privileged commands are the distribution's `dpkg-divert --no-rename`, `ln --symbolic --no-target-directory` and `dpkg --install` invoked by sudo. Pilgrim checks the original base-files symlink before saving it at `/etc/os-release.trisquel`. It leaves that original link in place for dpkg to replace. The [os-release lookup order](https://www.freedesktop.org/software/systemd/man/latest/os-release.html) keeps `/usr/lib/os-release` available as the vendor fallback. Pilgrim maintains the original Trisquel ID and gives the trial a Trinity display name, `VARIANT_ID=trinity` and the original Ecne compatibility fields. It assembles `trinity-workstation` from the running program and explicitly embedded assets using `dpkg-deb` without maintainer scripts. Existing destination files, unexpected diversions and unknown package versions block the operation.

The appearance change sets three keys in the current desktop account. These are the GTK and icon themes under `org.mate.interface` and the window theme under `org.mate.Marco.general`. Pilgrim compares the wallpaper filename, placement and opacity before and after activation. It never needs to read a Codex configuration, copy sign-in credentials, enroll a security baseline, restart a service or reboot. The package manifest helps diagnose accidental changes. It cannot authenticate a compromised machine or substitute for a signed release.

### If interrupted

If only the vendor link was diverted, repeat the same reviewed command. Pilgrim recognizes its own diversion and the exact vendor link, even if creation of the backup link was interrupted. If the complete package is installed but appearance activation stopped, rerun from the same MATE session to finish applying the three settings. Stop on an unexpected identity, changed file, partial package, lock or failed audit. Check `dpkg --audit` in the guest. For a known-good recovery, power off and restore the **entire guest snapshot**, including its desktop account. Removing the package alone leaves the diversion and cannot restore the earlier desktop settings.

The project is licensed under the [GNU Affero General Public License version 3](LICENSE).
