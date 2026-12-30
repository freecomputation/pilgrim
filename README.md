# Pilgrim · Trinity GNU/Linux in place

Pilgrim is the installer for [Trinity GNU/Linux](https://github.com/freecomputation/trinity),
an in-place distribution built on an existing Trisquel 12 Ecne amd64 system.
The aim is to preserve the desktop account, wallpaper, applications, local
security settings, data and a supported recovery kernel. The installation
path should need no USB installer. Keep an independent recovery route.

## Try the read-only preview

From a reviewed source checkout, use your ordinary desktop account.

```sh
./pilgrim plan
./pilgrim preview
```

The equivalent commands in Trinity are `./trinityctl plan` and
`./trinityctl preview`. No downloads, administrator prompt or telemetry are
involved. The preview draws the Trinity seal in a UTF-8 terminal. Choose
`--still` for color without animation or `--plain` for plain ASCII. Pipes,
dumb terminals and `NO_COLOR` use plain text. To disable motion for future
runs, set `TRINITY_REDUCE_MOTION=1`.

A HOLD identifies a prerequisite for a specific stage. WARN means evidence
is missing or needs attention. NOTE describes the scope. An OK observation
does not certify a machine. The plan returns 1 for a hold and 0 otherwise.
A development source copy can be incomplete. Check the available actions
with `./pilgrim --help`. Never run the checkout as root.

The assessment checks the installed release, package database, amount of
free space, memory, battery and AC information, local KVM access and the
kernel's thermal readings. Thermal limits come from each zone's reported
[trip points](https://docs.kernel.org/driver-api/thermal/sysfs-api.html).
[Power readings](https://docs.kernel.org/power/power_supply_class.html)
exclude peripheral batteries. For this preview a battery at or below 20%
without a supply, a reached thermal limit, less than 128 MiB of available
memory, or less than 64 MiB and 128 free file entries for the personal
stages are reasons to wait. These are project precautions for a small
installation. A full package transaction needs its own space estimate.

Visible LUKS devices under root and home give partial evidence. The check
cannot establish swap, boot, backup or recovery-key protection. It never
prints volume identifiers. Preserve existing encryption. Never reformat a
working volume during conversion.

## Intended stages

1. Inspect the current installation and show the owner what would change.
2. Bring up the personal tools and a reversible MATE appearance, retaining
   the current wallpaper. Keep desktop choices separate from system policy.
3. Resolve development tools and supported updates from authenticated
   Trisquel main. Review the transaction, reject unexpected removal or
   replacement and verify the resulting package state. Guix and guest
   workloads have separate resource and service considerations.
4. Verify the distribution identity, ordinary applications, security checks,
   fallback kernel and recovery route before announcing system completion.
   The user decides when to reboot. Kernel promotion, disk changes, signing
   and Noqed enrollment require independent decisions.

This draft includes the read-only checks and rehearsal. It is not a
production release or an FSF-endorsed distribution. Never install an unsigned
system preview on a daily-use computer.

## Source recovery

Use a trusted second computer and the commit identifier from a verified
checkpoint. The development branches can be retrieved independently.

```sh
git clone --branch x200/pilgrim https://github.com/freecomputation/pilgrim.git pilgrim-source
git clone --branch x200/p3-ecne https://github.com/freecomputation/trinity.git trinity-source
git -C pilgrim-source rev-parse HEAD
git -C trinity-source rev-parse HEAD
```

Compare the output with the saved checkpoint before using the code. Use
a fresh directory for each copy. Run `make check` inside it as an ordinary
user. Both projects are covered by GNU AGPL version 3. Keep machine-specific
state, keys and backups out of Git. Source recovery cannot recover an
encrypted disk, a lost passphrase, personal files or a bootloader. Test
a separate offline backup, a working local console and a bootable rescue
environment before system-level work.
