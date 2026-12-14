package launcher

import (
	"context"
	"fmt"
	"os"

	"github.com/kdlbs/kandev/apps/backend/internal/launcher/cli"
	"github.com/kdlbs/kandev/apps/backend/internal/launcher/remote"
)

type BuildInfo struct {
	Version   string
	Commit    string
	BuildTime string
}

func Run(args []string, build BuildInfo) int {
	if len(args) > 0 && args[0] == "remote" {
		return remote.Run(args[1:], os.Stdout, os.Stderr, os.Getenv)
	}
	if len(args) > 0 && args[0] == "service" {
		return runService(args[1:], build)
	}
	if len(args) > 0 && args[0] == "maintenance" {
		return runMaintenance(args[1:], build)
	}
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 2
	}
	build.Version = normalizedBuildVersion(build.Version)
	if opts.ShowVersion {
		if opts.VersionJSON {
			ignoreBrokenPipeSignal()
			return printVersionJSON(os.Stdout, os.Stderr, build)
		}
		fmt.Println(build.Version)
		return 0
	}
	if opts.ShowHelp {
		fmt.Print(cli.Help())
		return 0
	}
	// Root context for the launcher process; bounds the backend health probe so
	// an unresponsive backend cannot hang the launcher indefinitely.
	ctx := context.Background()
	switch opts.Command {
	case CommandStart:
		return runStart(ctx, opts, build)
	case CommandRun:
		return runInstalled(ctx, opts, build)
	case CommandDev:
		return runDev(ctx, opts, build)
	}
	fmt.Fprintf(os.Stderr, "[kandev] native launcher command %q is not implemented yet\n", opts.Command)
	return 1
}
