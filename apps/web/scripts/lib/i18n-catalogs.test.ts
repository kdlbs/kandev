import { describe, expect, it } from "vitest";

import { realLocaleParityIssues } from "./i18n-catalogs.mjs";

const messages = (entries: Record<string, string>) => new Map(Object.entries(entries));
const namespaces = (entries: Record<string, Record<string, string>>) =>
  new Map(Object.entries(entries).map(([namespace, values]) => [namespace, messages(values)]));

const source = namespaces({
  plugins: {
    tokens_one: "{{formattedCount}} token",
    tokens_other: "{{formattedCount}} tokens",
  },
});

const translated = (extra: Record<string, string>) =>
  namespaces({
    plugins: {
      tokens_one: "{{formattedCount}} jeton",
      tokens_other: "{{formattedCount}} jetons",
      ...extra,
    },
  });

const issuesFor = (locale: string, extra: Record<string, string>) =>
  realLocaleParityIssues(source, translated(extra), locale);

describe("realLocaleParityIssues plural categories", () => {
  it("permits a locale-specific plural category the locale actually selects", () => {
    expect(issuesFor("fr", { tokens_many: "{{formattedCount}} jetons" })).toEqual([]);
  });

  it("still checks placeholders in a locale-specific plural category", () => {
    expect(issuesFor("fr", { tokens_many: "jetons" })).toContainEqual({
      locale: "fr",
      namespace: "plugins",
      key: "tokens_many",
      type: "interpolation placeholder mismatch",
    });
  });

  it("rejects a category the locale does not select", () => {
    expect(issuesFor("ja", { tokens_many: "{{formattedCount}} トークン" })).toContainEqual({
      locale: "ja",
      namespace: "plugins",
      key: "tokens_many",
      type: "extra key",
    });
  });

  it("rejects an arbitrary extra key", () => {
    expect(issuesFor("fr", { tokens_plural: "{{formattedCount}} jetons" })).toContainEqual({
      locale: "fr",
      namespace: "plugins",
      key: "tokens_plural",
      type: "extra key",
    });
  });

  it("does not treat a category suffix on a non-plural key as allowed", () => {
    expect(issuesFor("fr", { title_many: "Titre" })).toContainEqual({
      locale: "fr",
      namespace: "plugins",
      key: "title_many",
      type: "extra key",
    });
  });
});
