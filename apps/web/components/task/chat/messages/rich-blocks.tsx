"use client";

import { IconBrain, IconCode, IconExternalLink } from "@tabler/icons-react";
import type { Message } from "@/lib/types/http";
import {
  isImageOnlyMessage,
  type ContentBlock,
  type RichMetadata,
} from "@/components/task/chat/types";
import { DiffViewBlock } from "@/components/task/chat/messages/diff-view-block";
import { TodoMessage } from "@/components/task/chat/messages/todo-message";
import { ImagePreviewDialog } from "@/components/task/chat/image-preview-dialog";
import {
  agentImageBlockSource,
  useAgentImageGallery,
  type AgentImageEntry,
} from "@/components/task/chat/agent-image-gallery";
import { normalizeDiffString } from "@/lib/diff";
import type { FileDiffData } from "@/lib/diff/types";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";

const IMAGE_TILE_SIZE_CLASSES = "h-[72px] w-[104px] md:h-24 md:w-36";
const IMAGE_TILE_CLASSES = `${IMAGE_TILE_SIZE_CLASSES} rounded-md border border-border/50 bg-muted object-contain transition-colors [button:hover_&]:border-foreground/40`;
const UNAVAILABLE_TILE_CLASSES = `${IMAGE_TILE_SIZE_CLASSES} flex items-center justify-center rounded-md border border-border/50 bg-muted p-1.5 text-center text-[11px] text-muted-foreground`;

/**
 * Resolve old diff payload format to new FileDiffData format
 */
function resolveDiffPayload(diff: unknown): FileDiffData | null {
  if (!diff) return null;

  // Handle string diff
  if (typeof diff === "string") {
    const normalized = normalizeDiffString(diff, "file");
    if (!normalized) return null;
    return {
      filePath: "file",
      oldContent: "",
      newContent: "",
      diff: normalized,
      additions: 0,
      deletions: 0,
    };
  }

  // Handle array of hunks (legacy format)
  if (Array.isArray(diff)) {
    const hunkStrings = diff.map((hunk) => String(hunk)).join("\n");
    const normalized = normalizeDiffString(hunkStrings, "file");
    if (!normalized) return null;
    return {
      filePath: "file",
      oldContent: "",
      newContent: "",
      diff: normalized,
      additions: 0,
      deletions: 0,
    };
  }

  // Handle object with hunks array (legacy format)
  if (typeof diff === "object" && diff !== null) {
    const candidate = diff as {
      hunks?: unknown[];
      oldFile?: { fileName?: string };
      newFile?: { fileName?: string };
    };
    if (Array.isArray(candidate.hunks)) {
      const hunkStrings = candidate.hunks.map((hunk) => String(hunk)).join("\n");
      const filePath = candidate.newFile?.fileName || candidate.oldFile?.fileName || "file";
      const normalized = normalizeDiffString(hunkStrings, filePath);
      if (!normalized) return null;
      return {
        filePath,
        oldContent: "",
        newContent: "",
        diff: normalized,
        additions: 0,
        deletions: 0,
      };
    }
  }

  return null;
}

export function RichBlocks({ comment }: { comment: Message }) {
  const { t } = useTranslation();
  const gallery = useAgentImageGallery(comment);
  const metadata = comment.metadata as RichMetadata | undefined;
  if (!metadata) return null;

  const hasTodos = (metadata.todos ?? []).length > 0;
  const diffData = resolveDiffPayload(metadata.diff);
  const diffText = typeof metadata.diff === "string" ? metadata.diff : null;
  const visibleBlocks = (metadata.content_blocks ?? []).flatMap((block, blockIndex) => {
    if (!block || (block.type !== "image" && block.type !== "resource_link")) return [];
    return [{ block, blockIndex }];
  });
  const imageEntries = visibleBlocks.filter(({ block }) => block.type === "image");
  const firstImageIndex = visibleBlocks.findIndex(({ block }) => block.type === "image");

  return (
    <>
      {metadata.thinking && (
        <div className="mt-3 rounded-md border border-border/50 bg-background/60 px-3 py-2 text-xs">
          <div className="flex items-center gap-2 text-muted-foreground mb-1 uppercase tracking-wide">
            <IconBrain className="h-3.5 w-3.5" />
            <span>{t("task:thinking")}</span>
          </div>
          <div className="whitespace-pre-wrap text-foreground/80">{metadata.thinking}</div>
        </div>
      )}
      {hasTodos && <TodoMessage comment={comment} />}
      {diffData && <DiffViewBlock data={diffData} />}
      {!diffData && diffText && (
        <div className="mt-3 rounded-md border border-border/50 bg-background/60 px-3 py-2 text-xs">
          <div className="flex items-center gap-2 text-muted-foreground mb-1 uppercase tracking-wide">
            <IconCode className="h-3.5 w-3.5" />
            <span>{t("task:diff")}</span>
          </div>
          <pre className="whitespace-pre-wrap break-words text-[11px] text-foreground/80">
            {diffText}
          </pre>
        </div>
      )}
      {visibleBlocks.map(({ block, blockIndex }, index) => {
        if (block.type === "resource_link") {
          return <ResourceLinkBlock key={`resource-link-${blockIndex}`} block={block} />;
        }
        if (index !== firstImageIndex) return null;
        return (
          <div
            key="images"
            className={cn("flex flex-wrap gap-2", !isImageOnlyMessage(comment) && "mt-3")}
          >
            {imageEntries.map(({ block: imageBlock, blockIndex: imageBlockIndex }) => (
              <ImageBlock
                key={imageBlockIndex}
                block={imageBlock}
                imageId={`${comment.id}:${imageBlockIndex}`}
                gallery={gallery}
              />
            ))}
          </div>
        );
      })}
    </>
  );
}

function ImageBlock({
  block,
  imageId,
  gallery,
}: {
  block: ContentBlock;
  imageId: string;
  gallery: readonly AgentImageEntry[];
}) {
  const { t } = useTranslation();
  const src = agentImageBlockSource(block);
  if (!src) {
    return (
      <div className={UNAVAILABLE_TILE_CLASSES}>
        <p role="status">{t("task:failedToLoadPreview")}</p>
      </div>
    );
  }
  const alt = gallery.find((entry) => entry.id === imageId)?.alt ?? t("task:agentImage");
  return (
    <ImagePreviewDialog
      src={src}
      alt={alt}
      gallery={gallery}
      initialImageId={imageId}
      thumbnailClassName={IMAGE_TILE_CLASSES}
      thumbnailProps={{ decoding: "async" }}
    />
  );
}

function ResourceLinkBlock({ block }: { block: ContentBlock }) {
  return (
    <a
      href={block.uri}
      target="_blank"
      rel="noopener noreferrer"
      className="mt-2 flex items-center gap-2 rounded-md border border-border/50 bg-background/60 px-3 py-2 text-xs hover:bg-muted/50 transition-colors cursor-pointer"
    >
      <IconExternalLink className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
      <div className="min-w-0">
        <div className="font-medium text-foreground truncate">
          {block.title || block.name || block.uri}
        </div>
        {block.description && (
          <div className="text-muted-foreground truncate">{block.description}</div>
        )}
      </div>
    </a>
  );
}
