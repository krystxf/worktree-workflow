package main

import (
	"os"

	"github.com/krystof/worktree-workflow/internal/cmd"
	"github.com/krystof/worktree-workflow/internal/tty"
)

func main() {
	tty.DiscardLateColorReply()

	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
