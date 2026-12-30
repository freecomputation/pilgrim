// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"flag"
	"fmt"
	"os"
)

const version = "0.1~trial1"

func run(args []string) int {
	action := "plan"
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		action = args[0]
		args = args[1:]
	}
	opts := flag.NewFlagSet("pilgrim", flag.ContinueOnError)
	plain := opts.Bool("plain", false, "plain text, no terminal control sequences")
	still := opts.Bool("still", false, "color without motion")
	opts.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage  pilgrim [plan|preview|version] [--plain] [--still]")
		opts.PrintDefaults()
	}
	if err := opts.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if opts.NArg() != 0 {
		opts.Usage()
		return 2
	}
	t := terminal(*plain, *still)
	switch action {
	case "version":
		fmt.Println("Trinity GNU/Linux  /  Pilgrim " + version)
	case "preview":
		t.preview()
	case "plan":
		fmt.Println("PILGRIM  /  TRINITY GNU/Linux  /  IN-PLACE READINESS")
		r := inspect()
		for _, f := range r {
			t.say(f.level, f.area, f.text)
		}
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
