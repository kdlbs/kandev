import type { AgentProfile, ProfileEnvVar } from "@/lib/types/http";
import { describe, expect, it } from "vitest";
import { envVarsToRows, rowsToEnvVars } from "./env-vars-card";
import { areEnvVarsEqual } from "./profile-env-vars-section";

const NEW_SLOT_ID = "new-slot";
const LATER_EDIT = "Later edit";

describe("workspace profile slot drafts", () => {
  it("retains slot identity across row edits and emits explicit conversion intent", () => {
    const source = [{ key: "TOKEN", workspace_secret_slot_id: "slot-a" }];
    const rows = envVarsToRows(source);
    expect(rows[0].mode).toBe("workspace");
    expect(rowsToEnvVars(rows)).toEqual([{ ...source[0], workspace_provided: true }]);
    expect(rowsToEnvVars([{ ...rows[0], mode: "value", value: "literal" }])).toEqual([
      { key: "TOKEN", value: "literal", workspace_provided: false },
    ]);
    expect(areEnvVarsEqual(source, [{ key: "TOKEN", workspace_secret_slot_id: "slot-b" }])).toBe(
      false,
    );
  });
  it("declares a new workspace input without inventing an identity or fallback", () => {
    expect(
      rowsToEnvVars([{ key: " NEW ", mode: "workspace", value: "old", secretId: "old" }]),
    ).toEqual([{ key: "NEW", workspace_provided: true }]);
  });
});

it("treats slot identity returned by a save as its own acknowledgement", async () => {
  const { reconcileAgentProfileSnapshot } = await import("../agent-profile-reconciliation");
  const base = {
    id: "profile",
    updatedAt: "2026-12-09T09:00:00Z",
    envVars: [],
  } as unknown as AgentProfile;
  const submitted = { ...base, envVars: [{ key: "TOKEN", workspace_provided: true }] };
  const incoming = {
    ...submitted,
    updatedAt: "2026-12-09T09:00:01Z",
    envVars: [{ key: "TOKEN", workspace_secret_slot_id: NEW_SLOT_ID }],
  };
  const result = reconcileAgentProfileSnapshot({
    previous: base,
    saved: base,
    draft: submitted,
    submitted,
    incoming,
    conflicted: false,
  });
  expect(result.kind).toBe("own-acknowledgement");
  expect(result.draft).toBe(incoming);
});

it("adopts minted slot identities while retaining a later unrelated draft edit", async () => {
  const { reconcileAgentProfileSnapshot } = await import("../agent-profile-reconciliation");
  const base = {
    id: "profile",
    name: "Original",
    updatedAt: "2026-12-09T09:00:00Z",
    envVars: [],
  } as unknown as AgentProfile;
  const submitted = { ...base, envVars: [{ key: "TOKEN", workspace_provided: true }] };
  const incoming = {
    ...submitted,
    updatedAt: "2026-12-09T09:00:01Z",
    envVars: [{ key: "TOKEN", workspace_secret_slot_id: NEW_SLOT_ID }],
  };
  const result = reconcileAgentProfileSnapshot({
    previous: base,
    saved: base,
    draft: { ...submitted, name: LATER_EDIT },
    submitted,
    incoming,
    conflicted: false,
  });
  expect(result.draft.name).toBe(LATER_EDIT);
  expect(result.draft.envVars?.[0].workspace_secret_slot_id).toBe(NEW_SLOT_ID);
});

it("mints a fresh declaration on key rename and restores identity if the rename is undone", () => {
  const [row] = envVarsToRows([{ key: "OLD_KEY", workspace_secret_slot_id: "old-slot" }]);
  const renamed = { ...row, key: "NEW_KEY" };
  expect(rowsToEnvVars([renamed])).toEqual([{ key: "NEW_KEY", workspace_provided: true }]);
  expect(rowsToEnvVars([{ ...renamed, key: "OLD_KEY" }])).toEqual([
    { key: "OLD_KEY", workspace_provided: true, workspace_secret_slot_id: "old-slot" },
  ]);
});

it("adopts the authoritative provider slot while preserving later destination edits", async () => {
  const { reconcileAgentProfileSnapshot } = await import("../agent-profile-reconciliation");
  const base = {
    id: "profile",
    name: "Original",
    updatedAt: "2026-12-09T09:00:00Z",
    providerKind: "openai_compatible",
    providerBaseUrl: "https://old.invalid/v1",
    providerApiKeyWorkspaceSlotId: "slot-p",
  } as unknown as AgentProfile;
  const submitted = { ...base, providerBaseUrl: "https://submitted.invalid/v1" };
  const incoming = {
    ...submitted,
    updatedAt: "2026-12-09T09:00:01Z",
    providerApiKeyWorkspaceSlotId: "slot-q",
  };
  const unchangedDestination = reconcileAgentProfileSnapshot({
    previous: base,
    saved: base,
    draft: { ...submitted, name: LATER_EDIT },
    submitted,
    incoming,
    conflicted: false,
  });
  expect(unchangedDestination.kind).toBe("own-acknowledgement");
  expect(unchangedDestination.draft.name).toBe(LATER_EDIT);
  expect(unchangedDestination.draft.providerApiKeyWorkspaceSlotId).toBe("slot-q");
  const changedDestination = reconcileAgentProfileSnapshot({
    previous: base,
    saved: base,
    draft: { ...submitted, providerBaseUrl: "https://later.invalid/v1" },
    submitted,
    incoming,
    conflicted: false,
  });
  expect(changedDestination.draft.providerApiKeyWorkspaceSlotId).toBe("slot-q");
  expect(changedDestination.draft.providerBaseUrl).toBe("https://later.invalid/v1");
  const { toAgentProfilePayload } = await import("@/lib/api/domains/agent-profile-normalize");
  expect(toAgentProfilePayload(changedDestination.draft)).toMatchObject({
    provider_api_key_workspace_slot_id: "slot-q",
    provider_api_key_workspace_provided: true,
    provider_base_url: "https://later.invalid/v1",
  });
  const { acceptAssignedProfileSlotIDs } = await import("../agent-profile-reconciliation");
  const converted = {
    ...submitted,
    providerApiKeyWorkspaceProvided: false,
    providerApiKeyWorkspaceSlotId: "",
    providerApiKeySecretId: "personal",
  };
  expect(acceptAssignedProfileSlotIDs(converted, submitted, incoming)).toBe(converted);
});

it("adopts saved Executor slot identities and forgets a removed source without replacing edits", async () => {
  const { act, renderHook } = await import("@testing-library/react");
  const { useEnvVarRows } = await import("./env-vars-card");
  const view = renderHook(({ saved }) => useEnvVarRows(saved), {
    initialProps: {
      saved: [{ key: "TOKEN", value: "prior" }] as ProfileEnvVar[],
    },
  });
  act(() => view.result.current.updateEnvVar(0, "mode", "workspace"));
  act(() => view.rerender({ saved: [{ key: "TOKEN", workspace_secret_slot_id: "assigned" }] }));
  expect(rowsToEnvVars(view.result.current.envVarRows)[0].workspace_secret_slot_id).toBe(
    "assigned",
  );
  act(() => view.result.current.updateEnvVar(0, "mode", "value"));
  act(() => view.result.current.updateEnvVar(0, "value", "later edit"));
  act(() => view.rerender({ saved: [{ key: "TOKEN", value: "committed" }] }));
  expect(view.result.current.envVarRows[0].value).toBe("later edit");
  act(() => view.result.current.updateEnvVar(0, "mode", "workspace"));
  expect(rowsToEnvVars(view.result.current.envVarRows)).toEqual([
    { key: "TOKEN", workspace_provided: true },
  ]);
  view.unmount();
});

it("preserves later conversion intent when the response assigns a slot", async () => {
  const { acceptAssignedProfileSlotIDs } = await import("../agent-profile-reconciliation");
  const submitted = {
    id: "profile",
    envVars: [{ key: "TOKEN", workspace_provided: true }],
  } as unknown as AgentProfile;
  for (const converted of [
    { key: "TOKEN", value: "later" },
    { key: "TOKEN", secret_id: "private" },
  ]) {
    const result = acceptAssignedProfileSlotIDs({ ...submitted, envVars: [converted] }, submitted, {
      ...submitted,
      envVars: [{ key: "TOKEN", workspace_secret_slot_id: "assigned" }],
    });
    expect(result.envVars).toEqual([{ ...converted, workspace_provided: false }]);
  }
});
it("forgets env and provider identities retired by an acknowledged conversion", async () => {
  const { acceptAssignedProfileSlotIDs } = await import("../agent-profile-reconciliation");
  const draft = {
    id: "profile",
    envVars: [{ key: "TOKEN", workspace_provided: true, workspace_secret_slot_id: "retired" }],
    providerApiKeyWorkspaceProvided: true,
    providerApiKeyWorkspaceSlotId: "retired-provider",
  } as unknown as AgentProfile;
  const submitted = {
    ...draft,
    envVars: [{ key: "TOKEN", value: "literal", workspace_provided: false }],
    providerApiKeyWorkspaceProvided: false,
    providerApiKeyWorkspaceSlotId: "",
    providerApiKeySecretId: "private",
  };
  const result = acceptAssignedProfileSlotIDs(draft, submitted, submitted);
  expect(result.envVars).toEqual([
    { key: "TOKEN", workspace_provided: true, workspace_secret_slot_id: undefined },
  ]);
  expect(result.providerApiKeyWorkspaceProvided).toBe(true);
  expect(result.providerApiKeyWorkspaceSlotId).toBe("");
  const removed = { ...submitted, envVars: [] };
  expect(acceptAssignedProfileSlotIDs(draft, removed, removed).envVars).toEqual([
    { key: "TOKEN", workspace_provided: true, workspace_secret_slot_id: undefined },
  ]);
});
