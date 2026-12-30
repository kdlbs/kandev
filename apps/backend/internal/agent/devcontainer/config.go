// Package devcontainer turns a repository's devcontainer.json into the image and
// the setup commands of a task container.
//
// Only properties that describe the image and its setup are honored. A property
// that Kandev cannot apply is refused rather than skipped, above all one that
// would widen the container's access to its host: the repository, not the
// operator, writes this file.
package devcontainer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/tailscale/hujson"
)

// ErrNotFound reports a repository without a devcontainer.json.
var ErrNotFound = errors.New("repository has no devcontainer.json")

const jsonNull = "null"

// WorkspaceFolder is where Kandev's Docker runtimes clone the repository.
const WorkspaceFolder = "/workspace"

// configPaths are the single-configuration locations of the specification, in
// its order of precedence.
var configPaths = []string{".devcontainer/devcontainer.json", ".devcontainer.json"}

// Config is the supported part of one devcontainer.json.
type Config struct {
	// Path is the file's location in the repository.
	Path string
	// Image is set when the configuration names a published image.
	Image string
	// Build is set when the configuration builds a Dockerfile.
	Build *Build
	// ContainerEnv is baked into the image, so every process sees it.
	ContainerEnv map[string]string
	// SetupCommands run in the workspace after the clone, in order.
	SetupCommands []string
	// Ignored lists properties that have no effect in a Kandev container.
	Ignored []string
}

// Build describes a Dockerfile build. Paths are relative to the repository root.
type Build struct {
	Dockerfile string
	Context    string
	Target     string
	Args       map[string]string
}

type rawBuild struct {
	Dockerfile string            `json:"dockerfile"`
	Context    string            `json:"context"`
	Target     string            `json:"target"`
	Args       map[string]string `json:"args"`
}

type rawConfig struct {
	Image         string            `json:"image"`
	Build         json.RawMessage   `json:"build"`
	DockerFile    string            `json:"dockerFile"`
	Context       string            `json:"context"`
	ContainerEnv  map[string]string `json:"containerEnv"`
	OnCreate      json.RawMessage   `json:"onCreateCommand"`
	UpdateContent json.RawMessage   `json:"updateContentCommand"`
	PostCreate    json.RawMessage   `json:"postCreateCommand"`
}

// supportedProperties are read by Parse or carry no meaning for a container.
var supportedProperties = map[string]bool{
	"$schema": true, "name": true, "image": true, "build": true, "dockerFile": true,
	"context": true, "containerEnv": true, "onCreateCommand": true,
	"updateContentCommand": true, "postCreateCommand": true, "customizations": true,
}

// ignoredProperties only inform an editor or its user. Kandev reports them and
// continues.
var ignoredProperties = map[string]bool{
	"forwardPorts": true, "portsAttributes": true, "otherPortsAttributes": true,
	"hostRequirements": true, "secrets": true,
}

// fixedProperties describe behavior Kandev always has. Asking for exactly that
// is fine; asking for anything else is refused.
var fixedProperties = map[string][]string{
	"remoteUser":          {`"root"`, `"0"`},
	"containerUser":       {`"root"`, `"0"`},
	"workspaceFolder":     {`"` + WorkspaceFolder + `"`},
	"overrideCommand":     {"true"},
	"shutdownAction":      {`"none"`},
	"userEnvProbe":        {`"none"`},
	"waitFor":             {`"onCreateCommand"`, `"updateContentCommand"`, `"postCreateCommand"`},
	"updateRemoteUserUID": {"false"},
}

// refusedProperties are known and not supported. Their empty values ask for
// nothing and are fine.
var refusedProperties = map[string]bool{
	"appPort": true, "capAdd": true, "dockerComposeFile": true, "features": true, "init": true,
	"initializeCommand": true, "mounts": true, "overrideFeatureInstallOrder": true,
	"postAttachCommand": true, "postStartCommand": true, "privileged": true, "remoteEnv": true,
	"runArgs": true, "runServices": true, "securityOpt": true, "service": true, "workspaceMount": true,
}

// Parse reads one devcontainer.json, which allows comments and trailing commas.
func Parse(configPath string, data []byte) (*Config, error) {
	standard, err := hujson.Standardize(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", configPath, err)
	}
	var properties map[string]json.RawMessage
	if err := json.Unmarshal(standard, &properties); err != nil {
		return nil, fmt.Errorf("%s: %w", configPath, err)
	}
	ignored, refused := classify(properties)
	if len(refused) > 0 {
		return nil, fmt.Errorf("%s uses properties Kandev does not support: %s", configPath, strings.Join(refused, ", "))
	}
	var raw rawConfig
	if err := json.Unmarshal(standard, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", configPath, err)
	}

	cfg := &Config{Path: configPath, Image: strings.TrimSpace(raw.Image), Ignored: ignored}
	if cfg.Build, err = resolveBuild(configPath, raw); err != nil {
		return nil, err
	}
	if (cfg.Image == "") == (cfg.Build == nil) {
		return nil, fmt.Errorf("%s must name either an image or a Dockerfile", configPath)
	}
	if strings.ContainsAny(cfg.Image, " \t\r\n$") {
		return nil, fmt.Errorf("%s: invalid image %q", configPath, cfg.Image)
	}
	if cfg.ContainerEnv, err = resolveEnv(configPath, raw.ContainerEnv); err != nil {
		return nil, err
	}
	for _, command := range []struct {
		name string
		raw  json.RawMessage
	}{
		{"onCreateCommand", raw.OnCreate},
		{"updateContentCommand", raw.UpdateContent},
		{"postCreateCommand", raw.PostCreate},
	} {
		resolved, err := resolveCommand(command.raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", configPath, command.name, err)
		}
		cfg.SetupCommands = append(cfg.SetupCommands, resolved...)
	}
	return cfg, nil
}

// classify sorts the properties Parse does not read. Everything unknown is
// refused, whatever its value: skipping it could start something other than what
// the repository describes.
func classify(properties map[string]json.RawMessage) (ignored, refused []string) {
	for name, value := range properties {
		text := compactJSON(value)
		fixed, isFixed := fixedProperties[name]
		switch {
		case supportedProperties[name], isFixed && text == jsonNull, slices.Contains(fixed, text):
		case ignoredProperties[name]:
			ignored = append(ignored, name)
		case refusedProperties[name] && slices.Contains([]string{jsonNull, "false", "{}", "[]", `""`}, text):
		default:
			refused = append(refused, name)
		}
	}
	sort.Strings(ignored)
	sort.Strings(refused)
	return ignored, refused
}

// compactJSON removes the whitespace around tokens and decodes escapes, so that
// equal values have equal text. Whitespace inside a string stays.
func compactJSON(raw json.RawMessage) string {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return string(raw)
	}
	text, err := json.Marshal(value)
	if err != nil {
		return string(raw)
	}
	return string(text)
}

func resolveBuild(configPath string, raw rawConfig) (*Build, error) {
	build := rawBuild{}
	if len(raw.Build) > 0 {
		// `options` and `cacheFrom` change the build; dropping them is not an option.
		decoder := json.NewDecoder(bytes.NewReader(raw.Build))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&build); err != nil {
			return nil, fmt.Errorf("%s: build: %w", configPath, err)
		}
	}
	dockerfile, contextDir := build.Dockerfile, build.Context
	if dockerfile == "" {
		dockerfile = raw.DockerFile
	}
	if dockerfile == "" {
		return nil, nil
	}
	if contextDir == "" {
		contextDir = raw.Context
	}
	for name, value := range build.Args {
		if strings.Contains(value, "${") {
			return nil, fmt.Errorf("%s: build argument %q uses a variable, which is not supported", configPath, name)
		}
	}
	resolved := &Build{Target: build.Target, Args: build.Args}
	var err error
	if resolved.Dockerfile, err = repositoryPath(configPath, dockerfile); err != nil {
		return nil, err
	}
	if resolved.Context, err = repositoryPath(configPath, contextDir); err != nil {
		return nil, err
	}
	if resolved.Context != "." && !strings.HasPrefix(resolved.Dockerfile, resolved.Context+"/") {
		return nil, fmt.Errorf("%s: the Dockerfile must be inside the build context %q", configPath, resolved.Context)
	}
	return resolved, nil
}

// repositoryPath resolves a path written relative to devcontainer.json.
func repositoryPath(configPath, relative string) (string, error) {
	resolved := path.Join(path.Dir(configPath), relative)
	if path.IsAbs(relative) || resolved == ".." || strings.HasPrefix(resolved, "../") {
		return "", fmt.Errorf("%s: path %q leaves the repository", configPath, relative)
	}
	return resolved, nil
}

var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// resolveEnv substitutes the workspace variables. Any other variable is refused:
// ${localEnv:...} would hand the backend's environment to the repository.
func resolveEnv(configPath string, env map[string]string) (map[string]string, error) {
	folders := strings.NewReplacer(
		"${containerWorkspaceFolder}", WorkspaceFolder,
		"${containerWorkspaceFolderBasename}", path.Base(WorkspaceFolder),
	)
	resolved := make(map[string]string, len(env))
	for name, value := range env {
		value = folders.Replace(value)
		if !envNamePattern.MatchString(name) || strings.ContainsAny(value, "\r\n\x00") || strings.Contains(value, "${") {
			return nil, fmt.Errorf("%s: containerEnv %q is not supported", configPath, name)
		}
		resolved[name] = value
	}
	return resolved, nil
}

// resolveCommand accepts the specification's three forms: a shell string, an
// argument list, and an object of named commands. Named commands may run in
// parallel; here they run one after another, in name order.
func resolveCommand(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == jsonNull {
		return nil, nil
	}
	var line string
	if json.Unmarshal(raw, &line) == nil {
		if strings.TrimSpace(line) == "" {
			return nil, nil
		}
		return []string{line}, nil
	}
	var args []string
	if json.Unmarshal(raw, &args) == nil {
		if len(args) == 0 {
			return nil, nil
		}
		quoted := make([]string, len(args))
		for i, arg := range args {
			quoted[i] = shellQuote(arg)
		}
		return []string{strings.Join(quoted, " ")}, nil
	}
	var named map[string]json.RawMessage
	if err := json.Unmarshal(raw, &named); err != nil {
		return nil, errors.New("must be a string, a list or an object")
	}
	names := make([]string, 0, len(named))
	for name := range named {
		names = append(names, name)
	}
	sort.Strings(names)
	var commands []string
	for _, name := range names {
		if strings.HasPrefix(strings.TrimSpace(string(named[name])), "{") {
			return nil, fmt.Errorf("%q must be a string or a list", name)
		}
		nested, err := resolveCommand(named[name])
		if err != nil {
			return nil, err
		}
		commands = append(commands, nested...)
	}
	return commands, nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// WithSetup returns the prepare script followed by the setup commands. The
// prepare script gets a subshell, so its `exit 0` does not end the setup too,
// and each command a shell of its own.
//
// The commands run only after a successful prepare script. The first failure
// skips the rest and is reported, but does not change the exit status: some
// sessions refuse to start the agent when the prepare script fails.
//
// beforeSetup runs in between, in the shell of the setup commands: what the
// prepare script does to its environment ends with its subshell.
func (c *Config) WithSetup(prepareScript, beforeSetup string) string {
	if len(c.SetupCommands) == 0 {
		return prepareScript
	}
	commands := make([]string, len(c.SetupCommands))
	for i, command := range c.SetupCommands {
		commands[i] = "(cd " + WorkspaceFolder + " && sh -c " + shellQuote(command) + ")"
	}
	return "(\n" + prepareScript + `
)
kandev_prepare_status=$?
# ---- Setup commands from ` + c.Path + ` ----
if [ "$kandev_prepare_status" -eq 0 ]; then
` + beforeSetup + `
{ ` + strings.Join(commands, " &&\n") + `; } ||
echo "[kandev] a setup command from ` + c.Path + ` failed (exit $?), the remaining ones were skipped" >&2
fi
(exit "$kandev_prepare_status")
`
}
