import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import type { Message } from "@/lib/types/http";
import { ToolSearchMessage } from "./tool-search-message";

function searchComment(files?: string[], fileCount?: number): Message {
  return {
    id: "m1",
    metadata: {
      status: "complete",
      normalized: {
        code_search: { pattern: "useTranslation", output: { files, file_count: fileCount } },
      },
    },
  } as unknown as Message;
}

// The header label used to build its own "s" in a template literal, which the
// jsx-only lint rule and the inline-plural check both miss. It now selects
// _one/_other, and the English has to stay byte-identical.
describe("ToolSearchMessage", () => {
  it("uses the singular header label for a single hit", () => {
    const html = renderToStaticMarkup(<ToolSearchMessage comment={searchComment(["a.ts"])} />);
    expect(html).toContain("Found 1 file");
    expect(html).not.toContain("Found 1 files");
  });

  it("uses the plural header label for several hits", () => {
    const html = renderToStaticMarkup(
      <ToolSearchMessage comment={searchComment(["a.ts", "b.ts", "c.ts"])} />,
    );
    expect(html).toContain("Found 3 files");
  });

  it("prefers the reported file_count over the returned file list length", () => {
    // The backend truncates `files` but keeps the true total in `file_count`,
    // so the label must plural-select on the count it actually renders.
    const html = renderToStaticMarkup(<ToolSearchMessage comment={searchComment(["a.ts"], 12)} />);
    expect(html).toContain("Found 12 files");
  });

  it("falls back to the searching label before any result arrives", () => {
    const html = renderToStaticMarkup(<ToolSearchMessage comment={searchComment([])} />);
    expect(html).toContain("Searching");
    expect(html).not.toContain("Found");
  });
});

describe("ToolSearchMessage structured summaries", () => {
  it("shows query, directory and glob filter distinctly", () => {
    const comment = {
      id: "m2",
      metadata: {
        status: "complete",
        normalized: {
          code_search: {
            query: "needle_old",
            path: "/workspace/src",
            glob: "*.txt",
            output: { files: ["/workspace/src/a.txt"], file_count: 1 },
          },
        },
      },
    } as unknown as Message;
    const html = renderToStaticMarkup(
      <ToolSearchMessage comment={comment} worktreePath="/workspace" />,
    );
    expect(html).toContain("Search &quot;needle_old&quot;");
    expect(html).toContain(">in<");
    expect(html).toContain(">src<");
    expect(html).toContain("(*.txt)");
    expect(html).toContain("Found 1 file");
  });

  it("renders a glob-only discovery without inventing a query", () => {
    const comment = {
      id: "m3",
      metadata: {
        status: "complete",
        normalized: {
          code_search: {
            glob: "**/*.test.ts",
            path: ".",
            output: { files: ["/workspace/src/a.test.ts"], file_count: 1 },
          },
        },
      },
    } as unknown as Message;
    const html = renderToStaticMarkup(
      <ToolSearchMessage comment={comment} worktreePath="/workspace" />,
    );
    expect(html).toContain("Find **/*.test.ts");
    expect(html).not.toContain("Search &quot;");
  });

  it("keeps failures visible", () => {
    const comment = {
      id: "m4",
      metadata: {
        status: "failed",
        normalized: { code_search: { query: "needle_old", path: "src" } },
      },
    } as unknown as Message;
    const html = renderToStaticMarkup(
      <ToolSearchMessage comment={comment} worktreePath="/workspace" />,
    );
    expect(html).toContain("Search &quot;needle_old&quot;");
    expect(html).toContain("failed");
  });
});

describe("ToolSearchMessage structured summary", () => {
  it("shows query, directory and glob filter distinctly", () => {
    const html = renderToStaticMarkup(
      <ToolSearchMessage
        worktreePath="/workspace"
        comment={
          {
            id: "grep",
            metadata: {
              status: "complete",
              normalized: {
                code_search: {
                  query: "needle_old",
                  path: "/workspace/src",
                  glob: "*.txt",
                  output: { files: ["/workspace/src/a.txt"], file_count: 1 },
                },
              },
            },
          } as unknown as Message
        }
      />,
    );
    expect(html).toContain("needle_old");
    expect(html).toContain("src");
    expect(html).toContain("(*.txt)");
    expect(html).toContain("Found 1 file");
  });

  it("shows glob discovery without inventing a query", () => {
    const html = renderToStaticMarkup(
      <ToolSearchMessage
        worktreePath="/workspace"
        comment={
          {
            id: "glob",
            metadata: {
              status: "complete",
              normalized: {
                code_search: {
                  path: ".",
                  glob: "**/*.test.ts",
                  output: { files: [], file_count: 0 },
                },
              },
            },
          } as unknown as Message
        }
      />,
    );
    expect(html).toContain("Find **/*.test.ts");
    expect(html).not.toContain("Search &quot;");
  });

  it("keeps failures visible", () => {
    const html = renderToStaticMarkup(
      <ToolSearchMessage
        comment={
          {
            id: "search-failed",
            metadata: {
              status: "error",
              normalized: { code_search: { query: "boom", path: "src" } },
            },
          } as unknown as Message
        }
      />,
    );
    expect(html).toContain("failed");
    expect(html).toContain("boom");
  });
});
