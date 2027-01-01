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
  // @covers AC-PLATFORM-I18N-001.11
  it("requires both additional Russian forms on each English plural pair", () => {
    const missing = (key: string) => ({
      locale: "ru",
      namespace: "plugins",
      key,
      type: "missing key",
    });
    const few = { tokens_few: "{{formattedCount}} токена" };
    const complete = { ...few, tokens_many: "{{formattedCount}} токенов" };
    expect(issuesFor("ru", {})).toEqual([missing("tokens_few"), missing("tokens_many")]);
    expect(issuesFor("ru", few)).toEqual([missing("tokens_many")]);
    expect(issuesFor("ru", complete)).toEqual([]);
    expect(issuesFor("ru", { ...complete, tokens_many: "{{count}} токенов" })).toContainEqual(
      expect.objectContaining({ key: "tokens_many", type: "interpolation placeholder mismatch" }),
    );
    expect(issuesFor("pt-pt", {})).toEqual([]);
  });

  // @covers AC-PLATFORM-I18N-001.11
  it("requires count on Russian singulars used for 21 while preserving other arguments and tags", () => {
    const en = namespaces({
      task: {
        sent_one: "Sent one message to <1>{{name}}</1>",
        sent_other: "Sent {{count}} messages to <1>{{name}}</1>",
      },
    });
    const check = (singular: string) =>
      realLocaleParityIssues(
        en,
        namespaces({
          task: {
            sent_one: singular,
            sent_few: "Для <1>{{name}}</1>: {{count}} сообщения",
            sent_many: "Для <1>{{name}}</1>: {{count}} сообщений",
            sent_other: "Для <1>{{name}}</1>: {{count}} сообщения",
          },
        }),
        "ru",
      );
    expect(check("Для <1>{{name}}</1>: {{count}} сообщение")).toEqual([]);
    for (const bad of [
      "Для <1>{{name}}</1>: одно сообщение",
      "Для <1>{{user}}</1>: {{count}} сообщение",
      "Для {{name}}: {{count}} сообщение",
    ]) {
      expect(check(bad)).toContainEqual(expect.objectContaining({ key: "sent_one" }));
    }
  });

  it("keeps unit-only forms free of count placeholders", () => {
    const en = namespaces({ startup: { time_one: "second", time_other: "seconds" } });
    const ru = namespaces({
      startup: {
        time_one: "{{count}} секунда",
        time_few: "секунды",
        time_many: "секунд",
        time_other: "секунды",
      },
    });
    expect(realLocaleParityIssues(en, ru, "ru")).toEqual([
      expect.objectContaining({ key: "time_one", type: "interpolation placeholder mismatch" }),
    ]);
  });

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
