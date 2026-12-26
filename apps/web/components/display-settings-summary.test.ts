import type { TFunction } from "i18next";
import { describe, expect, it } from "vitest";
import type { RepositoryId } from "@/lib/types/ids";
import {
  buildDisplayBooleanSummary,
  buildDisplayFilterSummary,
  buildDisplaySortSummary,
} from "./display-settings-summary";

const WORKSPACE_A = "workspace-a";

const t = ((key: string, options?: { count?: number; label?: string }) => {
  const labels: Record<string, string> = {
    "common:loading": "Loading",
    "common:unavailable": "Unavailable",
    "kanban:allPriorities": "All priorities",
    "kanban:allRepositories": "All repositories",
    "kanban:allWorkflowsTitleCase": "All Workflows",
    "kanban:boardSortCreatedDesc": "Newest first",
    "kanban:boardSortPriorityDesc": "Priority",
    "kanban:noRepositories": "No repositories",
    "kanban:off": "Off",
    "kanban:on": "On",
    "kanban:priorityCritical": "Critical",
    "kanban:priorityHigh": "High",
    "kanban:priorityLow": "Low",
    "kanban:priorityMedium": "Medium",
  };
  if (key === "kanban:selectedFilterCount") {
    return `${options?.label}: ${options?.count} selected`;
  }
  return labels[key] ?? key;
}) as TFunction;

const baseOptions = {
  t,
  workflowFilterIds: [],
  workflows: [],
  showWorkflow: true,
  repositoryIds: [],
  repositories: [],
  repositoriesLoading: false,
  showRepository: false,
  priorityFilterTokens: [],
  showPriority: true,
};

describe("display settings summaries", () => {
  it("uses explicit All summaries for empty selections", () => {
    expect(buildDisplayFilterSummary(baseOptions)).toBe("All Workflows, All priorities");
  });

  it("uses loading and unavailable states without inventing names", () => {
    expect(
      buildDisplayFilterSummary({
        ...baseOptions,
        workflowFilterIds: ["missing-workflow"],
        repositoryIds: [],
        repositoriesLoading: true,
        showRepository: true,
      }),
    ).toBe("Unavailable, Loading, All priorities");

    expect(
      buildDisplayFilterSummary({
        ...baseOptions,
        workflowFilterIds: ["missing-workflow"],
        repositoryIds: ["missing-repository"],
        showRepository: true,
      }),
    ).toBe("Unavailable, Unavailable, All priorities");
  });

  it("lists several selections in option order with unavailable IDs last", () => {
    expect(
      buildDisplayFilterSummary({
        ...baseOptions,
        workflows: [
          { id: "zzz", workspaceId: WORKSPACE_A, name: "Alpha" },
          { id: "aaa", workspaceId: WORKSPACE_A, name: "Beta" },
          { id: "mmm", workspaceId: WORKSPACE_A, name: "Gamma" },
        ],
        workflowFilterIds: ["aaa", "gone", "zzz"],
        repositories: [
          { id: "r2" as RepositoryId, name: "Second" },
          { id: "r1" as RepositoryId, name: "First" },
        ],
        repositoryIds: ["r1", "r2"],
        showRepository: true,
      }),
    ).toBe("Alpha, Beta, Unavailable, Second, First, All priorities");
  });

  it("lists selected priorities and active plugin counts", () => {
    expect(
      buildDisplayFilterSummary({
        ...baseOptions,
        workflows: [{ id: "wf-a", workspaceId: WORKSPACE_A, name: "Workflow A" }],
        workflowFilterIds: ["wf-a"],
        repositories: [{ id: "repo-a" as RepositoryId, name: "Repository A" }],
        repositoryIds: ["repo-a"],
        showRepository: true,
        priorityFilterTokens: ["critical", "high", "medium", "low"],
        pluginFilters: [
          {
            pluginId: "plugin-a",
            id: "tags",
            label: "Tags",
            getOptions: () => [],
            matches: () => true,
          },
        ],
        pluginFilterSelections: { "plugin-a:tags": ["bug", "feature"] },
      }),
    ).toBe("Workflow A, Repository A, Critical, High, Medium, Low, Tags: 2 selected");
  });

  it("summarizes sort and boolean values through translation keys", () => {
    expect(buildDisplaySortSummary(t, "created_desc")).toBe("Newest first");
    expect(buildDisplaySortSummary(t, "priority_desc")).toBe("Priority");
    expect(buildDisplayBooleanSummary(t, true)).toBe("On");
    expect(buildDisplayBooleanSummary(t, false)).toBe("Off");
    expect(buildDisplayBooleanSummary(t, undefined)).toBe("Off");
  });
});
