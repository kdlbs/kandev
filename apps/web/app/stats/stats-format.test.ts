import { describe, expect, it } from "vitest";
import { i18n } from "@/lib/i18n";
import {
  formatMoneySubcents,
  formatStatCount,
  formatStatDuration,
  formatStatWeekday,
} from "./stats-format";

const locales = ["en", "pt-pt", "ja"] as const;

async function withLocale(locale: string, run: () => void) {
  const previous = i18n.language;
  await i18n.changeLanguage(locale);
  try {
    run();
  } finally {
    await i18n.changeLanguage(previous);
  }
}

describe("Stats number and date formatting", () => {
  it.each(locales)("formats counts, dates, and durations for %s", async (locale) => {
    await withLocale(locale, () => {
      const intlLocale = locale === "pt-pt" ? "pt-PT" : locale;
      const count = formatStatCount("1234567");
      expect(count).toEqual({
        short: new Intl.NumberFormat(intlLocale, {
          notation: "compact",
          maximumSignificantDigits: 3,
        }).format(1_234_567),
        exact: new Intl.NumberFormat(intlLocale).format(1_234_567),
      });

      const date = new Date(Date.UTC(2024, 0, 7));
      expect(formatStatWeekday(0)).toBe(
        new Intl.DateTimeFormat(intlLocale, { weekday: "short", timeZone: "UTC" }).format(date),
      );

      const hour = new Intl.NumberFormat(intlLocale, {
        style: "unit",
        unit: "hour",
        unitDisplay: "narrow",
      }).format(1);
      const minute = new Intl.NumberFormat(intlLocale, {
        style: "unit",
        unit: "minute",
        unitDisplay: "narrow",
      }).format(2);
      expect(formatStatDuration(3_725_000)).toEqual({
        short: `${hour} ${minute}`,
        exact: `${hour} ${minute}`,
      });
    });
  });

  it("keeps integer strings exact beyond Number.MAX_SAFE_INTEGER", async () => {
    await withLocale("en", () => {
      const value = "9007199254740993";
      const integer = BigInt(value);
      expect(formatStatCount(value)).toEqual({
        short: new Intl.NumberFormat("en", {
          notation: "compact",
          maximumSignificantDigits: 3,
        }).format(integer),
        exact: new Intl.NumberFormat("en").format(integer),
      });
    });
  });

  it("uses two decimals for visible money and preserves the exact amount", async () => {
    await withLocale("en", () => {
      const money = formatMoneySubcents("12345600", "USD");
      expect(money).toEqual({
        short: new Intl.NumberFormat("en", {
          style: "currency",
          currency: "USD",
          minimumFractionDigits: 2,
          maximumFractionDigits: 2,
        }).format(1234.56),
        exact: new Intl.NumberFormat("en", {
          style: "currency",
          currency: "USD",
          minimumFractionDigits: 2,
          maximumFractionDigits: 4,
        }).format(1234.56),
      });
    });
  });

  it("marks a nonzero amount that rounds to zero and keeps its exact value", async () => {
    await withLocale("en", () => {
      const amount = formatMoneySubcents("1", "USD");
      const lowerBound = new Intl.NumberFormat("en", {
        style: "currency",
        currency: "USD",
        minimumFractionDigits: 2,
        maximumFractionDigits: 2,
      }).format(0.01);
      expect(amount).toEqual({
        short: i18n.t("stats:rateBelowPrecision", { amount: lowerBound }),
        exact: new Intl.NumberFormat("en", {
          style: "currency",
          currency: "USD",
          minimumFractionDigits: 2,
          maximumFractionDigits: 4,
        }).format(0.0001),
      });
    });
  });

  it("shortens counts only from ten thousand", async () => {
    await withLocale("en", () => {
      expect(formatStatCount(1_064)).toEqual({ short: "1,064", exact: "1,064" });
      expect(formatStatCount(10_500)).toEqual({ short: "10.5K", exact: "10,500" });
    });
  });
});
