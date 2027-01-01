import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  AGENT_A_ID,
  AGENT_B_ID,
  AGENT_SELECTOR_TEST_ID,
  DESCRIPTION_TEST_ID,
  SEND_TEST_ID,
  WORKSPACE_ID,
  initialDraft,
  props,
  QuickChatSetupHarness,
  quickChatSetupMockState,
  resetQuickChatSetupState,
} from "./quick-chat-setup-test-support";

beforeEach(() => {
  resetQuickChatSetupState();
  vi.clearAllMocks();
});

afterEach(cleanup);

describe("QuickChatSetup profile validation", () => {
  it("uses the configuration default until the user selects a profile", () => {
    render(
      <QuickChatSetupHarness
        overrides={{
          kind: "config",
          draft: { ...initialDraft, agentProfileId: "", agentProfileExplicit: false },
        }}
      />,
    );

    expect(screen.getByTestId(AGENT_SELECTOR_TEST_ID).textContent).toContain(AGENT_B_ID);
    expect(props.onDraftChange).not.toHaveBeenCalledWith({ agentProfileId: AGENT_B_ID });
  });

  it("falls back to the workspace profile when the configuration default is unavailable", () => {
    quickChatSetupMockState.agentProfiles = [
      { id: AGENT_A_ID },
      { id: AGENT_B_ID, enabled: false },
    ];
    render(
      <QuickChatSetupHarness
        overrides={{
          kind: "config",
          draft: { ...initialDraft, agentProfileId: "", agentProfileExplicit: false },
        }}
      />,
    );

    expect(screen.getByTestId(AGENT_SELECTOR_TEST_ID).textContent).toContain(AGENT_A_ID);
    expect(props.onDraftChange).not.toHaveBeenCalledWith({ agentProfileId: AGENT_A_ID });
  });

  it("preserves an explicit profile and blocks Send when that profile is disabled", () => {
    quickChatSetupMockState.agentProfiles = [
      { id: AGENT_A_ID },
      { id: AGENT_B_ID, enabled: false },
    ];
    render(
      <QuickChatSetupHarness
        overrides={{
          draft: { ...initialDraft, agentProfileId: AGENT_B_ID, agentProfileExplicit: true },
        }}
      />,
    );

    expect(screen.getByTestId(AGENT_SELECTOR_TEST_ID).textContent).toContain(AGENT_B_ID);
    fireEvent.change(screen.getByTestId(DESCRIPTION_TEST_ID), {
      target: { value: "Still editable" },
    });
    expect((screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
    expect(props.onDraftChange).not.toHaveBeenCalledWith({ agentProfileId: "" });
  });

  it("prefers a selectable remembered profile over the workspace default", () => {
    quickChatSetupMockState.quickChatLastUsedByWorkspace = {
      [WORKSPACE_ID]: {
        agentProfileId: AGENT_B_ID,
        executorId: "exec-worktree",
        executorProfileId: null,
        workspaceSources: [],
      },
    };
    render(<QuickChatSetupHarness />);

    expect(screen.getByTestId(AGENT_SELECTOR_TEST_ID).textContent).toContain(AGENT_B_ID);
  });

  it("falls back and shows a notice when a remembered profile is unavailable", () => {
    quickChatSetupMockState.agentProfiles = [
      { id: AGENT_A_ID },
      { id: AGENT_B_ID, enabled: false },
    ];
    quickChatSetupMockState.quickChatLastUsedByWorkspace = {
      [WORKSPACE_ID]: {
        agentProfileId: AGENT_B_ID,
        executorId: "exec-worktree",
        executorProfileId: null,
        workspaceSources: [],
      },
    };
    render(<QuickChatSetupHarness />);

    expect(screen.getByTestId(AGENT_SELECTOR_TEST_ID).textContent).toContain(AGENT_A_ID);
    expect(screen.getByTestId("quick-chat-remembered-setup-notice")).toBeTruthy();
  });

  it("does not apply remembered settings to configuration chats", () => {
    quickChatSetupMockState.quickChatLastUsedByWorkspace = {
      [WORKSPACE_ID]: {
        agentProfileId: AGENT_A_ID,
        executorId: "deleted-executor",
        executorProfileId: "deleted-profile",
        workspaceSources: [],
      },
    };
    render(
      <QuickChatSetupHarness
        overrides={{
          kind: "config",
          draft: { ...initialDraft, agentProfileId: "", agentProfileExplicit: false },
        }}
      />,
    );

    expect(screen.getByTestId(AGENT_SELECTOR_TEST_ID).textContent).toContain(AGENT_B_ID);
    expect(screen.queryByTestId("quick-chat-remembered-setup-notice")).toBeNull();
  });
});
