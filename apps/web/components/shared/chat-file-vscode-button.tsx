import type { MouseEvent } from "react";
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

/** Small icon that opens a chat file reference in the embedded VS Code panel. */
export function ChatFileVscodeButton({
  reference,
  opener,
  resolveOptions,
}: ChatFileVscodeButtonProps) {
  const { t } = useTranslation("editors");
  if (!opener) return null;
  const target = resolveVscodeTarget(reference, opener, resolveOptions);
  if (!target) return null;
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
