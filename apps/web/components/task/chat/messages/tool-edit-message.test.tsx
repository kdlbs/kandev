import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Message } from "@/lib/types/http";
import { ToolEditMessage } from "./tool-edit-message";

const PERMISSION_DENIED = "permission denied";

function writeComment(content: string, body: string): Message {
  return {
    id: "m1",
    content,
    metadata: {
      status: "complete",
      normalized: {
        modify_file: {
          file_path: "apps/web/lib/utils.ts",
          mutations: [{ type: "create", content: body, start_line: 1 }],
        },
      },
    },
  } as unknown as Message;
}

// The write-card header used to append "(N line(s))" with a template-literal
// plural. It now selects _one/_other, with the path kept out of the plural
// decision and passed through as an interpolated value.
describe("ToolEditMessage write summary", () => {
  it("uses the singular line suffix for a one-line write", () => {
    const html = renderToStaticMarkup(
      <ToolEditMessage comment={writeComment("Write utils.ts", "only line")} />,
    );
    expect(html).toContain("Write apps/web/lib/utils.ts (1 line)");
    expect(html).not.toContain("(1 lines)");
  });

  it("uses the plural line suffix for a multi-line write", () => {
    const html = renderToStaticMarkup(
      <ToolEditMessage comment={writeComment("Write utils.ts", "a\nb\nc")} />,
    );
    expect(html).toContain("Write apps/web/lib/utils.ts (3 lines)");
  });

  it("leaves the summary untouched for an edit that is not a write", () => {
    const comment = {
      id: "m1",
      content: "Edit utils.ts",
      metadata: {
        status: "complete",
        normalized: {
          modify_file: {
            file_path: "apps/web/lib/utils.ts",
            mutations: [{ type: "edit", old_string: "a", new_string: "b", start_line: 1 }],
          },
        },
      },
    } as unknown as Message;
    const html = renderToStaticMarkup(<ToolEditMessage comment={comment} />);
    expect(html).toContain("Edit apps/web/lib/utils.ts");
    expect(html).not.toContain("line)");
  });
});

describe("ToolEditMessage file action", () => {
  // @covers AC-UI-FILE-TREE-PATH-SCOPE-001.1
  it("does not treat a workspace prefix collision as an in-workspace file", () => {
    const comment = writeComment("Write utils.ts", "only line");
    const metadata = comment.metadata as {
      normalized: { modify_file: { file_path: string } };
    };
    metadata.normalized.modify_file.file_path = "/workspace-old/apps/web/lib/utils.ts";

    const html = renderToStaticMarkup(
      <ToolEditMessage comment={comment} worktreePath="/workspace" onOpenFile={() => undefined} />,
    );

    expect(html).toContain('title="Copy path"');
    expect(html).not.toContain('title="Open file"');
  });
});

afterEach(cleanup);

function structuredEditComment() {
  return {
    id: "m2",
    content: "Edit files",
    metadata: {
      status: "complete",
      normalized: {
        modify_file: {
          file_path: "src/a.ts",
          mutations: [
            { type: "rename", file_path: "/workspace/src/a.ts", new_path: "/workspace/src/b.ts" },
            { type: "delete", file_path: "/workspace/src/old.ts" },
          ],
        },
      },
    },
  } as unknown as Message;
}

describe("ToolEditMessage structured summaries", () => {
  it("groups multiple targets and exposes rename destinations to the opener", () => {
    const openFile = vi.fn();
    render(
      <ToolEditMessage
        comment={structuredEditComment()}
        worktreePath="/workspace"
        onOpenFile={openFile}
      />,
    );
    expect(screen.getByText("2 files")).toBeTruthy();
    expect(screen.getByText("Rename")).toBeTruthy();
    expect(screen.getByText("src/a.ts")).toBeTruthy();
    expect(screen.getByText("src/b.ts")).toBeTruthy();
    expect(screen.getByText("Delete src/old.ts")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Open file: src/b.ts" }));
    expect(openFile).toHaveBeenCalledWith("src/b.ts");
  });

  it("shows verified counts and write line totals only for complete values", () => {
    const comment = {
      id: "m3",
      content: "Edit",
      metadata: {
        status: "complete",
        normalized: {
          modify_file: {
            file_path: "src/a.ts",
            mutations: [
              {
                type: "patch",
                file_path: "src/a.ts",
                diff: "diff --git a/src/a.ts b/src/a.ts\n-old\n+new\n",
                additions: 1,
                deletions: 1,
              },
              {
                type: "create",
                file_path: "src/result.txt",
                content: "",
                line_count: 0,
              },
            ],
          },
        },
      },
    } as unknown as Message;
    const html = renderToStaticMarkup(
      <ToolEditMessage comment={comment} worktreePath="/workspace" />,
    );
    expect(html).toContain("+1");
    expect(html).toContain("-1");
    expect(html).toContain("Write src/result.txt (0 lines)");

    const failed = {
      id: "m4",
      content: "Edit",
      metadata: {
        status: "error",
        normalized: {
          modify_file: {
            file_path: "src/failed.ts",
            error: PERMISSION_DENIED,
            mutations: [{ type: "patch", file_path: "src/failed.ts", additions: 3, deletions: 2 }],
          },
        },
      },
    } as unknown as Message;
    const failedHtml = renderToStaticMarkup(
      <ToolEditMessage comment={failed} worktreePath="/workspace" />,
    );
    expect(failedHtml).toContain("failed");
    expect(failedHtml).toContain(PERMISSION_DENIED);
    expect(failedHtml).not.toContain("text-emerald-600");
    expect(failedHtml).not.toContain("text-rose-600");
  });
});

describe("ToolEditMessage structured fallbacks", () => {
  it("shows a useful fallback for omitted details and legacy single-file rows", () => {
    const omitted = {
      id: "m5",
      content: "Edit src/large.ts",
      metadata: {
        status: "complete",
        normalized: {
          modify_file: {
            file_path: "src/large.ts",
            mutations: [],
            omitted: true,
          },
        },
      },
    } as unknown as Message;
    const html = renderToStaticMarkup(
      <ToolEditMessage comment={omitted} worktreePath="/workspace" />,
    );
    expect(html).toContain("Edit src/large.ts");
    expect(html).toContain("Details unavailable");

    const legacy = {
      id: "m6",
      content: "Edit utils.ts",
      metadata: {
        status: "complete",
        normalized: {
          modify_file: {
            file_path: "/workspace/apps/web/lib/utils.ts",
            mutations: [{ type: "create", content: "one\ntwo" }],
          },
        },
      },
    } as unknown as Message;
    const legacyHtml = renderToStaticMarkup(
      <ToolEditMessage comment={legacy} worktreePath="/workspace" />,
    );
    expect(legacyHtml).toContain("apps/web/lib/utils.ts");
    expect(legacyHtml).toContain("(2 lines)");
  });
});

function fileToolComment(metadata: Record<string, unknown>, content = "Tool edit"): Message {
  return {
    id: "multi",
    content,
    metadata,
  } as unknown as Message;
}

describe("ToolEditMessage structured file summaries", () => {
  it("groups multiple targets once with operations, counts, destinations and paths", () => {
    const html = renderToStaticMarkup(
      <ToolEditMessage
        worktreePath="/workspace"
        onOpenFile={() => undefined}
        comment={fileToolComment({
          status: "complete",
          normalized: {
            modify_file: {
              file_path: "/workspace/src/a.ts",
              mutations: [
                {
                  type: "patch",
                  file_path: "/workspace/src/a.ts",
                  diff: "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -1,1 +1,1 @@\n-old\n+new\n",
                  additions: 1,
                  deletions: 1,
                  start_line: 4,
                },
                {
                  type: "create",
                  file_path: "/workspace/result.txt",
                  content: "only line",
                  line_count: 1,
                },
                {
                  type: "rename",
                  file_path: "/workspace/src/old.ts",
                  new_path: "/workspace/src/renamed.ts",
                },
                {
                  type: "delete",
                  file_path: "/workspace/src/removed.ts",
                },
              ],
            },
          },
        })}
      />,
    );
    expect(html).toContain("4 files");
    expect(html).toContain("Edit");
    expect(html).toContain("src/a.ts");
    expect(html).toContain("+1");
    expect(html).toContain("-1");
    expect(html).toContain("Write result.txt (1 line)");
    expect(html).toContain("Rename");
    expect(html).toContain("src/old.ts");
    expect(html).toContain("src/renamed.ts");
    expect(html).toContain("Delete");
    expect(html).toContain("src/removed.ts");
    expect(html).toContain('title="Open file"');
    expect(html).toContain('aria-label="Open file: src/a.ts"');
    expect(html).toContain('aria-label="Open file: src/renamed.ts"');
    expect(html).not.toContain("Details unavailable");
  });

  it("keeps failures visible and suppresses unverified counts", () => {
    const html = renderToStaticMarkup(
      <ToolEditMessage
        worktreePath="/workspace"
        onOpenFile={() => undefined}
        comment={fileToolComment({
          status: "error",
          normalized: {
            modify_file: {
              file_path: "/workspace/src/failed.ts",
              error: PERMISSION_DENIED,
              mutations: [
                {
                  type: "patch",
                  file_path: "/workspace/src/failed.ts",
                  additions: 2,
                  deletions: 1,
                },
              ],
            },
          },
        })}
      />,
    );
    expect(html).toContain("Edit src/failed.ts");
    expect(html).toContain("failed");
    expect(html).toContain(PERMISSION_DENIED);
    expect(html).not.toContain("text-emerald-600");
    expect(html).not.toContain("text-rose-600");
  });
});

describe("ToolEditMessage failure and fallback summaries", () => {
  it("shows an unavailable fallback for omitted bodies and keeps paths", () => {
    const html = renderToStaticMarkup(
      <ToolEditMessage
        worktreePath="/workspace"
        comment={fileToolComment({
          status: "complete",
          normalized: {
            modify_file: {
              file_path: "/workspace/src/large.ts",
              omitted: true,
              mutations: [],
            },
          },
        })}
      />,
    );
    expect(html).toContain("Edit src/large.ts");
    expect(html).toContain("Details unavailable");
  });

  it("does not invent totals for partial diffs", () => {
    const html = renderToStaticMarkup(
      <ToolEditMessage
        worktreePath="/workspace"
        comment={fileToolComment({
          status: "complete",
          normalized: {
            modify_file: {
              file_path: "/workspace/src/partial.ts",
              mutations: [
                {
                  type: "patch",
                  file_path: "/workspace/src/partial.ts",
                  diff: "diff --git a/src/partial.ts b/src/partial.ts\n--- a/src/partial.ts\n+++ b/src/partial.ts\n@@ -1,1 +1,1 @@\n-a\n+b\n",
                },
              ],
            },
          },
        })}
      />,
    );
    expect(html).toContain("Edit src/partial.ts");
    expect(html).not.toContain("text-emerald-600");
    expect(html).not.toContain("text-rose-600");
  });
});

describe("ToolEditMessage external targets", () => {
  it("keeps an external target copy-only and names the action", () => {
    const html = renderToStaticMarkup(
      <ToolEditMessage
        worktreePath="/workspace"
        onOpenFile={() => undefined}
        comment={fileToolComment({
          status: "complete",
          normalized: {
            modify_file: {
              file_path: "/external/secret.ts",
              mutations: [
                {
                  type: "patch",
                  file_path: "/external/secret.ts",
                  diff: "diff --git a/secret.ts b/secret.ts\n--- a/secret.ts\n+++ b/secret.ts\n@@ -1,1 +1,1 @@\n-a\n+b\n",
                },
              ],
            },
          },
        })}
      />,
    );
    expect(html).toContain('title="Copy path"');
    expect(html).toContain('aria-label="Copy path: /external/secret.ts"');
    expect(html).not.toContain('title="Open file"');
  });
});
