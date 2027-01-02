package lifecycle

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	sprites "github.com/superfly/sprites-go"
	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle/skill"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/common/instructionrefs"
	"github.com/kandev/kandev/internal/scriptengine"
	"github.com/kandev/kandev/internal/task/models"
)

// validSlugRe matches slugs that are safe for use in shell commands and file paths.
var validSlugRe = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

type spriteOutputWriter func([]byte)

func (w spriteOutputWriter) Write(data []byte) (int, error) {
	w(data)
	return len(data), nil
}

func spriteProjectSkillDir(metadata map[string]interface{}) string {
	manifestJSON := getMetadataString(metadata, MetadataKeySkillManifestJSON)
	if manifestJSON == "" {
		return ""
	}
	var manifest struct {
		ProjectSkillDir string `json:"ProjectSkillDir"`
	}
	if err := json.Unmarshal([]byte(manifestJSON), &manifest); err != nil {
		return ""
	}
	if strings.TrimSpace(manifest.ProjectSkillDir) == "" {
		return skill.DefaultProjectSkillDir
	}
	return manifest.ProjectSkillDir
}

// createSprite creates a new sprite via the API (explicit POST, not lazy).
func (r *SpritesExecutor) createSprite(
	ctx context.Context,
	client *sprites.Client,
	token, name string,
	metadata map[string]interface{},
) (*sprites.Sprite, error) {
	config, configured, err := spriteResourceConfig(metadata)
	if err != nil {
		return nil, err
	}
	stepCtx, cancel := context.WithTimeout(ctx, spriteStepTimeout)
	defer cancel()

	r.logger.Debug("creating sprite via API", zap.String("sprite", name))
	var sprite *sprites.Sprite
	if configured {
		sprite, err = r.createSpriteWithResources(stepCtx, client, token, name, config)
	} else {
		sprite, err = client.CreateSprite(stepCtx, name, nil)
	}
	if err != nil {
		createErr := fmt.Errorf("failed to create sprite: %w", safeSpriteProviderError(err))
		if isDefiniteSpriteCreateRefusal(err) {
			return nil, &definiteSpriteCreateRefusalError{cause: createErr}
		}
		return nil, createErr
	}
	return sprite, nil
}

func (r *SpritesExecutor) uploadAgentctl(ctx, helperCtx context.Context, sprite *sprites.Sprite, backend spriteBackend, token string, onProgress PrepareProgressCallback) error {
	binaryPath, err := r.agentctlResolver.ResolveLinuxBinaryContext(helperCtx, onProgress)
	if err != nil {
		return fmt.Errorf("agentctl binary not found: %w", err)
	}

	data, err := os.ReadFile(binaryPath)
	if err != nil {
		return fmt.Errorf("failed to read agentctl binary: %w", err)
	}

	stepCtx, cancel := context.WithTimeout(ctx, spriteUploadTimeout)
	defer cancel()

	r.logger.Debug("uploading agentctl binary", zap.Int("size_bytes", len(data)))

	if err := r.writeGzipFileWithRetry(stepCtx, token, sprite, backend, "/usr/local/bin", "/usr/local/bin/agentctl", data, 0o755); err != nil {
		return fmt.Errorf("failed to upload agentctl: %w", err)
	}

	// Verify the binary is present and executable.
	if _, err := r.runSpriteCommandOutput(stepCtx, token, sprite, backend, "test", "-x", "/usr/local/bin/agentctl"); err != nil {
		return &spriteControllerProbeError{cause: err}
	}
	return nil
}

type spriteControllerProbeError struct{ cause error }

func (e *spriteControllerProbeError) Error() string { return "agent controller verification failed" }

func (e *spriteControllerProbeError) Unwrap() error { return e.cause }

type spriteSkillManifest struct {
	Skills []struct {
		Slug    string `json:"Slug"`
		Content string `json:"Content"`
		Files   []struct {
			Path    string `json:"Path"`
			Content string `json:"Content"`
		} `json:"Files"`
	} `json:"Skills"`
	Instructions []struct {
		Filename string `json:"Filename"`
		Content  string `json:"Content"`
	} `json:"Instructions"`
	WorkspaceSlug   string `json:"WorkspaceSlug"`
	AgentID         string `json:"AgentID"`
	AgentTypeID     string `json:"AgentTypeID"`
	ProjectSkillDir string `json:"ProjectSkillDir"`
}

// parseSpriteSkillManifest returns nil when the launch has no manifest, as for
// normal kanban tasks.
func parseSpriteSkillManifest(req *ExecutorCreateRequest) (*spriteSkillManifest, error) {
	raw := getMetadataString(req.Metadata, MetadataKeySkillManifestJSON)
	if raw == "" {
		return nil, nil
	}
	var manifest spriteSkillManifest
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		return nil, fmt.Errorf("unmarshal skill manifest: %w", err)
	}
	return &manifest, nil
}

// uploadSkillFiles uploads office skill and instruction files to a sprite.
// This is a no-op when the request metadata does not contain a skill manifest
// (i.e., for normal kanban tasks). Only office sessions set the manifest.
//
// Skills are written into the sprite's worktree at
// /workspace/<ProjectSkillDir>/kandev-<slug>/SKILL.md so the agent CLI's
// project-skill discovery picks them up natively. Instruction files
// (e.g. AGENTS.md) stay in the readable runtime tree at
// /usr/local/libexec/kandev/runtime/<ws>/instructions/<agentID>/.
func (r *SpritesExecutor) uploadSkillFiles(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
	backend spriteBackend,
	token string,
) error {
	manifest, err := parseSpriteSkillManifest(req)
	if err != nil || manifest == nil {
		return err
	}

	stepCtx, cancel := context.WithTimeout(ctx, spriteUploadTimeout)
	defer cancel()

	projectSkillDir := manifest.ProjectSkillDir
	if projectSkillDir == "" {
		projectSkillDir = skill.DefaultProjectSkillDir
	}

	// Wipe any kandev-* skills from a previous session and append the
	// git-exclude pattern. Both are best-effort: a sprite without git
	// init in /workspace just keeps the script's failures non-fatal.
	r.cleanSpriteKandevSkills(stepCtx, token, sprite, backend, projectSkillDir)

	// Upload each skill into /workspace/<projectSkillDir>/<skill.DirName(slug)>/SKILL.md.
	// skill.DirName is not injective (a "kandev-"-prefixed slug and its
	// unprefixed counterpart collide on the same directory) — the first
	// skill in manifest order claims a directory; later collisions are
	// skipped and logged rather than overwriting the first upload.
	claimedDirs := make(map[string]string, len(manifest.Skills))
	for _, sk := range manifest.Skills {
		if !validSlugRe.MatchString(sk.Slug) {
			continue
		}
		dirName := skill.DirName(sk.Slug)
		if owner, ok := claimedDirs[dirName]; ok {
			r.logger.Warn("skipping sprite skill upload: directory name collides with an already-uploaded skill",
				zap.String("slug", sk.Slug),
				zap.String("collides_with_slug", owner),
				zap.String("dir", dirName))
			continue
		}
		claimedDirs[dirName] = sk.Slug
		skillRoot := fmt.Sprintf("/workspace/%s/%s", projectSkillDir, dirName)
		skillPath := skillRoot + "/SKILL.md"
		if err := r.writeFileWithRetry(stepCtx, token, sprite, backend, spritesWorkspacePath, skillPath, []byte(sk.Content), 0o644); err != nil {
			return fmt.Errorf("upload skill file %q: %w", skillPath, err)
		}
		for _, file := range sk.Files {
			rel, ok := cleanSpriteSkillFilePath(file.Path)
			if !ok {
				continue
			}
			path := skillRoot + "/" + rel
			if err := r.writeFileWithRetry(stepCtx, token, sprite, backend, spritesWorkspacePath, path, []byte(file.Content), 0o644); err != nil {
				return fmt.Errorf("upload skill support file %q: %w", path, err)
			}
		}
	}

	r.ensureSpriteGitExclude(stepCtx, token, sprite, backend, projectSkillDir)

	if err := r.uploadManifestInstructions(stepCtx, sprite, manifest, backend, token); err != nil {
		return err
	}

	r.logger.Debug("uploaded skill files to sprite",
		zap.Int("skills", len(manifest.Skills)),
		zap.Int("instructions", len(manifest.Instructions)),
		zap.String("project_skill_dir", projectSkillDir))
	return nil
}

// uploadInstructionFiles delivers the launch manifest's instruction files and
// nothing else. A retained sandbox can predate the path that prompts reference,
// so a reconnect refreshes the files without touching the workspace.
func (r *SpritesExecutor) uploadInstructionFiles(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
	backend spriteBackend,
	token string,
) error {
	manifest, err := parseSpriteSkillManifest(req)
	if err != nil || manifest == nil {
		return err
	}
	stepCtx, cancel := context.WithTimeout(ctx, spriteUploadTimeout)
	defer cancel()
	return r.uploadManifestInstructions(stepCtx, sprite, manifest, backend, token)
}

func (r *SpritesExecutor) uploadManifestInstructions(
	ctx context.Context,
	sprite *sprites.Sprite,
	manifest *spriteSkillManifest,
	backend spriteBackend,
	token string,
) error {
	for _, instr := range manifest.Instructions {
		path := fmt.Sprintf("%s/%s/instructions/%s/%s",
			instructionrefs.SpritesRuntimeBase, manifest.WorkspaceSlug, manifest.AgentID, instr.Filename)
		if err := r.writeFileWithRetry(ctx, token, sprite, backend, "/usr/local/libexec", path, []byte(instr.Content), 0o644); err != nil {
			return fmt.Errorf("upload instruction file %q: %w", path, err)
		}
	}
	return nil
}

func cleanSpriteSkillFilePath(p string) (string, bool) {
	p = strings.TrimSpace(p)
	if p == "" || strings.Contains(p, "\\") {
		return "", false
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") ||
		strings.HasPrefix(cleaned, "/") ||
		cleaned == "SKILL.md" {
		return "", false
	}
	return cleaned, true
}

// cleanSpriteKandevSkills removes any kandev-* directories left over from
// a previous session in the sprite's worktree. Best-effort: failures are
// logged at debug because a fresh sprite has no skills dir to clean.
func (r *SpritesExecutor) cleanSpriteKandevSkills(ctx context.Context, token string, sprite *sprites.Sprite, backend spriteBackend, projectSkillDir string) {
	script := fmt.Sprintf("rm -rf /workspace/%s/kandev-* 2>/dev/null || true", projectSkillDir)
	if _, err := r.runSpriteCommandOutput(ctx, token, sprite, backend, "bash", "-c", script); err != nil {
		r.logger.Debug("clean kandev skills in sprite (non-fatal)", zap.Error(err))
	}
}

// ensureSpriteGitExclude appends "<projectSkillDir>/kandev-*" to
// /workspace/.git/info/exclude inside the sprite. Best-effort: a sprite
// without a git-initialised /workspace is fine.
func (r *SpritesExecutor) ensureSpriteGitExclude(ctx context.Context, token string, sprite *sprites.Sprite, backend spriteBackend, projectSkillDir string) {
	pattern := projectSkillDir + "/kandev-*"
	// Resolve gitdir for both regular repos (.git is a dir) and linked
	// worktrees (.git is a file with "gitdir: ..."). Then idempotently
	// append the pattern.
	script := `set -e
if [ ! -e /workspace/.git ]; then exit 0; fi
if [ -d /workspace/.git ]; then
  gitdir=/workspace/.git
else
  gitdir=$(sed -n 's/^gitdir: //p' /workspace/.git)
fi
[ -z "$gitdir" ] && exit 0
mkdir -p "$gitdir/info"
grep -qxF '` + pattern + `' "$gitdir/info/exclude" 2>/dev/null || echo '` + pattern + `' >> "$gitdir/info/exclude"
`
	if _, err := r.runSpriteCommandOutput(ctx, token, sprite, backend, "bash", "-c", script); err != nil {
		r.logger.Debug("ensure git exclude in sprite (non-fatal)", zap.Error(err))
	}
}

// runPrepareScript resolves the prepare script with scriptengine and executes it,
// streaming stdout/stderr output through the onOutput callback.
func (r *SpritesExecutor) runPrepareScript(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
	backend spriteBackend,
	token string,
	onOutput func(string),
) error {
	_, err := r.runPrepareScriptWithResult(ctx, sprite, req, backend, token, onOutput)
	return err
}

func (r *SpritesExecutor) runPrepareScriptWithResult(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
	backend spriteBackend,
	token string,
	onOutput func(string),
) (scriptRunResult, error) {
	script, err := r.resolvePrepareScript(req)
	if err != nil {
		return scriptRunResult{}, err
	}
	if script == "" {
		r.logger.Debug("no prepare script configured, skipping")
		return scriptRunResult{}, nil
	}
	requiredScript, err := r.resolveRequiredPrepareScript(req)
	if err != nil {
		return scriptRunResult{}, err
	}

	r.logger.Debug("running prepare script")
	env := r.buildSpriteEnv(req.Env, req.AgentctlStartupConfig)
	if req.StateLayout == string(models.TaskSessionStateLayoutDurableStateV1) {
		env = append(env, "AGENTCTL_AUTH_TOKEN="+getMetadataString(req.Metadata, MetadataKeySpritesControlToken))
	}
	prepareInvocation, requiredInvocation, err := newScriptRunnerInvocations(
		script, requiredScript, "bash", constants.SetupScriptTimeout,
	)
	if err != nil {
		return scriptRunResult{}, err
	}
	progress := &spritePrepareProgressCollector{onOutput: onOutput}
	run := func(runCtx context.Context, command string) (string, error) {
		callback := progress.callbackFor(command, prepareInvocation.confirmCommand, requiredInvocation.confirmCommand)
		if command == prepareInvocation.confirmCommand || command == requiredInvocation.confirmCommand {
			output, runErr := r.runSpriteCommandCombinedStreaming(runCtx, token, sprite, backend, req, callback, "bash", "-c", command)
			return string(output), runErr
		}
		output, runErr := r.runSpriteLauncher(runCtx, token, sprite, backend, req, env, []string{"bash", "-c", command}, callback)
		return string(output), runErr
	}
	result, runErr := runScriptWithRequiredInvocations(
		preparationContext(ctx), prepareInvocation, requiredInvocation, run,
	)
	if runErr != nil {
		return result, prepareScriptFailureError(runErr)
	}
	return result, nil
}

type spritePrepareOutputStream struct {
	mu       sync.Mutex
	output   bytes.Buffer
	req      *ExecutorCreateRequest
	onOutput func(string)
}

type spritePrepareProgressCollector struct {
	mu       sync.Mutex
	runs     int
	prepare  string
	required string
	onOutput func(string)
}

func (c *spritePrepareProgressCollector) callbackFor(command string, confirmCommands ...string) func(string) {
	for _, confirmCommand := range confirmCommands {
		if command == confirmCommand {
			return nil
		}
	}
	if c.onOutput == nil {
		return nil
	}
	c.mu.Lock()
	required := c.runs > 0
	c.runs++
	c.mu.Unlock()
	return func(output string) {
		c.mu.Lock()
		if required {
			c.required = output
		} else {
			c.prepare = output
		}
		combined := strings.TrimSpace(c.prepare + "\n" + c.required)
		c.mu.Unlock()
		if combined != "" {
			c.onOutput(combined)
		}
	}
}

func (s *spritePrepareOutputStream) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.output.Write(data); err != nil {
		return 0, err
	}
	if s.onOutput != nil {
		if output := spritePrepareProgress(s.output.String(), s.req); output != "" {
			s.onOutput(output)
		}
	}
	return len(data), nil
}

func (s *spritePrepareOutputStream) Bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.output.Bytes()...)
}

func spritePrepareProgress(raw string, req *ExecutorCreateRequest) string {
	output := stripPrepareANSI(raw)
	if spriteHostLogin(req) && req.Env["GH_TOKEN"] != "" {
		secret := req.Env["GH_TOKEN"]
		output = strings.ReplaceAll(output, secret, "[REDACTED]")
		// Hold a trailing fragment until the next chunk disambiguates it.
		for length := min(len(secret)-1, len(output)); length > 0; length-- {
			if strings.HasSuffix(output, secret[:length]) {
				output = output[:len(output)-length]
				break
			}
		}
	}
	return lastLines(output, spriteOutputMaxLines)
}

// resolvePrepareScript builds the resolved prepare script using scriptengine.
//
// The kandev-managed feature-branch checkout is appended as an invariant
// postlude after the user's script — see executor_docker.go for the same
// pattern. Profiles created in the UI snapshot the default at create time,
// so without an unconditional postlude older Sprites profiles would still
// commit straight onto main.
func (r *SpritesExecutor) resolvePrepareScript(req *ExecutorCreateRequest) (string, error) {
	script := getMetadataString(req.Metadata, MetadataKeySetupScript)
	if isLegacySpritesPrepareScript(script) {
		script = DefaultPrepareScript("sprites")
	}
	if script == "" {
		script = DefaultPrepareScript("sprites")
	}
	if script == "" {
		return "", nil
	}
	script = withBranchCheckout(req, script)
	if binding, ok := req.RemoteContributions[""]; ok {
		contributionScript, err := scriptengine.RemoteContributionSetupScript(&binding)
		if err != nil {
			return "", err
		}
		script += contributionScript
	}
	if destination, ok := req.ContributionDestinations[""]; ok {
		destinationScript, err := scriptengine.ContributionDestinationSetupScript(&destination)
		if err != nil {
			return "", err
		}
		script += destinationScript
	}

	installScripts := r.collectAgentInstallScripts(req)
	injector := injectGitHubTokenIntoCloneURL
	if spriteHostLogin(req) {
		injector = spriteCloneURL
		script = strings.ReplaceAll(script, "{{kandev.agentctl.start}}", "(\nunset GH_TOKEN GITHUB_TOKEN\n{{kandev.agentctl.start}}\n)")
	}

	resolver := scriptengine.NewResolver().
		WithStatic(map[string]string{"repository.clone_url": "''"}).
		WithProvider(scriptengine.WorkspaceProvider(spritesWorkspacePath)).
		WithProvider(scriptengine.AgentctlProvider(r.agentctlPort, spritesWorkspacePath)).
		WithProvider(func() map[string]string {
			// The upload already verified the root-owned executable before user setup.
			return map[string]string{"kandev.agentctl.install": "test -x /usr/local/bin/agentctl"}
		}).
		WithProvider(scriptengine.GitIdentityProvider(req.Metadata)).
		WithProvider(scriptengine.GitHubAuthProvider(req.Env)).
		WithProvider(scriptengine.AgentInstallProvider(installScripts)).
		WithProvider(scriptengine.WorktreeProvider(
			"",
			spritesWorkspacePath,
			getMetadataString(req.Metadata, MetadataKeyWorktreeID),
			getMetadataString(req.Metadata, MetadataKeyWorktreeBranch),
			getMetadataString(req.Metadata, MetadataKeyBaseBranch),
		)).
		WithProvider(scriptengine.RepositoryProvider(
			req.Metadata,
			req.Env,
			getGitRemoteURL,
			injector,
		))

	if req.StateLayout == string(models.TaskSessionStateLayoutDurableStateV1) &&
		getMetadataString(req.Metadata, MetadataKeySpritesControlToken) == "" {
		token, err := generateBootstrapNonce()
		if err != nil {
			return "", err
		}
		if req.Metadata == nil {
			req.Metadata = map[string]interface{}{}
		}
		req.Metadata[MetadataKeySpritesControlToken] = token
	}
	resolved := resolver.Resolve(script)
	if exports := spritesDurableStateEnv(req); exports != "" {
		resolved = exports + "\n" + resolved
	}
	return resolved, nil
}

// collectAgentInstallScripts extracts agent IDs from the executor profile metadata
// and the current task's agent config, then collects their install scripts.
func (r *SpritesExecutor) collectAgentInstallScripts(req *ExecutorCreateRequest) []string {
	agentIDs := map[string]bool{}

	// Always include the current task's agent.
	if req.AgentConfig != nil {
		agentIDs[req.AgentConfig.ID()] = true
	}

	// Extract agent IDs from remote_credentials (e.g., "agent:claude-code:files:0").
	if credsJSON, _ := req.Metadata["remote_credentials"].(string); credsJSON != "" {
		var methodIDs []string
		if json.Unmarshal([]byte(credsJSON), &methodIDs) == nil {
			for _, id := range methodIDs {
				if agentID := extractAgentID(id); agentID != "" {
					agentIDs[agentID] = true
				}
			}
		}
	}

	// Extract agent IDs from remote_auth_secrets (e.g., "agent:codex:env:OPENAI_API_KEY").
	if secretsJSON, _ := req.Metadata["remote_auth_secrets"].(string); secretsJSON != "" {
		var secretsMap map[string]string
		if json.Unmarshal([]byte(secretsJSON), &secretsMap) == nil {
			for methodID := range secretsMap {
				if agentID := extractAgentID(methodID); agentID != "" {
					agentIDs[agentID] = true
				}
			}
		}
	}

	// Look up install scripts from the agent list.
	var scripts []string
	if r.agentList != nil {
		for _, ag := range r.agentList.ListEnabled() {
			if agentIDs[ag.ID()] {
				scripts = append(scripts, ag.InstallScript())
			}
		}
	}
	return scripts
}

// extractAgentID extracts the agent ID from method IDs like "agent:claude-code:env:TOKEN".
func extractAgentID(methodID string) string {
	parts := strings.SplitN(methodID, ":", 3)
	if len(parts) >= 2 && parts[0] == "agent" {
		return parts[1]
	}
	return ""
}

// createAgentInstance creates a per-instance server on the agentctl control server
// running inside the sprite. Returns the port of the per-instance server.
func spritesAgentctlCreateRequest(req *ExecutorCreateRequest) (agentctl.CreateInstanceRequest, error) {
	instanceReq := agentctlInstanceRequest(req, spritesWorkspacePath)
	journalPath, err := spritesAgentctlJournalPath(req)
	if err != nil {
		return agentctl.CreateInstanceRequest{}, err
	}
	if spriteHostLogin(req) && !selectedCheckoutIsPullRequest(req.Metadata) {
		instanceReq.Env, err = spriteGitLoginEnv(instanceReq.Env)
		if err != nil {
			return agentctl.CreateInstanceRequest{}, fmt.Errorf("compose Sprite Git configuration: %w", err)
		}
	}
	// Sprite images choose Node.js from the working directory, so the repository
	// must not decide which one starts the agent.
	instanceReq.IsolateAgentNode = true
	instanceReq.DurableJournalPath = journalPath
	instanceReq.DurableJournalInitialize = cloneBoolPointer(req.DurableJournalInitialize)
	return instanceReq, nil
}

func (r *SpritesExecutor) createAgentInstance(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	req *ExecutorCreateRequest,
) (*agentctl.CreateInstanceResponse, error) {
	instanceReq, err := spritesAgentctlCreateRequest(req)
	if err != nil {
		return nil, err
	}
	if err := r.prepareSpritePush(ctx, token, sprite, backend, req); err != nil {
		return nil, err
	}
	stepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if err := requireBuiltinRemoteHelper(stepCtx, req, func(ctx context.Context) ([]byte, error) {
		return r.runSpriteCommandOutput(ctx, token, sprite, backend, "curl", "-sf", fmt.Sprintf("http://localhost:%d/identity", r.agentctlPort))
	}); err != nil {
		return nil, err
	}

	instanceReq.RichOutputPublication = req.RichOutputPublication
	reqJSON, err := json.Marshal(instanceReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal instance request: %w", err)
	}

	out, err := r.runSpriteCommandInput(stepCtx, token, sprite, backend, "sh", bytes.NewReader(reqJSON), "-c",
		fmt.Sprintf("curl -sf -X POST http://localhost:%d/api/v1/instances -H 'Content-Type: application/json' -d @-", r.agentctlPort))
	if err != nil {
		return nil, fmt.Errorf("failed to create agent instance: %w", err)
	}

	var resp agentctl.CreateInstanceResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse instance response: %w (output: %s)", err, string(out))
	}
	if resp.Port < 1 || resp.Port > 65535 || resp.ID == "" {
		return nil, fmt.Errorf("agentctl returned an invalid instance response")
	}

	r.logger.Debug("agent instance created inside sprite",
		zap.String("instance_id", resp.ID),
		zap.Int("port", resp.Port))

	return &resp, nil
}

func agentctlInstanceRequest(req *ExecutorCreateRequest, workspacePath string) agentctl.CreateInstanceRequest {
	agentEnv := selectedCheckoutAgentEnv(req.Env, req.Metadata)
	delete(agentEnv, spriteAccountTokenEnv)
	request := agentctl.CreateInstanceRequest{
		ID:                    req.InstanceID,
		ScopedMCPRoutes:       true,
		WorkspacePath:         workspacePath,
		SessionID:             req.SessionID,
		TaskID:                req.TaskID,
		WorkspaceID:           req.WorkspaceID,
		Protocol:              req.Protocol,
		CodexAppServerEnabled: req.CodexAppServerEnabled,
		AgentType:             agentTypeFromReq(req),
		AutoApprovePermissions: autoApprovePermissionsOverride(
			req.AutoApprovePermissions,
			req.AutoApprovePermissionsOverride,
		),
		McpServers:                 req.McpServers,
		McpMode:                    req.McpMode,
		PromptSuggestions:          req.PromptSuggestions,
		CopilotNativeSessionEvents: req.CopilotNativeSessionEvents,
		SessionNotices:             req.SessionNotices,
		McpProviders:               req.McpProviders,
		McpProfile:                 req.McpProfile,
		NamespacesMCPToolsByServer: namespacesMCPToolsByServerFromReq(req),
		RequiresProcessKill:        requiresProcessKillFromReq(req),
		OfflineBudgetMinutes:       offlineBudgetFromMetadata(req.Metadata),
		StripEnv:                   spriteStripEnvFromReq(req),
		ProviderGatewayAuth:        req.ProviderGatewayAuth,
		BaseBranches:               getMetadataStringMap(req.Metadata, MetadataKeyBaseBranches),
		RemoteContributions:        req.RemoteContributions,
		ContributionDestinations:   req.ContributionDestinations,
		ComparisonTargets:          req.ComparisonTargets,
		DeliveryStreamID:           req.DeliveryStreamID,
		DeliveryJournalSetAsideID:  req.DeliveryJournalSetAsideID,
		DeliveryIncarnationID:      req.DeliveryIncarnationID,
		DeliveryHarnessGeneration:  req.DeliveryHarnessGeneration,
		Env:                        agentEnv,
		OpenCodePluginRuntime:      req.OpenCodePluginRuntime,
	}
	applyAgentAuthPolicyToCreateRequest(&request, req)
	return request
}

func spriteStripEnvFromReq(req *ExecutorCreateRequest) []string {
	stripEnv := append([]string(nil), stripEnvFromReq(req)...)
	for _, key := range stripEnv {
		if key == spriteAccountTokenEnv {
			return stripEnv
		}
	}
	return append(stripEnv, spriteAccountTokenEnv)
}

type spriteReconnectInstanceControl interface {
	Delete(context.Context, string) error
	Create(context.Context, *ExecutorCreateRequest) (*agentctl.CreateInstanceResponse, error)
}

type liveSpriteReconnectInstanceControl struct {
	executor *SpritesExecutor
	sprite   *sprites.Sprite
	token    string
	backend  spriteBackend
}

func (c liveSpriteReconnectInstanceControl) Delete(ctx context.Context, instanceID string) error {
	return c.executor.deleteAgentInstance(ctx, c.token, c.sprite, c.backend, instanceID)
}

func (c liveSpriteReconnectInstanceControl) Create(ctx context.Context, req *ExecutorCreateRequest) (*agentctl.CreateInstanceResponse, error) {
	return c.executor.createAgentInstance(ctx, c.token, c.sprite, c.backend, req)
}

func replaceSpriteReconnectInstance(
	ctx context.Context,
	control spriteReconnectInstanceControl,
	req *ExecutorCreateRequest,
	instanceID string,
) (*agentctl.CreateInstanceResponse, error) {
	if err := control.Delete(ctx, instanceID); err != nil {
		return nil, err
	}
	return control.Create(ctx, req)
}

func (r *SpritesExecutor) deleteAgentInstance(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	instanceID string,
) error {
	stepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if out, err := r.runSpriteCommandCombined(stepCtx, token, sprite, backend, "sh", "-c",
		fmt.Sprintf("curl -sf -X DELETE http://localhost:%d/api/v1/instances/%s", r.agentctlPort, url.PathEscape(instanceID))); err != nil {
		return fmt.Errorf("delete agent instance for GitHub credential refresh: %w (output: %s)", err, string(out))
	}
	return nil
}

// getExistingInstancePort queries agentctl inside the sprite to check if a
// previously created instance is still running. Returns its port if found.
func (r *SpritesExecutor) getExistingInstancePort(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	instanceID string,
) (int, error) {
	info, err := r.getExistingInstanceInfo(ctx, token, sprite, backend, instanceID)
	if err != nil {
		return 0, err
	}
	return info.Port, nil
}

func (r *SpritesExecutor) getExistingInstanceInfo(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	instanceID string,
) (*agentctl.InstanceInfo, error) {
	if instanceID == "" {
		return nil, fmt.Errorf("no instance ID")
	}

	stepCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	proxy, err := r.createPortForwardingSession(stepCtx, token, sprite, backend, sprite.Name(), r.agentctlPort)
	if err != nil {
		return nil, fmt.Errorf("open Sprite agentctl proxy for instance %s: %w", instanceID, err)
	}
	defer r.closeProxySession(proxy)
	if proxy.localPort <= 0 {
		return nil, fmt.Errorf("sprite agentctl proxy for instance %s has no local address", instanceID)
	}

	requestURL := fmt.Sprintf("http://127.0.0.1:%d/api/v1/instances/%s", proxy.localPort, url.PathEscape(instanceID))
	request, err := http.NewRequestWithContext(stepCtx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create instance lookup request: %w", err)
	}
	transport := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	response, err := (&http.Client{Transport: transport, Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return nil, fmt.Errorf("instance %s not found: %w", instanceID, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		if response.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("%w: %q", agentctl.ErrInstanceNotFound, instanceID)
		}
		return nil, fmt.Errorf("instance %s lookup returned HTTP %d", instanceID, response.StatusCode)
	}
	const maxInstanceInfoBytes = 64 * 1024
	out, err := io.ReadAll(io.LimitReader(response.Body, maxInstanceInfoBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read exact instance response: %w", err)
	}
	if len(out) > maxInstanceInfoBytes {
		return nil, fmt.Errorf("instance %s response exceeds %d bytes", instanceID, maxInstanceInfoBytes)
	}

	var info agentctl.InstanceInfo
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, fmt.Errorf("failed to parse exact instance response: %v", err)
	}
	if info.Port == 0 || info.ID != instanceID {
		return nil, fmt.Errorf("agentctl returned a different instance for %q", instanceID)
	}

	r.logger.Info("reusing existing agent instance",
		zap.String("instance_id", instanceID),
		zap.Int("port", info.Port))
	return &info, nil
}

const (
	spriteAgentStatusReady   = "ready"
	spriteAgentStatusRunning = "running"
	spriteAgentStatusStopped = "stopped"
)

// isAgentSubprocessRunning checks whether the agent subprocess (e.g., Claude Code)
// is still alive inside an existing agentctl instance by querying the status endpoint.
func (r *SpritesExecutor) isAgentSubprocessRunning(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	instancePort int,
) bool {
	status, err := r.spriteAgentSubprocessStatus(ctx, token, sprite, backend, instancePort)
	if err != nil {
		return false
	}
	alive := status == spriteAgentStatusRunning || status == spriteAgentStatusReady
	r.logger.Debug("checked agent subprocess status",
		zap.Int("instance_port", instancePort),
		zap.String("agent_status", status),
		zap.Bool("alive", alive))
	return alive
}

func (r *SpritesExecutor) spriteAgentSubprocessStatus(ctx context.Context, token string, sprite *sprites.Sprite, backend spriteBackend, instancePort int) (string, error) {
	statusCmd := fmt.Sprintf("curl -sf http://localhost:%d/api/v1/status", instancePort)
	stepCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	out, err := r.runSpriteCommandOutput(stepCtx, token, sprite, backend, "sh", "-c", statusCmd)
	if err != nil {
		return "", err
	}

	var status struct {
		AgentStatus string `json:"agent_status"`
	}
	if err := json.Unmarshal(out, &status); err != nil {
		return "", err
	}
	return status.AgentStatus, nil
}

func agentTypeFromReq(req *ExecutorCreateRequest) string {
	if req.AgentConfig != nil {
		return req.AgentConfig.ID()
	}
	return ""
}

// requiresProcessKillFromReq returns the agent's RequiresProcessKill setting
// from its RuntimeConfig (false when unset).
func requiresProcessKillFromReq(req *ExecutorCreateRequest) bool {
	if req == nil || req.AgentConfig == nil {
		return false
	}
	rt := req.AgentConfig.Runtime()
	if rt == nil {
		return false
	}
	return rt.RequiresProcessKill
}

// namespacesMCPToolsByServerFromReq returns the agent's MCP tool presentation
// setting from its RuntimeConfig (false when unset).
func namespacesMCPToolsByServerFromReq(req *ExecutorCreateRequest) bool {
	if req == nil || req.AgentConfig == nil {
		return false
	}
	rt := req.AgentConfig.Runtime()
	return rt != nil && rt.NamespacesMCPToolsByServer
}

// stripEnvFromReq returns the agent's StripEnv list from its RuntimeConfig
// (nil when unset). Used by remote executors (SSH, Sprites) that serialize
// the CreateInstanceRequest over the wire.
func stripEnvFromReq(req *ExecutorCreateRequest) []string {
	if req == nil || req.AgentConfig == nil {
		return nil
	}
	rt := req.AgentConfig.Runtime()
	if rt == nil {
		return nil
	}
	return rt.StripEnv
}

func (r *SpritesExecutor) waitForHealth(ctx context.Context, sprite *sprites.Sprite, backend spriteBackend, token string) error {
	deadline := time.Now().Add(spriteHealthTimeout)
	healthURL := fmt.Sprintf("http://localhost:%d/health", r.agentctlPort)

	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		out, err := r.runSpriteCommandOutput(checkCtx, token, sprite, backend, "curl", "-sf", healthURL)
		cancel()

		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && len(out) > 0 {
			r.logger.Debug("agentctl is healthy in sprite")
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(spriteHealthRetryWait):
		}
	}
	return fmt.Errorf("agentctl did not become healthy within %v", spriteHealthTimeout)
}
