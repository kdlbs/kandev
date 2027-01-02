"use client";

import type { ReactNode } from "react";
import type { Components } from "react-markdown";
import {
  MemoizedMarkdown,
  cacheableMarkdownComponents,
} from "@/components/shared/memoized-markdown";
import { FILE_PATH_ELEMENT } from "@/lib/markdown/file-path-references";

export type MarkdownProps = {
  content: string;
  emptyText?: string;
};

function safeExternalHttpHref(href?: string): string | null {
  if (!href) return null;
  const trimmed = href.trim();
  if (!trimmed) return null;
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol === "http:" || parsed.protocol === "https:") {
      return parsed.href;
    }
    return null;
  } catch {
    return null;
  }
}

const cardMarkdownComponents = cacheableMarkdownComponents({
  a: ({ href, children }: { href?: string; children?: ReactNode }) => {
    const safeHref = safeExternalHttpHref(href);
    if (!safeHref) return <>{children}</>;
    return (
      <a href={safeHref} target="_blank" rel="noopener noreferrer">
        {children}
      </a>
    );
  },
  img: () => null,
  table: ({ children }: { children?: ReactNode }) => (
    <div className="min-w-0 max-w-full overflow-x-auto [scrollbar-width:thin]">
      <table>{children}</table>
    </div>
  ),
  [FILE_PATH_ELEMENT]: ({ children }: { children?: ReactNode }) => <>{children}</>,
} as Components);

/** Renders safe Markdown inside a Home card with no raw HTML, no images, and http(s)-only links. */
export function Markdown({ content, emptyText }: MarkdownProps) {
  if (!content.trim()) {
    if (!emptyText) return null;
    return <p className="min-w-0 break-words text-sm text-muted-foreground">{emptyText}</p>;
  }
  return (
    <div
      data-testid="recipe-markdown"
      className="markdown-body min-w-0 max-w-full break-words text-sm"
    >
      <MemoizedMarkdown content={content} components={cardMarkdownComponents} />
    </div>
  );
}
