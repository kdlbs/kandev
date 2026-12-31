"use client";

import { createContext, useContext, useMemo, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { Message } from "@/lib/types/http";
import type { ContentBlock, RichMetadata, ToolCallMetadata } from "@/components/task/chat/types";
import { t as translate } from "@/lib/i18n";

export type AgentImageEntry = {
  id: string;
  src: string;
  alt: string;
};

type AgentImageGallery = ReadonlyMap<string, readonly AgentImageEntry[]>;

const EMPTY_ENTRIES: readonly AgentImageEntry[] = [];
const AgentImageGalleryContext = createContext<AgentImageGallery | null>(null);

/** Browser image source for an available agent image block. */
export function agentImageBlockSource(block: ContentBlock | undefined): string | undefined {
  if (!block || block.type !== "image") return undefined;
  if (block.data) return `data:${block.mime_type || "image/png"};base64,${block.data}`;
  return block.uri || undefined;
}

function messageImageBlocks(message: Message): ContentBlock[] {
  if (message.author_type !== "agent") return [];
  if (message.type && message.type !== "message" && message.type !== "content") return [];
  const blocks = (message.metadata as RichMetadata | undefined)?.content_blocks;
  return Array.isArray(blocks) ? blocks : [];
}

function hasAvailableAgentImage(message: Message): boolean {
  return messageImageBlocks(message).some((block) => Boolean(agentImageBlockSource(block)));
}

/** Subagent images stay with their own call, which the transcript shows apart from the turn. */
function galleryKey(message: Message): string {
  const parent = (message.metadata as ToolCallMetadata | undefined)?.parent_tool_call_id;
  if (parent) return `subagent:${parent}`;
  return message.turn_id || message.id;
}

/**
 * Collects each turn's available agent images in message and block order.
 * Unavailable blocks are omitted and do not affect numbering.
 */
export function collectAgentImages(messages: readonly Message[]): AgentImageGallery {
  const entriesByKey = new Map<string, Array<{ id: string; src: string }>>();
  for (const message of messages) {
    const key = galleryKey(message);
    for (const [blockIndex, block] of messageImageBlocks(message).entries()) {
      const src = agentImageBlockSource(block);
      if (!src) continue;
      const entries = entriesByKey.get(key) ?? [];
      entries.push({ id: `${message.id}:${blockIndex}`, src });
      entriesByKey.set(key, entries);
    }
  }
  const gallery = new Map<string, readonly AgentImageEntry[]>();
  for (const [key, entries] of entriesByKey) {
    gallery.set(
      key,
      entries.map((entry, index) => ({
        ...entry,
        alt: translate("task:agentImageNumbered", { index: index + 1, total: entries.length }),
      })),
    );
  }
  return gallery;
}

function useStableImageMessages(messages: readonly Message[]): readonly Message[] {
  const previousRef = useRef<readonly Message[]>([]);
  const previous = previousRef.current;
  const current = messages.filter(hasAvailableAgentImage);
  const unchanged =
    previous.length === current.length &&
    previous.every((message, index) => message === current[index]);
  if (!unchanged) previousRef.current = current;
  return unchanged ? previous : current;
}

export function AgentImageGalleryProvider({
  messages,
  children,
}: {
  messages: readonly Message[];
  children: ReactNode;
}) {
  const { i18n } = useTranslation();
  const imageMessages = useStableImageMessages(messages);
  const value = useMemo(() => collectAgentImages(imageMessages), [imageMessages, i18n.language]);
  return (
    <AgentImageGalleryContext.Provider value={value}>{children}</AgentImageGalleryContext.Provider>
  );
}

/** Entries for the message's turn, or the message's own images without a provider. */
export function useAgentImageGallery(message: Message): readonly AgentImageEntry[] {
  const { i18n } = useTranslation();
  const gallery = useContext(AgentImageGalleryContext);
  const fallback = useMemo(
    () => (gallery ? null : collectAgentImages([message])),
    [gallery, message, i18n.language],
  );
  const entries = gallery ?? fallback;
  return entries?.get(galleryKey(message)) ?? EMPTY_ENTRIES;
}
