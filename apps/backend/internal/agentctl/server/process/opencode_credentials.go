package process

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/filelock"
	"github.com/kandev/kandev/internal/common/npmresolution"
	"github.com/kandev/kandev/internal/common/opencode"
	tools "github.com/kandev/kandev/internal/tools/installer"
)

const (
	openCodeCredentialStoreLockNamespace = "opencode-credential-stores"
	openCodeCredentialPreferOfflineArg   = "--prefer-offline"
	openCodeCredentialPreferOnlineArg    = "--prefer-online"
	openCodeCredentialStageStorePath     = "store_path"
	openCodeCredentialStageExport        = "export"
	openCodeCredentialStageImport        = "import"
	openCodeCredentialFalse              = "false"
)

// OpenCodeCredentialStatus returns only readiness, never credential data.
func (m *Manager) OpenCodeCredentialStatus(parent context.Context) (state string, err error) {
	m.startMu.Lock()
	if m.credentialImport || m.commandActive() || m.passthrough.Live() {
		m.startMu.Unlock()
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeAgentNotIdle, nil)
	}
	args, err := m.cfg.OpenCodeRuntime.CredentialCommand("export")
	if err != nil {
		m.startMu.Unlock()
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeUnsupportedRuntime, err)
	}
	args, err = m.prepareSessionArgs(args)
	dir := m.cfg.WorkDir
	if err == nil {
		m.credentialImport = true
	}
	m.startMu.Unlock()
	if err != nil {
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeExportFailed, err)
	}
	defer func() {
		if releaseErr := m.releaseOpenCodeCredentialAdmission(); releaseErr != nil {
			err = errors.Join(err, opencode.NewCredentialError(opencode.CredentialErrorCodeStoreLocked, releaseErr))
		}
	}()
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	storePath, err := m.openCodeCredentialStorePath(ctx)
	if err != nil {
		return "", err
	}
	lock, err := filelock.Acquire(ctx, openCodeCredentialStoreLockNamespace, storePath)
	if err != nil {
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeStoreLocked, err)
	}
	m.startMu.Lock()
	m.credentialStoreLock = lock
	m.startMu.Unlock()
	marker := openCodePendingMarker(storePath)
	if pending, err := inspectOpenCodePendingMarker(marker); err != nil {
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeStorePathUnresolved, err)
	} else if pending {
		return opencode.CredentialStorePending, nil
	}
	return m.inspectOpenCodeCredentials(ctx, args, dir)
}

func (m *Manager) inspectOpenCodeCredentials(ctx context.Context, args []string, dir string) (string, error) {
	data, err := m.runOpenCodeCredentialReadCommand(ctx, args, dir, openCodeCredentialStageExport)
	entries, ok := parseOpenCodeCredentialEntries(data, err)
	if !ok {
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeExportFailed, err)
	}
	if len(entries) == 0 {
		return opencode.CredentialStoreEmpty, nil
	}
	for _, entry := range entries {
		if entry.ID == "" {
			return "", opencode.NewCredentialError(opencode.CredentialErrorCodeExportFailed, nil)
		}
	}
	return opencode.CredentialStorePresent, nil
}

type openCodeCredentialEntry struct {
	ID string `json:"id"`
}

func parseOpenCodeCredentialEntries(data []byte, err error) ([]openCodeCredentialEntry, bool) {
	if err != nil || len(data) >= managedCommandOutputLimit {
		return nil, false
	}
	payload, ok := stripBenignOpenCodeNPMPreamble(data)
	if !ok {
		return nil, false
	}
	var entries []openCodeCredentialEntry
	if json.Unmarshal(payload, &entries) != nil || entries == nil {
		return nil, false
	}
	return entries, true
}

func stripBenignOpenCodeNPMPreamble(data []byte) ([]byte, bool) {
	return opencode.StripBenignNPMPreamble(data)
}

// ImportOpenCodeCredentials provisions the configured session through the CLI's
// merge contract. Credential values are carried only through stdin.
func (m *Manager) ImportOpenCodeCredentials(ctx context.Context, data []byte) (err error) {
	m.startMu.Lock()
	if m.credentialImport || m.commandActive() || m.passthrough.Live() {
		m.startMu.Unlock()
		return opencode.NewCredentialError(opencode.CredentialErrorCodeAgentNotIdle, nil)
	}
	args, err := m.cfg.OpenCodeRuntime.CredentialCommand("import")
	if err != nil {
		m.startMu.Unlock()
		return opencode.NewCredentialError(opencode.CredentialErrorCodeUnsupportedRuntime, err)
	}
	args, err = m.prepareSessionArgs(args)
	dir := m.cfg.WorkDir
	if err == nil {
		m.credentialImport = true
	}
	m.startMu.Unlock()
	if err != nil {
		return opencode.NewCredentialError(opencode.CredentialErrorCodeImportFailed, err)
	}
	defer func() {
		if releaseErr := m.releaseOpenCodeCredentialAdmission(); releaseErr != nil {
			err = errors.Join(err, opencode.NewCredentialError(opencode.CredentialErrorCodeStoreLocked, releaseErr))
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	storePath, err := m.openCodeCredentialStorePath(ctx)
	if err != nil {
		return err
	}
	lock, err := filelock.Acquire(ctx, openCodeCredentialStoreLockNamespace, storePath)
	if err != nil {
		return opencode.NewCredentialError(opencode.CredentialErrorCodeStoreLocked, err)
	}
	m.startMu.Lock()
	m.credentialStoreLock = lock
	m.startMu.Unlock()
	marker := openCodePendingMarker(storePath)
	ready, err := m.prepareOpenCodeBootstrap(ctx, marker, dir)
	if err != nil || ready {
		return err
	}
	// Import mutates the credential store. Do not replay it after an ambiguous failure.
	_, stderr, err := m.runManagedCommandInput(ctx, m.openCodeCredentialCommandSpec(args, dir), data)
	if err != nil {
		m.logOpenCodeCredentialFailure(openCodeCredentialStageImport, err, stderr)
		return opencode.NewCredentialError(opencode.CredentialErrorCodeImportFailed, err)
	}
	if err := os.Remove(marker); err != nil {
		return opencode.NewCredentialError(opencode.CredentialErrorCodeStorePathUnresolved, err)
	}
	if err := syncOpenCodeMarkerDirectory(marker); err != nil {
		return opencode.NewCredentialError(opencode.CredentialErrorCodeStorePathUnresolved, err)
	}
	return nil
}

func (m *Manager) prepareOpenCodeBootstrap(ctx context.Context, marker, dir string) (bool, error) {
	pending, markerErr := inspectOpenCodePendingMarker(marker)
	if markerErr != nil {
		return false, markerErr
	}
	if pending {
		return false, nil
	}
	exportArgs, exportErr := m.cfg.OpenCodeRuntime.CredentialCommand("export")
	if exportErr != nil {
		return false, opencode.NewCredentialError(opencode.CredentialErrorCodeUnsupportedRuntime, exportErr)
	}
	exportArgs, exportErr = m.prepareSessionArgs(exportArgs)
	if exportErr != nil {
		return false, opencode.NewCredentialError(opencode.CredentialErrorCodeExportFailed, exportErr)
	}
	state, inspectErr := m.inspectOpenCodeCredentials(ctx, exportArgs, dir)
	if inspectErr != nil {
		return false, inspectErr
	}
	if state == opencode.CredentialStorePresent {
		return true, nil
	}
	if err := persistOpenCodePendingMarker(marker); err != nil {
		return false, opencode.NewCredentialError(opencode.CredentialErrorCodeStorePathUnresolved, err)
	}
	return false, nil
}

func persistOpenCodePendingMarker(marker string) error {
	if err := os.MkdirAll(filepath.Dir(marker), 0700); err != nil {
		return errors.New("could not persist OpenCode bootstrap state")
	}
	file, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("could not persist OpenCode bootstrap state")
	}
	syncErr := file.Sync()
	closeErr := file.Close()
	if syncErr != nil || closeErr != nil {
		return errors.New("could not persist OpenCode bootstrap state")
	}
	return syncOpenCodeMarkerDirectory(marker)
}

func inspectOpenCodePendingMarker(marker string) (bool, error) {
	info, err := os.Lstat(marker)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
		return false, errors.New("could not inspect OpenCode bootstrap state")
	}
	return true, nil
}

func syncOpenCodeMarkerDirectory(marker string) error {
	dir, err := os.Open(filepath.Dir(marker))
	if err != nil {
		return errors.New("could not persist OpenCode bootstrap state")
	}
	syncErr := dir.Sync()
	closeErr := dir.Close()
	if syncErr != nil || closeErr != nil {
		return errors.New("could not persist OpenCode bootstrap state")
	}
	return nil
}

// Ask the public CLI for the effective store path, including OPENCODE_DB and
// XDG overrides. Kandev uses this path only as the identity for a file lock and
// the adjacent retry marker.
func (m *Manager) openCodeCredentialStorePath(ctx context.Context) (string, error) {
	args, err := m.cfg.OpenCodeRuntime.CredentialStoreCommand()
	if err != nil {
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeUnsupportedRuntime, err)
	}
	args, err = m.prepareSessionArgs(args)
	if err != nil {
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeStorePathUnresolved, err)
	}
	data, err := m.runOpenCodeCredentialReadCommand(ctx, args, m.cfg.WorkDir, openCodeCredentialStageStorePath)
	if err != nil {
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeStorePathUnresolved, err)
	}
	path, err := parseOpenCodeCredentialStorePath(data)
	if err != nil {
		return "", opencode.NewCredentialError(opencode.CredentialErrorCodeStorePathUnresolved, err)
	}
	return path, nil
}

func (m *Manager) runOpenCodeCredentialReadCommand(ctx context.Context, args []string, dir, stage string) ([]byte, error) {
	if len(args) == 0 {
		return nil, opencode.NewCredentialError(opencode.CredentialErrorCodeUnsupportedRuntime, errors.New("OpenCode credential command is empty"))
	}
	spec := m.openCodeCredentialCommandSpec(args, dir)
	stdout, stderr, err := runOpenCodeCredentialReadCommandWithRetry(
		ctx, m.cfg.OpenCodeRuntime, spec,
		func(ctx context.Context, spec tools.CommandSpec) ([]byte, []byte, error) {
			return m.runManagedCommandInput(ctx, spec, nil)
		},
	)
	if err != nil {
		m.logOpenCodeCredentialFailure(stage, err, stderr)
		return nil, err
	}
	return stdout, nil
}

func parseOpenCodeCredentialStorePath(data []byte) (string, error) {
	if len(data) >= managedCommandOutputLimit {
		return "", errors.New("OpenCode credential store output exceeded its limit")
	}
	var path string
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if isBenignOpenCodeNPMLine(line) {
			continue
		}
		if !filepath.IsAbs(line) || strings.ContainsAny(line, "\r\n\x00") {
			return "", errors.New("OpenCode credential store path was invalid")
		}
		if path != "" {
			return "", errors.New("OpenCode credential store path was ambiguous")
		}
		path = line
	}
	if path == "" {
		return "", errors.New("OpenCode credential store path was missing")
	}
	return path, nil
}

func isBenignOpenCodeNPMLine(line string) bool {
	return opencode.IsBenignNPMLine(line)
}

func (m *Manager) openCodeCredentialCommandSpec(args []string, dir string) tools.CommandSpec {
	env := make(map[string]string)
	for _, entry := range m.cfg.AgentEnv {
		eq := strings.IndexByte(entry, '=')
		if eq <= 0 {
			continue
		}
		env[entry[:eq]] = entry[eq+1:]
	}
	for _, key := range m.cfg.StripEnv {
		delete(env, key)
	}
	env["npm_config_loglevel"] = "error"
	env["npm_config_update_notifier"] = openCodeCredentialFalse
	return tools.CommandSpec{
		Path:     args[0],
		Args:     args[1:],
		Dir:      dir,
		Env:      env,
		StripEnv: append([]string(nil), m.cfg.StripEnv...),
	}
}

func (m *Manager) logOpenCodeCredentialFailure(stage string, err error, stderr []byte) {
	if m.logger == nil || err == nil {
		return
	}
	fields := []zap.Field{zap.String("stage", stage)}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr != nil {
		if code := exitErr.ExitCode(); code >= 0 {
			fields = append(fields, zap.Int("exit_code", code))
		}
	}
	if summary := npmresolution.AnalyzeManagedStartupDiagnostics(string(stderr)); summary.Complete && len(summary.Codes) > 0 {
		fields = append(fields, zap.String("npm_error_code", summary.Codes[0]))
	}
	m.logger.Warn("OpenCode credential operation failed", fields...)
}

type openCodeCredentialCommandRunner func(context.Context, tools.CommandSpec) ([]byte, []byte, error)

func runOpenCodeCredentialReadCommandWithRetry(
	ctx context.Context,
	runtime opencode.Runtime,
	spec tools.CommandSpec,
	run openCodeCredentialCommandRunner,
) ([]byte, []byte, error) {
	stdout, stderr, err := run(ctx, spec)
	if err == nil || ctx.Err() != nil {
		return stdout, stderr, err
	}
	retrySpec, ok := openCodeCredentialOnlineRetrySpec(runtime, spec, stderr)
	if !ok {
		return stdout, stderr, err
	}
	return run(ctx, retrySpec)
}

func openCodeCredentialOnlineRetrySpec(
	runtime opencode.Runtime,
	spec tools.CommandSpec,
	stderr []byte,
) (tools.CommandSpec, bool) {
	diagnostic := string(stderr)
	packageSpec := opencode.PackageV2 + "@" + runtime.Version
	summary := npmresolution.AnalyzeManagedStartupDiagnostics(diagnostic)
	if !summary.Complete || summary.UnclassifiedCode || len(summary.Codes) != 1 {
		return tools.CommandSpec{}, false
	}
	switch summary.Codes[0] {
	case "ETARGET":
		if !npmresolution.MatchesExactPackage(diagnostic, packageSpec) ||
			npmresolution.MatchesReleaseAgePolicy(diagnostic, packageSpec) {
			return tools.CommandSpec{}, false
		}
	default:
		if !npmresolution.IsTransientManagedStartupCode(summary.Codes[0]) {
			return tools.CommandSpec{}, false
		}
	}

	args := append([]string(nil), spec.Args...)
	preferenceIndex := -1
	for i, arg := range args {
		if arg != openCodeCredentialPreferOfflineArg {
			continue
		}
		if preferenceIndex >= 0 {
			return tools.CommandSpec{}, false
		}
		preferenceIndex = i
	}
	if preferenceIndex < 0 {
		return tools.CommandSpec{}, false
	}
	args[preferenceIndex] = openCodeCredentialPreferOnlineArg
	spec.Args = args
	return spec, true
}

func openCodePendingMarker(storePath string) string {
	return storePath + ".kandev-bootstrap-v1.pending"
}
