# system-console · workstation integration

The canonical inputs are in [Trinity](https://github.com/freecomputation/trinity/tree/e180f71bfbffab4fc1c34f222fca9056aeaca24eedf6df485a5ed9825f58b467).
[The console guide](https://github.com/freecomputation/trinity/blob/e180f71bfbffab4fc1c34f222fca9056aeaca24eedf6df485a5ed9825f58b467/docs/system-console.md)
describes the local diagnostics and step debugger.

This preview embeds the [workstation manifest](assets/system-console/workstation.lock)
and all 33 files it names. The Go allowlist fixes the destination and
mode independently. workstation-installer checks each source digest during package
assembly, includes the files in its existing installed manifest and
compares the workstation after installation. A manifest cannot replace
independent release authentication.

The MATE menu opens `system-console` in a simulation. The [desktop guide](https://github.com/freecomputation/trinity/blob/e180f71bfbffab4fc1c34f222fca9056aeaca24eedf6df485a5ed9825f58b467/docs/desktop.md)
explains the `desktop-hub` launcher and the `desktop-terminal` wallpaper.
The MATE-only `desktop-session` entry starts `desktop-hub --session` as
the desktop user. It joins the panel and hands control to the wallpaper.
One interactive Bash starts in the home directory beside the locally
drawn observatory. The panel's notification area can display the three
shell states. Keyboard input requires
focus. The wallpaper preserves MATE's saved background. The installer
recognizes the three exact palette names derived from the packaged theme.
The desktop shell and the default MATE Terminal profile use the same
16 ANSI colors when those profile settings are writable. The hub keeps
their previous values for rollback. Recheck the palette names against
the embedded assets after a theme change.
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
