package remote

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/kandev/kandev/internal/externalagent/apiv1"
)

func runMCP(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote mcp list|get|create|update|selections")
	}
	if args[0] == "selections" {
		return runMCPSelections(args[1:], stdout, stderr, getenv)
	}
	switch args[0] {
	case listCommand:
		return runMCPList(args[1:], stdout, stderr, getenv)
	case getCommand:
		return runMCPGet(args[1:], stdout, stderr, getenv)
	case createCommand:
		return runMCPCreate(args[1:], stdout, stderr, getenv)
	case updateCommand:
		return runMCPUpdate(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown mcp command %q", args[0]))
	}
}

type mcpCommandFlags struct {
	flags     *flag.FlagSet
	workspace *string
	server    *string
	profile   *string
	bodyFile  *string
}

func newMCPCommandFlags(name string, server, profile, bodyFile bool) mcpCommandFlags {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	result := mcpCommandFlags{flags: flags}
	result.workspace = flags.String("workspace", "", "workspace ID")
	if server {
		result.server = flags.String("id", "", "MCP server definition ID")
	}
	if profile {
		result.profile = flags.String("profile", "", "global agent profile ID")
	}
	if bodyFile {
		result.bodyFile = flags.String("body-file", "", "JSON request body file")
	}
	return result
}

func parseMCPFlags(command mcpCommandFlags, args []string, usage string, stderr io.Writer, required ...*string) bool {
	if err := command.flags.Parse(args); err != nil || command.flags.NArg() != 0 {
		usageError(stderr, usage)
		return false
	}
	for _, value := range required {
		if *value == "" {
			usageError(stderr, usage)
			return false
		}
	}
	return true
}

func runMCPList(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	command := newMCPCommandFlags("mcp list", false, false, false)
	const usage = "usage: kandev remote mcp list --workspace WORKSPACE_ID"
	if !parseMCPFlags(command, args, usage, stderr, command.workspace) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ListMCPServers(context.Background(), *command.workspace)
	return ctx.finish(response, err)
}

func runMCPGet(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	command := newMCPCommandFlags("mcp get", true, false, false)
	const usage = "usage: kandev remote mcp get --workspace WORKSPACE_ID --id SERVER_ID"
	if !parseMCPFlags(command, args, usage, stderr, command.workspace, command.server) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.GetMCPServer(context.Background(), *command.workspace, *command.server)
	return ctx.finish(response, err)
}

func runMCPCreate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	command := newMCPCommandFlags("mcp create", false, false, true)
	const usage = "usage: kandev remote mcp create --workspace WORKSPACE_ID --body-file PATH"
	if !parseMCPFlags(command, args, usage, stderr, command.workspace, command.bodyFile) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.CreateMCPServerJSONRequestBody](*command.bodyFile, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.CreateMCPServerWithBody(
		context.Background(), *command.workspace, jsonContentType, body,
	)
	return ctx.finish(response, err)
}

func runMCPUpdate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	command := newMCPCommandFlags("mcp update", true, false, true)
	const usage = "usage: kandev remote mcp update --workspace WORKSPACE_ID --id SERVER_ID --body-file PATH"
	if !parseMCPFlags(command, args, usage, stderr, command.workspace, command.server, command.bodyFile) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.UpdateMCPServerJSONRequestBody](*command.bodyFile, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.UpdateMCPServerWithBody(
		context.Background(), *command.workspace, *command.server, jsonContentType, body,
	)
	return ctx.finish(response, err)
}

func runMCPSelections(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote mcp selections get|replace --workspace WORKSPACE_ID --profile PROFILE_ID")
	}
	switch args[0] {
	case getCommand:
		return runMCPSelectionsGet(args[1:], stdout, stderr, getenv)
	case "replace", updateCommand:
		return runMCPSelectionsReplace(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown mcp selections command %q", args[0]))
	}
}

func runMCPSelectionsGet(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	command := newMCPCommandFlags("mcp selections get", false, true, false)
	const usage = "usage: kandev remote mcp selections get --workspace WORKSPACE_ID --profile PROFILE_ID"
	if !parseMCPFlags(command, args, usage, stderr, command.workspace, command.profile) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.GetAgentProfileMCPSelections(
		context.Background(), *command.workspace, *command.profile,
	)
	return ctx.finish(response, err)
}

func runMCPSelectionsReplace(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	command := newMCPCommandFlags("mcp selections replace", false, true, true)
	const usage = "usage: kandev remote mcp selections replace --workspace WORKSPACE_ID --profile PROFILE_ID --body-file PATH"
	if !parseMCPFlags(command, args, usage, stderr, command.workspace, command.profile, command.bodyFile) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.ReplaceAgentProfileMCPSelectionsJSONRequestBody](*command.bodyFile, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ReplaceAgentProfileMCPSelectionsWithBody(
		context.Background(), *command.workspace, *command.profile, jsonContentType, body,
	)
	return ctx.finish(response, err)
}
