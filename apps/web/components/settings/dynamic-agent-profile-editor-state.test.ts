import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import {
  normalizeAgentProfile,
  toAgentProfilePayload,
} from "@/lib/api/domains/agent-profile-normalize";
import { agentProfileId } from "@/lib/types/ids";
import { useDynamicAgentProfileEditorDraft } from "./dynamic-agent-profile-editor-draft";
import * as editorState from "./dynamic-agent-profile-editor-state";

describe("dynamic profile editor save payload", () => {
  it("retains API-configured unclassified policy values", () => {
    const buildPayload = (editorState as unknown as Record<string, unknown>).dynamicProfilePayload;
    expect(typeof buildPayload).toBe("function");
    if (typeof buildPayload !== "function") return;

    const payload = buildPayload("Dynamic", true, 1, [
      {
        position: 0,
        executionProfileId: "candidate-1",
        enabled: true,
        policies: {
          version: 1,
          transient: {
            retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
            waitForReset: { enabled: false, maxWaitSeconds: 0 },
            onExhausted: "skip",
          },
          hard: {
            retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
            waitForReset: { enabled: false, maxWaitSeconds: 0 },
            onExhausted: "stop",
          },
          unclassified: { enabled: true, consecutiveFailureThreshold: 4 },
        },
      },
    ]);

    expect(payload).toMatchObject({
      dynamic: {
        candidates: [
          {
            policies: {
              unclassified: { enabled: true, consecutive_failure_threshold: 4 },
            },
          },
        ],
      },
    });
  });
});

describe("dynamic profile mid-turn failover setting", () => {
  const candidate = {
    position: 0,
    executionProfileId: agentProfileId("candidate-1"),
    enabled: true,
    policies: {
      version: 1,
      transient: {
        retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
        waitForReset: { enabled: false, maxWaitSeconds: 0 },
        onExhausted: "skip" as const,
      },
      hard: {
        retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
        waitForReset: { enabled: false, maxWaitSeconds: 0 },
        onExhausted: "skip" as const,
      },
      unclassified: { enabled: false, consecutiveFailureThreshold: 0 },
    },
  };

  it("sends the setting with the dynamic document, off by default", () => {
    expect(
      editorState.dynamicProfilePayload("Dynamic", true, 2, [candidate]).dynamic,
    ).toMatchObject({ version: 2, midturn_failover_enabled: false });
    expect(
      editorState.dynamicProfilePayload("Dynamic", true, 2, [candidate], true).dynamic,
    ).toMatchObject({ midturn_failover_enabled: true });
  });

  it("reads the setting from the profile and treats an absent field as off", () => {
    const wire = {
      id: "dynamic-profile",
      agent_id: "dynamic",
      name: "Dynamic",
      kind: "dynamic",
      dynamic: { version: 3, candidates: [], midturn_failover_enabled: true },
    };
    expect(normalizeAgentProfile(wire).dynamic?.midTurnFailoverEnabled).toBe(true);
    expect(
      normalizeAgentProfile({ ...wire, dynamic: { version: 3, candidates: [] } }).dynamic
        ?.midTurnFailoverEnabled,
    ).toBe(false);
    const payload = toAgentProfilePayload(normalizeAgentProfile(wire));
    expect(payload.dynamic?.midturn_failover_enabled).toBe(true);
  });

  it("tracks the toggle in the draft and restores it on reset", () => {
    const onDraftChange = vi.fn();
    const profile = normalizeAgentProfile({
      id: "dynamic-profile",
      agent_id: "dynamic",
      name: "Dynamic",
      kind: "dynamic",
      dynamic: { version: 1, candidates: [] },
    });
    const { result } = renderHook(
      () => useDynamicAgentProfileEditorDraft({ profile, onDraftChange }),
      { wrapper: StateProvider },
    );
    expect(result.current.midTurnFailoverEnabled).toBe(false);

    act(() => result.current.updateMidTurnFailoverEnabled(true));
    expect(result.current.midTurnFailoverEnabled).toBe(true);
    expect(result.current.currentProfile.dynamic?.midTurnFailoverEnabled).toBe(true);
    expect(onDraftChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        dynamic: expect.objectContaining({ midTurnFailoverEnabled: true }),
      }),
    );

    act(() => result.current.reset());
    expect(result.current.midTurnFailoverEnabled).toBe(false);
  });
});

describe("dormant saved tiers activation", () => {
  const candidate = {
    position: 0,
    executionProfileId: "candidate-1",
    enabled: true,
    policies: {
      version: 1,
      transient: {
        retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
        waitForReset: { enabled: false, maxWaitSeconds: 0 },
        onExhausted: "skip" as const,
      },
      hard: {
        retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
        waitForReset: { enabled: false, maxWaitSeconds: 0 },
        onExhausted: "skip" as const,
      },
      unclassified: { enabled: false, consecutiveFailureThreshold: 0 },
      selection: { tier: { mode: "order", on_failure: "same_tier_next" } },
    },
  };

  it("stages explicit activation and includes activate_tiers on save", () => {
    const profile = normalizeAgentProfile({
      id: "dynamic-profile",
      agent_id: "dynamic",
      name: "Dynamic",
      kind: "dynamic",
      dynamic: {
        version: 1,
        tiers_activation: "dormant",
        candidates: [candidate],
      },
    });
    const { result } = renderHook(() => useDynamicAgentProfileEditorDraft({ profile }), {
      wrapper: StateProvider,
    });
    expect(result.current.tiersActivation).toBe("dormant");
    expect(result.current.tiersEditable).toBe(false);
    act(() => result.current.activateSavedTiers());
    expect(result.current.tiersActivation).toBe("active");
    expect(result.current.activateTiers).toBe(true);
    expect(result.current.tiersEditable).toBe(true);
    const payload = editorState.dynamicProfilePayload(
      "Dynamic",
      true,
      1,
      result.current.candidates,
      false,
      result.current.activateTiers,
    );
    expect(payload.dynamic.activate_tiers).toBe(true);
  });
});
