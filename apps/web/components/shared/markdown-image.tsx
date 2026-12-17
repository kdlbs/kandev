"use client";

import { useContext, useState, type ComponentProps, type MouseEvent } from "react";
import type { ExtraProps } from "react-markdown";
import { useTranslation } from "react-i18next";
import { MarkdownFileLinkContext, type MarkdownFileLinkContextValue } from "./markdown-components";
import {
  AssistantMarkdownContext,
  type AssistantMarkdownContextValue,
  type AssistantSandboxTarget,
} from "./assistant-markdown-context";
import {
  isBlockedMarkdownImageSource,
  resolveMarkdownFileTarget,
  type MarkdownFileTarget,
} from "@/lib/markdown/file-link-target";
import { isCanonicalSandboxUri, readMarkdownSandboxCandidate } from "@/lib/rich-output/sandbox-uri";
import { useMarkdownImage } from "@/hooks/use-markdown-image";
import { ImagePreviewDialog } from "@/components/task/chat/image-preview-dialog";
import { cn } from "@/lib/utils";

type MarkdownImageProps = ComponentProps<"img"> & ExtraProps;

type RegularImage = {
  target: MarkdownFileTarget | null;
  targetPath: string | null;
  blocked: boolean;
};

type ImageTargets = {
  candidate: string | null;
  publishedTarget: AssistantSandboxTarget | null;
  regular: RegularImage | null;
};

type ImageDisplay = "pending" | "unavailable" | "plain" | "loading" | "preview";

function preventMarkdownLinkNavigation(event: MouseEvent<HTMLSpanElement>) {
  event.preventDefault();
  event.stopPropagation();
}

function resolveRegularImage(src: string | undefined, context: MarkdownFileLinkContextValue) {
  const target = resolveMarkdownFileTarget(src, {
    workspaceRoot: context.worktreePath,
    relativeBasePath: context.relativeBasePath,
    sourcePrefixes: context.sourcePrefixes,
    fileRootAliases: context.fileRootAliases,
  });
  const blocked = target?.kind === "blocked" || isBlockedMarkdownImageSource(src) || !src?.trim();
  if (blocked) return { target, targetPath: null, blocked: true };
  return {
    target,
    targetPath: target?.kind === "file" ? target.path : null,
    blocked: false,
  };
}

function resolveImageTargets({
  src,
  node,
  context,
  assistantContext,
}: {
  src: string | undefined;
  node: MarkdownImageProps["node"];
  context: MarkdownFileLinkContextValue;
  assistantContext: AssistantMarkdownContextValue | null;
}): ImageTargets {
  const candidate = readMarkdownSandboxCandidate(node);
  if (candidate) {
    const publishedTarget = assistantContext?.resolveSandboxTarget(candidate) ?? null;
    return { candidate, publishedTarget, regular: null };
  }
  return { candidate: null, publishedTarget: null, regular: resolveRegularImage(src, context) };
}

function resolveImageDisplay({
  targets,
  image,
  failedSrc,
  hasSession,
}: {
  targets: ImageTargets;
  image: ReturnType<typeof useMarkdownImage>;
  failedSrc: string | null;
  hasSession: boolean;
}): ImageDisplay {
  if (targets.candidate && !targets.publishedTarget) return "unavailable";
  const regular = targets.regular;
  if (regular?.blocked || image.error || (image.src && failedSrc === image.src)) {
    return "unavailable";
  }
  if (!targets.publishedTarget && (regular?.targetPath == null || !hasSession)) return "plain";
  if (!hasSession) return "unavailable";
  return image.src ? "preview" : "loading";
}

function MarkdownImageDisplay({
  display,
  src,
  alt,
  className,
  imageProps,
  image,
  onFail,
}: {
  display: ImageDisplay;
  src: string | undefined;
  alt: string | undefined;
  className: string | undefined;
  imageProps: Omit<ComponentProps<"img">, "src" | "alt" | "className">;
  image: ReturnType<typeof useMarkdownImage>;
  onFail: () => void;
}) {
  const { t } = useTranslation();
  if (display === "pending" || display === "loading") {
    return <span role="status">{t("common:loading")}</span>;
  }
  if (display === "unavailable") {
    return (
      <span role="status">
        {alt} ({t("common:unavailable")})
      </span>
    );
  }
  if (display === "plain") {
    return <img {...imageProps} src={src} alt={alt} className={cn("max-w-full", className)} />;
  }
  return (
    <span onClick={preventMarkdownLinkNavigation} onErrorCapture={onFail}>
      <ImagePreviewDialog
        src={image.src ?? ""}
        alt={alt ?? ""}
        thumbnailClassName={cn("max-h-80 max-w-full object-contain", className)}
        thumbnailProps={imageProps}
      />
    </span>
  );
}

export function MarkdownImage({ src, alt, className, node, ...imageProps }: MarkdownImageProps) {
  const context = useContext(MarkdownFileLinkContext);
  const assistantContext = useContext(AssistantMarkdownContext);
  const targets = resolveImageTargets({ src, node, context, assistantContext });
  const targetPath = targets.publishedTarget?.path ?? targets.regular?.targetPath ?? null;
  const repoArgs: [] | [string] = targets.publishedTarget?.repo
    ? [targets.publishedTarget.repo]
    : [];
  const image = useMarkdownImage(context.sessionId, targetPath, ...repoArgs);
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const pendingCandidate = Boolean(
    targets.candidate &&
    isCanonicalSandboxUri(targets.candidate) &&
    !targets.publishedTarget &&
    assistantContext?.pending,
  );
  const display = pendingCandidate
    ? "pending"
    : resolveImageDisplay({
        targets,
        image,
        failedSrc,
        hasSession: Boolean(context.sessionId),
      });
  return (
    <MarkdownImageDisplay
      display={display}
      src={src}
      alt={alt}
      className={className}
      imageProps={imageProps}
      image={image}
      onFail={() => setFailedSrc(image.src ?? null)}
    />
  );
}
