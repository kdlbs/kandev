package remote

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
)

func runWorkspaces(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote workspaces list|create|get|update|delete")
	}
	switch args[0] {
	case listCommand:
		return runWorkspacesList(args[1:], stdout, stderr, getenv)
	case createCommand:
		return runWorkspaceCreate(args[1:], stdout, stderr, getenv)
	case getCommand:
		return runWorkspaceGet(args[1:], stdout, stderr, getenv)
	case updateCommand:
		return runWorkspaceUpdate(args[1:], stdout, stderr, getenv)
	case deleteCommand:
		return runWorkspaceDelete(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown workspaces command %q", args[0]))
	}
}

func newWorkspaceIDFlags(name string) (*flag.FlagSet, *string) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("id", "", "workspace ID")
	return flags, workspace
}

func parseWorkspaceID(flags *flag.FlagSet, args []string, workspace *string, usage string, stderr io.Writer) bool {
	if err := flags.Parse(args); err != nil || *workspace == "" || flags.NArg() != 0 {
		usageError(stderr, usage)
		return false
	}
	return true
}

func runWorkspaceCreate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("workspaces create", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	bodyPath := flags.String("body-file", "", "JSON workspace request file")
	const usage = "usage: kandev remote workspaces create --body-file PATH"
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return usageError(stderr, usage)
	}
	body, ok := jsonBodyFromFile[apiv1.CreateWorkspaceJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.CreateWorkspaceWithBody(context.Background(), jsonContentType, body)
	return ctx.finish(response, err)
}

func runWorkspaceGet(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace := newWorkspaceIDFlags("workspaces get")
	const usage = "usage: kandev remote workspaces get --id WORKSPACE_ID"
	if !parseWorkspaceID(flags, args, workspace, usage, stderr) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.GetWorkspace(context.Background(), *workspace)
	return ctx.finish(response, err)
}

func runWorkspaceUpdate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace := newWorkspaceIDFlags("workspaces update")
	bodyPath := flags.String("body-file", "", "JSON workspace update file")
	const usage = "usage: kandev remote workspaces update --id WORKSPACE_ID --body-file PATH"
	if !parseWorkspaceID(flags, args, workspace, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.UpdateWorkspaceJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.UpdateWorkspaceWithBody(context.Background(), *workspace, jsonContentType, body)
	return ctx.finish(response, err)
}

func runWorkspaceDelete(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace := newWorkspaceIDFlags("workspaces delete")
	bodyPath := flags.String("body-file", "", "JSON workspace confirmation file")
	const usage = "usage: kandev remote workspaces delete --id WORKSPACE_ID --body-file PATH"
	if !parseWorkspaceID(flags, args, workspace, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.DeleteWorkspaceJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.DeleteWorkspaceWithBody(context.Background(), *workspace, jsonContentType, body)
	return ctx.finish(response, err)
}
