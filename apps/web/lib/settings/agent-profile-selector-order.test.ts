import { normalizeAgentProfile } from "@/lib/api/domains/agent-profile-normalize";
import { toAgentProfileOption, isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import type { Agent } from "@/lib/types/http";
import { describe, expect, it } from "vitest";
import {
  hydrateSelectorProfileOptions,
  orderProfilesForSelection,
  orderProfileOptionsForSelection,
} from "./agent-profile-selector-order";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";

const JANUARY = "2026-01-01T00:00:00Z";
const FEBRUARY = "2026-02-01T00:00:00Z";

describe("selector creation baseline", () => {
  it("compares creation instants including submillisecond precision before breaking ties by ID", () => {
    const profiles = [
      { id: "a", createdAt: "2026-01-01T00:00:00.000100Z" },
      { id: "z", createdAt: "2026-01-01T00:00:00.000200Z" },
      { id: "b", createdAt: "2026-01-01T01:00:00.000200+01:00" },
    ];
    expect(orderProfilesForSelection(profiles).map((profile) => profile.id)).toEqual([
      "b",
      "z",
      "a",
    ]);
    expect(profiles.map((profile) => profile.id)).toEqual(["a", "z", "b"]);
  });

  it.each(["invalid", "2026-02-30T00:00:00Z", "2026-01-01", "9999"])(
    "preserves source order when creation timestamp %s is malformed",
    (createdAt) => {
      const profiles = [
        { id: "z", createdAt: JANUARY },
        { id: "a", createdAt },
        { id: "b", createdAt: FEBRUARY },
      ];
      expect(orderProfilesForSelection(profiles)).toBe(profiles);
    },
  );

  it("keeps other agent slots and unstamped orphan options without using profile updatedAt", () => {
    const options = [
      {
        id: "old",
        agent_id: "a",
        createdAt: JANUARY,
        updatedAt: "2026-03-01T00:00:00Z",
      },
      { id: "office", agent_id: "office" },
      { id: "new", agent_id: "a", createdAt: FEBRUARY },
    ] as AgentProfileOption[];
    expect(orderProfileOptionsForSelection(options).map((profile) => profile.id)).toEqual([
      "new",
      "office",
      "old",
    ]);
  });

  it("preserves an unstamped Office option in the owning agent's slots without blocking the global baseline", () => {
    const options = [
      { id: "old", agent_id: "a", createdAt: JANUARY },
      { id: "office", agent_id: "a", workspace_id: "office-workspace" },
      { id: "new", agent_id: "a", createdAt: FEBRUARY },
    ] as AgentProfileOption[];
    expect(orderProfileOptionsForSelection(options).map((profile) => profile.id)).toEqual([
      "new",
      "office",
      "old",
    ]);
  });
  it("keeps a stamped workspace-scoped option in its slot while restoring global profile order", () => {
    const options = [
      { id: "old", agent_id: "a", createdAt: JANUARY },
      {
        id: "office",
        agent_id: "a",
        workspace_id: "office-workspace",
        createdAt: "2026-03-01T00:00:00Z",
      },
      { id: "new", agent_id: "a", createdAt: FEBRUARY },
    ] as AgentProfileOption[];
    expect(orderProfileOptionsForSelection(options).map((profile) => profile.id)).toEqual([
      "new",
      "office",
      "old",
    ]);
  });
});

// @covers AC-AGENTS-REMOTE-AUTH-ADMISSION-002.3
it("hydrates the same credential evidence as live options without copying literal values", () => {
  const profiles = [
    normalizeAgentProfile({
      id: "a",
      enabled: false,
      updated_at: JANUARY,
      env_vars: [
        { key: "TOKEN", value: "private" },
        { key: "EMPTY", value: " " },
      ],
    }),
    normalizeAgentProfile({
      id: "d",
      kind: "dynamic",
      dynamic: {
        candidates: [
          { execution_profile_id: "a", position: 0, enabled: true },
          { execution_profile_id: "other", position: 1, enabled: false },
        ],
      },
    }),
  ];
  const agent = { id: "family", name: "family", profiles } as Agent;
  const live = profiles.map((p) => toAgentProfileOption(agent, p));
  const boot = hydrateSelectorProfileOptions(
    live.map(({ id }) => ({ id, agent_id: agent.id }) as AgentProfileOption),
    [agent],
  );
  for (const options of [live, boot]) {
    expect(options[0].auth_env).toEqual([{ key: "TOKEN", has_literal: true }]);
    expect(JSON.stringify(options)).not.toContain("private");
    expect(options[1].candidate_profile_ids).toEqual(["a"]);
  }
  expect(isSelectableAgentProfile(boot[1], false)).toBe(false);
  expect(isSelectableAgentProfile(boot[0])).toBe(false);
  const stale = {
    ...live[0],
    enabled: true,
    updatedAt: "2025-12-01T00:00:00Z",
    auth_env: undefined,
  };
  expect(hydrateSelectorProfileOptions([stale], [agent])[0]).toMatchObject({
    enabled: false,
    updatedAt: JANUARY,
    auth_env: live[0].auth_env,
  });
  const updated = { ...live[0], enabled: true, updatedAt: FEBRUARY, auth_env: undefined };
  expect(hydrateSelectorProfileOptions([updated], [agent])[0]).toEqual(updated);
});
