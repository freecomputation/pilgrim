# Verifying the Ecne trial

Development target • Trisquel 12.0 Ecne amd64 with MATE in a disposable, offline QEMU or KVM guest.

## Offline build

Use `make check build` as a regular user on GNU/Linux. For a slower machine, prefix it with `GOMAXPROCS=1`. The test suite uses a synthetic file tree and desktop, a local package built under a restrictive umask, and a pseudoterminal. Install the distribution's `dpkg` and `util-linux` tools in the test environment to exercise the real archive and terminal tests. Check for skips with `go test -count=1 -v ./...`. A second source export built with the same toolchain and Makefile should produce the same `build/pilgrim` bytes.

## Guest acceptance checks

Start from a clean installed Ecne desktop. Keep the original powered-off disk immutable. Create a disposable copy for each destructive test and restore a second copy to prove recovery. Do not attach a personal disk or home folder. Use synthetic data to represent user files and developer settings. Keep all comparisons inside the lab.

Build Noqed independently at the [pinned revision](README.md#automatic-noqed-checks).
Verify its size and digest before use. Place the separate `noqed` and
`pilgrim` executables at the root of a read-only guest kit mounted at
`/opt/trial`, owned by root and mode 0555 or 0755. Do not include enrollment
state. When testing from the kit use `/opt/trial/pilgrim` for the original
copy. The installed Noqed location takes precedence. Run all installation
commands inside the guest only.

| Check | Required observation |
| --- | --- |
| Origin | `/etc/os-release` is the base-files link to `../usr/lib/os-release`. The trial package and its diversion are absent. The package audit is clean. |
| Optional rehearsal | `pilgrim preview` labels every scene. Enter or Ctrl+C restores the terminal. Plain output contains no escapes and no installation claim. |
| Live graphics | Use a maximized UTF-8 MATE Terminal. A single red cue follows consent and any authentication. No cue on refusal, cancellation or a matching rerun. Resize during a drawing and verify the next result remains readable. |
| Output | Compare `--details`, `--still` and `--plain`. Diagnostic output must remain visible. A failed check must never produce a success receipt. |
| Target | From the read-only kit, `/opt/trial/pilgrim init` selects only the guest. A standalone build needs `--trial`. Reject conflicting flags and unknown locations without an explicit target. |
| Cancellation | Run `/opt/trial/pilgrim init` in MATE Terminal. Expect **Make sure you have backed up your files** once. Press Enter at confirmation. The original link remains, no package or diversion appears, and there is no administrator prompt. |
| Noqed | The five kernel readings and verified Noqed report agree. A compliant guest skips repair. Test low readings only in the Go fixtures. Never lower a live setting. |
| Refusal | On another clean copy, omit the bundle or use different bytes. Expect a hold before authentication or any package or appearance changes. |
| Conversion | Repeat and confirm once in the guest. No separate plan or verify command is needed to complete conversion. Check that the terminal displays actual package output and waits for verification before the film and final message. |
| Preservation | Compare the wallpaper filename, placement and opacity, synthetic user files, existing package states, and hashes of readable boot, APT and AppArmor files. Include `/etc/fstab` and `/usr/lib/os-release`. Only the new package should change the inventory. |
| Appearance | Check active and inactive window borders, panel icon, GTK appearance, Workbench launch, and the original background. |
| Gilead | In the guest, open Gilead. Run `system-console simulate all`. Verify all cases pass. Compare an original trace with a disconnected wire. |
| Startup | Sign into MATE again. Check `system-coordinator status` and `system-coordinator history`. Stop the guest and verify a complete restoration. Confirm other desktops did not start the coordinator. |
| Verification | Run `pilgrim verify` from the installed package and the original reviewed copy. Compare `/usr/bin/pilgrim` with the original executable. Run `dpkg --audit`. |
| Repeat | A second matching invocation should report verification, skip sudo and leave no package staging directory. |
| Restart | Power off, start the same guest disk, sign into MATE and repeat verification, preservation and launcher checks. |
| Recovery | Power off and start from the known-good snapshot. Repeat the origin and appearance checks. |

Use the plain transcript to verify the six stages in order, INSPECT,
NOQED, PACKAGE, INSTALL, DESKTOP and VERIFY. On the animated path, check
the ordinary package output between the drawings. A coordinator conflict during repair, source change, missing
value or failed readback must prevent the next change. Test positive repair
and these failure states using `go test -count=1 -run Noqed ./...`.

## Interruption cases

Run these only in separate disposable guests. The [dpkg-divert manual](https://manpages.debian.org/trixie/dpkg/dpkg-divert.1.en.html) describes why an Essential package's file must stay available during diversion. The test fixture can reproduce the state after just the first registration operation, without cutting power to a package manager.

| State | Expected behavior |
| --- | --- |
| Diversion registered, original link present, backup absent | The original identity is readable. A confirmed retry creates only the missing backup link and installs the package. |
| Original and backup links present, package absent | A confirmed retry installs the package without another diversion or link operation. |
| Package verified, an appearance key still at its old value | With compliant runtime settings a confirmed retry sets only missing appearance values and needs no sudo. |
| Wrong owner, incompatible package, custom identity, altered payload, or unexpected link | Stop. Do not certify, overwrite or silently repair the installation. |
| Package removed manually | A saved link, the diversion and desktop choices can remain. Restore the complete guest snapshot. |

The trial leaves vendor compatibility fields in place. A successful result covers only this workstation package and session. It does not qualify an installation on hardware, test updates, prove full-disk encryption or verify the trustworthiness of the running kernel.
