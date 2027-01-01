package remote

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/kandev/kandev/internal/externalagent/apiv1"
)

func runProfiles(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote profiles list|create|update|delete|office")
	}
	if args[0] == "office" {
		return runOfficeProfiles(args[1:], stdout, stderr, getenv)
	}
	switch args[0] {
	case listCommand:
		return runGlobalProfilesList(args[1:], stdout, stderr, getenv)
	case createCommand:
		return runGlobalProfilesCreate(args[1:], stdout, stderr, getenv)
	case updateCommand:
		return runGlobalProfilesUpdate(args[1:], stdout, stderr, getenv)
	case deleteCommand:
		return runGlobalProfilesDelete(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown profiles command %q", args[0]))
	}
}

func runOfficeProfiles(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote profiles office list|create|update|delete")
	}
	switch args[0] {
	case listCommand:
		return runOfficeProfilesList(args[1:], stdout, stderr, getenv)
	case createCommand:
		return runOfficeProfilesCreate(args[1:], stdout, stderr, getenv)
	case updateCommand:
		return runOfficeProfilesUpdate(args[1:], stdout, stderr, getenv)
	case deleteCommand:
		return runOfficeProfilesDelete(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown Office profiles command %q", args[0]))
	}
}

type profileCommandFlags struct {
	flags     *flag.FlagSet
	workspace *string
	agent     *string
	profile   *string
	bodyFile  *string
}

func newProfileCommandFlags(name string, workspace, agent, profile, bodyFile bool) profileCommandFlags {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	result := profileCommandFlags{flags: flags}
	if workspace {
		result.workspace = flags.String("workspace", "", "workspace ID")
	}
	if agent {
		result.agent = flags.String("agent", "", "agent ID")
	}
	if profile {
		result.profile = flags.String("id", "", "profile ID")
	}
	if bodyFile {
		result.bodyFile = flags.String("body-file", "", "JSON request body file")
	}
	return result
}

func parseProfileCommandFlags(
	command profileCommandFlags,
	args []string,
	usage string,
	stderr io.Writer,
	required ...*string,
) bool {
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

func runGlobalProfilesList(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	const usage = "usage: kandev remote profiles list --agent AGENT_ID [--include-execution]"
	command := newProfileCommandFlags("profiles list", false, true, false, false)
	includeExecution := command.flags.Bool("include-execution", false, "include saved execution settings")
	if !parseProfileCommandFlags(command, args, usage, stderr, command.agent) {
		return 2
	}
	var params *apiv1.ListAgentProfilesParams
	if *includeExecution {
		params = &apiv1.ListAgentProfilesParams{IncludeExecution: includeExecution}
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ListAgentProfiles(context.Background(), *command.agent, params)
	return ctx.finish(response, err)
}

func runGlobalProfilesCreate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	const usage = "usage: kandev remote profiles create --agent AGENT_ID --body-file PATH"
	command := newProfileCommandFlags("profiles create", false, true, false, true)
	if !parseProfileCommandFlags(command, args, usage, stderr, command.agent, command.bodyFile) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.CreateAgentProfileJSONRequestBody](*command.bodyFile, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.CreateAgentProfileWithBody(context.Background(), *command.agent, jsonContentType, body)
	return ctx.finish(response, err)
}

func runGlobalProfilesUpdate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	const usage = "usage: kandev remote profiles update --agent AGENT_ID --id PROFILE_ID --body-file PATH"
	command := newProfileCommandFlags("profiles update", false, true, true, true)
	if !parseProfileCommandFlags(command, args, usage, stderr, command.agent, command.profile, command.bodyFile) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.UpdateAgentProfileJSONRequestBody](*command.bodyFile, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.UpdateAgentProfileWithBody(context.Background(), *command.agent, *command.profile, jsonContentType, body)
	return ctx.finish(response, err)
}

func runGlobalProfilesDelete(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	const usage = "usage: kandev remote profiles delete --agent AGENT_ID --id PROFILE_ID"
	command := newProfileCommandFlags("profiles delete", false, true, true, false)
	if !parseProfileCommandFlags(command, args, usage, stderr, command.agent, command.profile) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.DeleteAgentProfile(context.Background(), *command.agent, *command.profile)
	return ctx.finish(response, err)
}

func runOfficeProfilesList(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	const usage = "usage: kandev remote profiles office list --workspace WORKSPACE_ID"
	command := newProfileCommandFlags("profiles office list", true, false, false, false)
	if !parseProfileCommandFlags(command, args, usage, stderr, command.workspace) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ListOfficeAgentProfiles(context.Background(), *command.workspace)
	return ctx.finish(response, err)
}

func runOfficeProfilesCreate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	const usage = "usage: kandev remote profiles office create --workspace WORKSPACE_ID --body-file PATH"
	command := newProfileCommandFlags("profiles office create", true, false, false, true)
	if !parseProfileCommandFlags(command, args, usage, stderr, command.workspace, command.bodyFile) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.CreateOfficeAgentProfileJSONRequestBody](*command.bodyFile, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.CreateOfficeAgentProfileWithBody(context.Background(), *command.workspace, jsonContentType, body)
	return ctx.finish(response, err)
}

func runOfficeProfilesUpdate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	const usage = "usage: kandev remote profiles office update --workspace WORKSPACE_ID --agent AGENT_ID --id PROFILE_ID --body-file PATH"
	command := newProfileCommandFlags("profiles office update", true, true, true, true)
	if !parseProfileCommandFlags(command, args, usage, stderr,
		command.workspace, command.agent, command.profile, command.bodyFile) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.UpdateOfficeAgentProfileJSONRequestBody](*command.bodyFile, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.UpdateOfficeAgentProfileWithBody(context.Background(),
		*command.workspace, *command.agent, *command.profile, jsonContentType, body)
	return ctx.finish(response, err)
}

func runOfficeProfilesDelete(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	const usage = "usage: kandev remote profiles office delete --workspace WORKSPACE_ID --agent AGENT_ID --id PROFILE_ID"
	command := newProfileCommandFlags("profiles office delete", true, true, true, false)
	if !parseProfileCommandFlags(command, args, usage, stderr, command.workspace, command.agent, command.profile) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.DeleteOfficeAgentProfile(context.Background(),
		*command.workspace, *command.agent, *command.profile)
	return ctx.finish(response, err)
}
