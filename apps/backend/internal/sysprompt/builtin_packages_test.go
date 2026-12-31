package sysprompt

import (
	"strings"
	"testing"

	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

func TestBuiltinGuidanceFollowsBoundManifest(t *testing.T) {
	for _, selected := range []bool{false, true} {
		manifest := &p.BuiltinManifest{Version: 1, CatalogVersion: 1, TaskID: "task", WorkspaceID: "workspace", Surface: p.SurfaceKanbanTask, Packages: []p.PackageID{p.PackageCore}, Origins: map[p.PackageID]string{p.PackageCore: "required"}}
		if selected {
			for _, id := range []p.PackageID{p.PackageConfiguration, p.PackageRichOutput, p.PackageWalkthroughs, p.PackageDiagnostics, p.PackageSubscriptions} {
				manifest.Packages = append(manifest.Packages, id)
				manifest.Origins[id] = "task"
			}
		}
		text := FormatKandevContextWithOptions("task", "session", KandevContextOptions{BuiltinPackages: manifest, RequiresCompletionSignal: true, IncludeTaskTitleTool: true, IncludeUserQuestionTool: true})
		for _, required := range []string{"Kandev Task ID: task", "Kandev Session ID: session", "step_complete_kandev", "set_task_title_kandev", "ask_user_question_kandev", "PLAN EDITING:", "DELEGATION POLICY:"} {
			require.Contains(t, text, required)
		}
		for _, optional := range []string{"call show_rich_output_kandev", "- show_rich_output_kandev:", "- show_walkthrough_kandev", "- subscribe_kandev:", "kandev-configuration", "kandev-diagnostics", "kandev-subscriptions"} {
			require.Equal(t, selected, strings.Contains(text, optional), optional)
		}
		if selected {
			require.Contains(t, text, "Screenshots: save to $KANDEV_TASK_ARTIFACTS_DIR; FilePreview uses .kandev-artifacts/<file>; otherwise save/reference from cwd")
			require.Contains(t, text, "Multi-repo artifacts omit repo.")
			require.Contains(t, text, "Workspace-relative [View image](./preview.png); avoid /mnt/data exports; sandboxUri declares exact alias")
		} else {
			require.Contains(t, text, "![Screenshot](previews/view.png)")
			require.NotContains(t, text, "[View image](./preview.png)")
			require.NotContains(t, text, "/mnt/data")
			require.NotContains(t, text, "sandbox URLs")
		}
		require.Contains(t, text, "supersedes earlier optional-tool guidance")
		require.NotContains(t, text, "Selected tools from \"kandev\".")
		require.NotContains(t, text, "Use callable tools from \"kandev\" with")
		if selected {
			require.Contains(t, text, "shared resources")
			require.Contains(t, text, "cannot change built-in package policy")
		}
	}
}

func TestSubscriptionsPromptSectionStaysWithinBudget(t *testing.T) {
	require.LessOrEqual(t, len(subscriptionsSection), 160)
	require.Contains(t, subscriptionsSection, "session/task")
	require.Contains(t, subscriptionsSection, "mode=wait")
	require.Contains(t, subscriptionsSection, "reread target state")
	require.NotContains(t, subscriptionsSection, "PR/MR")
	require.NotContains(t, subscriptionsSection, "plugin")
}

func TestBuiltinConfigurationDiscoveryAllowsPackageServers(t *testing.T) {
	text := FormatConfigContext("session")
	require.NotContains(t, text, "from the \"kandev\" server")
	require.Contains(t, text, "client-specific callable names")
}

func TestBuiltinOfficeGuidanceKeepsRequiredTools(t *testing.T) {
	manifest := &p.BuiltinManifest{Version: 1, CatalogVersion: 1, TaskID: "task", WorkspaceID: "workspace", Surface: p.SurfaceOfficeTask, Packages: []p.PackageID{p.PackageCore}, Origins: map[p.PackageID]string{p.PackageCore: "required"}}
	text := FormatOfficeContextWithPackages("task", "session", OfficeContextOptions{RequiresCompletionSignal: true, BuiltinPackages: manifest})
	require.NotContains(t, text, "show_rich_output_kandev")
	require.Contains(t, text, "step_complete_kandev")
	require.Contains(t, text, "write_task_document_kandev")
	require.Contains(t, text, "transfer_task_kandev")
	require.Contains(t, text, "$KANDEV_CLI")
	manifest.Packages = append(manifest.Packages, p.PackageRichOutput)
	manifest.Origins[p.PackageRichOutput] = "workspace"
	selected := FormatOfficeContextWithPackages("task", "session", OfficeContextOptions{RequiresCompletionSignal: true, BuiltinPackages: manifest})
	require.Contains(t, selected, "show_rich_output_kandev")
	require.Contains(t, selected, "Screenshots: save to $KANDEV_TASK_ARTIFACTS_DIR and reference .kandev-artifacts/<file>")
	require.Contains(t, selected, "Multi-repo artifacts omit repo.")
	require.NotContains(t, selected, "from the \"kandev\" server")
	require.Contains(t, selected, "client-specific callable names")
	require.Contains(t, FormatOfficeContext("task", "session"), "from the \"kandev\" server")
}
