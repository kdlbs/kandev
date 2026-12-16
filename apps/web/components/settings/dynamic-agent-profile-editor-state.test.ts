import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import {
  normalizeAgentProfile,
  toAgentProfilePayload,
} from "@/lib/api/domains/agent-profile-normalize";
import { agentProfileId } from "@/lib/types/ids";
import {
  dynamicDraftRevision,
  useDynamicAgentProfileEditorDraft,
} from "./dynamic-agent-profile-editor-draft";
import * as editorState from "./dynamic-agent-profile-editor-state";

const DYNAMIC_PROFILE_ID = "dynamic-profile";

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
      id: DYNAMIC_PROFILE_ID,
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
      id: DYNAMIC_PROFILE_ID,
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

const dormantTierCandidate = {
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

describe("dormant saved tiers activation", () => {
  it("stages explicit activation and includes activate_tiers on save", () => {
    const profile = normalizeAgentProfile({
      id: DYNAMIC_PROFILE_ID,
      agent_id: "dynamic",
      name: "Dynamic",
      kind: "dynamic",
      dynamic: {
        version: 1,
        tiers_activation: "dormant",
        candidates: [dormantTierCandidate],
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

  it("clears staged activation when a concurrent name edit preserves the draft", () => {
    const profile = normalizeAgentProfile({
      id: DYNAMIC_PROFILE_ID,
      agent_id: "dynamic",
      name: "Dynamic",
      kind: "dynamic",
      updated_at: "2026-01-01T00:00:00Z",
      dynamic: {
        version: 1,
        tiers_activation: "dormant",
        candidates: [dormantTierCandidate],
      },
    });
    const { result } = renderHook(() => useDynamicAgentProfileEditorDraft({ profile }), {
      wrapper: StateProvider,
    });
    act(() => result.current.activateSavedTiers());
    const submitted = result.current.currentProfile;
    act(() => result.current.updateName("Renamed"));
    const updated = normalizeAgentProfile({
      id: DYNAMIC_PROFILE_ID,
      agent_id: "dynamic",
      name: "Dynamic",
      kind: "dynamic",
      updated_at: "2026-01-02T00:00:00Z",
      dynamic: {
        version: 1,
        tiers_activation: "active",
        candidates: [dormantTierCandidate],
      },
    });
    act(() => result.current.acceptProfileSaveResponse(updated, submitted));

    expect(result.current.name).toBe("Renamed");
    expect(result.current.tiersActivation).toBe("active");
    expect(result.current.activateTiers).toBe(false);
    const draftRevision = () =>
      dynamicDraftRevision(
        result.current.name,
        result.current.candidates,
        result.current.profileEnabled,
        result.current.midTurnFailoverEnabled,
        result.current.tiersActivation,
        result.current.activateTiers,
      );
    const savedRevision = () =>
      dynamicDraftRevision(
        result.current.savedProfile.name,
        result.current.savedProfile.dynamic?.candidates ?? [],
        result.current.savedProfile.enabled !== false,
        result.current.savedProfile.dynamic?.midTurnFailoverEnabled === true,
        result.current.savedProfile.dynamic?.tiersActivation ?? "active",
      );
    expect(draftRevision()).not.toBe(savedRevision());
    act(() => result.current.updateName("Dynamic"));
    expect(draftRevision()).toBe(savedRevision());
  });
});
