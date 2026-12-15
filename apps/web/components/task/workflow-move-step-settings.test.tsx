import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { WorkflowMovePreviewDefaults } from "@/lib/api/domains/kanban-api";
import { WorkflowMoveStepSettings } from "./workflow-move-step-settings";
import {
  EMPTY_STEP_SETTINGS,
  stepSettingsProfilePatch,
  type WorkflowMoveStepSettingsDraft,
} from "./workflow-move-step-settings-model";

const TASK_ID = "task-1";
const CLAUDE_PROFILE = { id: "p-claude", agent_name: "claude", cli_passthrough: false };
const CLAUDE_FAST_PROFILE = { id: "p-claude-fast", agent_name: "claude", cli_passthrough: false };
const CODEX_PROFILE = { id: "p-codex", agent_name: "codex", cli_passthrough: false };
const PASSTHROUGH_PROFILE = { id: "p-tui", agent_name: "claude", cli_passthrough: true };

const state = vi.hoisted(() => ({
  taskOverview: { byId: {} as Record<string, { isFromOffice?: boolean }> },
  agentProfiles: { items: [] as unknown[] },
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: typeof state) => unknown) => selector(state),
}));
vi.mock("@/hooks/domains/settings/use-available-agents", () => ({
  useAvailableAgents: () => ({
    items: [{ name: "claude", model_config: { available_modes: [{ id: "plan", name: "Plan" }] } }],
  }),
}));
vi.mock("./handoff-profile-menu-items", () => ({
  useHandoffProfiles: () => [{ id: CLAUDE_PROFILE.id, label: "Claude", disabled: false }],
}));
vi.mock("@/components/settings/workflow-session-config-rule-card", () => ({
  SessionConfigSetRuleSettings: () => <div data-testid="model-config-selector" />,
}));

afterEach(() => {
  cleanup();
  state.taskOverview.byId = {};
  state.agentProfiles.items = [];
});

function previewDefaults(profileId = CLAUDE_PROFILE.id): WorkflowMovePreviewDefaults {
  return {
    profile_id: profileId,
    model: { known: true, id: "opus" },
    plan_mode: { known: true, enabled: false },
    auto_start: { known: true, enabled: true },
  };
}

function renderSettings(
  settings: WorkflowMoveStepSettingsDraft = EMPTY_STEP_SETTINGS,
  defaults: WorkflowMovePreviewDefaults = previewDefaults(),
  recipientIsOriginal = false,
) {
  const onChange = vi.fn();
  render(
    <WorkflowMoveStepSettings
      taskId={TASK_ID}
      settings={settings}
      onChange={onChange}
      defaults={defaults}
      recipientIsOriginal={recipientIsOriginal}
      isTouchSurface={false}
    />,
  );
  fireEvent.click(screen.getByTestId("workflow-move-step-settings-toggle"));
  return onChange;
}

describe("WorkflowMoveStepSettings", () => {
  it("is hidden for Office tasks", () => {
    state.taskOverview.byId[TASK_ID] = { isFromOffice: true };
    render(
      <WorkflowMoveStepSettings
        taskId={TASK_ID}
        settings={EMPTY_STEP_SETTINGS}
        onChange={vi.fn()}
        isTouchSurface={false}
      />,
    );
    expect(screen.queryByTestId("workflow-move-step-settings")).toBeNull();
  });

  it("offers model and mode controls for a configurable recipient", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    renderSettings();
    expect(screen.getByTestId("model-config-selector")).toBeTruthy();
    expect(screen.getByTestId("workflow-move-session-mode")).toBeTruthy();
  });

  it("hides model and mode controls for a passthrough recipient", () => {
    state.agentProfiles.items = [PASSTHROUGH_PROFILE];
    renderSettings(EMPTY_STEP_SETTINGS, previewDefaults(PASSTHROUGH_PROFILE.id));
    expect(screen.queryByTestId("model-config-selector")).toBeNull();
    expect(screen.queryByTestId("workflow-move-session-mode")).toBeNull();
    expect(screen.getByTestId("workflow-move-plan-mode")).toBeTruthy();
  });

  it("keeps the recipient's controls while the preview reloads", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    const props = {
      taskId: TASK_ID,
      settings: EMPTY_STEP_SETTINGS,
      onChange: vi.fn(),
      isTouchSurface: false,
    };
    const { rerender } = render(
      <WorkflowMoveStepSettings {...props} defaults={previewDefaults()} />,
    );
    fireEvent.click(screen.getByTestId("workflow-move-step-settings-toggle"));
    rerender(<WorkflowMoveStepSettings {...props} pending />);
    expect(screen.getByTestId("model-config-selector")).toBeTruthy();
  });

  it("names each control by its label", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    renderSettings();
    expect(screen.getByRole("combobox", { name: "Agent profile" })).toBeTruthy();
    expect(screen.getByRole("combobox", { name: "Mode" })).toBeTruthy();
    expect(screen.getByRole("group", { name: "Model" })).toBeTruthy();
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7
  it("opens each control on the predicted default", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    renderSettings();
    expect(screen.getByRole("combobox", { name: "Agent profile" }).textContent).toBe("Claude");
    expect(screen.getByTestId("workflow-move-plan-mode-off").getAttribute("data-state")).toBe("on");
    expect(screen.getByTestId("workflow-move-start-agent-on").getAttribute("data-state")).toBe(
      "on",
    );
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  it("sends only changes from the default and counts them", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    const onChange = renderSettings({ ...EMPTY_STEP_SETTINGS, planMode: true });
    fireEvent.click(screen.getByTestId("workflow-move-start-agent-off"));
    expect(onChange).toHaveBeenLastCalledWith({ autoStart: false });
    fireEvent.click(screen.getByTestId("workflow-move-plan-mode-reset"));
    expect(onChange).toHaveBeenLastCalledWith({ planMode: undefined });
    expect(screen.getByTestId("workflow-move-step-settings-toggle").textContent).toContain("1");
  });

  it("shows Step default when the preview cannot predict a setting", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    renderSettings(EMPTY_STEP_SETTINGS, {
      ...previewDefaults(),
      auto_start: { known: false, enabled: false },
    });
    expect(screen.getByTestId("workflow-move-start-agent-on").getAttribute("data-state")).toBe(
      "off",
    );
    expect(screen.getByTestId("workflow-move-start-agent").parentElement?.textContent).toContain(
      "Step default",
    );
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.8
  it("offers Make this the original model only for a changed model on the original", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    const changed = { ...EMPTY_STEP_SETTINGS, model: "sonnet" };
    renderSettings(changed, previewDefaults(), false);
    expect(screen.queryByTestId("workflow-move-set-as-original")).toBeNull();
    cleanup();

    const onChange = renderSettings(changed, previewDefaults(), true);
    fireEvent.click(screen.getByRole("checkbox", { name: "Make this the original model" }));
    expect(onChange).toHaveBeenLastCalledWith({ setAsOriginal: true });
  });
});

describe("stepSettingsProfilePatch", () => {
  const profiles = [CLAUDE_PROFILE, CLAUDE_FAST_PROFILE, CODEX_PROFILE];
  const drafted: WorkflowMoveStepSettingsDraft = {
    ...EMPTY_STEP_SETTINGS,
    model: "opus",
    configOptions: { effort: "high" },
    sessionMode: "plan",
  };

  it("keeps model settings when the agent family is unchanged", () => {
    expect(
      stepSettingsProfilePatch(profiles, drafted, CLAUDE_FAST_PROFILE.id, CLAUDE_PROFILE.id),
    ).toEqual({ agentProfileId: CLAUDE_FAST_PROFILE.id });
  });

  it("clears model settings when the agent family changes", () => {
    expect(
      stepSettingsProfilePatch(profiles, drafted, CODEX_PROFILE.id, CLAUDE_PROFILE.id),
    ).toEqual({
      agentProfileId: CODEX_PROFILE.id,
      model: "",
      configOptions: {},
      sessionMode: "",
      setAsOriginal: false,
    });
  });

  it("clears model settings when the recipient uses passthrough", () => {
    expect(
      stepSettingsProfilePatch(
        [...profiles, PASSTHROUGH_PROFILE],
        drafted,
        PASSTHROUGH_PROFILE.id,
        CLAUDE_PROFILE.id,
      ),
    ).toEqual({
      agentProfileId: PASSTHROUGH_PROFILE.id,
      model: "",
      configOptions: {},
      sessionMode: "",
      setAsOriginal: false,
    });
  });

  it("compares a reset to the step default recipient", () => {
    const overridden = { ...drafted, agentProfileId: CODEX_PROFILE.id };
    expect(stepSettingsProfilePatch(profiles, overridden, "", CLAUDE_PROFILE.id)).toEqual({
      agentProfileId: "",
      model: "",
      configOptions: {},
      sessionMode: "",
      setAsOriginal: false,
    });
  });
});
