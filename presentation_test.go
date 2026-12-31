// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestTechnicalPreview(t *testing.T) {
	for _, details := range []bool{false, true} {
		var out bytes.Buffer
		display := term{out: &out, details: details}
		if err := display.preview(); err != nil {
			t.Fatal(err)
		}
		first := out.String()
		out.Reset()
		if err := display.preview(); err != nil || out.String() != first {
			t.Fatal("unstable preview", err)
		}
		if !strings.Contains(first, "PREVIEW ONLY") || strings.Contains(first, success) || strings.ContainsAny(first, "\x1b\r") {
			t.Fatal("unexpected terminal state or success claim")
		}
		if !strings.Contains(first, "MATE themes and wallpaper are unchanged") || strings.Contains(first, "desktop-terminal") || strings.Contains(first, "desktop-hub") {
			t.Fatal("preview does not describe the native MATE desktop")
		}
		if strings.Count(first, "Make sure you have backed up your files") != 1 {
			t.Fatal("backup warning")
		}
		if strings.Contains(first, guardianDigest) != details {
			t.Fatal("details selection")
		}
		if !strings.Contains(first, "Recovery") || !strings.Contains(first, "workstation-installer verify") {
			t.Fatal("no recovery or verification")
		}
		pos := -1
		for i, stage := range stages {
			s := fmt.Sprintf("%02d/%02d %s", i+1, len(stages), stage)
			n := strings.Index(first, s)
			if n <= pos || strings.Count(first, s) != 1 {
				t.Fatal("stage order", stage)
			}
			pos = n
		}
		for _, rule := range runtimeControls {
			if strings.Contains(first, strings.ReplaceAll(rule.path, "/", ".")) != details {
				t.Fatal("control detail", rule.path)
			}
		}
	}
}

type incompleteWriter struct{}

func (incompleteWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestPreviewReportsOutputFailure(t *testing.T) {
	if err := (&term{out: incompleteWriter{}}).preview(); err != io.ErrShortWrite {
		t.Fatalf("expected short write, got %v", err)
	}
}

func TestStageReceiptsFollowActualSuccess(t *testing.T) {
	for i := range stages {
		for _, fail := range []bool{false, true} {
			var out bytes.Buffer
			display := term{out: &out}
			sentinel := errors.New("stopped")
			calls := 0
			err := display.follow(i, func() error {
				calls++
				if !strings.Contains(out.String(), stages[i]) || strings.Contains(out.String(), okLevel) {
					t.Fatal("premature receipt")
				}
				if fail {
					return sentinel
				}
				return nil
			})
			if calls != 1 || (err == sentinel) != fail || (err == nil) == fail {
				t.Fatal("operation result", i, err)
			}
			if strings.Contains(out.String(), display.evidence(i)) == fail || strings.ContainsAny(out.String(), "\r\x1b") {
				t.Fatal("misleading output", i)
			}
		}
	}
}

func TestMeasurementsDoNotPrintPayload(t *testing.T) {
	var out bytes.Buffer
	profile := protection{source: "private-marker", values: runtimeValues{2, 1, 1, 2, 1}}
	files := fixtureFiles(t)
	display := term{out: &out, details: true, facts: measured(files, profile)}
	display.showPlan()
	s := out.String()
	if len(display.facts.manifest) != 64 || !strings.Contains(s, display.facts.manifest) || !strings.Contains(s, "kernel.randomize_va_space") || strings.Contains(s, "private-marker") {
		t.Fatal("invalid evidence")
	}
}

func TestTechnicalOptionsCannotAuthorize(t *testing.T) {
	for _, args := range [][]string{{"init", "--details"}, {"init", "--x200", "--trial", "--details"}, {"plan", "--details"}, {"candidate", "--x200", "--details"}, {"preview", "--x200"}, {"preview", "--trial"}} {
		if run(args) != 2 {
			t.Fatal("unexpected authorization", args)
		}
	}
}

func TestEarlierInstallBlocksMediaFallback(t *testing.T) {
	for _, marker := range previousGuardianLayout {
		root := t.TempDir()
		ref, _ := referenceFixture(t, root, mediaGuardian)
		referenceFixture(t, root, marker)
		if _, err := ref.locate(root); err != errGuardianPrevious {
			t.Fatal("accepted earlier layout", marker, err)
		}
	}
}
