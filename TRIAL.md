# Verifying the Ecne trial

Development target • Trisquel 12.0 Ecne amd64 with MATE in a disposable, offline QEMU or KVM guest.

## Offline build

Use `make check build` as a regular user on GNU/Linux. For a slower machine, prefix it with `GOMAXPROCS=1`. The test suite uses a synthetic file tree and desktop, a local package built under a restrictive umask, and a pseudoterminal. Install the distribution's `dpkg` and `util-linux` tools in the test environment to exercise the real archive and terminal tests. Check for skips with `go test -count=1 -v ./...`. A second source export built with the same toolchain and Makefile should produce the same `build/workstation-installer` bytes.

## Guest acceptance checks

Start from a clean installed Ecne desktop with the [package dependencies](README.md#initialize-a-disposable-guest). Keep the original powered-off disk immutable. Create a disposable copy for each destructive test and restore a second copy to prove recovery. Do not attach a personal disk or home folder. Use synthetic data to represent user files and developer settings. Keep all comparisons inside the lab.

Build security-guardian independently at the [pinned revision](README.md#automatic-security-guardian-checks).
Verify its size and digest before use. Place the separate `security-guardian` and
`workstation-installer` executables at the root of a read-only guest kit mounted at
`/opt/trial`, owned by root and mode 0555 or 0755. Do not include enrollment
state. When testing from the kit use `/opt/trial/workstation-installer` for the original
copy. The installed security-guardian location takes precedence. Run all installation
commands inside the guest only.

| Check | Required observation |
| --- | --- |
| Origin | `/etc/os-release` is the base-files link to `../usr/lib/os-release`. The trial package and its diversion are absent. The package audit is clean. |
| Preview | Compare `workstation-installer preview` with `workstation-installer preview --details`. Both print all six stages and one backup warning without prompts, escape sequences or success claims. |
| Output | Check the live record in MATE Terminal. Prompt text and diagnostic output remain visible. Each stage reports completion only after the corresponding operation succeeds. |
| Target | From the read-only kit, `/opt/trial/workstation-installer init` selects only the guest. A standalone build needs `--trial`. Reject conflicting flags and unknown locations without an explicit target. |
| Cancellation | Run `/opt/trial/workstation-installer init` in MATE Terminal. Expect **Make sure you have backed up your files** once. Press Enter at confirmation. The original link remains, no package or diversion appears, and there is no administrator prompt. |
| security-guardian | The five kernel readings and verified security-guardian report agree. A compliant guest skips repair. Test low readings only in the Go fixtures. Never lower a live setting. |
| Refusal | On another clean copy, omit the bundle or use different bytes. Expect a hold before authentication or any package or appearance changes. |
| Conversion | Repeat and confirm once in the guest. No separate plan or verify command is needed to complete conversion. Check that the terminal displays actual package output and waits for verification before printing the final message. |
| Preservation | Compare the wallpaper filename, placement and opacity, synthetic user files, existing package states, and hashes of readable boot, APT and AppArmor files. Include `/etc/fstab` and `/usr/lib/os-release`. Only the new package should change the inventory. |
| Appearance | Check active and inactive window borders, panel icon, GTK appearance, workstation-installer launch, keyboard focus, disabled text, Caja navigation and the original background. Check that Morning Ridge appears as an optional background. |
| desktop-hub | Combine `research + write` and check launch order, missing applications and keyboard navigation. Try `desk --plan files + write`. With Wnck, test window reuse, Alt+Enter and Alt+Backspace. Verify one hub launcher, all previous applets and three numbered shells in the bottom notification area when XEmbed is available. Start with a custom panel background and confirm its restoration after trial expiry. |
| Palettes | Try `desktop-hub --preview blue`. Check automatic restoration after 30 seconds without terminating the preview shell. Keep each available palette and verify matching GTK, icon and window settings. Confirm a mixed set fails verification. Compare MATE Terminal and desktop Bash ANSI colors. Check restoration on timeout, a locked terminal palette and an unrelated profile. |
| desktop-terminal | Run `desktop-terminal --check`. Verify one shell starts at MATE login without stealing input. Test Ctrl+Shift+Enter in a nested directory, Ctrl+Shift+S for split panes, Ctrl+Shift+I for plain Bash and Ctrl+Shift+T for graphite, paper and navy. Check Ctrl+Shift+P for applications and Files here, and Ctrl+Shift+G for the gauge and timeline. Check focus loss, search and panel access. Confirm `desktop-terminal --stop` refuses while a shell runs. Exit the shells and repeat to restore Caja. |
| system-console | In the guest, open system-console. Run `system-console simulate all`. Verify all cases pass. Compare an original trace with a disconnected wire. |
| Startup | Sign into MATE again. Check `system-coordinator status` and `system-coordinator history`. Stop the guest and verify a complete restoration. Confirm other desktops did not start the coordinator or the terminal wallpaper. |
| Verification | Run `workstation-installer verify` from the installed package and the original reviewed copy. Compare `/usr/bin/workstation-installer` with the original executable. Run `dpkg --audit`. |
| Repeat | A second matching invocation should report verification, skip sudo and leave no package staging directory. |
| Restart | Power off, start the same guest disk, sign into MATE and repeat verification, preservation and launcher checks. |
| Recovery | Power off and start from the known-good snapshot. Repeat the origin and appearance checks. |

Use the transcript to verify the stages in order on a fresh conversion.
Expect `inspect`, `security-guardian`, `package`, `install`, `desktop` and `verify`.
A coordinator conflict during repair, source change, missing value or failed
readback must prevent the next change. Exercise repair and refusal fixtures
with `go test -count=1 -run TestGuardian ./...`.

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
