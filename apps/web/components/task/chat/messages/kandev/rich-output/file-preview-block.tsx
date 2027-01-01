"use client";

import { useCallback, useId, useMemo, useEffect, useState } from "react";
import {
  IconAlertCircle,
  IconChevronDown,
  IconChevronRight,
  IconExternalLink,
  IconFile,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useOptionalAppStore } from "@/components/state-provider";
import { GridSpinner } from "@/components/grid-spinner";
import { getFileCategory, getImageMimeType } from "@/lib/utils/file-types";
import {
  useWorkspaceFilePreview,
  type WorkspaceFilePreviewState,
} from "@/hooks/domains/session/use-workspace-file-preview";
import type { FilePreviewProps } from "@/lib/rich-output/catalog";

import { usePluginRegistry } from "@/lib/plugins/registry";
import { shouldOpenFilePreview, fileViewerCandidates } from "@/lib/plugins/file-viewer-selection";
import { PluginFilePreview } from "@/components/task/plugin-file-preview";

import { useRichOutputViewState } from "./view-state";
import { GalleryImagePreview } from "./image-gallery";

import { parsePreviewDiff } from "./diff-preview-model";
import { DiffPreview } from "./diff-preview";

const DIFF_PATH = /\.(diff|patch)$/i;
const TEXT_PREVIEW_CHARS = 2000;

// Narrow cards show icons only; the label stays as the accessible name.
const ACTION_CLASS =
  "cursor-pointer gap-1.5 px-2 max-md:h-12 max-md:min-w-12 [@media(pointer:coarse)]:h-12 [@media(pointer:coarse)]:min-w-12";
const ACTION_LABEL_CLASS = "sr-only @[26rem]:not-sr-only";

function FilePreviewContent({
  file,
  state,
}: {
  file: FilePreviewProps;
  state: WorkspaceFilePreviewState;
}) {
  const { t } = useTranslation();
  const content =
    "response" in state && !state.response.is_binary ? state.response.content : undefined;
  const diff = useMemo(
    () => (content && DIFF_PATH.test(file.path) ? parsePreviewDiff(content) : null),
    [content, file.path],
  );
  if (state.kind === "loading") {
    return (
      <div className="flex min-h-20 items-center justify-center gap-2 text-xs text-muted-foreground">
        <GridSpinner />
        <span>{t("task:richOutputLoadingPreview")}</span>
      </div>
    );
  }
  if (state.kind === "error" && state.reason === "file_not_found") {
    return (
      <p className="flex items-center gap-2 py-4 text-xs text-muted-foreground">
        <IconAlertCircle className="size-4 shrink-0" aria-hidden />
        <span>{t("task:richOutputFileNotFound")}</span>
      </p>
    );
  }
  if (state.kind === "error" || state.kind === "idle") {
    return (
      <p className="py-4 text-xs text-muted-foreground">{t("task:richOutputPreviewFailed")}</p>
    );
  }
  if (state.response.is_binary) {
    if (getFileCategory(file.path) !== "image") {
      return (
        <p className="py-4 text-xs text-muted-foreground">
          {t("task:richOutputBinaryPreviewUnavailable")}
        </p>
      );
    }
    return (
      <GalleryImagePreview
        src={`data:${getImageMimeType(file.path)};base64,${state.response.content}`}
        alt={file.title || file.path}
        thumbnailClassName="max-h-64 max-w-full rounded-md object-contain ring-1 ring-black/10 dark:ring-white/10"
      />
    );
  }
  if (diff) return <DiffPreview diff={diff} />;
  const clipped = state.response.content.slice(0, TEXT_PREVIEW_CHARS);
  const wasClipped = state.response.content.length > TEXT_PREVIEW_CHARS;
  return (
    <div className="space-y-2 py-2">
      <pre className="max-h-52 max-w-full overflow-y-auto whitespace-pre-wrap break-words font-mono text-[10px] leading-relaxed text-foreground">
        {clipped}
      </pre>
      {wasClipped && (
        <p className="text-[10px] text-muted-foreground">{t("task:richOutputPreviewTruncated")}</p>
      )}
    </div>
  );
}

function FileCardActions({
  expanded,
  previewId,
  onToggle,
  onOpen,
}: {
  expanded: boolean;
  previewId: string;
  onToggle: () => void;
  onOpen?: () => void;
}) {
  const { t } = useTranslation();
  const toggleLabel = expanded ? t("task:richOutputHidePreview") : t("task:richOutputPreview");
  const openLabel = t("task:richOutputOpenFile");
  const ToggleIcon = expanded ? IconChevronDown : IconChevronRight;
  return (
    <div className="flex shrink-0 items-center gap-1">
      <Button
        type="button"
        variant="ghost"
        className={ACTION_CLASS}
        title={toggleLabel}
        aria-expanded={expanded}
        aria-controls={previewId}
        onClick={onToggle}
        data-testid="rich-output-file-preview-toggle"
      >
        <ToggleIcon className="size-4" />
        <span className={ACTION_LABEL_CLASS}>{toggleLabel}</span>
      </Button>
      {onOpen && (
        <Button
          type="button"
          variant="ghost"
          className={ACTION_CLASS}
          title={openLabel}
          onClick={onOpen}
          data-testid="rich-output-file-open"
        >
          <IconExternalLink className="size-4" />
          <span className={ACTION_LABEL_CLASS}>{openLabel}</span>
        </Button>
      )}
    </div>
  );
}

type NativeFilePreviewProps = FilePreviewProps & {
  sessionId?: string;
  onOpenFile?: (path: string, repo?: string) => void;
};

function expandByDefault(path: string, pluginPreview: boolean, expandImages: boolean) {
  if (pluginPreview) return fileViewerCandidates(path).length > 0;
  return DIFF_PATH.test(path) || (getFileCategory(path) === "image" && expandImages);
}

export function FilePreview({ sessionId, onOpenFile, ...file }: NativeFilePreviewProps) {
  const previewId = useId();
  usePluginRegistry();
  const eligible = shouldOpenFilePreview(file.path);
  // Keep the permission-aware route if a plugin disappears while this card is open.
  const [pluginPreview, setPluginPreview] = useState(eligible);
  if (eligible && !pluginPreview) setPluginPreview(true);
  const fileCategory = getFileCategory(file.path);
  const defaultExpanded = useOptionalAppStore(
    (store) => store.imagePreviewsExpandedByDefault,
    true,
  );
  const [expanded, setExpanded] = useRichOutputViewState(
    JSON.stringify([file.repo, file.path]),
    expandByDefault(file.path, pluginPreview, defaultExpanded),
  );
  const { load, state } = useWorkspaceFilePreview(sessionId, file.path, file.repo);

  useEffect(() => {
    if (!pluginPreview && expanded && state.kind === "idle") void load();
  }, [pluginPreview, expanded, load, state.kind]);

  const handleToggle = useCallback(() => {
    const next = !expanded;
    if (!pluginPreview && next && (fileCategory !== "image" || state.kind === "error")) {
      void load();
    }
    setExpanded(next);
  }, [pluginPreview, expanded, fileCategory, state.kind, load]);

  return (
    <article
      className="@container min-w-0 rounded-lg border border-border/50 bg-background/50"
      data-testid="rich-output-file"
    >
      <div className="flex min-h-16 min-w-0 items-center gap-2 px-3 py-2 @[26rem]:min-h-0">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <IconFile
            className="hidden size-4 shrink-0 text-muted-foreground @[16rem]:block"
            aria-hidden
          />
          <div className="min-w-0">
            {file.title && (
              <p className="line-clamp-2 break-words text-xs font-medium" title={file.title}>
                {file.title}
              </p>
            )}
            <p className="truncate font-mono text-[11px] text-muted-foreground" title={file.path}>
              {file.repo ? `${file.repo}:` : ""}
              {file.path}
            </p>
            {file.caption && (
              <p className="mt-0.5 text-[11px] leading-relaxed text-muted-foreground">
                {file.caption}
              </p>
            )}
          </div>
        </div>
        <FileCardActions
          expanded={expanded}
          previewId={previewId}
          onToggle={handleToggle}
          onOpen={onOpenFile && (() => onOpenFile(file.path, file.repo))}
        />
      </div>
      {expanded && (
        <div id={previewId} className="border-t border-border/50 px-3 py-2">
          {pluginPreview && sessionId ? (
            <div
              className="h-[min(32rem,70dvh)] min-h-80 overflow-hidden"
              data-testid="rich-output-plugin-viewport"
            >
              <PluginFilePreview path={file.path} repo={file.repo} sessionId={sessionId} />
            </div>
          ) : (
            <FilePreviewContent file={file} state={state} />
          )}
        </div>
      )}
    </article>
  );
}
