import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { i18n, initI18n } from "@/lib/i18n";
import { bytesToGigabytes, formatGigabytes, gigabytesToBytes } from "./storage-units";

afterEach(async () => {
  await i18n.changeLanguage("en");
});

beforeEach(() => {
  initI18n("en");
});

describe("storage units", () => {
  it("converts between API bytes and editable gigabytes", () => {
    expect(bytesToGigabytes(16_106_127_360)).toBe(15);
    expect(gigabytesToBytes(2.5)).toBe(2_684_354_560);
  });

  it("formats normal byte values as gigabytes", () => {
    expect(formatGigabytes(0)).toBe("0 GB");
    expect(formatGigabytes(1)).toBe("<0.01 GB");
    expect(formatGigabytes(16_106_127_360)).toBe("15 GB");
  });

  it("formats decimal separators with the active locale", async () => {
    await i18n.changeLanguage("fr");
    expect(formatGigabytes(1.5 * 1024 ** 3)).toBe("1,5 GB");
    expect(formatGigabytes(1)).toBe("<0,01 GB");
  });

  it("returns a dash for missing or non-finite values", () => {
    expect(formatGigabytes(null)).toBe("-");
    expect(formatGigabytes(undefined)).toBe("-");
    expect(formatGigabytes(Infinity)).toBe("-");
    expect(formatGigabytes(NaN)).toBe("-");
  });
});
