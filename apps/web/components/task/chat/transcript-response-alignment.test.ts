import { describe, expect, it } from "vitest";
import { getTranscriptResponseScrollDelta } from "./transcript-response-alignment";

describe("latest transcript response alignment", () => {
  it("pins an oversized response to its top edge", () => {
    expect(
      getTranscriptResponseScrollDelta({ top: 84, bottom: 147 }, { top: 104, bottom: 148 }),
    ).toBe(-20);
  });

  it("keeps an oversized response at its bottom edge when the reader reaches the end", () => {
    expect(
      getTranscriptResponseScrollDelta(
        { top: 77, bottom: 140 },
        { top: 104, bottom: 148 },
        8,
        "end",
      ),
    ).toBe(-8);
    expect(
      getTranscriptResponseScrollDelta(
        { top: 95, bottom: 158 },
        { top: 104, bottom: 148 },
        8,
        "end",
      ),
    ).toBe(10);
  });

  it("keeps a short response inside the transcript margin", () => {
    expect(
      getTranscriptResponseScrollDelta({ top: 98, bottom: 130 }, { top: 100, bottom: 144 }),
    ).toBe(-8);
    expect(
      getTranscriptResponseScrollDelta({ top: 118, bottom: 150 }, { top: 100, bottom: 144 }),
    ).toBe(12);
  });

  it("leaves a response that already fits unchanged", () => {
    expect(
      getTranscriptResponseScrollDelta({ top: 108, bottom: 136 }, { top: 100, bottom: 144 }),
    ).toBe(0);
  });
});
