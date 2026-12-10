import { createElement } from "react";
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
import {
  applyRoutingSettingsPatch,
  isValidFailedRouteAutoRetryMax,
  type DynamicRoutingSettingsDraft,
} from "./dynamic-agent-profile-routing-settings";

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

const routingSettings = (
  patch: Partial<DynamicRoutingSettingsDraft> = {},
): DynamicRoutingSettingsDraft => ({
  midTurnFailoverEnabled: false,
  failedRouteAutoRetryEnabled: false,
  failedRouteAutoRetryMax: "1",
  ...patch,
});

describe("dynamic profile route recovery settings", () => {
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
      editorState.dynamicProfilePayload(
        "Dynamic",
        true,
        2,
        [candidate],
        routingSettings({
          midTurnFailoverEnabled: true,
          failedRouteAutoRetryEnabled: true,
          failedRouteAutoRetryMax: " 2 ",
        }),
      ).dynamic,
    ).toMatchObject({
      midturn_failover_enabled: true,
      failed_route_auto_retry_enabled: true,
      failed_route_auto_retry_max: 2,
    });
  });

  it("reads the setting from the profile and treats an absent field as off", () => {
    const wire = {
      id: "dynamic-profile",
      agent_id: "dynamic",
      name: "Dynamic",
      kind: "dynamic",
      dynamic: {
        version: 3,
        candidates: [],
        midturn_failover_enabled: true,
        failed_route_auto_retry_enabled: true,
        failed_route_auto_retry_max: 3,
      },
    };
    expect(normalizeAgentProfile(wire).dynamic).toMatchObject({
      midTurnFailoverEnabled: true,
      failedRouteAutoRetryEnabled: true,
      failedRouteAutoRetryMax: 3,
    });
    expect(
      normalizeAgentProfile({ ...wire, dynamic: { version: 3, candidates: [] } }).dynamic,
    ).toMatchObject({
      midTurnFailoverEnabled: false,
      failedRouteAutoRetryEnabled: false,
      failedRouteAutoRetryMax: 1,
    });
    const payload = toAgentProfilePayload(normalizeAgentProfile(wire));
    expect(payload.dynamic).toMatchObject({
      midturn_failover_enabled: true,
      failed_route_auto_retry_enabled: true,
      failed_route_auto_retry_max: 3,
    });
  });
});

describe("dynamic profile route recovery draft", () => {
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
      { wrapper: ({ children }) => createElement(StateProvider, { children }) },
    );
    expect(result.current.routingSettings).toEqual(routingSettings());

    act(() => result.current.updateRoutingSettings({ midTurnFailoverEnabled: true }));
    act(() =>
      result.current.updateRoutingSettings({
        failedRouteAutoRetryEnabled: true,
        failedRouteAutoRetryMax: "3",
      }),
    );
    expect(result.current.currentProfile.dynamic).toMatchObject({
      midTurnFailoverEnabled: true,
      failedRouteAutoRetryEnabled: true,
      failedRouteAutoRetryMax: 3,
    });
    expect(onDraftChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        dynamic: expect.objectContaining({
          midTurnFailoverEnabled: true,
          failedRouteAutoRetryEnabled: true,
          failedRouteAutoRetryMax: 3,
        }),
      }),
    );

    act(() => result.current.reset());
    expect(result.current.routingSettings).toEqual(routingSettings());
  });

  it("drops an invalid retry limit when the retry is turned off", () => {
    expect(isValidFailedRouteAutoRetryMax("4")).toBe(false);
    expect(isValidFailedRouteAutoRetryMax(" 3 ")).toBe(true);
    const saved = routingSettings({ failedRouteAutoRetryMax: "2" });
    const invalid = routingSettings({
      failedRouteAutoRetryEnabled: true,
      failedRouteAutoRetryMax: "9",
    });
    expect(
      applyRoutingSettingsPatch(invalid, { failedRouteAutoRetryEnabled: false }, saved),
    ).toEqual(routingSettings({ failedRouteAutoRetryMax: "2" }));
    expect(
      applyRoutingSettingsPatch(invalid, { midTurnFailoverEnabled: true }, saved)
        .failedRouteAutoRetryMax,
    ).toBe("9");
  });
});
