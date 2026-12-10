/* eslint-disable max-lines-per-function, sonarjs/no-duplicate-string -- provenance cases share one fixture vocabulary. */
import { describe, expect, it } from "vitest";
import type { TaskOverview } from "./task-overview-types";
import { mergeTaskOverview } from "./task-overview-merge";

function task(fields: Partial<TaskOverview> = {}): TaskOverview {
  return {
    id: "task-1",
    workspaceId: "workspace",
    workflowId: "workflow",
    workflowStepId: "step",
    title: "Task",
    position: 0,
    updatedAt: "2026-12-09T10:00:00Z",
    ...fields,
  } as TaskOverview;
}

describe("mergeTaskOverview — 3-state provenance", () => {
  it("retains canonical fields across a same-version sidebar refresh", () => {
    const full = task({
      projection: "full",
      description: "full description",
      descriptionTruncated: false,
      metadata: { agent_profile_id: "profile-1", full: true },
      repositories: [{ id: "repo-link", repository_id: "repo", base_branch: "main", position: 0 }],
    });
    const summary = task({
      projection: "summary",
      description: "bounded",
      descriptionTruncated: true,
      metadata: { agent_profile_id: "profile-1" },
      repositories: [{ id: "repo-link", repository_id: "repo", base_branch: "main", position: 0 }],
      statusSummary: { revision: 2, updated_at: "2026-12-09T10:00:00Z" },
    });

    const merged = mergeTaskOverview(full, summary);

    expect(merged.projection).toBe("full");
    expect(merged.description).toBe("full description");
    expect(merged.descriptionTruncated).toBe(false);
    expect(merged.metadata).toEqual({ agent_profile_id: "profile-1", full: true });
    expect(merged.statusSummary?.revision).toBe(2);
  });

  it("rejects a stale deferred canonical read after a newer summary", () => {
    const summaryV2 = task({
      projection: "summary",
      description: "bounded v2",
      descriptionTruncated: true,
      updatedAt: "2026-12-09T12:00:00Z",
    });
    const canonicalV1 = task({
      projection: "full",
      description: "canonical v1",
      updatedAt: "2026-12-09T10:00:00Z",
    });

    const merged = mergeTaskOverview(summaryV2, canonicalV1);

    expect(merged.projection).toBe("summary");
    expect(merged.description).toBe("bounded v2");
    expect(merged.updatedAt).toBe("2026-12-09T12:00:00Z");
  });

  it("promotes a same-version partial WebSocket stub to summary", () => {
    const partial = task({ projection: "partial", title: "Event stub" });
    const summary = task({
      projection: "summary",
      description: "bounded",
      descriptionTruncated: true,
      metadata: { agent_profile_id: "profile-1" },
    });

    const merged = mergeTaskOverview(partial, summary);

    expect(merged.projection).toBe("summary");
    expect(merged.description).toBe("bounded");
    expect(merged.descriptionTruncated).toBe(true);
  });

  it("downgrades full v1 on a newer partial v2 and then accepts summary v2", () => {
    const fullV1 = task({
      projection: "full",
      description: "canonical v1",
      descriptionTruncated: false,
      updatedAt: "2026-12-09T10:00:00Z",
    });
    const partialV2 = task({
      projection: "partial",
      title: "Lifecycle v2",
      state: "IN_PROGRESS",
      updatedAt: "2026-12-09T12:00:00Z",
    });
    const summaryV2 = task({
      projection: "summary",
      description: "bounded v2",
      descriptionTruncated: true,
      metadata: { agent_profile_id: "profile-1" },
      updatedAt: "2026-12-09T12:00:00Z",
    });

    const downgraded = mergeTaskOverview(fullV1, partialV2);
    expect(downgraded.projection).toBe("partial");
    expect(downgraded.state).toBe("IN_PROGRESS");

    const promoted = mergeTaskOverview(downgraded, summaryV2);
    expect(promoted.projection).toBe("summary");
    expect(promoted.description).toBe("bounded v2");
    expect(promoted.descriptionTruncated).toBe(true);
    expect(promoted.metadata).toEqual({ agent_profile_id: "profile-1" });
  });

  it("promotes summary to full and clears the truncated flag", () => {
    const summary = task({
      projection: "summary",
      description: "bounded",
      descriptionTruncated: true,
    });
    const full = task({
      projection: "full",
      description: "canonical",
      repositories: [{ id: "repo-link", repository_id: "repo", base_branch: "main", position: 0 }],
    });

    const merged = mergeTaskOverview(summary, full);

    expect(merged.projection).toBe("full");
    expect(merged.description).toBe("canonical");
    expect(merged.descriptionTruncated).toBe(false);
    expect(merged.repositories).toHaveLength(1);
  });

  it("keeps a same-version partial patch from masquerading as canonical", () => {
    const full = task({ projection: "full", description: "canonical" });
    const partial = task({ projection: "partial", state: "IN_PROGRESS" });

    const merged = mergeTaskOverview(full, partial);

    expect(merged.projection).toBe("full");
    expect(merged.description).toBe("canonical");
  });
});

it("clears stale truncation when a newer summary has a short description", () => {
  const summaryV1 = task({
    projection: "summary",
    description: "x".repeat(512),
    descriptionTruncated: true,
    updatedAt: "2026-12-09T10:00:00Z",
  });
  const summaryV2 = task({
    projection: "summary",
    description: "short",
    updatedAt: "2026-12-09T12:00:00Z",
  });

  const merged = mergeTaskOverview(summaryV1, summaryV2);

  expect(merged.projection).toBe("summary");
  expect(merged.description).toBe("short");
  expect(merged.descriptionTruncated).toBe(false);
});
