package remote

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
)

func runWorkflows(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote workflows list|create|get|update|delete|steps")
	}
	switch args[0] {
	case listCommand:
		return runWorkflowsList(args[1:], stdout, stderr, getenv)
	case createCommand:
		return runWorkflowCreate(args[1:], stdout, stderr, getenv)
	case getCommand:
		return runWorkflowGet(args[1:], stdout, stderr, getenv)
	case updateCommand:
		return runWorkflowUpdate(args[1:], stdout, stderr, getenv)
	case deleteCommand:
		return runWorkflowDelete(args[1:], stdout, stderr, getenv)
	case "steps":
		return runWorkflowSteps(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown workflows command %q", args[0]))
	}
}

func newWorkflowFlags(name string) (*flag.FlagSet, *string, *string) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	workflow := flags.String("id", "", "workflow ID")
	return flags, workspace, workflow
}

func parseWorkflowTarget(flags *flag.FlagSet, args []string, workspace, workflow *string, usage string, stderr io.Writer) bool {
	if err := flags.Parse(args); err != nil || *workspace == "" || *workflow == "" || flags.NArg() != 0 {
		usageError(stderr, usage)
		return false
	}
	return true
}

func runWorkflowsList(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("workflows list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	if err := flags.Parse(args); err != nil || *workspace == "" || flags.NArg() != 0 {
		return usageError(stderr, "usage: kandev remote workflows list --workspace ID")
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ListWorkflows(context.Background(), *workspace)
	return ctx.finish(response, err)
}

func runWorkflowCreate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("workflows create", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	bodyPath := flags.String("body-file", "", "JSON workflow request file")
	const usage = "usage: kandev remote workflows create --workspace ID --body-file PATH"
	if err := flags.Parse(args); err != nil || *workspace == "" || flags.NArg() != 0 {
		return usageError(stderr, usage)
	}
	body, ok := jsonBodyFromFile[apiv1.CreateWorkflowJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.CreateWorkflowWithBody(context.Background(), *workspace, jsonContentType, body)
	return ctx.finish(response, err)
}

func runWorkflowGet(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, workflow := newWorkflowFlags("workflows get")
	const usage = "usage: kandev remote workflows get --workspace ID --id WORKFLOW_ID"
	if !parseWorkflowTarget(flags, args, workspace, workflow, usage, stderr) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.GetWorkflow(context.Background(), *workspace, *workflow)
	return ctx.finish(response, err)
}

func runWorkflowUpdate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, workflow := newWorkflowFlags("workflows update")
	bodyPath := flags.String("body-file", "", "JSON workflow update file")
	const usage = "usage: kandev remote workflows update --workspace ID --id WORKFLOW_ID --body-file PATH"
	if !parseWorkflowTarget(flags, args, workspace, workflow, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.UpdateWorkflowJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.UpdateWorkflowWithBody(context.Background(), *workspace, *workflow, jsonContentType, body)
	return ctx.finish(response, err)
}

func runWorkflowDelete(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, workflow := newWorkflowFlags("workflows delete")
	const usage = "usage: kandev remote workflows delete --workspace ID --id WORKFLOW_ID"
	if !parseWorkflowTarget(flags, args, workspace, workflow, usage, stderr) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.DeleteWorkflow(context.Background(), *workspace, *workflow)
	return ctx.finish(response, err)
}

func newWorkflowStepFlags(name string) (*flag.FlagSet, *string, *string) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	workflow := flags.String("workflow", "", "workflow ID")
	return flags, workspace, workflow
}

func parseWorkflowStepsTarget(flags *flag.FlagSet, args []string, workspace, workflow *string, usage string, stderr io.Writer) bool {
	if err := flags.Parse(args); err != nil || *workspace == "" || *workflow == "" || flags.NArg() != 0 {
		usageError(stderr, usage)
		return false
	}
	return true
}

func runWorkflowSteps(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote workflows steps list|create|reorder|get|update|delete")
	}
	switch args[0] {
	case listCommand:
		return runWorkflowStepsList(args[1:], stdout, stderr, getenv)
	case createCommand:
		return runWorkflowStepCreate(args[1:], stdout, stderr, getenv)
	case "reorder":
		return runWorkflowStepsReorder(args[1:], stdout, stderr, getenv)
	case getCommand:
		return runWorkflowStepGet(args[1:], stdout, stderr, getenv)
	case updateCommand:
		return runWorkflowStepUpdate(args[1:], stdout, stderr, getenv)
	case deleteCommand:
		return runWorkflowStepDelete(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown workflow steps command %q", args[0]))
	}
}

func runWorkflowStepsList(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, workflow := newWorkflowStepFlags("workflows steps list")
	const usage = "usage: kandev remote workflows steps list --workspace ID --workflow ID"
	if !parseWorkflowStepsTarget(flags, args, workspace, workflow, usage, stderr) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ListWorkflowSteps(context.Background(), *workspace, *workflow)
	return ctx.finish(response, err)
}

func runWorkflowStepCreate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, workflow := newWorkflowStepFlags("workflows steps create")
	bodyPath := flags.String("body-file", "", "JSON workflow step request file")
	const usage = "usage: kandev remote workflows steps create --workspace ID --workflow ID --body-file PATH"
	if !parseWorkflowStepsTarget(flags, args, workspace, workflow, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.CreateWorkflowStepJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.CreateWorkflowStepWithBody(context.Background(), *workspace, *workflow, jsonContentType, body)
	return ctx.finish(response, err)
}

func runWorkflowStepsReorder(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, workflow := newWorkflowStepFlags("workflows steps reorder")
	bodyPath := flags.String("body-file", "", "JSON workflow step order file")
	const usage = "usage: kandev remote workflows steps reorder --workspace ID --workflow ID --body-file PATH"
	if !parseWorkflowStepsTarget(flags, args, workspace, workflow, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.ReorderWorkflowStepsJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ReorderWorkflowStepsWithBody(context.Background(), *workspace, *workflow, jsonContentType, body)
	return ctx.finish(response, err)
}

func newWorkflowStepIDFlags(name string) (*flag.FlagSet, *string, *string, *string) {
	flags, workspace, workflow := newWorkflowStepFlags(name)
	stepID := flags.String("id", "", "workflow step ID")
	return flags, workspace, workflow, stepID
}

func parseWorkflowStepTarget(flags *flag.FlagSet, args []string, workspace, workflow, stepID *string, usage string, stderr io.Writer) bool {
	if !parseWorkflowStepsTarget(flags, args, workspace, workflow, usage, stderr) {
		return false
	}
	if *stepID == "" {
		usageError(stderr, usage)
		return false
	}
	return true
}

func runWorkflowStepGet(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, workflow, stepID := newWorkflowStepIDFlags("workflows steps get")
	const usage = "usage: kandev remote workflows steps get --workspace ID --workflow ID --id STEP_ID"
	if !parseWorkflowStepTarget(flags, args, workspace, workflow, stepID, usage, stderr) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.GetWorkflowStep(context.Background(), *workspace, *workflow, *stepID)
	return ctx.finish(response, err)
}

func runWorkflowStepUpdate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, workflow, stepID := newWorkflowStepIDFlags("workflows steps update")
	bodyPath := flags.String("body-file", "", "JSON workflow step update file")
	const usage = "usage: kandev remote workflows steps update --workspace ID --workflow ID --id STEP_ID --body-file PATH"
	if !parseWorkflowStepTarget(flags, args, workspace, workflow, stepID, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.UpdateWorkflowStepJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.UpdateWorkflowStepWithBody(context.Background(), *workspace, *workflow, *stepID, jsonContentType, body)
	return ctx.finish(response, err)
}

func runWorkflowStepDelete(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, workflow, stepID := newWorkflowStepIDFlags("workflows steps delete")
	const usage = "usage: kandev remote workflows steps delete --workspace ID --workflow ID --id STEP_ID"
	if !parseWorkflowStepTarget(flags, args, workspace, workflow, stepID, usage, stderr) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.DeleteWorkflowStep(context.Background(), *workspace, *workflow, *stepID)
	return ctx.finish(response, err)
}
