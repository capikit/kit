// Command check-private looks for personal or server data in what a change adds,
// and fails when it finds some: check-private.sh, beside this file, says what.
// It needs sh and git, and runs in the folder of the repository.
//
//	go run github.com/capikit/kit/cmd/check-private origin/main HEAD
//	go run github.com/capikit/kit/cmd/check-private all HEAD   # every commit there is:
//	                                                           # before the first push
package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
)

//go:embed check-private.sh
var script string

func main() {
	cmd := exec.Command("sh", append([]string{"-c", script, "check-private"}, os.Args[1:]...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "check-private:", err)
		os.Exit(1)
	}
}
