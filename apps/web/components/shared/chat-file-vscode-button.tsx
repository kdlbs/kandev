import { useEffect, useState, type MouseEvent } from "react";
import { IconBrandVscode } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { VscodeFileOpener } from "@/hooks/use-chat-vscode-file-opener";
import {
  resolveWorkspaceFileTarget,
  type ResolveMarkdownFileTargetOptions,
} from "@/lib/markdown/file-link-target";
import { parseLocationSuffix } from "@/lib/markdown/file-path-references";

type ChatFileVscodeButtonProps = {
  reference: string | undefined;
  opener: VscodeFileOpener | undefined;
  resolveOptions: ResolveMarkdownFileTargetOptions;
};

function resolveVscodeTarget(
  reference: string | undefined,
  opener: VscodeFileOpener,
  resolveOptions: ResolveMarkdownFileTargetOptions,
) {
  if (!reference) return null;
  const { path, line, column } = parseLocationSuffix(reference.trim());
  const target = resolveWorkspaceFileTarget(path, resolveOptions);
  // Absolute results lie outside the workspace and cannot open in VS Code.
  if (target?.kind !== "file" || target.path.startsWith("/")) return null;
  if (!opener.canOpen(target.path)) return null;
  return { path: target.path, line, column };
}

// Agents mention files that do not exist (yet), so the icon waits for the workspace to confirm one.
function useConfirmedFile(opener: VscodeFileOpener | undefined, path: string | undefined) {
  const [confirmed, setConfirmed] = useState<string | null>(null);
  useEffect(() => {
    if (!opener || !path) return;
    let active = true;
    void opener.exists(path).then((exists) => {
      if (active) setConfirmed(exists ? path : null);
    });
    return () => {
      active = false;
    };
  }, [opener, path]);
  return confirmed;
}

/** Small icon that opens a chat file reference in the embedded VS Code panel. */
export function ChatFileVscodeButton({
  reference,
  opener,
  resolveOptions,
}: ChatFileVscodeButtonProps) {
  const { t } = useTranslation("editors");
  const target = opener ? resolveVscodeTarget(reference, opener, resolveOptions) : null;
  const confirmed = useConfirmedFile(opener, target?.path);
  if (!opener || !target || confirmed !== target.path) return null;
  const label = t("openFileInVscode", { file: target.path.split("/").pop() });
  const handleClick = (event: MouseEvent<HTMLButtonElement>) => {
    event.preventDefault();
    event.stopPropagation();
    opener.open(target.path, target.line, target.column);
  };
  return (
    <button
      type="button"
      data-testid="chat-file-vscode-button"
      aria-label={label}
      title={label}
      onClick={handleClick}
      className="mx-0.5 inline-flex cursor-pointer items-center rounded-sm align-middle text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
    >
      <IconBrandVscode className="h-3.5 w-3.5" aria-hidden="true" />
    </button>
  );
}
