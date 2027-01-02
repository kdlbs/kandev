package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	sprites "github.com/superfly/sprites-go"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/remoteauth"
)

// uploadCredentials reads the remote_credentials metadata and uploads the selected
// credential files to the sprite. It also handles secret-based auth via
// remote_auth_secrets and agent auth setup scripts.
func (r *SpritesExecutor) uploadCredentials(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
	backend spriteBackend,
	token string,
	remoteHomeDir string,
	onProgress func(output, warning, warningDetail string),
) error {
	catalog := r.buildRemoteAuthCatalog()
	suppressCredentials := suppressDirectProviderCredentials(req)

	var selectedMethodIDs []string
	if !suppressCredentials {
		// Handle secret-based auth (e.g., GITHUB_TOKEN from a stored secret)
		if err := r.resolveAuthSecrets(ctx, req, catalog); err != nil {
			return err
		}

		// Run auth setup scripts for env-type methods (e.g., Claude Code credential files)
		r.runAuthSetupScripts(ctx, sprite, backend, token, req, catalog, onProgress)

		ids, err := selectedCredentialFiles(req)
		if err != nil {
			return err
		}
		// Ignore the retired host-global gh token method in stale profiles. GitHub
		// automation credentials are supplied by the workspace credential broker.
		selectedMethodIDs = r.resolveGHToken(ids)
	}
	selectedBundles := selectedPortableConfigBundleIDs(req.Metadata)
	if len(selectedMethodIDs) == 0 && len(selectedBundles) == 0 {
		return nil
	}

	fileMethods := make([]remoteauth.Method, 0, len(selectedMethodIDs))
	for _, methodID := range selectedMethodIDs {
		method, ok := catalog.FindMethod(methodID)
		if !ok {
			r.logger.Warn("unknown remote auth method, skipping", zap.String("method_id", methodID))
			continue
		}
		if method.Type != "files" {
			continue
		}
		fileMethods = append(fileMethods, method)
	}
	stepCtx, cancel := context.WithTimeout(ctx, spriteUploadTimeout)
	defer cancel()

	uploader := &spriteFileUploader{sprite: sprite, runtime: r, token: token, backend: backend}
	targetHomeDir := remoteHomeDir
	if targetHomeDir == "" {
		var err error
		targetHomeDir, err = r.resolveRemoteAuthHomeDir(stepCtx, req, uploader)
		if err != nil {
			return err
		}
	}
	if err := validateSpriteAuthHome(targetHomeDir); err != nil {
		return err
	}
	uploader.allowedRoot = targetHomeDir
	var uploadErr error
	if len(fileMethods) > 0 {
		uploadErr = UploadCredentialFiles(stepCtx, uploader, fileMethods, targetHomeDir, r.logger)
		if uploadErr != nil {
			r.logger.Warn("sprites executor: credential files failed; continuing with configuration bundles", zap.Error(uploadErr))
		}
	}
	if len(selectedBundles) > 0 && req.AgentConfig != nil {
		warnings := UploadPortableConfigBundles(stepCtx, uploader, req.AgentConfig, selectedBundles, targetHomeDir, r.logger)
		reportPortableConfigWarnings(req.OnProgress, warnings)
	}
	return uploadErr
}

// runAuthSetupScripts executes setup scripts for env-type auth methods whose env var
// is present in req.Env. This handles both secret-store-resolved and directly-injected env vars.
// The optional callback reports safe progress and warning details to the caller.
func (r *SpritesExecutor) runAuthSetupScripts(
	ctx context.Context,
	sprite *sprites.Sprite,
	backend spriteBackend,
	token string,
	req *ExecutorCreateRequest,
	catalog remoteauth.Catalog,
	onProgress func(output, warning, warningDetail string),
) {
	for _, spec := range catalog.Specs {
		for _, method := range spec.Methods {
			if method.Type != "env" || method.SetupScript == "" || method.EnvVar == "" {
				continue
			}
			if req.Env[method.EnvVar] == "" {
				continue
			}

			if onProgress != nil {
				onProgress(fmt.Sprintf("Setting up %s credentials...", spec.DisplayName), "", "")
			}

			stepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			_, err := r.runSpriteLauncher(stepCtx, token, sprite, backend, req,
				r.buildSpriteEnv(req.Env, req.AgentctlStartupConfig), []string{"sh", "-c", method.SetupScript}, nil)
			cancel()

			if err != nil {
				r.logger.Warn("auth setup script failed",
					zap.String("method_id", method.MethodID),
					zap.String("reason", spriteAuthSetupFailureDetail(err)))
				if onProgress != nil {
					onProgress("", fmt.Sprintf("%s credential setup failed", spec.DisplayName), spriteAuthSetupFailureDetail(err))
				}
			} else {
				r.logger.Debug("auth setup script completed",
					zap.String("method_id", method.MethodID))
			}
		}
	}
}

func spriteAuthSetupFailureDetail(err error) string {
	safeErr := safeSpriteCommandError(err)
	if errors.Is(safeErr, context.DeadlineExceeded) {
		return "The setup script timed out."
	}
	if errors.Is(safeErr, context.Canceled) {
		return "The setup script was canceled."
	}
	var exitErr *spriteCommandExitError
	if errors.As(safeErr, &exitErr) {
		return fmt.Sprintf("The setup script exited with status %d.", exitErr.status)
	}
	var statusErr *spriteCommandHTTPStatusError
	if errors.As(safeErr, &statusErr) {
		return fmt.Sprintf("Sprites rejected the setup command with HTTP %d.", statusErr.statusCode)
	}
	return "The setup script could not be completed."
}

// resolveGHToken filters the retired host-global gh token method from stale
// profiles. Explicit secret-backed GITHUB_TOKEN values are resolved separately.
func (r *SpritesExecutor) resolveGHToken(credentialIDs []string) []string {
	return removeID(credentialIDs, "gh_cli_token")
}

// resolveAuthSecrets reads remote_auth_secrets from metadata and resolves secret values
// into environment variables (e.g., gh_cli secret -> GITHUB_TOKEN).
func (r *SpritesExecutor) resolveAuthSecrets(
	ctx context.Context,
	req *ExecutorCreateRequest,
	catalog remoteauth.Catalog,
) error {
	authSecretsJSON := ""
	if req.ExecutorProfileResolved {
		authSecretsJSON = req.ExecutorProfileConfig["remote_auth_secrets"]
	} else {
		authSecretsJSON, _ = req.Metadata["remote_auth_secrets"].(string)
	}
	if authSecretsJSON == "" {
		return nil
	}
	var authSecrets map[string]*string
	if err := json.Unmarshal([]byte(authSecretsJSON), &authSecrets); err != nil {
		return fmt.Errorf("%w: selected authentication bindings are invalid", ErrSelectedAuthUnavailable)
	}
	for methodID, secretID := range authSecrets {
		if secretID == nil || *secretID == "" {
			continue
		}
		method, ok := catalog.FindMethod(methodID)
		if !ok || method.Type != "env" || method.EnvVar == "" {
			continue
		}
		if req.Env[method.EnvVar] != "" {
			continue
		}
		value, err := revealSelectedAuthSecret(ctx, r.secretStore, *secretID, req.WorkspaceID, method.EnvVar)
		if err != nil {
			return fmt.Errorf("%w: secret for %s", ErrSelectedAuthUnavailable, method.EnvVar)
		}
		if strings.TrimSpace(value) == "" || strings.Contains(value, "\x00") {
			return fmt.Errorf("%w: secret for %s is empty or invalid", ErrSelectedAuthUnavailable, method.EnvVar)
		}
		if req.Env == nil {
			req.Env = make(map[string]string)
		}
		req.Env[method.EnvVar] = value
		r.logger.Debug("set env from auth secret", zap.String("key", method.EnvVar), zap.String("method_id", methodID))
	}
	return nil
}

func (r *SpritesExecutor) buildRemoteAuthCatalog() remoteauth.Catalog {
	if r.agentList == nil {
		return remoteauth.BuildCatalog(nil)
	}
	return remoteauth.BuildCatalog(r.agentList.ListEnabled())
}

func (r *SpritesExecutor) resolveRemoteAuthHomeDir(
	ctx context.Context,
	req *ExecutorCreateRequest,
	cmdRunner commandOutputRunner,
) (string, error) {
	if req != nil && req.Metadata != nil {
		if override, ok := req.Metadata[MetadataKeyRemoteAuthHome].(string); ok {
			trimmed := strings.TrimSpace(override)
			if trimmed != "" {
				if err := validateSpriteAuthHome(trimmed); err != nil {
					return "", err
				}
				r.logger.Debug("using remote auth home override", zap.String("home_dir", trimmed))
				return trimmed, nil
			}
		}
	}

	if cmdRunner == nil {
		return "", fmt.Errorf("failed to resolve remote user home for credential upload: command runner unavailable")
	}

	out, err := cmdRunner.RunCommandOutput(ctx, "sh", "-lc", "printf %s \"$HOME\"")
	if err != nil {
		return "", fmt.Errorf("failed to resolve remote user home for credential upload: %w", err)
	}
	home := strings.TrimSpace(string(out))
	if home == "" {
		return "", fmt.Errorf("failed to resolve remote user home for credential upload: empty HOME")
	}
	if err := validateSpriteAuthHome(home); err != nil {
		return "", err
	}
	r.logger.Debug("resolved remote auth home", zap.String("home_dir", home))
	return home, nil
}

func removeID(ids []string, target string) []string {
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != target {
			result = append(result, id)
		}
	}
	return result
}
