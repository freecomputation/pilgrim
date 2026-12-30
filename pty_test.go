// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

// The preview must finish even when no key is sent to the terminal.
func TestPreviewPTY(t *testing.T) {
	if os.Getenv("INSTALLER_PREVIEW_HELPER") == "1" {
		if run([]string{"preview", "--details"}) != 0 {
			t.Fatal("preview failed")
		}
		return
	}
	if _, err := os.Stat("/usr/bin/script"); os.IsNotExist(err) {
		t.Skip("util-linux script unavailable")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer w.Close()
	const helper = `stty rows 24 cols 80 && exec "$INSTALLER_TEST_BINARY" -test.run '^TestPreviewPTY$'`
	cmd := exec.CommandContext(ctx, "/usr/bin/script", "-qefc", helper, "/dev/null")
	cmd.Env = []string{"PATH=/usr/bin:/bin", "SHELL=/bin/sh", "LC_ALL=C.UTF-8", "TERM=xterm-256color", "INSTALLER_PREVIEW_HELPER=1", "INSTALLER_TEST_BINARY=" + exe}
	cmd.WaitDelay = time.Second
	cmd.Stdin = in
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte(success)) || bytes.Contains(out, []byte{27}) || !bytes.Contains(out, []byte("PREVIEW ONLY")) || !bytes.Contains(out, []byte("06/06 verify")) {
		t.Fatal("unexpected preview output")
	}
}
