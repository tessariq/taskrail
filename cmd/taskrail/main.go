package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/tessariq/taskrail/internal/taskrail"
)

func main() {
	usePhysicalDirectory()
	cmd := newRootCmd(os.Args[1:])
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd.SetContext(ctx)
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// usePhysicalDirectory makes a relative argument such as ../result.json name what
// it names to the shell. Go resolves it against PWD, so in a repository entered
// through a symlink ".." would be the directory that holds the link (T-557). In one
// entered in another letter case, reported paths would have that case (T-576).
// Programs that Taskrail starts inherit the same PWD from every entry.
func usePhysicalDirectory() {
	dir, err := os.Getwd()
	if err != nil || dir != os.Getenv("PWD") {
		return // PWD is unset, stale, or not what Go reads, as on Windows.
	}
	if physical, err := taskrail.ResolveDirectory(dir); err == nil {
		_ = os.Setenv("PWD", physical)
	}
}
