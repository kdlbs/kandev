package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/managedruntime"
)

// nodeLookupTimeout bounds the toolchain call made outside the workspace.
const nodeLookupTimeout = 10 * time.Second

// processReplacer starts argv in place of the launcher. It returns only when it
// cannot, or in tests.
type processReplacer func(path string, argv, env []string) int

const (
	npxCacheOption  = "--cache"
	npxPrefixOption = "--prefix"
)

// npxCommand is an npx invocation split at its package.
type npxCommand struct {
	options []string
	spec    string
	args    []string
}

// parseNpxCommand accepts only the options that Kandev passes to npx, so an
// unknown form is never mistaken for a pinned package.
func parseNpxCommand(command []string) (npxCommand, bool) {
	for i := 1; i < len(command); i++ {
		switch arg := command[i]; {
		case arg == "-y" || arg == "--yes" || arg == "--prefer-offline" || arg == "--prefer-online":
		case arg == npxPrefixOption || arg == npxCacheOption:
			i++
		case strings.HasPrefix(arg, "-") || managedruntime.ValidateExactPackageSpec(arg) != nil:
			return npxCommand{}, false
		default:
			return npxCommand{options: command[1:i], spec: arg, args: command[i+1:]}, true
		}
	}
	return npxCommand{}, false
}

// runAgentLaunch is `agentctl agent-launch -- npx ...`. It runs in the task
// workspace with the agent environment, and starts the agent with the Node.js
// that $HOME selects, so the repository's toolchain files cannot stop it.
func runAgentLaunch(args []string, stderr io.Writer, replace processReplacer) int {
	if len(args) < 2 || args[0] != "--" {
		_, _ = fmt.Fprintln(stderr, "agent-launch: expected -- followed by a command")
		return 2
	}
	command := args[1:]
	nodeDir, err := outsideNodeDirectory()
	if err != nil {
		return replaceWithCommand(command, os.Environ(), stderr, replace)
	}
	toolEnv := environWithLeadingPath(os.Environ(), nodeDir)
	npx, pinned := parseNpxCommand(command)
	if !pinned {
		command = append([]string{filepath.Join(nodeDir, "npx")}, command[1:]...)
		return replaceWithCommand(command, toolEnv, stderr, replace)
	}
	if code := installPackage(nodeDir, npx, toolEnv, stderr); code != 0 {
		return code
	}
	script, err := packageScript(nodeDir, npx, toolEnv)
	if err != nil {
		return replaceWithCommand(command, os.Environ(), stderr, replace)
	}
	node := filepath.Join(nodeDir, "node")
	return replaceWithCommand(append([]string{node, script}, npx.args...), os.Environ(), stderr, replace)
}

func replaceWithCommand(command, env []string, stderr io.Writer, replace processReplacer) int {
	path, err := exec.LookPath(command[0])
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "agent-launch: %s was not found\n", command[0])
		return 127
	}
	return replace(path, command, env)
}

func outsideNodeDirectory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), nodeLookupTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "-p", "process.execPath")
	cmd.Dir = home
	cmd.WaitDelay = time.Second
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	node := strings.TrimSpace(string(output))
	if !filepath.IsAbs(node) {
		return "", errors.New("node did not report its path")
	}
	return filepath.Dir(node), nil
}

func environWithLeadingPath(env []string, dir string) []string {
	result := slices.Clone(env)
	for i, entry := range result {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			result[i] = "PATH=" + dir + string(os.PathListSeparator) + value
			return result
		}
	}
	return append(result, "PATH="+dir)
}

// installPackage fills npm's execution tree without starting the package. It
// reads no input and writes only to stderr, which keeps the agent protocol clean.
func installPackage(nodeDir string, npx npxCommand, env []string, stderr io.Writer) int {
	args := slices.Concat(npx.options, []string{"--package=" + npx.spec, "--", "node", "-e", ""})
	cmd := exec.Command(filepath.Join(nodeDir, "npx"), args...)
	cmd.Env, cmd.Stdout, cmd.Stderr = env, stderr, stderr
	err := cmd.Run()
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() > 0 {
		return exitErr.ExitCode()
	}
	_, _ = fmt.Fprintln(stderr, "agent-launch: npm package preparation failed")
	return 1
}

// packageScript returns the installed package's executable when Node.js runs it.
func packageScript(nodeDir string, npx npxCommand, env []string) (string, error) {
	cache, err := npmCacheDirectory(nodeDir, npx.options, env)
	if err != nil {
		return "", err
	}
	inventory, err := managedruntime.InspectNpxExecutionTree(cache, npx.spec)
	if err != nil {
		return "", err
	}
	if !inventory.PackageIdentityMatches || !inventory.BinSelectionValid || !inventory.BinTargetPresent {
		return "", errors.New("package executable is unavailable")
	}
	root, err := managedruntime.NpxExecutionRoot(cache, npx.spec)
	if err != nil {
		return "", err
	}
	script := filepath.Join(root, "node_modules", filepath.FromSlash(inventory.PackageName),
		filepath.FromSlash(inventory.BinTarget))
	if !isNodeScript(script) {
		return "", errors.New("package executable is not a Node.js script")
	}
	return script, nil
}

func npmCacheDirectory(nodeDir string, options, env []string) (string, error) {
	args := []string{}
	for i := 0; i+1 < len(options); i++ {
		switch options[i] {
		case npxCacheOption:
			return options[i+1], nil
		case npxPrefixOption:
			args = append(args, npxPrefixOption, options[i+1])
		}
	}
	cmd := exec.Command(filepath.Join(nodeDir, "npm"), append(args, "config", "get", "cache")...)
	cmd.Env = env
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func isNodeScript(path string) bool {
	switch filepath.Ext(path) {
	case ".js", ".mjs", ".cjs":
		return true
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	head := make([]byte, 128)
	n, _ := io.ReadFull(file, head)
	line, _, _ := bytes.Cut(head[:n], []byte("\n"))
	return bytes.HasPrefix(line, []byte("#!")) && bytes.Contains(line, []byte("node"))
}
