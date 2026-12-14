package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
)

const maxRequestBytes = 1 << 20

func runCapabilities(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) != 0 {
		return usageError(stderr, "usage: kandev remote capabilities")
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.GetCapabilities(context.Background())
	return ctx.finish(response, err)
}

func newTaskTargetFlags(name string) (*flag.FlagSet, *string, *string) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	taskID := flags.String("id", "", "task ID")
	return flags, workspace, taskID
}

func parseTaskTarget(flags *flag.FlagSet, args []string, workspace, taskID *string, usage string, stderr io.Writer) bool {
	if err := flags.Parse(args); err != nil || *workspace == "" || *taskID == "" || flags.NArg() != 0 {
		usageError(stderr, usage)
		return false
	}
	return true
}

const jsonContentType = "application/json"

func readJSONBodyFile[T any](path string) (*bytes.Reader, error) {
	if path == "" {
		return nil, fmt.Errorf("--body-file is required")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("could not read --body-file")
	}
	if len(content) > maxRequestBytes {
		return nil, fmt.Errorf("--body-file exceeds 1 MiB")
	}
	trimmed := bytes.TrimSpace(content)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return nil, fmt.Errorf("--body-file must contain a valid JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	var body T
	if err := decoder.Decode(&body); err != nil {
		return nil, fmt.Errorf("--body-file must match the request schema")
	}
	return bytes.NewReader(content), nil
}

func jsonBodyFromFile[T any](path string, stderr io.Writer) (*bytes.Reader, bool) {
	body, err := readJSONBodyFile[T](path)
	if err != nil {
		usageError(stderr, err.Error())
		return body, false
	}
	return body, true
}

func runTaskUpdate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID := newTaskTargetFlags("tasks update")
	bodyPath := flags.String("body-file", "", "JSON request body file")
	const usage = "usage: kandev remote tasks update --workspace ID --id TASK_ID --body-file PATH"
	if !parseTaskTarget(flags, args, workspace, taskID, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.UpdateTaskJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.UpdateTaskWithBody(context.Background(), *workspace, *taskID, jsonContentType, body)
	return ctx.finish(response, err)
}

func runTaskMove(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID := newTaskTargetFlags("tasks move")
	bodyPath := flags.String("body-file", "", "JSON request body file")
	const usage = "usage: kandev remote tasks move --workspace ID --id TASK_ID --body-file PATH"
	if !parseTaskTarget(flags, args, workspace, taskID, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.MoveTaskJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.MoveTaskWithBody(context.Background(), *workspace, *taskID, jsonContentType, body)
	return ctx.finish(response, err)
}

func runTaskTransfer(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID := newTaskTargetFlags("tasks transfer")
	bodyPath := flags.String("body-file", "", "JSON request body file")
	const usage = "usage: kandev remote tasks transfer --workspace ID --id TASK_ID --body-file PATH"
	if !parseTaskTarget(flags, args, workspace, taskID, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.TransferTaskJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.TransferTaskWithBody(context.Background(), *workspace, *taskID, jsonContentType, body)
	return ctx.finish(response, err)
}

func runTaskArchive(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID := newTaskTargetFlags("tasks archive")
	cascade := flags.Bool("cascade", false, "archive the native task tree")
	if !parseTaskTarget(flags, args, workspace, taskID, "usage: kandev remote tasks archive --workspace ID --id TASK_ID [--cascade]", stderr) {
		return 2
	}
	params := &apiv1.ArchiveTaskParams{}
	if flagWasSet(flags, "cascade") {
		params.Cascade = cascade
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ArchiveTask(context.Background(), *workspace, *taskID, params)
	return ctx.finish(response, err)
}

func runTaskUnarchive(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID := newTaskTargetFlags("tasks unarchive")
	const usage = "usage: kandev remote tasks unarchive --workspace ID --id TASK_ID"
	if !parseTaskTarget(flags, args, workspace, taskID, usage, stderr) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.UnarchiveTask(context.Background(), *workspace, *taskID)
	return ctx.finish(response, err)
}

func runTaskDeletePreflight(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID := newTaskTargetFlags("tasks delete-preflight")
	bodyPath := flags.String("body-file", "", "JSON cleanup options file")
	const usage = "usage: kandev remote tasks delete-preflight --workspace ID --id TASK_ID --body-file PATH"
	if !parseTaskTarget(flags, args, workspace, taskID, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.PreflightTaskDeleteJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.PreflightTaskDeleteWithBody(context.Background(), *workspace, *taskID, jsonContentType, body)
	return ctx.finish(response, err)
}

func flagWasSet(flags *flag.FlagSet, name string) bool {
	set := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

func runTaskDelete(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID := newTaskTargetFlags("tasks delete")
	confirmation := flags.String("confirmation", "", "confirmation_id returned by delete-preflight")
	cascade := flags.Bool("cascade", false, "delete the native task tree")
	discard := flags.Bool("discard-worktree-changes", false, "discard the inspected worktree changes")
	allowUnverified := flags.Bool("allow-unverified-workspace-changes", false, "allow cleanup when workspace inspection is incomplete")
	cleanup := flags.String("workspace-cleanup", "", "workspace cleanup mode: retain or delete")
	const usage = "usage: kandev remote tasks delete --workspace ID --id TASK_ID --confirmation ID [--cascade] [--discard-worktree-changes] [--workspace-cleanup retain|delete] [--allow-unverified-workspace-changes]"
	if !parseTaskTarget(flags, args, workspace, taskID, usage, stderr) {
		return 2
	}
	if *confirmation == "" {
		usageError(stderr, usage)
		return 2
	}
	params := &apiv1.DeleteTaskParams{XKandevTaskDeleteConfirmation: confirmation}
	if flagWasSet(flags, "cascade") {
		params.Cascade = cascade
	}
	if flagWasSet(flags, "discard-worktree-changes") {
		params.DiscardWorktreeChanges = discard
	}
	if flagWasSet(flags, "allow-unverified-workspace-changes") {
		params.AllowUnverifiedWorkspaceChanges = allowUnverified
	}
	if *cleanup != "" {
		mode := apiv1.WorkspaceCleanupMode(*cleanup)
		if !mode.Valid() {
			return usageError(stderr, "--workspace-cleanup must be retain or delete")
		}
		params.WorkspaceCleanup = &mode
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.DeleteTask(context.Background(), *workspace, *taskID, params)
	return ctx.finish(response, err)
}

func runSessions(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote sessions list|start|resume|message|receipt|stop")
	}
	switch args[0] {
	case listCommand:
		return runTaskSessionsList(args[1:], stdout, stderr, getenv)
	case "start":
		return runTaskSessionStart(args[1:], stdout, stderr, getenv)
	case "resume":
		return runTaskSessionResume(args[1:], stdout, stderr, getenv)
	case "message":
		return runTaskSessionMessage(args[1:], stdout, stderr, getenv)
	case "receipt":
		return runTaskSessionReceipt(args[1:], stdout, stderr, getenv)
	case "stop":
		return runTaskSessionStop(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown sessions command %q", args[0]))
	}
}

func runTaskSessionsList(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID := newSessionTaskFlags("sessions list")
	const usage = "usage: kandev remote sessions list --workspace ID --task TASK_ID"
	if !parseTaskTarget(flags, args, workspace, taskID, usage, stderr) {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ListTaskSessions(context.Background(), *workspace, *taskID)
	return ctx.finish(response, err)
}

func sessionTargetFlags(name string) (*flag.FlagSet, *string, *string, *string) {
	flags, workspace, taskID := newSessionTaskFlags(name)
	sessionID := flags.String("session", "", "session ID")
	return flags, workspace, taskID, sessionID
}

func newSessionTaskFlags(name string) (*flag.FlagSet, *string, *string) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	taskID := flags.String("task", "", "task ID")
	return flags, workspace, taskID
}

func parseSessionTarget(flags *flag.FlagSet, args []string, workspace, taskID, sessionID *string, usage string, stderr io.Writer) bool {
	if !parseTaskTarget(flags, args, workspace, taskID, usage, stderr) {
		return false
	}
	if *sessionID == "" {
		usageError(stderr, usage)
		return false
	}
	return true
}

func runTaskSessionStart(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID := newSessionTaskFlags("sessions start")
	bodyPath := flags.String("body-file", "", "optional JSON start request file")
	const usage = "usage: kandev remote sessions start --workspace ID --task TASK_ID [--body-file PATH]"
	if !parseTaskTarget(flags, args, workspace, taskID, usage, stderr) {
		return 2
	}
	body := bytes.NewReader([]byte("{}"))
	if *bodyPath != "" {
		parsed, ok := jsonBodyFromFile[apiv1.StartTaskSessionJSONRequestBody](*bodyPath, stderr)
		if !ok {
			return 2
		}
		body = parsed
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.StartTaskSessionWithBody(context.Background(), *workspace, *taskID, jsonContentType, body)
	return ctx.finish(response, err)
}

func runTaskSessionResume(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID, sessionID := sessionTargetFlags("sessions resume")
	bodyPath := flags.String("body-file", "", "JSON resume request file")
	const usage = "usage: kandev remote sessions resume --workspace ID --task TASK_ID --session SESSION_ID --body-file PATH"
	if !parseSessionTarget(flags, args, workspace, taskID, sessionID, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.ResumeTaskSessionJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ResumeTaskSessionWithBody(context.Background(), *workspace, *taskID, *sessionID, jsonContentType, body)
	return ctx.finish(response, err)
}

func runTaskSessionMessage(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID, sessionID := sessionTargetFlags("sessions message")
	bodyPath := flags.String("body-file", "", "JSON message request file")
	const usage = "usage: kandev remote sessions message --workspace ID --task TASK_ID --session SESSION_ID --body-file PATH"
	if !parseSessionTarget(flags, args, workspace, taskID, sessionID, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.SendTaskMessageJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.SendTaskMessageWithBody(context.Background(), *workspace, *taskID, *sessionID, jsonContentType, body)
	return ctx.finish(response, err)
}

func runTaskSessionReceipt(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID, sessionID := sessionTargetFlags("sessions receipt")
	messageID := flags.String("client-message-id", "", "caller-supplied message ID")
	incarnationID := flags.String("session-incarnation-id", "", "observed session incarnation ID")
	const usage = "usage: kandev remote sessions receipt --workspace ID --task TASK_ID --session SESSION_ID --client-message-id ID --session-incarnation-id ID"
	if !parseSessionTarget(flags, args, workspace, taskID, sessionID, usage, stderr) {
		return 2
	}
	if *messageID == "" || *incarnationID == "" {
		usageError(stderr, usage)
		return 2
	}
	params := &apiv1.GetTaskMessageReceiptParams{SessionIncarnationId: *incarnationID}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.GetTaskMessageReceipt(context.Background(), *workspace, *taskID, *sessionID, *messageID, params)
	return ctx.finish(response, err)
}

func runTaskSessionStop(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags, workspace, taskID, sessionID := sessionTargetFlags("sessions stop")
	bodyPath := flags.String("body-file", "", "JSON stop request file")
	const usage = "usage: kandev remote sessions stop --workspace ID --task TASK_ID --session SESSION_ID --body-file PATH"
	if !parseSessionTarget(flags, args, workspace, taskID, sessionID, usage, stderr) {
		return 2
	}
	body, ok := jsonBodyFromFile[apiv1.StopTaskSessionJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.StopTaskSessionWithBody(context.Background(), *workspace, *taskID, *sessionID, jsonContentType, body)
	return ctx.finish(response, err)
}

func runQuestions(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote questions list|respond")
	}
	switch args[0] {
	case listCommand:
		return runQuestionsList(args[1:], stdout, stderr, getenv)
	case "respond":
		return runQuestionRespond(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown questions command %q", args[0]))
	}
}

func runQuestionsList(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("questions list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "filter by workspace ID")
	limit := flags.Int("limit", 0, "maximum number of bundles (1-200)")
	cursor := flags.String("cursor", "", "next page cursor")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return usageError(stderr, "usage: kandev remote questions list [--workspace ID] [--limit N] [--cursor CURSOR]")
	}
	params := &apiv1.ListQuestionsParams{}
	if *workspace != "" {
		params.WorkspaceId = workspace
	}
	if flagWasSet(flags, "limit") {
		if *limit < 1 || *limit > 200 {
			return usageError(stderr, "--limit must be between 1 and 200")
		}
		params.Limit = limit
	}
	if *cursor != "" {
		params.Cursor = cursor
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ListQuestions(context.Background(), params)
	return ctx.finish(response, err)
}

func runQuestionRespond(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("questions respond", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	pendingID := flags.String("id", "", "pending question bundle ID")
	bodyPath := flags.String("body-file", "", "JSON response request file")
	const usage = "usage: kandev remote questions respond --workspace ID --id PENDING_ID --body-file PATH"
	if err := flags.Parse(args); err != nil || *workspace == "" || *pendingID == "" || flags.NArg() != 0 {
		return usageError(stderr, usage)
	}
	body, ok := jsonBodyFromFile[apiv1.RespondQuestionJSONRequestBody](*bodyPath, stderr)
	if !ok {
		return 2
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.RespondQuestionWithBody(context.Background(), *workspace, *pendingID, jsonContentType, body)
	return ctx.finish(response, err)
}
