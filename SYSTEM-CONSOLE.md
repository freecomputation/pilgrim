# system-console · workstation integration

This document covers the disposable guest kit. The standalone backend
requires no workstation installation. The canonical inputs are in [Trinity](https://github.com/freecomputation/trinity/tree/a67fdaacbea3457f1c94488d56807557ba3048b762617f9a592132baff0b18c1).
[The console guide](https://github.com/freecomputation/trinity/blob/a67fdaacbea3457f1c94488d56807557ba3048b762617f9a592132baff0b18c1/docs/system-console.md)
describes the local diagnostics and step debugger. The default rehearsal
now starts in an existing Trisquel session. Select the conversion case
explicitly to rehearse this guest experiment.

This preview embeds the [workstation manifest](assets/system-console/workstation.lock)
and all 20 files it names. The Go allowlist fixes the destination and
mode independently. workstation-installer checks each source digest during package
assembly, includes the files in its existing installed manifest and
compares the workstation after installation. A manifest cannot replace
independent release authentication.

The MATE menu opens `system-console` in a simulation. The [desktop guide](https://github.com/freecomputation/trinity/blob/a67fdaacbea3457f1c94488d56807557ba3048b762617f9a592132baff0b18c1/docs/desktop.md)
explains recovery from earlier desktop trials. The package excludes
desktop-hub and desktop-terminal. The MATE panel, wallpaper and terminal
profiles stay under the user's control.

`system-coordinator session` runs as the signed-in user from the only
Trinity autostart entry. The coordinator keeps a bounded private observation
history. Its automatic recovery is limited to that history. It never
selects a kernel or installs an update. Existing security-guardian, release
authentication and the Trisquel recovery entry stay independent.

For the separate [Trinity Core runtime](https://github.com/freecomputation/trinity/blob/a67fdaacbea3457f1c94488d56807557ba3048b762617f9a592132baff0b18c1/docs/core.md),
use the portable build outside this lab. The guest payload omits the
portable user service and management modules. Enabling a second coordinator
for the same account would conflict with the guest's existing writer.

## Refreshing the embedded inputs

1. Review the pinned Trinity and coordinator commits, their tests, source
   licenses, desktop launchers and the full list of package paths.
2. Copy only the manifest and its named sources under `assets/system-console/`
   in the same relative layout. Update the explicit Go allowlist, embed
   directives, tests, preview version and source reference together.
3. In the Trinity checkout run `./master-controller check --installer ../workstation-installer`.
   In this checkout run `GOMAXPROCS=1 make check build`.
4. Inspect the extracted package as a regular user, then test the complete
   offline guest and recovery flow. Keep any earlier approved release
   intact. A different build needs its own review.

The source is a development preview. No existing hardware approval covers
these new bytes. Do not rerun a conversion on an already converted machine
to update it.
