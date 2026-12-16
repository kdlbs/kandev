import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useMultiSelect } from "@/hooks/use-multi-select";
import {
  filterChangesFiles,
  matchesChangesFileQuery,
  normalizeChangesFileQuery,
  useChangesFileFilter,
  useFilteredTimelineProps,
} from "./changes-panel-file-filter";
import type { ChangedFile } from "./changes-panel-helpers";
import type { PRChangedFile } from "./changes-panel-timeline";

const WEB_BUTTON = "apps/web/button.tsx";
const WEB_CARD = "apps/web/card.tsx";
const DOCS_BUTTON = "docs/button.md";

function file(path: string, oldPath?: string): ChangedFile {
  return {
    path,
    oldPath,
    status: "modified",
    staged: false,
    plus: 1,
    minus: 0,
  };
}

function prFile(path: string, oldPath?: string): PRChangedFile {
  return {
    path,
    oldPath,
    status: "modified",
    plus: 1,
    minus: 0,
  };
}

function changeInput(value: string): React.ChangeEvent<HTMLInputElement> {
  return { target: { value } } as unknown as React.ChangeEvent<HTMLInputElement>;
}

describe("normalizeChangesFileQuery", () => {
  it("trims surrounding whitespace and ignores letter case", () => {
    expect(normalizeChangesFileQuery("  Web/BUTTON  ")).toBe("web/button");
    expect(normalizeChangesFileQuery("   ")).toBe("");
  });
});

describe("matchesChangesFileQuery", () => {
  it("matches a case-insensitive substring of the full repository-relative path", () => {
    expect(matchesChangesFileQuery(file(WEB_BUTTON), "WEB/BUTTON")).toBe(true);
    expect(matchesChangesFileQuery(file(WEB_BUTTON), "button")).toBe(true);
    expect(matchesChangesFileQuery(file(WEB_BUTTON), "web/surface")).toBe(false);
  });

  it("matches the previous path of a rename", () => {
    expect(
      matchesChangesFileQuery(file("src/renamed.ts", "legacy/old-button.ts"), "old-button"),
    ).toBe(true);
  });

  it("treats a whitespace-only query as empty and matches every file", () => {
    expect(matchesChangesFileQuery(file("src/anything.ts"), "   ")).toBe(true);
  });
});

describe("filterChangesFiles", () => {
  it("returns the input array by identity when the query is empty", () => {
    const files = [file("a.ts"), file("b.ts")];

    expect(filterChangesFiles(files, "")).toBe(files);
    expect(filterChangesFiles(files, "   ")).toBe(files);
  });

  it("returns only matching files for a case-insensitive partial path", () => {
    const files = [
      file(WEB_BUTTON),
      file("apps/web/button-group.tsx"),
      file(WEB_CARD),
      file(DOCS_BUTTON),
    ];

    expect(filterChangesFiles(files, "WEB/BUTTON")).toEqual([files[0], files[1]]);
  });
});

describe("useFilteredTimelineProps", () => {
  it("filters every file section and recomputes the section flags", () => {
    const props = {
      hasUnstaged: true,
      hasStaged: true,
      hasPRFiles: true,
      unstagedFiles: [file(WEB_BUTTON), file(WEB_CARD)],
      stagedFiles: [file("apps/web/button-group.tsx")],
      prFiles: [prFile("docs/readme.md")],
    };
    const hook = renderHook(({ query }) => useFilteredTimelineProps(props, query), {
      initialProps: { query: "" },
    });

    expect(hook.result.current.hasUnstaged).toBe(true);
    expect(hook.result.current.hasStaged).toBe(true);
    expect(hook.result.current.hasPRFiles).toBe(true);

    hook.rerender({ query: "BUTTON" });

    expect(hook.result.current.unstagedFiles).toEqual([props.unstagedFiles[0]]);
    expect(hook.result.current.stagedFiles).toEqual(props.stagedFiles);
    expect(hook.result.current.prFiles).toEqual([]);
    expect(hook.result.current.hasUnstaged).toBe(true);
    expect(hook.result.current.hasStaged).toBe(true);
    expect(hook.result.current.hasPRFiles).toBe(false);
    expect(hook.result.current.unstagedCount).toBe(2);
    expect(hook.result.current.stagedCount).toBe(1);
    expect(hook.result.current.prFileCount).toBe(1);
    expect(hook.result.current.unstagedRepositoryCounts).toEqual({ "": 2 });
    expect(hook.result.current.stagedRepositoryCounts).toEqual({ "": 1 });
    expect(hook.result.current.prRepositoryCounts).toEqual({ "": 1 });
  });
});

describe("useChangesFileFilter", () => {
  it("opens, updates the query, and closes by clearing the query and restoring focus", async () => {
    const hook = renderHook(({ contextKey }) => useChangesFileFilter(contextKey), {
      initialProps: { contextKey: "task-a" },
    });
    const searchButton = document.createElement("button");
    document.body.appendChild(searchButton);
    hook.result.current.searchButtonRef.current = searchButton;

    act(() => hook.result.current.open());
    expect(hook.result.current.active).toBe(true);
    expect(hook.result.current.query).toBe("");

    act(() => hook.result.current.onQueryChange(changeInput("Button")));
    expect(hook.result.current.query).toBe("Button");
    expect(hook.result.current.deferredQuery).toBe("Button");

    act(() => hook.result.current.close());
    expect(hook.result.current.active).toBe(false);
    expect(hook.result.current.query).toBe("");
    expect(hook.result.current.deferredQuery).toBe("");
    expect(hook.result.current.hasOpened).toBe(true);
    await waitFor(() => expect(document.activeElement).toBe(searchButton));
    searchButton.remove();
  });

  it("closes and resets the query when the context changes", () => {
    const hook = renderHook(({ contextKey }) => useChangesFileFilter(contextKey), {
      initialProps: { contextKey: "task-a" },
    });

    act(() => hook.result.current.open());
    act(() => hook.result.current.onQueryChange(changeInput("button")));
    expect(hook.result.current.query).toBe("button");

    hook.rerender({ contextKey: "task-b" });

    expect(hook.result.current.active).toBe(false);
    expect(hook.result.current.query).toBe("");
    expect(hook.result.current.deferredQuery).toBe("");
    expect(hook.result.current.hasOpened).toBe(false);

    hook.rerender({ contextKey: "task-a" });

    expect(hook.result.current.active).toBe(false);
    expect(hook.result.current.query).toBe("");
    expect(hook.result.current.deferredQuery).toBe("");
    expect(hook.result.current.hasOpened).toBe(false);
  });

  it("selects only matching file keys through the filtered list", () => {
    const files = [file(WEB_BUTTON), file(WEB_CARD), file(DOCS_BUTTON)];
    const matching = filterChangesFiles(files, "button").map((item) => item.path);
    const hook = renderHook(() => useMultiSelect({ items: matching }));

    act(() => hook.result.current.selectAll());

    expect([...hook.result.current.selectedPaths]).toEqual([WEB_BUTTON, DOCS_BUTTON]);
  });
});
