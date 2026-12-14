// Package remote implements the native `kandev remote` command. It talks to a
// running Kandev instance through the generated external agent client and never
// starts a local backend.
package remote

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/externalagent/apiv1"
)

const (
	remoteURLEnv   = "KANDEV_REMOTE_URL"
	agentTokenEnv  = "KANDEV_AGENT_TOKEN"
	cfAccessIDEnv  = "CF_ACCESS_CLIENT_ID"
	cfAccessKeyEnv = "CF_ACCESS_CLIENT_SECRET"

	maxResponseBytes = 4 << 20
	requestTimeout   = 30 * time.Second
	maxErrorBytes    = 240
	listCommand      = "list"
	getCommand       = "get"
	createCommand    = "create"
	updateCommand    = "update"
	deleteCommand    = "delete"
)

// Run executes a remote subcommand. It returns the process exit code: 0 on
// success, 1 for HTTP/network/output failures, and 2 for usage failures.
func Run(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, _ = io.WriteString(stdout, Help())
		return 0
	}
	if args[0] == "openapi" {
		if _, err := stdout.Write(apiv1.OpenAPISpec()); err != nil {
			_, _ = fmt.Fprintf(stderr, "[kandev] failed to write OpenAPI output: %s\n", boundedError(err.Error()))
			return 1
		}
		return 0
	}
	return dispatchRemoteCommand(args[0], args[1:], stdout, stderr, getenv)
}

type remoteCommandFunc func([]string, io.Writer, io.Writer, func(string) string) int

func dispatchRemoteCommand(
	command string,
	args []string,
	stdout, stderr io.Writer,
	getenv func(string) string,
) int {
	commands := map[string]remoteCommandFunc{
		"capabilities": runCapabilities,
		"workspaces":   runWorkspaces,
		"workflows":    runWorkflows,
		"profiles":     runProfiles,
		"mcp":          runMCP,
		"agents":       runAgents,
		"task-options": runTaskOptions,
		"tasks":        runTasks,
		"sessions":     runSessions,
		"questions":    runQuestions,
	}
	run, ok := commands[command]
	if !ok {
		return usageError(stderr, fmt.Sprintf("unknown remote command %q", command))
	}
	return run(args, stdout, stderr, getenv)
}

// Help returns the `kandev remote` usage text.
func Help() string {
	return `kandev remote

Usage:
  kandev remote capabilities
  kandev remote workspaces list [--limit N] [--cursor CURSOR]
  kandev remote workspaces create --body-file PATH
  kandev remote workspaces get|update|delete --id WORKSPACE_ID [--body-file PATH]
  kandev remote agents list [--workspace ID]
  kandev remote task-options --workspace ID
  kandev remote workflows list --workspace ID
  kandev remote workflows create --workspace ID --body-file PATH
  kandev remote workflows get|update|delete --workspace ID --id WORKFLOW_ID [--body-file PATH]
  kandev remote workflows steps list|create|reorder --workspace ID --workflow ID [--body-file PATH]
  kandev remote workflows steps get|update|delete --workspace ID --workflow ID --id STEP_ID [--body-file PATH]
  kandev remote profiles list|create|update|delete --agent AGENT_ID [--id PROFILE_ID] [--body-file PATH]
      [--include-execution]
  kandev remote profiles office list|create --workspace WORKSPACE_ID [--body-file PATH]
  kandev remote profiles office update|delete --workspace WORKSPACE_ID --agent AGENT_ID --id PROFILE_ID [--body-file PATH]
  kandev remote mcp list|create --workspace WORKSPACE_ID [--body-file PATH]
  kandev remote mcp get|update --workspace WORKSPACE_ID --id SERVER_ID [--body-file PATH]
  kandev remote mcp selections get|replace --workspace WORKSPACE_ID --profile PROFILE_ID [--body-file PATH]
  kandev remote tasks list --workspace ID [--archive active|archived|all] [--page N] [--page-size N]
  kandev remote tasks get --workspace ID --id TASK_ID
  kandev remote tasks create --workspace ID --title TITLE --external-id ID
      (--workflow ID | --project ID) [--repository ID ...]
      [--description TEXT | --description-file PATH]
      [--priority PRIORITY] [--start-agent --agent-profile ID]
  kandev remote tasks update|move|transfer --workspace ID --id TASK_ID --body-file PATH
  kandev remote tasks archive|unarchive --workspace ID --id TASK_ID [--cascade]
  kandev remote tasks delete-preflight --workspace ID --id TASK_ID --body-file PATH
  kandev remote tasks delete --workspace ID --id TASK_ID --confirmation ID [cleanup options]
  kandev remote sessions list|start|resume|message|receipt|stop ...
  kandev remote questions list|respond ...
  kandev remote openapi

Environment:
  KANDEV_REMOTE_URL           Kandev origin. HTTPS is required except for a
                              numeric loopback HTTP origin.
  KANDEV_AGENT_TOKEN          External agent token (kandev_agent_...).
  CF_ACCESS_CLIENT_ID         Optional Cloudflare Access service token ID.
  CF_ACCESS_CLIENT_SECRET     Optional Cloudflare Access service token secret.

Output:
  Successful HTTP commands print one JSON result to stdout. Failures print a
  bounded diagnostic to stderr and exit 1. Usage errors exit 2.
`
}

type commandContext struct {
	stdout  io.Writer
	stderr  io.Writer
	client  *apiv1.Client
	secrets []string
}

func runWorkspacesList(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("workspaces list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	limit := flags.Int("limit", 0, "maximum number of workspaces (1-100)")
	cursor := flags.String("cursor", "", "next page cursor")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return usageError(stderr, "usage: kandev remote workspaces list [--limit N] [--cursor CURSOR]")
	}
	var params *apiv1.ListWorkspacesParams
	if flagWasSet(flags, "limit") || *cursor != "" {
		if flagWasSet(flags, "limit") && (*limit < 1 || *limit > 100) {
			return usageError(stderr, "--limit must be between 1 and 100")
		}
		params = &apiv1.ListWorkspacesParams{}
		if flagWasSet(flags, "limit") {
			params.Limit = limit
		}
		if *cursor != "" {
			params.Cursor = cursor
		}
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ListWorkspaces(context.Background(), params)
	return ctx.finish(response, err)
}

func runAgents(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	const usage = "usage: kandev remote agents list [--workspace ID]"
	if len(args) < 1 || args[0] != listCommand {
		return usageError(stderr, usage)
	}
	flags := flag.NewFlagSet("agents list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 ||
		flagWasSet(flags, "workspace") && strings.TrimSpace(*workspace) == "" {
		return usageError(stderr, usage)
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	if *workspace == "" {
		response, err := ctx.client.ListAgents(context.Background())
		return ctx.finish(response, err)
	}
	response, err := ctx.client.GetTaskOptions(context.Background(), *workspace)
	return ctx.finishAgents(response, err)
}

func runTaskOptions(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("task-options", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	if err := flags.Parse(args); err != nil {
		return usageError(stderr, "usage: kandev remote task-options --workspace ID")
	}
	if *workspace == "" || flags.NArg() != 0 {
		return usageError(stderr, "usage: kandev remote task-options --workspace ID")
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.GetTaskOptions(context.Background(), *workspace)
	return ctx.finish(response, err)
}

func runTasks(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: kandev remote tasks list|get|create|update|move|transfer|archive|unarchive|delete-preflight|delete")
	}
	switch args[0] {
	case listCommand:
		return runTasksList(args[1:], stdout, stderr, getenv)
	case getCommand:
		return runTasksGet(args[1:], stdout, stderr, getenv)
	case createCommand:
		return runTasksCreate(args[1:], stdout, stderr, getenv)
	case updateCommand:
		return runTaskUpdate(args[1:], stdout, stderr, getenv)
	case "move":
		return runTaskMove(args[1:], stdout, stderr, getenv)
	case "transfer":
		return runTaskTransfer(args[1:], stdout, stderr, getenv)
	case "archive":
		return runTaskArchive(args[1:], stdout, stderr, getenv)
	case "unarchive":
		return runTaskUnarchive(args[1:], stdout, stderr, getenv)
	case "delete-preflight":
		return runTaskDeletePreflight(args[1:], stdout, stderr, getenv)
	case deleteCommand:
		return runTaskDelete(args[1:], stdout, stderr, getenv)
	default:
		return usageError(stderr, fmt.Sprintf("unknown tasks command %q", args[0]))
	}
}

func runTasksList(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("tasks list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	archive := flags.String("archive", "", "task archive filter: active, archived, or all")
	page := flags.Int("page", 0, "page number")
	pageSize := flags.Int("page-size", 0, "page size")
	if err := flags.Parse(args); err != nil || *workspace == "" || flags.NArg() != 0 {
		return usageError(stderr, "usage: kandev remote tasks list --workspace ID [--archive active|archived|all] [--page N] [--page-size N]")
	}
	params, validationMessage := taskListParams(flags, *archive, page, pageSize)
	if validationMessage != "" {
		return usageError(stderr, validationMessage)
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.ListTasks(context.Background(), *workspace, params)
	return ctx.finish(response, err)
}

func taskListParams(flags *flag.FlagSet, archive string, page, pageSize *int) (*apiv1.ListTasksParams, string) {
	pageSet, pageSizeSet, archiveSet := false, false, false
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "page":
			pageSet = true
		case "page-size":
			pageSizeSet = true
		case "archive":
			archiveSet = true
		}
	})
	params := &apiv1.ListTasksParams{}
	if archiveSet {
		filter := apiv1.TaskArchiveFilter(archive)
		if !filter.Valid() {
			return nil, "--archive must be active, archived, or all"
		}
		params.Archive = &filter
	}
	if (pageSet && *page < 1) || (pageSizeSet && *pageSize < 1) {
		return nil, "--page and --page-size must be at least 1"
	}
	if pageSet {
		params.Page = page
	}
	if pageSizeSet {
		params.PageSize = pageSize
	}
	return params, ""
}

func runTasksGet(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("tasks get", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	id := flags.String("id", "", "task ID")
	if err := flags.Parse(args); err != nil || *workspace == "" || *id == "" || flags.NArg() != 0 {
		return usageError(stderr, "usage: kandev remote tasks get --workspace ID --id TASK_ID")
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.GetTask(context.Background(), *workspace, *id)
	return ctx.finish(response, err)
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

type createOptions struct {
	workspace, title, externalID, workflow, project string
	description, descriptionFile, priority          string
	agentProfile                                    string
	startAgent                                      bool
	repositories                                    []string
	positionalArgs                                  int
}

func (o createOptions) validationError() string {
	if o.workspace == "" || o.title == "" || o.externalID == "" || o.positionalArgs != 0 {
		return createUsage
	}
	if message := o.destinationError(); message != "" {
		return message
	}
	return o.launchError()
}

func (o createOptions) destinationError() string {
	if (o.workflow == "") == (o.project == "") {
		return "provide exactly one of --workflow or --project"
	}
	if o.project != "" && (len(o.repositories) > 0 || o.startAgent) {
		return "Office projects do not accept --repository or --start-agent"
	}
	return ""
}

func (o createOptions) launchError() string {
	if o.startAgent && o.agentProfile == "" {
		return "--start-agent requires --agent-profile"
	}
	if !o.startAgent && o.agentProfile != "" {
		return "--agent-profile requires --start-agent"
	}
	if o.startAgent && o.description == "" && o.descriptionFile == "" {
		return "--start-agent requires --description or --description-file"
	}
	if o.description != "" && o.descriptionFile != "" {
		return "use --description or --description-file, not both"
	}
	return ""
}

func runTasksCreate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("tasks create", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	workspace := flags.String("workspace", "", "workspace ID")
	title := flags.String("title", "", "task title")
	externalID := flags.String("external-id", "", "caller-supplied idempotency ID")
	workflow := flags.String("workflow", "", "Kanban workflow ID")
	project := flags.String("project", "", "Office project ID")
	var repositories stringList
	flags.Var(&repositories, "repository", "Kanban repository ID (repeatable)")
	description := flags.String("description", "", "task description / initial prompt")
	descriptionFile := flags.String("description-file", "", "read the description from a file")
	priority := flags.String("priority", "", "task priority")
	startAgent := flags.Bool("start-agent", false, "explicitly launch the agent after creation")
	agentProfile := flags.String("agent-profile", "", "agent profile ID for --start-agent")
	if err := flags.Parse(args); err != nil {
		return usageError(stderr, createUsage)
	}
	options := createOptions{
		workspace: *workspace, title: *title, externalID: *externalID,
		workflow: *workflow, project: *project, description: *description,
		descriptionFile: *descriptionFile, priority: *priority,
		agentProfile: *agentProfile, startAgent: *startAgent,
		repositories: repositories, positionalArgs: flags.NArg(),
	}
	if message := options.validationError(); message != "" {
		return usageError(stderr, message)
	}
	body, err := buildCreateBody(*title, *externalID, *workflow, *project, *description, *descriptionFile,
		*priority, *agentProfile, *startAgent, repositories)
	if err != nil {
		return usageError(stderr, boundedError(err.Error()))
	}
	ctx, ok := openCommand(stdout, stderr, getenv)
	if !ok {
		return 1
	}
	response, err := ctx.client.SubmitTask(context.Background(), *workspace, body)
	return ctx.finish(response, err)
}

const createUsage = `usage: kandev remote tasks create --workspace ID --title TITLE --external-id ID
      (--workflow ID | --project ID) [--repository ID ...]
      [--description TEXT | --description-file PATH]
      [--priority PRIORITY] [--start-agent --agent-profile ID]`

func buildCreateBody(
	title, externalID, workflow, project, description, descriptionFile,
	priority, agentProfile string,
	startAgent bool,
	repositories []string,
) (apiv1.CreateTaskRequest, error) {
	if descriptionFile != "" {
		content, err := os.ReadFile(descriptionFile)
		if err != nil {
			return apiv1.CreateTaskRequest{}, fmt.Errorf("could not read --description-file: %w", err)
		}
		description = string(content)
	}
	body := apiv1.CreateTaskRequest{ExternalId: externalID, Title: &title}
	if workflow != "" {
		body.WorkflowId = &workflow
	}
	if project != "" {
		body.ProjectId = &project
	}
	if description != "" {
		body.Description = &description
	}
	if priority != "" {
		body.Priority = &priority
	}
	if startAgent {
		body.StartAgent = &startAgent
		if agentProfile != "" {
			body.AgentProfileId = &agentProfile
		}
	}
	if len(repositories) > 0 {
		ids := append([]string(nil), repositories...)
		body.RepositoryIds = &ids
	}
	return body, nil
}

func openCommand(stdout, stderr io.Writer, getenv func(string) string) (*commandContext, bool) {
	origin, err := normalizeOrigin(getenv(remoteURLEnv))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[kandev] %s\n", boundedError(err.Error()))
		return nil, false
	}
	token := strings.TrimSpace(getenv(agentTokenEnv))
	if token == "" {
		_, _ = fmt.Fprintf(stderr, "[kandev] %s is required\n", agentTokenEnv)
		return nil, false
	}
	cfID := strings.TrimSpace(getenv(cfAccessIDEnv))
	cfSecret := strings.TrimSpace(getenv(cfAccessKeyEnv))
	if (cfID == "") != (cfSecret == "") {
		_, _ = fmt.Fprintf(stderr, "[kandev] %s and %s must be set together\n", cfAccessIDEnv, cfAccessKeyEnv)
		return nil, false
	}
	httpClient := &http.Client{
		Timeout: requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	client, err := apiv1.NewClient(origin+"/api/v1/external", apiv1.WithHTTPClient(httpClient),
		apiv1.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", "Bearer "+token)
			if cfID != "" {
				req.Header.Set("CF-Access-Client-Id", cfID)
				req.Header.Set("CF-Access-Client-Secret", cfSecret)
			}
			return nil
		}))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "[kandev] invalid remote configuration: %s\n", boundedError(err.Error()))
		return nil, false
	}
	return &commandContext{
		stdout: stdout, stderr: stderr, client: client,
		secrets: []string{token, cfID, cfSecret},
	}, true
}

func normalizeOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%s is required", remoteURLEnv)
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("%s must be an absolute URL", remoteURLEnv)
	}
	if parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("%s must contain only an origin", remoteURLEnv)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
	case "http":
		ip := net.ParseIP(parsed.Hostname())
		if ip == nil || !ip.IsLoopback() {
			return "", fmt.Errorf("%s requires HTTPS except for numeric loopback HTTP origins", remoteURLEnv)
		}
	default:
		return "", fmt.Errorf("%s must use https", remoteURLEnv)
	}
	return strings.ToLower(parsed.Scheme) + "://" + parsed.Host, nil
}

func (c *commandContext) finish(response *http.Response, err error) int {
	body, code := c.readJSON(response, err)
	if code != 0 {
		return code
	}
	return c.writeJSON(body)
}

func (c *commandContext) finishAgents(response *http.Response, err error) int {
	body, code := c.readJSON(response, err)
	if code != 0 {
		return code
	}
	var options apiv1.TaskOptions
	if err := json.Unmarshal(body, &options); err != nil {
		_, _ = fmt.Fprintln(c.stderr, "[kandev] request failed: invalid task options response")
		return 1
	}
	result, err := json.Marshal(struct {
		Agents []apiv1.Agent `json:"agents"`
		Total  int           `json:"total"`
	}{Agents: options.Agents, Total: len(options.Agents)})
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "[kandev] could not write output")
		return 1
	}
	return c.writeJSON(result)
}

func (c *commandContext) diagnostic(message string) string {
	for _, secret := range c.secrets {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "***")
		}
	}
	return boundedError(securityutil.SanitizeCredentials(message))
}

func (c *commandContext) readJSON(response *http.Response, err error) ([]byte, int) {
	if err != nil {
		_, _ = fmt.Fprintf(c.stderr, "[kandev] request failed: %s\n", c.diagnostic(err.Error()))
		return nil, 1
	}
	defer func() { _ = response.Body.Close() }()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if readErr != nil {
		_, _ = fmt.Fprintln(c.stderr, "[kandev] request failed: could not read response")
		return nil, 1
	}
	if len(body) > maxResponseBytes {
		_, _ = fmt.Fprintln(c.stderr, "[kandev] request failed: response exceeds 4 MiB")
		return nil, 1
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		c.writeFailure(response, body)
		return nil, 1
	}
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		_, _ = fmt.Fprintf(c.stderr, "[kandev] HTTP %d: unexpected response content type\n", response.StatusCode)
		return nil, 1
	}
	if !json.Valid(body) {
		_, _ = fmt.Fprintln(c.stderr, "[kandev] request failed: response is not valid JSON")
		return nil, 1
	}
	return body, 0
}

func (c *commandContext) writeJSON(body []byte) int {
	if _, err := c.stdout.Write(body); err != nil {
		_, _ = fmt.Fprintln(c.stderr, "[kandev] could not write output")
		return 1
	}
	if len(body) == 0 || body[len(body)-1] != '\n' {
		if _, err := io.WriteString(c.stdout, "\n"); err != nil {
			_, _ = fmt.Fprintln(c.stderr, "[kandev] could not write output")
			return 1
		}
	}
	return 0
}

func (c *commandContext) writeFailure(response *http.Response, body []byte) {
	message := ""
	if strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		var payload apiv1.Error
		if json.Unmarshal(body, &payload) == nil {
			message = strings.TrimSpace(payload.Error)
		}
	}
	if message == "" {
		_, _ = fmt.Fprintf(c.stderr, "[kandev] HTTP %d %s\n", response.StatusCode, http.StatusText(response.StatusCode))
		return
	}
	_, _ = fmt.Fprintf(c.stderr, "[kandev] HTTP %d: %s\n", response.StatusCode, c.diagnostic(message))
}

func usageError(stderr io.Writer, message string) int {
	_, _ = fmt.Fprintln(stderr, "[kandev] "+message)
	return 2
}

func boundedError(message string) string {
	message = strings.TrimSpace(strings.ReplaceAll(message, "\n", " "))
	if len(message) <= maxErrorBytes {
		return message
	}
	return message[:maxErrorBytes] + "..."
}
