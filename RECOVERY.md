# Trinity GNU/Linux · X200 recovery

This guide applies to the Ecne amd64 workstation conversion. Keep a copy
with the exact approved release manifest and the **offline** system backup.
A Git clone restores source code. It cannot recover the installed OS,
personal files, passphrases, desktop settings or machine-specific trust records.

## Undo only a desktop trial

If an earlier preview changed MATE, follow the
[desktop restoration guide](https://github.com/freecomputation/trinity/blob/main/docs/desktop.md)
in your existing account. This separate operation leaves the workstation
package, identity, boot files and security services in place. A full system
restore is unnecessary for a theme or panel change.

## Before the first conversion

1. Save work and stop other package operations. Make a current independent
   offline backup of the installed system, including boot and system files,
   the package database, home directories and private machine state. Keep
   needed decryption material separately. Never upload these to GitHub.
2. Restore a sample file to a separate location and compare its contents
   with the original. Verify that the backup includes the development tree,
   any uncommitted work, local configuration and the original desktop.
3. Boot the rescue medium on this X200. Test the keyboard, local console,
   access to the encrypted system and the backup, and the restore procedure
   on a separate disposable target. Confirm the original Trisquel boot
   still works. Record the tested restore steps and exact release digest
   offline. Keep the backup disconnected during conversion.
4. Have the maintainer verify the release and recovery record for that
   digest. If any check is missing, stop here. workstation-installer cannot establish
   from the running OS that a physical backup is recoverable.

## If interrupted

Stop on a signature failure, unexpected diversion, changed files, partial
package, unreadable setting or failed audit. Do not reboot automatically,
force package work, reset security-guardian references or change boot policy. Keep the
working local console. Save new work separately before restoring a backup.

Use the original authenticated workstation-installer to inspect the plan. A registered
Trinity diversion with the original vendor link still present can resume
after review. A complete matching installation can finish its three MATE
settings. Do not retry an unknown state. Package removal alone can leave
the diversion and desktop settings behind.

## Restore Trisquel

Use the independently tested rescue boot and restore procedure for the
same machine. Confirm source, destination and backup date at the console.
Restore the matched system, boot, package database and home state together.
Use the previous known-good Trisquel boot and sign in locally. Check the
original desktop and wallpaper, the development files and a sample backup
checksum. Verify the original identity link, package audit, networking,
AppArmor and security-guardian state against the pre-conversion records. Investigate
differences without enrolling again or replacing trusted references.

If recovery is uncertain, keep the backup intact and seek operator review.
workstation-installer has no disk restore, repartition, firmware, or boot selection command.
