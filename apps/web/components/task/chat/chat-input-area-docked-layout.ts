import type { CSSProperties } from "react";

const PREFERRED_DOCKED_TRANSCRIPT_HEIGHT_PX = 96;
const MIN_DOCKED_TRANSCRIPT_HEIGHT_PX = 24;
// Keep space for the status controls, a two-line draft and one action row.
const MIN_DOCKED_COMPOSER_HEIGHT_PX = 166;
export const DOCKED_CHAT_COMPOSER_GAP_PX = 8;

export function getDockedChatInputAllocation(
  visibleBottom: number,
  transcriptTop: number,
  visibleTop = 0,
) {
  const topReservation = Math.max(0, visibleTop - transcriptTop);
  const visibleTranscriptTop = transcriptTop + topReservation;
  const availableHeight = Math.max(
    0,
    Math.floor(visibleBottom - visibleTranscriptTop - DOCKED_CHAT_COMPOSER_GAP_PX),
  );
  const transcriptHeight = Math.max(
    MIN_DOCKED_TRANSCRIPT_HEIGHT_PX,
    Math.min(
      PREFERRED_DOCKED_TRANSCRIPT_HEIGHT_PX,
      availableHeight - MIN_DOCKED_COMPOSER_HEIGHT_PX,
    ),
  );
  return {
    maxHeight: Math.max(0, availableHeight - transcriptHeight),
    transcriptHeight,
    topReservation,
  };
}

export function resolveDockedChatInputLayout({
  dockStyle,
  taskId,
  maxHeight,
  bottomReservation,
  areaHeight,
}: {
  dockStyle: CSSProperties | undefined;
  taskId: string | null;
  maxHeight: number | undefined;
  bottomReservation: number | undefined;
  areaHeight: number;
}) {
  const taskChatDocked = Boolean(dockStyle && taskId && maxHeight !== undefined);
  return {
    taskChatDocked,
    dataAttribute: taskChatDocked ? "true" : undefined,
    className: taskChatDocked ? "flex flex-col overflow-hidden" : undefined,
    style: dockStyle
      ? {
          ...dockStyle,
          ...(taskChatDocked ? { height: maxHeight, maxHeight, minHeight: 0 } : {}),
        }
      : undefined,
    spacerHeight: areaHeight + (taskChatDocked ? (bottomReservation ?? 0) : 0),
  };
}
