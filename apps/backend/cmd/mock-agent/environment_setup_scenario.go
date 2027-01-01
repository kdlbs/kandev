package main

import (
	"regexp"
	"strings"
	"sync"

	acp "github.com/coder/acp-go-sdk"
)

const (
	environmentSetupPromptPrefix   = "Set up a new remote environment for the executor profile"
	environmentSetupFailureText    = "The clean environment check failed."
	environmentPrepareRepairPrompt = "A setup step failed. Please diagnose its output, fix the script for that exact step, and propose only that script change for my review."
	environmentPrepareRepairScript = "printf 'repaired prepare script\\n'"
)

var environmentSetupRepoRE = regexp.MustCompile(`repository_id=([A-Za-z0-9_-]+)`)
var environmentSetupRepos sync.Map

// handleEnvironmentSetupPrompt scripts the environment setup journey: propose
// a setup whose clean check fails, then propose a corrected setup after the
// agent receives the failure message.
func handleEnvironmentSetupPrompt(e *emitter, prompt string) bool {
	trimmed := strings.TrimSpace(prompt)
	stripped := strings.TrimSpace(stripKandevSystem(trimmed))
	failure := strings.Contains(stripped, environmentSetupFailureText) || strings.Contains(trimmed, environmentSetupFailureText)
	isSetup := strings.HasPrefix(stripped, environmentSetupPromptPrefix) || strings.Contains(stripped, environmentSetupPromptPrefix)
	if strings.Contains(stripped, environmentPrepareRepairPrompt) {
		proposePrepareScriptRepair(e)
		return true
	}
	if !failure && !isSetup {
		return false
	}
	sessionKey := string(e.sid)
	if failure {
		waitForDelay(e.ctx, 3000)
		repos, _ := environmentSetupRepos.Load(sessionKey)
		repoIDs, _ := repos.([]string)
		if len(repoIDs) == 0 {
			e.text("Environment setup retry needs its repository list.")
			return true
		}
		proposeEnvironmentSetup(e, repoIDs, "Corrected setup proposal", "echo SETUP_SECOND_TRY_OK", "echo repo-setup-ok", "true")
		return true
	}
	repoIDs := parseEnvironmentSetupRepoIDs(stripped)
	if len(repoIDs) == 0 {
		e.text("Environment setup prompt did not list any repositories.")
		return true
	}
	environmentSetupRepos.Store(sessionKey, repoIDs)
	proposeEnvironmentSetup(e, repoIDs, "First setup proposal", "echo SETUP_FIRST_TRY_FAILURE; exit 9", "echo repo-setup", "true")
	return true
}

func proposePrepareScriptRepair(e *emitter) {
	readID := nextToolID()
	e.startTool(readID, "get_environment_setup_kandev", acp.ToolKindOther, map[string]any{})
	result, err := e.callMCPTool("kandev", "get_environment_setup_kandev", map[string]any{})
	if err != nil {
		e.completeTool(readID, map[string]any{toolKeyError: "MCP error: " + err.Error()})
		e.text("Could not read the environment setup: " + err.Error())
		return
	}
	e.completeTool(readID, map[string]any{toolKeyResult: result})

	args := map[string]any{
		"summary":        "Prepare script repair",
		"prepare_script": environmentPrepareRepairScript,
	}
	proposalID := nextToolID()
	e.startTool(proposalID, "propose_environment_setup_kandev", acp.ToolKindOther, args)
	result, err = e.callMCPTool("kandev", "propose_environment_setup_kandev", args)
	if err != nil {
		e.completeTool(proposalID, map[string]any{toolKeyError: "MCP error: " + err.Error()})
		e.text("Could not propose a prepare script repair: " + err.Error())
		return
	}
	e.completeTool(proposalID, map[string]any{toolKeyResult: result})
	e.text("Proposed a prepare script repair for review.")
}

func parseEnvironmentSetupRepoIDs(prompt string) []string {
	matches := environmentSetupRepoRE.FindAllStringSubmatch(prompt, -1)
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		id := strings.TrimSpace(match[1])
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func proposeEnvironmentSetup(e *emitter, repoIDs []string, summary, sharedScript, repoScript, checkCommand string) {
	repositories := make([]map[string]any, 0, len(repoIDs))
	for _, repositoryID := range repoIDs {
		repositories = append(repositories, map[string]any{
			"repository_id": repositoryID,
			"script":        repoScript,
			"check_command": checkCommand,
		})
	}
	args := map[string]any{
		"summary":          summary,
		"shared_script":    sharedScript,
		"repositories":     repositories,
		"required_secrets": []map[string]any{},
	}
	toolID := nextToolID()
	e.startTool(toolID, "propose_environment_setup_kandev", acp.ToolKindOther, args)
	result, err := e.callMCPTool("kandev", "propose_environment_setup_kandev", args)
	if err != nil {
		e.completeTool(toolID, map[string]any{toolKeyError: "MCP error: " + err.Error()})
		e.text("Could not propose environment setup: " + err.Error())
		return
	}
	e.completeTool(toolID, map[string]any{toolKeyResult: result})
	e.text("Proposed environment setup: " + summary)
}
