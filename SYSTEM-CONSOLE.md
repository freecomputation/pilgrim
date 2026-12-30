# system-console · workstation integration

The canonical inputs are in [Trinity](https://github.com/freecomputation/trinity/tree/cbdd11c6931ab333d2eb4c58146d648bd77c7994e1b947932d6240743c2a0312).
[The console guide](https://github.com/freecomputation/trinity/blob/cbdd11c6931ab333d2eb4c58146d648bd77c7994e1b947932d6240743c2a0312/docs/system-console.md)
describes the local diagnostics and step debugger.

This preview embeds the [workstation manifest](assets/system-console/workstation.lock)
and all 29 files it names. The Go allowlist fixes the destination and
mode independently. workstation-installer checks each source digest during package
assembly, includes the files in its existing installed manifest and
compares the workstation after installation. A manifest cannot replace
independent release authentication.

The MATE menu opens `system-console` in a simulation. The [desktop guide](https://github.com/freecomputation/trinity/blob/cbdd11c6931ab333d2eb4c58146d648bd77c7994e1b947932d6240743c2a0312/docs/desktop.md)
explains the `desktop-hub` launcher and the `desktop-terminal` wallpaper.
Both run as the current desktop user on request. Bash starts only when
the user activates a shell. The wallpaper preserves MATE's saved background.
`system-coordinator session` runs as the signed-in user from a separate
autostart entry. The coordinator keeps a bounded private observation
history. Its automatic recovery is limited to that history. It never
selects a kernel or installs an update. Existing security-guardian, release
authentication and the Trisquel recovery entry stay independent.

## Refreshing the embedded inputs

1. Review the pinned Trinity, coordinator and desktop-terminal commits, their tests, source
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
