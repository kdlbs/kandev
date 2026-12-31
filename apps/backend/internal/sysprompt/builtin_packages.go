package sysprompt

import (
	"slices"
	"strings"

	p "github.com/kandev/kandev/internal/mcp/profile"
)

const officeRichOutputSection = `- show_rich_output_kandev: For structured comparisons, recorded checks, charts/graphs/plots, file previews or KPI/metrics with data, call now. Compose version=2,catalog_version=1,spec.root/spec.elements from catalog (Stack,Group,Text,Chart,Table,StatusList,Callout,Metrics,FilePreview). Inline workspace CSV sources supported. Save screenshots in the workspace or .kandev-artifacts/; use that path with FilePreview. Prefer ordinary relative links; optional FilePreview sandboxUri declares exact export aliases. Use tool discovery. No ASCII/SVG/HTML/separate app. Otherwise prose or small Markdown tables. Kandev owns axes, legends, tooltips, layout, styling. Label series with units. Use Table, StatusList, Callout for comparisons, checks, findings.`
const richOutputInstruction = "For charts, previews, or metrics with data, call show_rich_output_kandev with its discovered schema."

// officePostMessageTool lists post_message_kandev for Office sessions whose
// launch offers it, ahead of the template's ask_user_question_kandev entry.
const officePostMessageTool = "- post_message_kandev: Post Markdown the user must read to this chat as an agent message, verbatim. Send the explanation a question depends on here, wait for its result, then call ask_user_question_kandev with no prose in between. Not for progress updates. Required: content.\n"

const walkthroughSection = "- show_walkthrough_kandev, get_walkthrough_kandev, delete_walkthrough_kandev."
const subscriptionsSection = "- subscribe_kandev: watch session/task or linked GitHub PR changes; observe by default; mode=wait blocks settlement. Wakes may coalesce; reread target state."

func resolveBuiltinPrompt(name string, values map[string]string, manifest *p.BuiltinManifest) string {
	values["rich_output_instruction"] = richOutputInstruction
	values["rich_output_section"] = richOutputSection
	values["office_rich_output_section"] = officeRichOutputSection
	values["walkthrough_section"] = walkthroughSection
	values["subscriptions_section"] = ""
	values["builtin_package_section"] = ""
	values["builtin_tools_heading"] = "Selected tools from \"kandev\"."
	values["builtin_discovery_instruction"] = "Use callable tools from \"kandev\" with their current schemas; otherwise use native tool search or discovery. Search \"kandev\" plus the operation/canonical name; without search, inspect available MCP tools."
	values["office_discovery_instruction"] = "This Office session has exactly the tools listed below from the \"kandev\" server.\nAlways use the exact tool names shown below (they include the _kandev suffix)."
	if manifest != nil {
		values["builtin_tools_heading"] = "Selected tools from the built-in servers listed below."
		values["builtin_discovery_instruction"] = "Use callable tools from the selected built-in servers with their current schemas. Otherwise use native tool search or discovery with the selected server name and canonical tool name. Without search, inspect available MCP tools."
		values["office_discovery_instruction"] = "This Office session uses the selected built-in servers listed below. Tool names below are canonical MCP names. Discover and use the client-specific callable names and schemas within those servers."
		values["builtin_package_section"] = builtinPackageGuidance(manifest)
		if manifest.Validate() != nil || !slices.Contains(manifest.Packages, p.PackageRichOutput) {
			values["rich_output_instruction"] = "Use normal text or Markdown for structured output. Rich Output is unavailable in this execution. For images, save the file in the workspace and use Markdown such as ![Screenshot](previews/view.png)."
			values["rich_output_section"], values["office_rich_output_section"] = "", ""
		}
		if manifest.Validate() != nil || !slices.Contains(manifest.Packages, p.PackageWalkthroughs) {
			values["walkthrough_section"] = ""
		}
		if manifest.Validate() == nil && slices.Contains(manifest.Packages, p.PackageSubscriptions) {
			values["subscriptions_section"] = subscriptionsSection
		}
	}
	return Resolve(name, values)
}

// builtinPackageGuidance describes only packages admitted by the current process manifest.
func builtinPackageGuidance(manifest *p.BuiltinManifest) string {
	if manifest.Validate() != nil {
		return "Built-in MCP binding is unavailable. Do not infer tool availability from previous turns."
	}
	names := make([]string, 0, len(manifest.Packages))
	for _, descriptor := range p.BuiltinPackageCatalog() {
		if slices.Contains(manifest.Packages, descriptor.ID) {
			names = append(names, descriptor.RuntimeName)
		}
	}
	text := "BUILT-IN PACKAGES: " + strings.Join(names, ", ") + ". This execution binding supersedes earlier optional-tool guidance. Discover tools only within these selected built-in servers. Do not rediscover an excluded package. Canonical tool names keep their _kandev suffix."
	if slices.Contains(manifest.Packages, p.PackageConfiguration) {
		text += " Configuration tools can change authorized shared resources, including workflows, agents, profiles, MCP settings, prompts, executors, and automations. Tool availability does not authorize a change."
		if manifest.Surface == p.SurfaceAutomation {
			text += " This private automation keeps its automation identity. It cannot change MCP access grants or plugin approvals."
		} else {
			text += " A regular task keeps its task identity and cannot change built-in package policy or grant packages."
		}
	}
	return text
}

// AppendBuiltinBindingGuidance states the new process binding after retained
// conversation content. Empty prompts must remain empty for deferred starts.
func AppendBuiltinBindingGuidance(prompt string, manifest *p.BuiltinManifest) string {
	if manifest == nil || strings.TrimSpace(prompt) == "" {
		return prompt
	}
	return prompt + "\n\n<kandev-system>" + builtinPackageGuidance(manifest) + "</kandev-system>"
}

// OfficeContextOptions selects the optional parts of the Office context.
type OfficeContextOptions struct {
	// RequiresCompletionSignal adds the step-completion instruction.
	RequiresCompletionSignal bool
	// IncludePostMessageTool lists post_message_kandev when the launch offers it.
	IncludePostMessageTool bool
	// BuiltinPackages is the manifest prepared for this execution.
	BuiltinPackages *p.BuiltinManifest
}

// FormatOfficeContextWithPackages retains Office lifecycle rules while reflecting
// the manifest prepared for this execution.
func FormatOfficeContextWithPackages(taskID, sessionID string, opts OfficeContextOptions) string {
	instruction := ""
	if opts.RequiresCompletionSignal {
		instruction = officeStepCompleteInstruction
	}
	postMessageTool := ""
	if opts.IncludePostMessageTool {
		postMessageTool = officePostMessageTool
	}
	return resolveBuiltinPrompt("office-context", map[string]string{
		"task_id": taskID, "session_id": sessionID, "step_complete_instruction": instruction,
		"office_post_message_tool": postMessageTool,
	}, opts.BuiltinPackages)
}

func InjectOfficeContextWithPackages(taskID, sessionID, prompt string, opts OfficeContextOptions, trustedContents ...string) string {
	return canonicalizeKandevContext(FormatOfficeContextWithPackages(taskID, sessionID, opts), prompt, trustedContextContents(sessionID, trustedContents...))
}
