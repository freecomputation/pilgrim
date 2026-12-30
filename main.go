// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"flag"
	"fmt"
	"os"
)

const version = "0.1~trial2"

func run(args []string) int {
	action := "plan"
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		action = args[0]
		args = args[1:]
	}
	opts := flag.NewFlagSet("pilgrim", flag.ContinueOnError)
	testGuest := opts.Bool("trial", false, "allow init only in a disposable QEMU guest")
	plain := opts.Bool("plain", false, "plain text, no terminal control sequences")
	still := opts.Bool("still", false, "color without motion")
	graphics := opts.String("graphics", "auto", "film renderer (auto, cells or kitty)")
	opts.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage  pilgrim [plan|preview|verify|welcome|version] [options]\n       pilgrim init --trial [options]")
		opts.PrintDefaults()
	}
	if err := opts.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if opts.NArg() != 0 || (action == "init") != *testGuest || (*graphics != "auto" && *graphics != "cells" && *graphics != "kitty") {
		opts.Usage()
		return 2
	}
	t := terminal(*plain, *still)
	switch action {
	case "init":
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
		if err := t.film(true, *graphics); err != nil {
			fmt.Fprintln(os.Stderr, "Cannot draw the film on this terminal.")
			return 1
		}
		t.motion = false
		t.preview()
	case "plan":
		fmt.Println("PILGRIM  /  TRINITY GNU/Linux  /  IN-PLACE READINESS")
		r, _ := readiness(trialGuest())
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
func main() { os.Exit(run(os.Args[1:])) }
