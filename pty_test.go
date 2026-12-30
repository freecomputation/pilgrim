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

// Feed one key only after the first frame reaches the virtual terminal.
// Retain a bounded transcript and never read from the operator's terminal.
type previewTerminal struct {
	transcript bytes.Buffer
	key        byte
	input      *os.File
	sent       bool
}

func (p *previewTerminal) Write(b []byte) (int, error) {
	if p.transcript.Len() < 1<<20 {
		p.transcript.Write(b)
	}
	if !p.sent && bytes.Contains(p.transcript.Bytes(), []byte("\033[48;2;")) {
		p.sent = true
		if _, err := p.input.Write([]byte{p.key}); err != nil {
			return 0, err
		}
	}
	return len(b), nil
}

func TestPreviewPTY(t *testing.T) {
	if os.Getenv("PILGRIM_PREVIEW_HELPER") == "1" {
		if run([]string{"preview", "--graphics", "cells"}) != 0 {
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
	for _, tt := range []struct {
		name string
		key  byte
	}{{"Enter", '\n'}, {"interrupt", 3}} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			in, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			defer w.Close()
			session := &previewTerminal{key: tt.key, input: w}
			// The executable path is an argument in a quoted environment
			// variable. No user input is interpolated into the command.
			const helper = `stty rows 28 cols 92 && exec "$PILGRIM_TEST_BINARY" -test.run '^TestPreviewPTY$'`
			cmd := exec.CommandContext(ctx, "/usr/bin/script", "-qefc", helper, "/dev/null")
			cmd.Env = []string{"PATH=/usr/bin:/bin", "SHELL=/bin/sh", "LC_ALL=C.UTF-8", "TERM=xterm-256color", "COLORTERM=truecolor", "PILGRIM_PREVIEW_HELPER=1", "PILGRIM_TEST_BINARY=" + exe}
			cmd.WaitDelay = time.Second
			cmd.Stdin = in
			cmd.Stdout = session
			if err := cmd.Run(); err != nil {
				t.Fatalf("pseudo-terminal failed (%d bytes): %v", session.transcript.Len(), err)
			}
			out := session.transcript.Bytes()
			if !session.sent || bytes.Contains(out, []byte(success)) {
				t.Fatal("no frame, or a false confirmation")
			}
			for _, seq := range []string{"\033[?1049h", "\033[?25l", "\033[?25h", "\033[?1049l", "Rehearsal complete."} {
				if bytes.Count(out, []byte(seq)) != 1 {
					t.Errorf("expected one %q", seq)
				}
			}
		})
	}
}
