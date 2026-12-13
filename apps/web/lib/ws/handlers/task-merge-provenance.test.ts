import { describe, expect, it } from "vitest";
import { mergeTaskUpdate } from "./task-merge";
import type { KanbanTask, TaskEventPayload } from "./task-archive-cache";

const BASE_TIMESTAMP = "2026-12-09T10:00:00Z";

function task(fields: Partial<KanbanTask> = {}): KanbanTask {
  return {
    id: "task-1",
    workflowId: "workflow",
    workflowStepId: "step",
    title: "Task",
    description: "full description",
    position: 0,
    projection: "full",
    metadata: { full: true },
    updatedAt: BASE_TIMESTAMP,
    ...fields,
  } as KanbanTask;
}

function payload(fields: Partial<TaskEventPayload> = {}): TaskEventPayload {
  return {
    task_id: "task-1",
    workflow_id: "workflow",
    updated_at: BASE_TIMESTAMP,
    ...fields,
  } as TaskEventPayload;
}

describe("mergeTaskUpdate — task-list provenance", () => {
  it("preserves canonical fields when a same-version partial event arrives", () => {
    const existing = task();
    const incoming = task({ projection: "partial", description: "event description" });
    const merged = mergeTaskUpdate(existing, incoming, payload({ state: "IN_PROGRESS" }));
    expect(merged.projection).toBe("full");
    expect(merged.description).toBe("full description");
    expect(merged.metadata).toEqual({ full: true });
  });

  it("accepts canonical repositories from a same-version task event", () => {
    const primary = {
      id: "repo-primary",
      repository_id: "repository",
      base_branch: "main",
      position: 0,
    };
    const adopted = {
      id: "repo-adopted",
      repository_id: "repository",
      base_branch: "main",
      workspace_relative_path: ".claude/worktrees/fix-b",
      position: 1,
    };
    const existing = task({ repositories: [primary] });
    const incoming = task({
      projection: "partial",
      repositories: [primary, adopted],
    });
    const merged = mergeTaskUpdate(
      existing,
      incoming,
      payload({ repositories: [primary, adopted] }),
    );
    expect(merged.projection).toBe("full");
    expect(merged.repositories).toEqual([primary, adopted]);
  });

  it("downgrades a full row when a newer partial event advances the version", () => {
    const existing = task();
    const incoming = task({
      projection: "partial",
      descriptionTruncated: true,
      updatedAt: "2026-12-09T12:00:00Z",
    });
    const merged = mergeTaskUpdate(
      existing,
      incoming,
      payload({ updated_at: "2026-12-09T12:00:00Z", state: "IN_PROGRESS" }),
    );
    expect(merged.projection).toBe("partial");
    expect(merged.descriptionTruncated).toBe(false);
  });

  it("keeps full fields when a same-version summary arrives", () => {
    const existing = task();
    const incoming = task({
      projection: "summary",
      description: "bounded",
      descriptionTruncated: true,
    });
    const merged = mergeTaskUpdate(existing, incoming, payload());
    expect(merged.projection).toBe("full");
    expect(merged.description).toBe("full description");
    expect(merged.descriptionTruncated).toBe(false);
  });

  it("promotes a partial row to summary and clears stale truncation", () => {
    const existing = task({
      projection: "partial",
      description: "x".repeat(512),
      descriptionTruncated: true,
    });
    const incoming = task({
      projection: "summary",
      description: "short",
      descriptionTruncated: false,
    });
    const merged = mergeTaskUpdate(existing, incoming, payload());
    expect(merged.projection).toBe("summary");
    expect(merged.description).toBe("short");
    expect(merged.descriptionTruncated).toBe(false);
  });
});
