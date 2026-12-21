import { describe, expect, it } from "vitest";
import type { ChangedFile } from "./changes-panel-helpers";
import { buildChangesTimelineRows, changesRepositoryExpansionKey } from "./changes-timeline-model";

function file(path: string, repositoryName: string): ChangedFile {
  return {
    path,
    repositoryName,
    status: "modified",
    staged: false,
    plus: 1,
    minus: 0,
    oldPath: undefined,
  };
}

describe("buildChangesTimelineRows repository spacing", () => {
  // @covers AC-UI-CHANGES-ROOTS-001.7
  it("spaces only consecutive repository headings", () => {
    const repositories = ["frontend", "backend", "worker"];
    const rows = buildChangesTimelineRows({
      layout: "flat",
      sections: [
        {
          variant: "unstaged",
          files: repositories.map((name) => file(`${name}.ts`, name)),
          collapsed: false,
          selectedKeys: [],
        },
      ],
      collapsedRepositories: new Set([
        changesRepositoryExpansionKey("frontend"),
        changesRepositoryExpansionKey("backend"),
      ]),
      collapsedDirectories: new Set(),
    });

    const repositoryRows = rows.filter((row) => row.kind === "repository");
    expect(repositoryRows).toMatchObject([
      { repositoryName: "frontend", paddingBlockEndPx: 4 },
      { repositoryName: "backend", paddingBlockEndPx: 4 },
      { repositoryName: "worker" },
    ]);
    expect(repositoryRows[2]).not.toHaveProperty("paddingBlockEndPx");
  });
});
