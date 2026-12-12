import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AutomationCredentialError } from "./automation-credential-error";
import type { FormState } from "./automation-payload";
import { AgentToolsDisclosure } from "./automation-agent-tools-section";

const mcpOptions = vi.hoisted(() => ({
  state: {
    options: {
      packages: [
        { id: "core", label_key: "settings:builtinMcp.packages.core.label" },
        { id: "rich_output", label_key: "settings:builtinMcp.packages.rich_output.label" },
      ],
      definitions: [{ id: "def-github", name: "github", enabled: true }],
      inherited: [],
      task_defaults: [],
      task_blocked: [],
    } as unknown,
    error: false,
    loading: false,
  },
}));

vi.mock("@/hooks/domains/settings/use-automation-mcp-options", () => ({
  useAutomationMCPOptions: () => ({ ...mcpOptions.state, reload: vi.fn() }),
}));
vi.mock("./automation-mcp-access", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./automation-mcp-access")>()),
  AutomationMCPAccess: () => <div data-testid="mcp-access" />,
}));
vi.mock("./automation-plugin-tools", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./automation-plugin-tools")>()),
  AutomationPluginTools: () => <div data-testid="plugin-tools" />,
}));

const LOADED_OPTIONS = mcpOptions.state.options;

afterEach(() => {
  cleanup();
  mcpOptions.state.options = LOADED_OPTIONS;
  mcpOptions.state.error = false;
});

function form(overrides: Partial<FormState> = {}): FormState {
  return {
    name: "Nightly",
    description: "",
    workflowId: "wf-1",
    parentTaskId: "",
    workflowStepId: "",
    agentProfileId: "agent-1",
    executorProfileId: "exec-1",
    taskMode: "automation_run",
    repositoryMode: "none",
    repositorySelections: [],
    prompt: "Run",
    taskTitleTemplate: "",
    enabled: true,
    maxConcurrentRuns: 1,
    continuationPolicy: "new_task",
    followUpPrompt: "",
    prContinuationStepId: "step-review",
    prMergedAction: "keep",
    prClosedAction: "keep",
    retryPolicy: {
      mode: "disabled",
      max_retries: "0",
      delay_seconds: "0",
      backoff: "fixed",
      history_mode: "attempts",
    },
    pluginTools: [],
    personalCredentialBindings: [],
    ...overrides,
  };
}

const GROUP = {
  plugin_id: "reports",
  display_name: "Reports",
  version: "1.0.0",
  installation_id: "inst-1",
  policy_version: "policy-2",
  tools: [],
};

function disclosure(
  current: FormState,
  saveFailed = false,
  groups = [GROUP],
  credentialError?: AutomationCredentialError,
) {
  return (
    <AgentToolsDisclosure
      form={current}
      credentialError={credentialError}
      savedForm={current}
      workspaceId="ws-1"
      supportsMultiRepo
      updateField={vi.fn()}
      mcp={{ saveFailed, reload: vi.fn() }}
      pluginTools={{ groups, loading: false, error: false, reload: vi.fn() }}
    />
  );
}

function renderDisclosure(current: FormState, saveFailed = false, groups = [GROUP]) {
  return render(disclosure(current, saveFailed, groups));
}

const toolsToggle = () => screen.getByRole("button", { name: /Tools/ });
const isExpanded = () => toolsToggle().getAttribute("aria-expanded");
const MCP_ACCESS = "mcp-access";

// @covers AC-OFFICE-AUTOMATIONS-SETTINGS-002.5
describe("AgentToolsDisclosure", () => {
  it("starts collapsed and names the enabled tools", () => {
    renderDisclosure(
      form({ mcpSelection: { builtin_packages: ["core"], definition_ids: ["def-github"] } }),
    );
    expect(isExpanded()).toBe("false");
    expect(toolsToggle().textContent).toContain("github");
    expect(screen.queryByTestId(MCP_ACCESS)).toBeNull();
  });

  it("opens the MCP and plugin tool choices on request", () => {
    renderDisclosure(form());
    fireEvent.click(toolsToggle());
    expect(screen.getByTestId(MCP_ACCESS)).toBeTruthy();
    expect(screen.getByTestId("plugin-tools")).toBeTruthy();
  });

  it("offers plugin tools only for automation history", () => {
    renderDisclosure(form({ taskMode: "normal_task" }));
    fireEvent.click(toolsToggle());
    expect(screen.queryByTestId("plugin-tools")).toBeNull();
  });

  it("opens by itself when approved plugin tools need review", () => {
    renderDisclosure(
      form({
        pluginTools: [
          {
            plugin_id: "reports",
            installation_id: "inst-1",
            policy_version: "policy-1",
            tool_names: ["list_findings"],
          },
        ],
      }),
    );
    expect(screen.getByTestId("plugin-tools")).toBeTruthy();
  });

  it("opens by itself when saved MCP choices need a reload", () => {
    renderDisclosure(form(), true);
    expect(screen.getByTestId(MCP_ACCESS)).toBeTruthy();
  });

  it("still closes on request after opening by itself", () => {
    renderDisclosure(form(), true);
    fireEvent.click(toolsToggle());
    expect(isExpanded()).toBe("false");
  });

  it.each(["save", "credential", "credential with another problem"])(
    "opens for a %s problem after the editor loaded",
    (kind) => {
      const priorProblem = kind === "credential with another problem";
      const { rerender } = renderDisclosure(form(), priorProblem);
      if (priorProblem) fireEvent.click(toolsToggle());
      expect(isExpanded()).toBe("false");
      const error =
        kind !== "save"
          ? { field: "Authorization", source: "MCP portal-shared", target: "mcpSelection" as const }
          : undefined;
      rerender(disclosure(form(), kind === "save" || priorProblem, [GROUP], error));
      expect(isExpanded()).toBe("true");
      if (error)
        expect(screen.getByRole("alert").textContent).toContain(
          "Authorization from MCP server portal-shared is unavailable.",
        );
      fireEvent.click(toolsToggle());
      rerender(
        disclosure(form({ name: "Edited" }), kind === "save" || priorProblem, [GROUP], error),
      );
      expect(isExpanded()).toBe("false");
    },
  );

  it("says the tools could not load and opens to offer a retry", () => {
    mcpOptions.state.options = undefined;
    mcpOptions.state.error = true;
    renderDisclosure(form());
    expect(toolsToggle().textContent).toContain("Couldn't load tools");
    expect(screen.getByTestId(MCP_ACCESS)).toBeTruthy();
  });
});
