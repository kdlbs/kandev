"use client";

import {
  createContext,
  isValidElement,
  useContext,
  useMemo,
  type MouseEvent,
  type ReactNode,
} from "react";
import { useShallow } from "zustand/react/shallow";
import ReactMarkdown, { type ExtraProps, type Options as MarkdownOptions } from "react-markdown";
import { readMarkdownSandboxCandidate } from "@/lib/rich-output/sandbox-uri";
import { markdownUrlTransform } from "@/lib/markdown/url-transform";
import {
  AssistantMarkdownContext,
  type AssistantSandboxTarget,
} from "./assistant-markdown-context";
import { MarkdownImage } from "./markdown-image";
import remarkGfm from "remark-gfm";
import remarkBreaks from "remark-breaks";
import remarkGemoji from "remark-gemoji";
import rehypeKatex from "rehype-katex";
import { InlineCode } from "@/components/task/chat/messages/inline-code";
import { CodeBlock } from "@/components/task/chat/messages/code-block";
import { MermaidBlock } from "@/components/shared/mermaid-block";
import { ResizableMarkdownTable } from "@/components/shared/resizable-markdown-table";
import { isMermaidContent } from "@/components/editors/tiptap/tiptap-mermaid-extension";
import { usePanelActions } from "@/hooks/use-panel-actions";
import { useAppStore } from "@/components/state-provider";
import { getSessionWorkspacePath } from "@/lib/session-workspace-path";
import { remarkMathCompat } from "@/lib/markdown/remark-math-compat";
import {
  buildMarkdownWorkspaceSourcePrefixes,
  resolveMarkdownFileTarget,
  type MarkdownFileRootAlias,
} from "@/lib/markdown/file-link-target";
import { FILE_PATH_ELEMENT, remarkFilePathReferences } from "@/lib/markdown/file-path-references";
import type { VscodeFileOpener } from "@/hooks/use-chat-vscode-file-opener";
import { ChatFileContextMenu } from "./chat-file-context-menu";

/** Shared remark plugins used by all markdown renderers */
type MarkdownPluginList = NonNullable<MarkdownOptions["remarkPlugins"]>;

type MarkdownReferenceNode = {
  type: string;
  lang?: string | null;
  position?: { start?: { offset?: number }; end?: { offset?: number } };
  data?: Record<string, unknown>;
  children?: MarkdownReferenceNode[];
};

type MarkdownReferenceRoot = MarkdownReferenceNode & {
  type: "root";
  children: MarkdownReferenceNode[];
};

const preserveReferenceDefinitions: MarkdownPluginList[number] =
  () => (tree: MarkdownReferenceRoot, file: { value: string | Uint8Array }) => {
    if (typeof file.value !== "string") return;

    const definitions = tree.children.flatMap((node) => {
      if (node.type !== "definition") return [];
      const { start, end } = node.position ?? {};
      if (start?.offset === undefined || end?.offset === undefined) return [];
      return [file.value.slice(start.offset, end.offset)];
    });
    if (definitions.length === 0) return;

    const serializedDefinitions = definitions.join("\n");
    const visit = (nodes: MarkdownReferenceNode[]): void => {
      for (const node of nodes) {
        if (node.type === "code" && node.lang === "mermaid") {
          const data = (node.data ??= {});
          const properties = (data.hProperties as Record<string, string> | undefined) ?? {};
          data.hProperties = {
            ...properties,
            "data-markdown-reference-definitions": serializedDefinitions,
          };
        }
        if (node.children) visit(node.children);
      }
    };
    visit(tree.children);
  };

export const remarkPlugins: MarkdownPluginList = [
  remarkGfm,
  remarkBreaks,
  remarkGemoji,
  remarkMathCompat,
  preserveReferenceDefinitions,
  remarkFilePathReferences,
];

/** Shared rehype plugins used by non-raw Markdown renderers. */
export const rehypePlugins: NonNullable<MarkdownOptions["rehypePlugins"]> = [rehypeKatex];

// `normalizeMarkdown` (pure string transform) and its cached variant live in
// the React-free markdown cache module. Re-exported here so existing importers
// keep working.
export { normalizeMarkdown } from "@/lib/markdown/normalize-cache";

/**
 * Recursively extracts text content from React children.
 * Optimized with fast paths for common cases (string/number).
 */
export function getTextContent(children: ReactNode): string {
  if (typeof children === "string") return children;
  if (typeof children === "number") return String(children);
  if (children == null) return "";

  if (Array.isArray(children)) {
    let result = "";
    for (let i = 0; i < children.length; i++) {
      result += getTextContent(children[i]);
    }
    return result;
  }

  if (isValidElement(children)) {
    const props = children.props as { children?: ReactNode };
    if (props.children) {
      return getTextContent(props.children);
    }
  }
  return "";
}

type MarkdownCodeProps = {
  className?: string;
  children?: ReactNode;
  "data-markdown-reference-definitions"?: string;
};

export type MarkdownFileLinkContextValue = {
  sessionId?: string | null;
  worktreePath?: string | null;
  /** Confirmed native workspace used as the base for relative links. */
  relativeBasePath?: string | null;
  /** Files-root-relative checkout directories that preserve explicit prefixes. */
  sourcePrefixes?: readonly string[];
  onOpenFile?: (path: string, repo?: string) => void;
  fileRootAliases?: readonly MarkdownFileRootAlias[];
  /** Present only when the session can open files in embedded VS Code. */
  vscodeFileOpener?: VscodeFileOpener;
};

export { markdownUrlTransform } from "@/lib/markdown/url-transform";

function publishedTargetHref(target: AssistantSandboxTarget): string {
  return target.repo ? `${target.repo}/${target.path}` : target.path;
}

function buildAnchorClickHandler({
  publishedTarget,
  target,
  filePath,
  openFile,
}: {
  publishedTarget?: AssistantSandboxTarget;
  target: ReturnType<typeof resolveMarkdownFileTarget>;
  filePath: string | null;
  openFile: (path: string, repo?: string) => void;
}): ((event: MouseEvent<HTMLAnchorElement>) => void) | undefined {
  if (publishedTarget) {
    return (event) => {
      event.preventDefault();
      if (publishedTarget.repo) openFile(publishedTarget.path, publishedTarget.repo);
      else openFile(publishedTarget.path);
    };
  }
  if (!target) return undefined;
  return (event) => {
    event.preventDefault();
    if (filePath) openFile(filePath);
  };
}

function resolveAnchorState({
  href,
  publishedTarget,
  worktreePath,
  relativeBasePath,
  sourcePrefixes,
  fileRootAliases,
}: {
  href?: string;
  publishedTarget?: AssistantSandboxTarget;
  worktreePath: string | null | undefined;
  relativeBasePath?: string | null;
  sourcePrefixes?: readonly string[];
  fileRootAliases?: readonly MarkdownFileRootAlias[];
}) {
  if (publishedTarget) {
    return {
      target: null,
      filePath: publishedTarget.path,
      isBlocked: false,
      isInternal: true,
    };
  }
  const target = resolveMarkdownFileTarget(href, {
    workspaceRoot: worktreePath,
    relativeBasePath,
    sourcePrefixes,
    fileRootAliases,
  });
  const filePath = target?.kind === "file" ? target.path : null;
  const isBlocked = target?.kind === "blocked";
  const isInternal =
    !!target || (href?.startsWith("/") && !href.startsWith("//")) || !!href?.startsWith("#");
  return { target, filePath, isBlocked, isInternal };
}

export const MarkdownFileLinkContext = createContext<MarkdownFileLinkContextValue>({});
export const MarkdownTaskContext = createContext<string | null>(null);

function isBlockCode(rawContent: string, hasLanguage: boolean): boolean {
  return hasLanguage || rawContent.includes("\n");
}

type MarkdownLinkProps = {
  href?: string;
  children?: ReactNode;
  node?: ExtraProps["node"];
};

function MarkdownFileAnchor({
  href,
  children,
  worktreePath,
  relativeBasePath,
  sourcePrefixes,
  openFile,
  fileRootAliases,
  publishedTarget,
}: MarkdownLinkProps & {
  worktreePath: string | null | undefined;
  relativeBasePath?: string | null;
  sourcePrefixes?: readonly string[];
  openFile: (path: string, repo?: string) => void;
  fileRootAliases?: readonly MarkdownFileRootAlias[];
  publishedTarget?: AssistantSandboxTarget;
}) {
  const { target, filePath, isBlocked, isInternal } = resolveAnchorState({
    href,
    publishedTarget,
    worktreePath,
    relativeBasePath,
    sourcePrefixes,
    fileRootAliases,
  });

  const handleClick = buildAnchorClickHandler({
    publishedTarget,
    target,
    filePath,
    openFile,
  });

  return (
    <a
      href={href}
      target={isInternal ? "_self" : "_blank"}
      rel={isInternal ? undefined : "noopener noreferrer"}
      onClick={handleClick}
      aria-disabled={isBlocked ? true : undefined}
    >
      {children}
    </a>
  );
}

function MarkdownFallbackLink(
  props: MarkdownLinkProps & {
    worktreePath?: string | null;
    relativeBasePath?: string | null;
    sourcePrefixes?: readonly string[];
    fileRootAliases?: readonly MarkdownFileRootAlias[];
    publishedTarget?: AssistantSandboxTarget;
  },
) {
  const { openFile } = usePanelActions();
  // Choose primitives into one shallow-compared snapshot. Returning a fresh
  // object from a bare Zustand selector makes React's external-store check see
  // a new snapshot on every read and re-render without end.
  const activeWorkspace = useAppStore(
    useShallow((state) => {
      const activeSession = state.tasks.activeSessionId
        ? state.taskSessions.items[state.tasks.activeSessionId]
        : undefined;
      // A surface that supplies its own worktree (for example a run
      // transcript) must use that session's native base, not another
      // globally active session's checkout.
      const renderingSession = props.worktreePath
        ? Object.values(state.taskSessions.items).find(
            (session) =>
              session.worktree_path === props.worktreePath ||
              getSessionWorkspacePath(session) === props.worktreePath,
          )
        : undefined;
      const session = renderingSession ?? activeSession;
      const sessionId = session?.id ?? state.tasks.activeSessionId;
      if (!session || !sessionId) return null;
      const liveWorktreeIds =
        state.sessionWorktreesBySessionId?.itemsBySessionId?.[sessionId] ?? [];
      const worktreePaths = [
        ...(session.worktrees ?? []).map((worktree) => worktree.worktree_path),
        ...liveWorktreeIds.map((id) => state.worktrees?.items?.[id]?.path),
      ].filter((path): path is string => Boolean(path));
      return {
        workspacePath: props.worktreePath ?? getSessionWorkspacePath(session) ?? null,
        agentWorkspacePath: session.agent_workspace_path ?? null,
        // Primitive key keeps the shallow snapshot stable; the prefix list is
        // derived outside the selector.
        worktreePaths: [...new Set(worktreePaths)].sort().join("\u0000"),
      };
    }),
  );
  const fallbackSourcePrefixes = useMemo(
    () =>
      buildMarkdownWorkspaceSourcePrefixes({
        workspaceRoot: activeWorkspace?.workspacePath,
        sessionWorktrees: activeWorkspace?.worktreePaths
          ? activeWorkspace.worktreePaths.split("\u0000").map((path) => ({ path }))
          : [],
      }),
    [activeWorkspace?.workspacePath, activeWorkspace?.worktreePaths],
  );

  return (
    <MarkdownFileAnchor
      {...props}
      worktreePath={props.worktreePath ?? activeWorkspace?.workspacePath}
      relativeBasePath={props.relativeBasePath ?? activeWorkspace?.agentWorkspacePath}
      sourcePrefixes={props.sourcePrefixes ?? fallbackSourcePrefixes}
      fileRootAliases={props.fileRootAliases}
      openFile={openFile}
    />
  );
}

/** True below a Markdown link, whose own menu covers its whole label. */
const InsideLinkContext = createContext(false);

function FileReference({
  reference,
  children,
}: {
  reference: string | undefined;
  children: ReactNode;
}) {
  const context = useContext(MarkdownFileLinkContext);
  const insideLink = useContext(InsideLinkContext);
  if (!context.vscodeFileOpener || insideLink) return <>{children}</>;
  return (
    <ChatFileContextMenu
      reference={reference}
      opener={context.vscodeFileOpener}
      resolveOptions={{
        workspaceRoot: context.worktreePath,
        relativeBasePath: context.relativeBasePath,
        sourcePrefixes: context.sourcePrefixes,
        fileRootAliases: context.fileRootAliases,
      }}
    >
      {children}
    </ChatFileContextMenu>
  );
}

function isBlankMarkdownHref(href?: string): boolean {
  if (!href?.trim()) return true;
  try {
    return !decodeURIComponent(href).trim();
  } catch {
    return false;
  }
}

function MarkdownLink(props: MarkdownLinkProps) {
  return (
    <FileReference reference={props.href}>
      <InsideLinkContext.Provider value={true}>
        <MarkdownContextLink {...props} />
      </InsideLinkContext.Provider>
    </FileReference>
  );
}

function MarkdownContextLink(props: MarkdownLinkProps) {
  const linkContext = useContext(MarkdownFileLinkContext);
  const assistantContext = useContext(AssistantMarkdownContext);
  const sandboxCandidate = readMarkdownSandboxCandidate(props.node);
  const publishedTarget =
    sandboxCandidate && assistantContext
      ? assistantContext.resolveSandboxTarget(sandboxCandidate)
      : null;
  if (sandboxCandidate && !publishedTarget) {
    return <>{props.children}</>;
  }
  if (isBlankMarkdownHref(props.href) && !publishedTarget) {
    return <>{props.children}</>;
  }
  const resolvedHref = publishedTarget ? publishedTargetHref(publishedTarget) : props.href;
  const linkProps = {
    ...props,
    href: resolvedHref,
    publishedTarget: publishedTarget ?? undefined,
  };
  if (linkContext.onOpenFile) {
    return (
      <MarkdownFileAnchor
        {...linkProps}
        worktreePath={linkContext.worktreePath}
        relativeBasePath={linkContext.relativeBasePath}
        sourcePrefixes={linkContext.sourcePrefixes}
        fileRootAliases={linkContext.fileRootAliases}
        openFile={linkContext.onOpenFile}
      />
    );
  }
  return (
    <MarkdownFallbackLink
      {...linkProps}
      worktreePath={linkContext.worktreePath}
      relativeBasePath={linkContext.relativeBasePath}
      sourcePrefixes={linkContext.sourcePrefixes}
      fileRootAliases={linkContext.fileRootAliases}
    />
  );
}

function MarkdownCode({ className, children }: MarkdownCodeProps) {
  const taskId = useContext(MarkdownTaskContext);
  const rawContent = getTextContent(children);
  const content = rawContent.replace(/\n$/, "");
  const lang = className?.replace("language-", "") ?? null;
  const hasLanguage = className?.startsWith("language-") ?? false;
  const isBlock = isBlockCode(rawContent, hasLanguage);
  if (isBlock && isMermaidContent(lang, content)) {
    return <MermaidBlock code={content} taskId={taskId} />;
  }
  if (isBlock) {
    return <CodeBlock className={className}>{content}</CodeBlock>;
  }
  const code = <InlineCode>{content}</InlineCode>;
  return /\s/.test(content) ? code : <FileReference reference={content}>{code}</FileReference>;
}

function renderFollowingMarkdown(source: string, referenceDefinitions?: string): ReactNode {
  // i18n-exempt: internal Markdown separator, not UI copy.
  const recoveredSource = referenceDefinitions ? `${referenceDefinitions}\n\n${source}` : source;
  return (
    <ReactMarkdown
      remarkPlugins={remarkPlugins}
      rehypePlugins={rehypePlugins}
      components={markdownComponents}
      urlTransform={markdownUrlTransform}
    >
      {recoveredSource}
    </ReactMarkdown>
  );
}

function MarkdownPre({ className, children }: { className?: string; children?: ReactNode }) {
  const taskId = useContext(MarkdownTaskContext);
  if (isValidElement(children)) {
    const codeProps = children.props as MarkdownCodeProps;
    const isExplicitMermaid = codeProps.className?.split(/\s+/).includes("language-mermaid");
    if (isExplicitMermaid) {
      const referenceDefinitions = codeProps["data-markdown-reference-definitions"];
      return (
        <MermaidBlock
          code={getTextContent(codeProps.children).replace(/\n$/, "")}
          taskId={taskId}
          renderFollowingMarkdown={(source) =>
            renderFollowingMarkdown(source, referenceDefinitions)
          }
        />
      );
    }
  }
  return <pre className={className}>{children}</pre>;
}

function MarkdownFilePath({ children }: { children?: ReactNode }) {
  return <FileReference reference={getTextContent(children)}>{children}</FileReference>;
}

/**
 * Shared markdown component overrides for ReactMarkdown.
 * Element styles (headings, lists, inline code, etc.) are handled by
 * the `.markdown-body` CSS class in globals.css. Only behavioral overrides
 * (code routing, link target, table overflow wrapper) remain here.
 */
export const markdownComponents = {
  pre: MarkdownPre,
  code: MarkdownCode,
  a: MarkdownLink,
  img: MarkdownImage,
  table: ResizableMarkdownTable,
  [FILE_PATH_ELEMENT]: MarkdownFilePath,
};
