package environmentsetup

import (
	"fmt"
	"sort"
	"strings"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// buildSetupPrompt creates the built-in English setup task prompt. It lists
// every selected repository, the current saved scripts, extra instructions,
// and the execution rules the proposal must follow.
func buildSetupPrompt(
	profile *taskmodels.ExecutorProfile,
	run *taskmodels.EnvironmentSetupRun,
	repositories []taskmodels.EnvironmentSetupRepository,
	repoByID map[string]*taskmodels.Repository,
	current *taskmodels.EnvironmentSetupRevision,
) string {
	var b strings.Builder
	profileName := profile.ID
	if strings.TrimSpace(profile.Name) != "" {
		profileName = profile.Name
	}
	fmt.Fprintf(&b, "Set up a new remote environment for the executor profile %q.\n\n", profileName)
	b.WriteString("Work in this sandbox exactly as you would on a fresh task: find the tools and services the repositories below need, install them, install repository dependencies, and try a build and simple tests.\n")
	b.WriteString("When you are satisfied, call `propose_environment_setup_kandev` with a shared script, one script and check command per repository, required secret names with their purpose, and a short summary. The tool only proposes; the user must review and approve it, and a clean check must pass before it is saved. Never wait for the user in the tool call.\n\n")

	b.WriteString("Rules:\n")
	b.WriteString("- Scripts run with `sh -lc` in a fresh environment. Tools must be reachable on the default login PATH (for example under a standard system path or configured in the shell profile).\n")
	b.WriteString("- The shared script runs once at the workspace root. Each repository script runs in that repository's workspace directory, in the order listed below.\n")
	b.WriteString("- Scripts must be non-interactive and safe to run repeatedly. Do not assume state from this sandbox will exist later.\n")
	b.WriteString("- Supply only secret names in `required_secrets`. Never write a secret value into a script, summary, or proposal.\n")
	b.WriteString("- Do not use profile configuration tools to approve or save the setup yourself.\n\n")

	b.WriteString("Repositories:\n")
	for _, repository := range repositories {
		name := repository.RepositoryID
		if repo := repoByID[repository.RepositoryID]; repo != nil && strings.TrimSpace(repo.Name) != "" {
			name = repo.Name
		}
		fmt.Fprintf(&b, "- %s (repository_id=%s, base_branch=%s)\n", name, repository.RepositoryID, repository.BaseBranch)
	}
	if run != nil && strings.TrimSpace(run.ExtraInstructions) != "" {
		fmt.Fprintf(&b, "\nExtra instructions from the user:\n%s\n", strings.TrimSpace(run.ExtraInstructions))
	}
	if current != nil {
		b.WriteString("\nCurrent saved setup (for reference; propose a complete replacement):\n")
		writeCurrentSetup(&b, current)
	}
	return b.String()
}

func writeCurrentSetup(b *strings.Builder, revision *taskmodels.EnvironmentSetupRevision) {
	if strings.TrimSpace(revision.SharedScript) != "" {
		fmt.Fprintf(b, "Shared script:\n%s\n", revision.SharedScript)
	} else {
		b.WriteString("Shared script: (none)\n")
	}
	repos := append([]taskmodels.EnvironmentSetupRepository(nil), revision.Repositories...)
	sort.SliceStable(repos, func(i, j int) bool { return repos[i].RepositoryID < repos[j].RepositoryID })
	for _, repository := range repos {
		fmt.Fprintf(b, "Repository %s (%s):\nscript:\n%s\ncheck: %s\n",
			repository.RepositoryID, repository.BaseBranch, repository.Script, repository.CheckCommand)
	}
}
