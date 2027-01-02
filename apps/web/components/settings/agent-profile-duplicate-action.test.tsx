import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Agent, AgentProfile } from "@/lib/types/http";
import {
  resolveProfileEditorInvalidReason,
  useProfileDuplicateAction,
} from "./agent-profile-duplicate-action";

const cancelPendingNavigation = vi.fn<() => void>();
const routerPush = vi.fn<(href: string) => void>();
const applyDuplicate = vi.fn<(agent: Agent, created: AgentProfile) => void>();
const bypass = vi.fn<(run: () => void) => void>((run) => run());
const MISSING_NAME_REASON = "missing name";
const BAD_PROVIDER_REASON = "bad provider";

const hoisted = vi.hoisted(() => ({
  contributorStates: [] as { id: string; isDirty: boolean }[],
}));

vi.mock("@/hooks/domains/settings/use-profile-duplicate", () => ({
  useApplyProfileDuplicate: () => applyDuplicate,
}));
vi.mock("@/components/settings/settings-save-provider", () => ({
  useSettingsSaveCoordinator: () => ({
    contributorStates: hoisted.contributorStates,
    cancelPendingNavigation,
  }),
}));
vi.mock("@/lib/routing/client-router", () => ({ useRouter: () => ({ push: routerPush }) }));
vi.mock("@/lib/routing/navigation-guard", () => ({
  runWithNavigationBlockerBypassed: (run: () => void) => bypass(run),
}));
vi.mock("@/components/settings/agent-profile-page-state", () => ({
  buildProfileUpdatePatch: (draft: AgentProfile) => ({ command_prefix: draft.commandPrefix }),
}));

describe("resolveProfileEditorInvalidReason", () => {
  const translate = (key: string) => key;

  it("prioritizes unavailable native profiles and external conflicts", () => {
    expect(
      resolveProfileEditorInvalidReason(
        {
          nativeCodexUnavailable: true,
          hasExternalConflict: true,
          profileInvalidReason: MISSING_NAME_REASON,
          providerInvalidReason: BAD_PROVIDER_REASON,
        },
        translate,
      ),
    ).toBe("agents:nativeCodexUnavailable");
    expect(
      resolveProfileEditorInvalidReason(
        {
          nativeCodexUnavailable: false,
          hasExternalConflict: true,
          profileInvalidReason: MISSING_NAME_REASON,
        },
        translate,
      ),
    ).toBe("agents:profileExternalChangeInvalidReason");
  });

  it("uses the first profile or provider validation reason", () => {
    expect(
      resolveProfileEditorInvalidReason(
        {
          nativeCodexUnavailable: false,
          hasExternalConflict: false,
          profileInvalidReason: MISSING_NAME_REASON,
          providerInvalidReason: BAD_PROVIDER_REASON,
        },
        translate,
      ),
    ).toBe(MISSING_NAME_REASON);
    expect(
      resolveProfileEditorInvalidReason(
        {
          nativeCodexUnavailable: false,
          hasExternalConflict: false,
          providerInvalidReason: BAD_PROVIDER_REASON,
        },
        translate,
      ),
    ).toBe(BAD_PROVIDER_REASON);
  });
});

const agent = { id: "a1", name: "mock-agent", profiles: [] } as unknown as Agent;
const saved = { id: "p1", name: "Default", commandPrefix: "" } as unknown as AgentProfile;
const draft = { ...saved, commandPrefix: "wrap --" };
const copy = { id: "p2", name: "Default Copy" } as unknown as AgentProfile;

function renderAction(isDirty: boolean) {
  return renderHook(() =>
    useProfileDuplicateAction({
      agent,
      draft: isDirty ? draft : saved,
      savedProfile: saved,
      isDirty,
      pendingMcpRef: { current: null },
    }),
  );
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  hoisted.contributorStates = [];
});

describe("useProfileDuplicateAction", () => {
  it("hands unsaved edits to the dialog instead of saving the source", () => {
    const { result } = renderAction(true);
    expect(result.current.dialog).toBeNull();

    act(() => result.current.openDuplicate());

    expect(result.current.dialog?.open).toBe(true);
    expect(result.current.dialog?.changes).toEqual({ command_prefix: "wrap --" });
  });

  it("sends no changes for a clean page", () => {
    const { result } = renderAction(false);
    act(() => result.current.openDuplicate());
    expect(result.current.dialog?.changes).toBeUndefined();
  });

  it("opens the copy without a leave warning", () => {
    const { result } = renderAction(true);
    act(() => result.current.openDuplicate());

    act(() => result.current.dialog?.onDuplicated(copy));

    expect(applyDuplicate).toHaveBeenCalledWith(agent, copy);
    expect(cancelPendingNavigation).toHaveBeenCalled();
    expect(bypass).toHaveBeenCalled();
    expect(routerPush).toHaveBeenCalledWith("/settings/agents/mock-agent/profiles/p2");
  });

  it("keeps the leave warning for a draft that the copy does not receive", () => {
    hoisted.contributorStates = [{ id: "agent-profile-mcp-selection:p1:w1", isDirty: true }];
    const { result } = renderAction(false);
    act(() => result.current.openDuplicate());

    act(() => result.current.dialog?.onDuplicated(copy));

    expect(bypass).not.toHaveBeenCalled();
    expect(routerPush).toHaveBeenCalled();
  });
});
