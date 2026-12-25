"use client";

import { useEffect, useMemo, useRef } from "react";
import { useAppStore } from "@/components/state-provider";
import { resolveFileTreeEditorTarget } from "@/components/task/file-tree-editor-target";
import { useEditors } from "@/hooks/domains/settings/use-editors";
import { useOpenSessionInEditor } from "@/hooks/use-open-session-in-editor";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { getWebSocketClient } from "@/lib/ws/connection";
import { workspaceFileExists } from "@/lib/ws/workspace-file-existence";

const EMBEDDED_VSCODE_KIND = "internal_vscode";

/** Opens Files-root-relative paths in the session's embedded VS Code. */
export type VscodeFileOpener = {
  canOpen: (filesRootPath: string) => boolean;
  exists: (filesRootPath: string) => Promise<boolean>;
  open: (filesRootPath: string, line: number, column: number) => void;
};

type ChatVscodeFileOpenerInput = {
  sessionId: string | null | undefined;
  /** Root the Files-relative paths are relative to; its basename names the tree root. */
  workspacePath: string | null | undefined;
  worktrees: readonly { id: string; path?: string }[];
};

function basename(path: string): string {
  return path.split(/[\\/]/).filter(Boolean).pop() ?? "";
}

/** Returns an opener only when embedded VS Code can show the file on this layout. */
export function useChatVscodeFileOpener({
  sessionId,
  workspacePath,
  worktrees,
}: ChatVscodeFileOpenerInput): VscodeFileOpener | undefined {
  const { editors } = useEditors();
  const supported = useAppStore((state) =>
    sessionId ? state.embeddedVscodeSupport.bySessionId[sessionId] === true : false,
  );
  const { usesDesktopWorkbench } = useResponsiveBreakpoint();
  const hasDockview = useDockviewStore((state) => state.api !== null);
  const { open } = useOpenSessionInEditor(sessionId);
  const openRef = useRef(open);
  useEffect(() => {
    openRef.current = open;
  });

  const editorId = editors.find(
    (editor) => editor.kind === EMBEDDED_VSCODE_KIND && editor.enabled,
  )?.id;
  const treeRootName = workspacePath ? basename(workspacePath) : undefined;

  return useMemo(() => {
    if (!sessionId || !editorId || !supported || !usesDesktopWorkbench || !hasDockview) {
      return undefined;
    }
    const resolve = (path: string) =>
      resolveFileTreeEditorTarget(path, [...worktrees], treeRootName);
    return {
      canOpen: (path) => resolve(path) !== null,
      exists: async (path) => {
        const client = getWebSocketClient();
        return client ? workspaceFileExists(client, sessionId, path) : false;
      },
      open: (path, line, column) => {
        const target = resolve(path);
        if (!target) return;
        void openRef.current({
          editorId,
          filePath: target.filePath,
          worktreeId: target.worktreeId,
          worktreeDir: target.worktreeDir,
          line: line > 0 ? line : undefined,
          column: column > 0 ? column : undefined,
        });
      },
    };
  }, [sessionId, editorId, supported, usesDesktopWorkbench, hasDockview, worktrees, treeRootName]);
}
