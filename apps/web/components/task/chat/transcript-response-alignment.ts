type VerticalBounds = Pick<DOMRectReadOnly, "top" | "bottom">;
export type OversizedResponseAlignment = "start" | "end";

export function getTranscriptResponseScrollDelta(
  response: VerticalBounds,
  transcript: VerticalBounds,
  edgeMargin = 8,
  oversizedAlignment: OversizedResponseAlignment = "start",
): number {
  const responseHeight = response.bottom - response.top;
  const transcriptHeight = transcript.bottom - transcript.top;

  if (responseHeight > transcriptHeight) {
    return oversizedAlignment === "end"
      ? response.bottom - transcript.bottom
      : response.top - transcript.top;
  }

  const margin = Math.min(edgeMargin, (transcriptHeight - responseHeight) / 2);
  const topLimit = transcript.top + margin;
  const bottomLimit = transcript.bottom - margin;

  if (response.top < topLimit) return response.top - topLimit;
  if (response.bottom > bottomLimit) return response.bottom - bottomLimit;
  return 0;
}
