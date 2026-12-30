// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"flag"
	"fmt"
	"os"
)

const version = "0.1~trial2+x200.4"

func run(args []string) int {
	action := "plan"
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		action = args[0]
		args = args[1:]
	}
	opts := flag.NewFlagSet("pilgrim", flag.ContinueOnError)
	testGuest := opts.Bool("trial", false, "allow init only in a disposable QEMU guest")
	hardware := opts.Bool("x200", false, "check the physical X200 or use its approved release")
	plain := opts.Bool("plain", false, "plain text, no terminal control sequences")
	still := opts.Bool("still", false, "color without motion")
	details := opts.Bool("details", false, "show technical drawings and readings during preview or init")
	graphics := opts.String("graphics", "auto", "film renderer (auto, cells or kitty)")
	opts.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage  workstation-installer plan [--x200] [options]\n       workstation-installer [preview|verify|welcome|version] [options]\n       workstation-installer init [--trial | --x200] [options]\n       workstation-installer candidate --x200")
		fmt.Fprintln(os.Stderr, "A prepared kit selects its target. Other builds need --trial or --x200.")
		opts.PrintDefaults()
	}
	if err := opts.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if action == "init" {
		if path, err := os.Executable(); err == nil {
			*testGuest, *hardware = initTarget(opts, path, *testGuest, *hardware)
		}
	}
	if opts.NArg() != 0 || !validTarget(action, *testGuest, *hardware) || (*details && action != "init" && action != "preview") || (*graphics != "auto" && *graphics != "cells" && *graphics != "kitty") {
		opts.Usage()
		return 2
	}
	t := terminal(*plain, *still)
	t.details = *details
	switch action {
	case "candidate":
		if os.Getuid() == 0 || os.Getuid() != os.Geteuid() {
			t.say(hold, "Candidate", "Build as your ordinary user.")
			return 1
		}
		files, err := runningFiles()
		if err != nil {
			t.say(hold, "Candidate", "Cannot read the running executable.")
			return 1
		}
		dir, err := buildCandidate("build", files)
		if err != nil {
			t.say(hold, "Candidate", "Could not stage the unsigned candidate under build/.")
			return 1
		}
		fmt.Println("Unsigned X200 candidate in", dir)
		fmt.Println("For offline review only. No signing, installation or system changes.")
	case "init":
		if *hardware {
			return x200(t, *graphics, true)
		}
		if err := trial(t, *graphics); err != nil {
			t.say(hold, "Trial", err.Error())
			return 1
		}
	case "verify":
		if err := verify(t); err != nil {
			t.say(hold, "Verify", err.Error())
			return 1
		}
	case "welcome":
		if err := workbench(t); err != nil {
			return 1
		}
	case "version":
		fmt.Println("Trinity GNU/Linux  /  Pilgrim " + version)
	case "preview":
		hadMotion := t.motion
		if err := t.film(true, *graphics); err != nil {
			fmt.Fprintln(os.Stderr, "Cannot draw the film on this terminal.")
			return 1
		}
		t.motion = false
		if !hadMotion && t.rich {
			t.rehearsalNotes()
		}
		t.preview()
	case "plan":
		guest := trialGuest()
		if *hardware || (!guest && readSmall("/sys/class/dmi/id/product_version") == x200Model) {
			return x200(t, *graphics, false)
		}
		fmt.Println("PILGRIM  /  TRINITY GNU/Linux  /  IN-PLACE READINESS")
		r, _ := readiness(guest)
		if !guest {
			r = append(r, finding{hold, "Init", "Only the physical X200 and disposable QEMU or KVM guests are supported."})
		}
		displayReport(t, r)
		fmt.Println("Read-only assessment. No files or settings changed.")
		if r.blocked() {
			return 1
		}
	default:
		opts.Usage()
		return 2
	}
	return 0
}

// Only a kit at its established path has a default for init. An explicit
// flag, including --trial=false, always takes precedence. The existing
// guest and X200 checks and interactive confirmations still run in full.
func initTarget(opts *flag.FlagSet, path string, guest, hardware bool) (bool, bool) {
	explicit := false
	opts.Visit(func(f *flag.Flag) {
		if f.Name == "trial" || f.Name == "x200" {
			explicit = true
		}
	})
	if explicit {
		return guest, hardware
	}
	return path == "/opt/trial/pilgrim", path == kitProgram
}

func validTarget(action string, guest, hardware bool) bool {
	switch action {
	case "init":
		return guest != hardware
	case "plan":
		return !guest
	case "candidate":
		return hardware && !guest
	default:
		return !guest && !hardware
	}
}
func main() { os.Exit(run(os.Args[1:])) }
