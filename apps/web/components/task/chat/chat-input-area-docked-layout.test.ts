import { describe, expect, it } from "vitest";
import { getDockedChatInputAllocation } from "./chat-input-area-docked-layout";

describe("getDockedChatInputAllocation", () => {
  it("keeps the preferred transcript space when the keyboard leaves room", () => {
    expect(getDockedChatInputAllocation(415, 104)).toEqual({
      maxHeight: 207,
      transcriptHeight: 96,
      topReservation: 0,
    });
  });

  it("keeps a wrapped reply above the single toolbar at 375px", () => {
    expect(getDockedChatInputAllocation(375, 104)).toEqual({
      maxHeight: 167,
      transcriptHeight: 96,
      topReservation: 0,
    });
  });

  it("reserves a wrapped response row while keeping the composer usable", () => {
    expect(getDockedChatInputAllocation(350, 104)).toEqual({
      maxHeight: 166,
      transcriptHeight: 72,
      topReservation: 0,
    });
    expect(getDockedChatInputAllocation(340, 104)).toEqual({
      maxHeight: 166,
      transcriptHeight: 62,
      topReservation: 0,
    });
    expect(getDockedChatInputAllocation(330, 104)).toEqual({
      maxHeight: 166,
      transcriptHeight: 52,
      topReservation: 0,
    });
  });

  it("moves the transcript and composer allocation into a panned visual viewport", () => {
    expect(getDockedChatInputAllocation(560, 104, 210)).toEqual({
      maxHeight: 246,
      transcriptHeight: 96,
      topReservation: 106,
    });
    expect(getDockedChatInputAllocation(510, 104, 160)).toEqual({
      maxHeight: 246,
      transcriptHeight: 96,
      topReservation: 56,
    });
  });
});
