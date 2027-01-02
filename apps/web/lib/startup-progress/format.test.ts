import type { TFunction } from "i18next";
import i18next from "i18next";
import { afterEach, describe, expect, it } from "vitest";
import { preloadLocale } from "@/lib/i18n";
import {
  formatDuration,
  formatTimingDuration,
  formatElapsed,
  formatEta,
  formatPhaseLabel,
  formatStalled,
  formatStepLabel,
  formatStepProgress,
  percentDone,
} from "./format";
import type { StartupStepSnapshot } from "./types";

const t = i18next.t.bind(i18next) as TFunction;

afterEach(async () => {
  await i18next.changeLanguage("en");
});

function step(overrides: Partial<StartupStepSnapshot>): StartupStepSnapshot {
  return {
    id: "stores.repositories",
    label_key: "startup.step.stores_repositories",
    measure: "counted",
    unit: "turns",
    elapsed_ms: 0,
    stalled: false,
    ...overrides,
  };
}

describe("formatDuration", () => {
  it("renders singular seconds", () => {
    expect(formatDuration(t, 1000)).toBe("1 second");
  });

  it("renders plural seconds", () => {
    expect(formatDuration(t, 2000)).toBe("2 seconds");
  });

  it("renders minutes past the 60s boundary", () => {
    expect(formatDuration(t, 60001)).toBe("2 minutes");
  });
});

describe("formatElapsed", () => {
  it("wraps the duration in the elapsed template", () => {
    expect(formatElapsed(t, 5000)).toBe("5 seconds elapsed");
  });
});

describe("formatEta", () => {
  it("wraps the duration in the eta template", () => {
    expect(formatEta(t, 30000)).toBe("About 30 seconds remaining");
  });
});

describe("formatStalled", () => {
  it("wraps the duration in the stalled template", () => {
    expect(formatStalled(t, 125000)).toBe("Stalled for 3 minutes");
  });
});

describe("formatPhaseLabel", () => {
  it("resolves a known phase", () => {
    expect(formatPhaseLabel(t, "opening_database")).toBe("Opening database");
  });
});

describe("formatStepLabel", () => {
  it("strips the startup. prefix before the namespace lookup", () => {
    expect(formatStepLabel(t, step({ label_key: "startup.step.database_backup" }))).toBe(
      "Database backup",
    );
  });
});

describe("formatStepProgress", () => {
  // @covers AC-PLATFORM-I18N-001.13 AC-PLATFORM-I18N-001.15
  it("uses Russian cardinals for progress, total and elapsed time while preserving byte units", async () => {
    await preloadLocale("ru");
    const counting = (done: number) => step({ measure: "counting", unit: "messages", done });
    expect(formatStepProgress(t, counting(21))).toBe("21 сообщение");
    expect(formatStepProgress(t, counting(22))).toBe("22 сообщения");
    expect(formatStepProgress(t, step({ unit: "messages", done: 22, total: 25 }))).toBe(
      "22 / 25 сообщений",
    );
    expect(formatStepProgress(t, step({ measure: "counting", unit: "bytes", done: 1 }))).toBe(
      "1 B",
    );
    expect(formatElapsed(t, 21000)).toBe("Прошло: 21 секунда");
    expect(formatDuration(t, 22000)).toBe("22 секунды");
    expect(formatTimingDuration(t, 25)).toBe("25 миллисекунд");
  });

  it("renders the progress-unavailable statement for an opaque step", () => {
    expect(formatStepProgress(t, step({ measure: "opaque" }))).toBe(
      "Progress cannot be measured for this step.",
    );
  });

  it("formats a counting byte step through the readable-size policy", () => {
    expect(formatStepProgress(t, step({ measure: "counting", unit: "bytes", done: 1 }))).toBe(
      "1 B",
    );
  });

  it("pluralizes a counting step's unit off done", () => {
    expect(formatStepProgress(t, step({ measure: "counting", unit: "sessions", done: 1 }))).toBe(
      "1 session",
    );
    expect(formatStepProgress(t, step({ measure: "counting", unit: "sessions", done: 2 }))).toBe(
      "2 sessions",
    );
  });

  it("pluralizes a counted step's unit off total", () => {
    expect(
      formatStepProgress(t, step({ measure: "counted", unit: "turns", done: 5, total: 10 })),
    ).toBe("5 of 10 turns");
  });

  it("uses a singular unit when total is 1", () => {
    expect(
      formatStepProgress(t, step({ measure: "counted", unit: "turns", done: 1, total: 1 })),
    ).toBe("1 of 1 turn");
  });
});

describe("formatStepProgress byte units", () => {
  it.each([
    [0, "0 B"],
    [1, "1 B"],
    [1023, "1023 B"],
    [1024, "1.0 KB"],
    [1280, "1.3 KB"],
    [1048575, "1024.0 KB"],
    [1048576, "1.0 MB"],
    [15389753344, "14.3 GB"],
    [1099511627776, "1.0 TB"],
    [2199023255552, "2.0 TB"],
    // The shared locale-aware formatter rounds this decimal midpoint up.
    [4504644163416883, "4097.0 TB"],
  ])("formats a counting byte step of %d as %s", (done, expected) => {
    expect(formatStepProgress(t, step({ measure: "counting", unit: "bytes", done }))).toBe(
      expected,
    );
  });

  it("formats a counted byte step's done and total independently", () => {
    expect(
      formatStepProgress(
        t,
        step({ measure: "counted", unit: "bytes", done: 1048576, total: 15389753344 }),
      ),
    ).toBe("1.0 MB of 14.3 GB");
  });
});

describe("percentDone", () => {
  it("computes the plain percentage", () => {
    expect(percentDone(5, 10)).toBe(50);
  });

  it("clamps to 0 when total is 0", () => {
    expect(percentDone(0, 0)).toBe(0);
  });

  it("clamps above 100", () => {
    expect(percentDone(15, 10)).toBe(100);
  });
});

it("keeps subsecond startup timing visible without a zero-second estimate", () => {
  expect(formatTimingDuration(t, 82)).toBe("82 milliseconds");
  expect(formatTimingDuration(t, 2000)).toBe("2 seconds");
});
