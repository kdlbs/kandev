import { useEffect, useRef, useState, type ReactNode } from "react";
import { IconBrandVscode } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger,
} from "@kandev/ui/context-menu";
import type { VscodeFileOpener } from "@/hooks/use-chat-vscode-file-opener";
import {
  resolveWorkspaceFileTarget,
  type ResolveMarkdownFileTargetOptions,
} from "@/lib/markdown/file-link-target";
import { parseLocationSuffix } from "@/lib/markdown/file-path-references";

type VscodeTarget = { path: string; line: number; column: number };

type ChatFileContextMenuProps = {
  reference: string | undefined;
  opener: VscodeFileOpener;
  resolveOptions: ResolveMarkdownFileTargetOptions;
  children: ReactNode;
};

function resolveVscodeTarget(
  reference: string | undefined,
  opener: VscodeFileOpener,
  resolveOptions: ResolveMarkdownFileTargetOptions,
): VscodeTarget | null {
  if (!reference) return null;
  const { path, line, column } = parseLocationSuffix(reference.trim());
  const target = resolveWorkspaceFileTarget(path, resolveOptions);
  // Absolute results lie outside the workspace and cannot open in VS Code.
  if (target?.kind !== "file" || target.path.startsWith("/")) return null;
  if (!opener.canOpen(target.path)) return null;
  return { path: target.path, line, column };
}

type FileCheck = { opener: VscodeFileOpener; path: string; exists: boolean | null };

/** Tracks whether the file exists; `exists` is null until the latest check answers. */
function useFileCheck(opener: VscodeFileOpener, path: string) {
  const [check, setCheck] = useState<FileCheck | null>(null);
  const latest = useRef(0);
  const refresh = () => {
    const id = ++latest.current;
    // Keep the previous result for the same (opener, path) while revalidating
    // so confirmed menu items do not flash disabled on re-hover.
    setCheck((prev) =>
      prev && prev.opener === opener && prev.path === path ? prev : { opener, path, exists: null },
    );
    void opener.exists(path).then((exists) => {
      if (id === latest.current) setCheck({ opener, path, exists });
    });
  };
  const current = check?.opener === opener && check.path === path ? check : null;
  return { checked: current !== null, exists: current?.exists ?? null, refresh };
}

/** Adds a right-click menu to a chat file reference that resolves inside the workspace. */
export function ChatFileContextMenu({
  reference,
  opener,
  resolveOptions,
  children,
}: ChatFileContextMenuProps) {
  const target = resolveVscodeTarget(reference, opener, resolveOptions);
  if (!target) return <>{children}</>;
  return (
    <ResolvedFileContextMenu target={target} opener={opener}>
      {children}
    </ResolvedFileContextMenu>
  );
}

function ResolvedFileContextMenu({
  target,
  opener,
  children,
}: {
  target: VscodeTarget;
  opener: VscodeFileOpener;
  children: ReactNode;
}) {
  const { t } = useTranslation("editors");
  const { checked, exists, refresh } = useFileCheck(opener, target.path);
  const [menuOpen, setMenuOpen] = useState(false);
  const [resetKey, setResetKey] = useState(0);

  useEffect(() => {
    // Disabling ContextMenuTrigger does not close an already-open uncontrolled
    // Radix ContextMenu, so remount to dismiss when a fast right-click misses.
    if (menuOpen && exists === false) {
      setMenuOpen(false);
      setResetKey((key) => key + 1);
    }
  }, [menuOpen, exists]);

  const handleOpenChange = (open: boolean) => {
    setMenuOpen(open);
    if (open && !checked) refresh();
  };
  return (
    <ContextMenu key={resetKey} onOpenChange={handleOpenChange}>
      {/* Disabled for a missing file, which leaves the browser's own menu. */}
      <ContextMenuTrigger
        data-testid="chat-file-reference"
        className="select-text"
        disabled={exists === false}
        onPointerEnter={refresh}
        onFocus={refresh}
      >
        {children}
      </ContextMenuTrigger>
      <ContextMenuContent>
        <ContextMenuItem
          data-testid="chat-file-open-in-vscode"
          className="cursor-pointer [@media(pointer:coarse)]:min-h-11"
          disabled={exists !== true}
          onSelect={() => opener.open(target.path, target.line, target.column)}
        >
          <IconBrandVscode aria-hidden="true" />
          {t("openFileInVscode", { file: target.path.split("/").pop() })}
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  );
}
