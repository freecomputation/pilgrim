# Gilead · workstation integration

The canonical inputs are in [Trinity](https://github.com/freecomputation/trinity/tree/00f507c49882693c496127346c5d45c7f592025f912a7b1ebb8d0b81de6a7dc4).
[The console guide](https://github.com/freecomputation/trinity/blob/00f507c49882693c496127346c5d45c7f592025f912a7b1ebb8d0b81de6a7dc4/docs/gilead.md)
describes the local diagnostics and step debugger.

This preview embeds the [workstation manifest](assets/gilead/workstation.lock)
and the exact files it names. The Go allowlist fixes the destination and
mode independently. Pilgrim checks each source digest during package
assembly, includes the files in its existing installed manifest and
compares the workstation after installation. A manifest cannot replace
independent release authentication.

The MATE launcher runs `system-console` and opens a simulation.
`system-coordinator session` runs as the signed-in user from a separate
autostart entry. The coordinator keeps a bounded private observation
history. Its automatic recovery is limited to that history. It never
selects a kernel or installs an update. Existing Noqed, release
authentication and the Trisquel recovery entry stay independent.

## Refreshing the embedded inputs

1. Review the exact Trinity and coordinator commits, their tests, source
   licenses, desktop launchers and the full list of package paths.
2. Copy only the manifest and its named sources under `assets/gilead/`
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
