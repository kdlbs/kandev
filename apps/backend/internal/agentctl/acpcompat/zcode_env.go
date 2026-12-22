package acpcompat

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kandev/kandev/internal/common/launchwrapper"
)

// PrepareZCodeEnv resolves the CLI on the execution host after profile overrides.
// An explicit entry owns its runtime and must never inherit a wrapper's Node.
func PrepareZCodeEnv(agentID string, env []string) []string {
	if agentID != "zcode-acp" || EnvValue(env, "ZCODE_BIN") != "" {
		return env
	}
	entry, node := zcodeCatalogEntry(env)
	if entry == "" {
		return env
	}
	paths := map[string]string{"ZCODE_BIN": entry}
	if node != "" && EnvValue(env, "ZCODE_NODE") == "" {
		paths["ZCODE_NODE"] = node
	}
	return MergeEnvMap(env, paths)
}

// The bridge locates the provider catalog relative to a JavaScript entry.
// Only unwrap a complete two-line launcher with literal paths and no setup.
const zcodeLauncherDir = `(?:\$HOME)?/[a-zA-Z0-9_./+ -]+/`

var zcodeWrapper = regexp.MustCompile(`^#!/bin/sh\nexec "(` + zcodeLauncherDir + `node)" "(` + zcodeLauncherDir + `zcode\.cjs)" "\$@"\n?$`)

func zcodeCatalogEntry(env []string) (entry, node string) {
	path, err := launchwrapper.FindExecutable("zcode", env)
	if err != nil {
		return "", ""
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", ""
	}
	if filepath.Base(path) == "zcode.cjs" {
		return path, ""
	}

	const limit = 4096
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return "", ""
	}
	file, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer func() { _ = file.Close() }()
	body, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(body) > limit {
		return "", ""
	}
	match := zcodeWrapper.FindSubmatch(body)
	if match == nil {
		return "", ""
	}
	home := EnvValue(env, "HOME")
	node = zcodeLauncherPath(string(match[1]), home)
	entry = zcodeLauncherPath(string(match[2]), home)
	if node == "" || entry == "" {
		return "", ""
	}
	return entry, node
}

func zcodeLauncherPath(path, home string) string {
	if suffix, ok := strings.CutPrefix(path, "$HOME/"); ok {
		if !filepath.IsAbs(home) {
			return ""
		}
		path = home + "/" + suffix
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}
