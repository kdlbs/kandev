"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import {
  agentProfileId,
  workflowId,
  workspaceId as toWorkspaceId,
  type Workflow,
} from "@/lib/types/http";

/**
 * Manages workflow list state for the settings page, synced with WS events
 * from the Zustand store. Supports local edits (dirty tracking) and temp drafts.
 *
 * `workspaceId` scopes the visible workflows to the current workspace so that
 * stale entries from previously visited workspaces (still cached in the global
 * Zustand store) don't leak into another workspace's settings page.
 */
export function useWorkflowSettings(initialWorkflows: Workflow[], workspaceId?: string) {
  const storeWorkflows = useAppStore((state) => state.workflows.items);
  const scopedStoreWorkflows = useScopedStoreWorkflows(storeWorkflows, workspaceId);
  const [workflowItems, setWorkflowItems] = useState<Workflow[]>(initialWorkflows);
  const [savedWorkflowItems, setSavedWorkflowItems] = useState<Workflow[]>(initialWorkflows);
  const workflowItemsRef = useRef(workflowItems);
  workflowItemsRef.current = workflowItems;
  const savedWorkflowItemsRef = useRef(savedWorkflowItems);
  savedWorkflowItemsRef.current = savedWorkflowItems;

  // Track all IDs we've ever seen from SSR props so we only add genuinely new ones
  // (not re-add workflows the user deleted locally).
  const seenInitialIdsRef = useRef<Set<string>>(new Set(initialWorkflows.map((w) => w.id)));

  // Merge new workflows from SSR props (e.g. after router.refresh() following import).
  // useState ignores updated initialWorkflows on re-render, so we sync manually.
  useEffect(() => {
    const seen = seenInitialIdsRef.current;
    const newWorkflows = initialWorkflows.filter((w) => !seen.has(w.id));
    if (newWorkflows.length === 0) return;

    for (const w of newWorkflows) seen.add(w.id);

    setWorkflowItems((prev) => {
      const localIds = new Set(prev.map((w) => w.id));
      const toAdd = newWorkflows.filter((w) => !localIds.has(w.id));
      if (toAdd.length === 0) return prev;
      return [...prev, ...toAdd];
    });
    setSavedWorkflowItems((prev) => {
      const localIds = new Set(prev.map((w) => w.id));
      const toAdd = newWorkflows.filter((w) => !localIds.has(w.id));
      if (toAdd.length === 0) return prev;
      return [...prev, ...toAdd];
    });
  }, [initialWorkflows]);

  // Track which IDs the store has previously reported so we only remove
  // workflows that were actually deleted via WS, not ones the store never knew about.
  const prevStoreIdsRef = useRef<Set<string>>(new Set());

  useEffect(() => {
    const currentStoreIds = new Set(scopedStoreWorkflows.map((w) => w.id));
    const prevStoreIds = prevStoreIdsRef.current;

    // IDs that were in the store last render but are gone now → actually deleted via WS.
    const deletedIds = new Set([...prevStoreIds].filter((id) => !currentStoreIds.has(id)));

    prevStoreIdsRef.current = currentStoreIds;

    const newFromStore = (prev: Workflow[]) => {
      const localIds = new Set(prev.map((w) => w.id));
      // Don't add workflows from store for workspaces where we have temp (pending create) workflows.
      // This prevents race conditions where WS event arrives before the create API callback.
      const tempWorkspaceIds = new Set(
        prev.filter((w) => w.id.startsWith("temp-")).map((w) => w.workspace_id),
      );
      return scopedStoreWorkflows
        .filter(
          (sw) =>
            !localIds.has(workflowId(sw.id)) &&
            !tempWorkspaceIds.has(toWorkspaceId(sw.workspaceId)),
        )
        .map((sw) => storeItemToWorkflow(sw));
    };

    setWorkflowItems((prev) => {
      const toAdd = newFromStore(prev);

      // Only remove workflows the store explicitly deleted, keep everything else.
      const filtered = prev.filter((w) => !deletedIds.has(w.id));
      const updated = filtered.map((w) => {
        if (w.id.startsWith("temp-")) return w;
        const sw = scopedStoreWorkflows.find((s) => s.id === w.id);
        if (!sw) return w;
        const saved = savedWorkflowItemsRef.current.find((item) => item.id === w.id);
        return mergeDisplayedWorkflowFromStore(w, saved, sw);
      });

      if (
        toAdd.length === 0 &&
        updated.length === prev.length &&
        updated.every((w, i) => w === prev[i])
      ) {
        return prev;
      }
      return [...toAdd, ...updated];
    });

    setSavedWorkflowItems((prev) => {
      const toAdd = newFromStore(prev);
      const filtered = prev.filter((w) => !deletedIds.has(w.id));
      const updated = filtered.map((workflow) => {
        const server = scopedStoreWorkflows.find((item) => item.id === workflow.id);
        const displayed =
          workflowItemsRef.current.find((item) => item.id === workflow.id) ?? workflow;
        return server ? mergeSavedWorkflowFromServer(workflow, displayed, server) : workflow;
      });
      if (
        toAdd.length === 0 &&
        updated.length === prev.length &&
        updated.every((workflow, index) => workflow === prev[index])
      ) {
        return prev;
      }
      return [...toAdd, ...updated];
    });
  }, [scopedStoreWorkflows]);

  const savedWorkflowsById = useMemo(() => {
    return new Map(savedWorkflowItems.map((w) => [w.id, w]));
  }, [savedWorkflowItems]);

  const isWorkflowDirty = (workflow: Workflow) => workflowIsDirty(workflow, savedWorkflowsById);

  return {
    workflowItems,
    setWorkflowItems,
    savedWorkflowItems,
    setSavedWorkflowItems,
    isWorkflowDirty,
  };
}

function workflowIsDirty(workflow: Workflow, savedWorkflows: Map<string, Workflow>): boolean {
  const saved = savedWorkflows.get(workflow.id);
  if (!saved) return true;
  return (
    workflow.name !== saved.name ||
    (workflow.description ?? "") !== (saved.description ?? "") ||
    (workflow.prompt ?? "") !== (saved.prompt ?? "") ||
    (workflow.agent_profile_id ?? "") !== (saved.agent_profile_id ?? "") ||
    (Boolean(workflow.auto_approve_fork_ci_touched) &&
      Boolean(workflow.auto_approve_fork_ci) !== Boolean(saved.auto_approve_fork_ci))
  );
}

type EditableWorkflowField =
  | "name"
  | "description"
  | "prompt"
  | "agent_profile_id"
  | "auto_approve_fork_ci";

// Whether the displayed value for `field` has already diverged from the last-known-saved
// baseline — i.e. the user has an uncommitted local edit that a store refresh must not clobber.
// No baseline (a workflow not yet tracked in savedWorkflowItems) is treated as "no draft" so a
// fresh store sync can still populate it, mirroring the pre-existing name-only behavior.
// Normalizes absent values via `?? ""` the same way `workflowIsDirty` does — otherwise a field
// that starts undefined, gets typed into, and is cleared back to "" reads as a phantom draft:
// it blocks a legitimate store sync while the saved baseline still advances underneath it,
// leaving the field falsely dirty and primed to clobber the remote value on the next Save.
function hasLocalDraft(
  displayed: Workflow,
  saved: Workflow | undefined,
  field: EditableWorkflowField,
): boolean {
  if (field === "auto_approve_fork_ci") {
    return (
      displayed.auto_approve_fork_ci_touched === true &&
      saved != null &&
      Boolean(displayed.auto_approve_fork_ci) !== Boolean(saved.auto_approve_fork_ci)
    );
  }
  return saved != null && (displayed[field] ?? "") !== (saved[field] ?? "");
}

type StoreWorkflowItem = {
  id: string;
  workspaceId: string;
  name: string;
  description?: string | null;
  prompt?: string;
  agent_profile_id?: string;
  auto_approve_fork_ci?: boolean;
  source?: string;
  source_path?: string;
};

function applyStoreField<K extends EditableWorkflowField>(
  next: Workflow,
  displayed: Workflow,
  saved: Workflow | undefined,
  field: K,
  value: Workflow[K],
): boolean {
  if (hasLocalDraft(displayed, saved, field) || Object.is(value, displayed[field])) return false;
  (next as Record<string, unknown>)[field] = value;
  return true;
}

// Pulls fresh values from the store into the displayed/editable draft, field by field, skipping
// any field the user is mid-edit on so a cross-tab update never clobbers an uncommitted change.
function mergeDisplayedWorkflowFromStore(
  displayed: Workflow,
  saved: Workflow | undefined,
  server: StoreWorkflowItem,
): Workflow {
  const next = { ...displayed };
  let changed = false;

  if (server.source !== undefined && server.source !== displayed.source) {
    next.source = server.source;
    changed = true;
  }
  if (server.source_path !== undefined && server.source_path !== displayed.source_path) {
    next.source_path = server.source_path;
    changed = true;
  }

  changed = applyStoreField(next, displayed, saved, "name", server.name) || changed;
  changed = applyStoreField(next, displayed, saved, "description", server.description) || changed;
  changed = applyStoreField(next, displayed, saved, "prompt", server.prompt) || changed;
  const serverAgentProfileId =
    server.agent_profile_id !== undefined ? agentProfileId(server.agent_profile_id) : undefined;
  changed =
    applyStoreField(next, displayed, saved, "agent_profile_id", serverAgentProfileId) || changed;
  if (
    server.auto_approve_fork_ci !== undefined &&
    applyStoreField(next, displayed, saved, "auto_approve_fork_ci", server.auto_approve_fork_ci)
  ) {
    next.auto_approve_fork_ci_touched = false;
    changed = true;
  }
  return changed ? next : displayed;
}

// Store sync advances the saved baseline for fields that have no local draft. When the server
// value matches a local draft (for example after a background autosave), keep the previous
// baseline so the explicit Save changes affordance and dirty state remain until the user saves.
function advanceSavedStringField(
  saved: Workflow,
  displayed: Workflow,
  next: Workflow,
  field: "name" | "description" | "prompt",
  serverValue: string | null | undefined,
): boolean {
  const normalizedServer = serverValue ?? "";
  const normalizedSaved = saved[field] ?? "";
  const normalizedDisplayed = displayed[field] ?? "";
  if (hasLocalDraft(displayed, saved, field) && normalizedServer === normalizedDisplayed) {
    return false;
  }
  if (normalizedServer === normalizedSaved) return false;
  (next as Record<string, unknown>)[field] = serverValue;
  return true;
}

function advanceSavedAgentProfileField(
  saved: Workflow,
  displayed: Workflow,
  next: Workflow,
  serverValue: Workflow["agent_profile_id"] | undefined,
): boolean {
  if (
    hasLocalDraft(displayed, saved, "agent_profile_id") &&
    (serverValue ?? "") === (displayed.agent_profile_id ?? "")
  ) {
    return false;
  }
  if (serverValue === saved.agent_profile_id) return false;
  next.agent_profile_id = serverValue;
  return true;
}

function advanceSavedForkCIField(
  saved: Workflow,
  displayed: Workflow,
  next: Workflow,
  serverValue: boolean | undefined,
): boolean {
  const nextValue = Boolean(serverValue ?? saved.auto_approve_fork_ci);
  if (
    hasLocalDraft(displayed, saved, "auto_approve_fork_ci") &&
    nextValue === Boolean(displayed.auto_approve_fork_ci)
  ) {
    return false;
  }
  if (nextValue === Boolean(saved.auto_approve_fork_ci)) return false;
  next.auto_approve_fork_ci = nextValue;
  return true;
}

function mergeSavedWorkflowFromServer(
  saved: Workflow,
  displayed: Workflow,
  server: StoreWorkflowItem,
): Workflow {
  const next = { ...saved };
  let changed = advanceSavedStringField(saved, displayed, next, "name", server.name);
  changed =
    advanceSavedStringField(saved, displayed, next, "description", server.description) || changed;
  changed = advanceSavedStringField(saved, displayed, next, "prompt", server.prompt) || changed;
  const serverAgentProfileId =
    server.agent_profile_id !== undefined ? agentProfileId(server.agent_profile_id) : undefined;
  changed = advanceSavedAgentProfileField(saved, displayed, next, serverAgentProfileId) || changed;
  changed = advanceSavedForkCIField(saved, displayed, next, server.auto_approve_fork_ci) || changed;
  const source = server.source ?? saved.source;
  const sourcePath = server.source_path ?? saved.source_path;
  if (source !== saved.source) {
    next.source = source;
    changed = true;
  }
  if (sourcePath !== saved.source_path) {
    next.source_path = sourcePath;
    changed = true;
  }
  return changed ? next : saved;
}

function useScopedStoreWorkflows<
  T extends {
    id: string;
    workspaceId: string;
    name: string;
    description?: string | null;
    prompt?: string;
    agent_profile_id?: string;
    auto_approve_fork_ci?: boolean;
    hidden?: boolean;
    style?: string;
  },
>(storeWorkflows: T[], workspaceId?: string): T[] {
  return useMemo(() => {
    const visible = storeWorkflows.filter(
      (workflow) => !workflow.hidden && workflow.style !== "office",
    );
    return workspaceId
      ? visible.filter((workflow) => workflow.workspaceId === workspaceId)
      : visible;
  }, [storeWorkflows, workspaceId]);
}

function storeItemToWorkflow(sw: StoreWorkflowItem): Workflow {
  return {
    id: workflowId(sw.id),
    workspace_id: toWorkspaceId(sw.workspaceId),
    name: sw.name,
    description: sw.description,
    prompt: sw.prompt,
    ...(sw.auto_approve_fork_ci !== undefined
      ? { auto_approve_fork_ci: Boolean(sw.auto_approve_fork_ci) }
      : {}),
    source: sw.source,
    source_path: sw.source_path,
    agent_profile_id:
      sw.agent_profile_id !== undefined ? agentProfileId(sw.agent_profile_id) : undefined,
    created_at: "",
    updated_at: "",
  };
}
