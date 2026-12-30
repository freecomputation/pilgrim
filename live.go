// SPDX-License-Identifier: AGPL-3.0-only
package main

// Emit fixed descriptions only. The package tools retain their own
// terminal and output. Never copy the guest's temporary paths or arguments.
func (t *term) packageSteps(admin adminCommand) adminCommand {
	return func(exe string, args ...string) error {
		what := "Install the workstation package"
		switch exe {
		case "/usr/bin/dpkg-divert":
			what = "Register the identity diversion without renaming the original"
		case "/usr/bin/ln":
			what = "Save the vendor link at " + previousIdentity
		}
		t.say(note, "Package", what)
		if err := admin(exe, args...); err != nil {
			return err
		}
		t.say(okLevel, "Package", what+"  /  done")
		return nil
	}
}
