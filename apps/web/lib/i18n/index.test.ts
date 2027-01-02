import { afterEach, describe, expect, it, vi } from "vitest";

import {
  activateLocale,
  DEFAULT_LOCALE,
  i18n,
  isSupportedLocale,
  LOCALE_LABELS,
  normalizeLocale,
  PSEUDO_LOCALE_BUNDLED,
  selectableLocales,
  SUPPORTED_LOCALES,
} from "./index";
import { LOCALE_COOKIE, readLocaleCookie } from "./cookie";

const ZH_CN_LOCALE = "zh-cn";
const ZH_TW_LOCALE = "zh-tw";
const ZH_HK_LOCALE = "zh-hk";
const PT_PT_LOCALE = "pt-pt";
const JA_LOCALE = "ja";
const KO_LOCALE = "ko";
const FR_LOCALE = "fr";
const RU_LOCALE = "ru";
const DISPLAY_LANGUAGE_KEY = "settings:displayLanguage";

const expectLocaleActivation = async (
  requested: string,
  canonical: string,
  displayLanguage: string,
) => {
  const result = await activateLocale(requested);
  expect(result).toBe(canonical);
  expect(i18n.language).toBe(canonical);
  expect(document.documentElement.lang).toBe(canonical);
  expect(readLocaleCookie()).toBe(canonical);
  expect(i18n.hasResourceBundle(canonical, "settings")).toBe(true);
  expect(i18n.getResource(canonical, "settings", "displayLanguage")).toBe(displayLanguage);
  expect(i18n.t(DISPLAY_LANGUAGE_KEY)).toBe(displayLanguage);
};

afterEach(async () => {
  document.cookie = `${LOCALE_COOKIE}=; path=/; max-age=0`;
  vi.clearAllMocks();
  // Leave the shared instance on the default locale for other suites.
  await activateLocale(DEFAULT_LOCALE);
});

describe("locale predicates", () => {
  it("recognizes supported locales", () => {
    expect(isSupportedLocale("en")).toBe(true);
    expect(isSupportedLocale(ZH_CN_LOCALE)).toBe(true);
    expect(isSupportedLocale("zh-CN")).toBe(true);
    expect(isSupportedLocale("  ZH-CN  ")).toBe(true);
    expect(isSupportedLocale(ZH_TW_LOCALE)).toBe(true);
    expect(isSupportedLocale("zh-TW")).toBe(true);
    expect(isSupportedLocale(ZH_HK_LOCALE)).toBe(true);
    expect(isSupportedLocale("zh-HK")).toBe(true);
    expect(isSupportedLocale(PT_PT_LOCALE)).toBe(true);
    expect(isSupportedLocale("pt-PT")).toBe(true);
    expect(isSupportedLocale(JA_LOCALE)).toBe(true);
    expect(isSupportedLocale("ja-JP")).toBe(true);
    expect(isSupportedLocale("  JA  ")).toBe(true);
    expect(isSupportedLocale(KO_LOCALE)).toBe(true);
    expect(isSupportedLocale("ko-KR")).toBe(true);
    expect(isSupportedLocale("  KO  ")).toBe(true);
    expect(isSupportedLocale(FR_LOCALE)).toBe(true);
    expect(isSupportedLocale("fr-FR")).toBe(true);
    expect(isSupportedLocale("fr-CA")).toBe(true);
    expect(isSupportedLocale("  FR  ")).toBe(true);
    expect(isSupportedLocale(RU_LOCALE)).toBe(true);
    expect(isSupportedLocale("ru-RU")).toBe(true);
    expect(isSupportedLocale("pseudo")).toBe(true);
    expect(isSupportedLocale("de")).toBe(false);
    expect(isSupportedLocale(42)).toBe(false);
  });

  it("normalizes unknown values to the default", () => {
    expect(normalizeLocale(ZH_CN_LOCALE)).toBe(ZH_CN_LOCALE);
    expect(normalizeLocale("zh-CN")).toBe(ZH_CN_LOCALE);
    expect(normalizeLocale("  ZH-CN  ")).toBe(ZH_CN_LOCALE);
    expect(normalizeLocale("zh-TW")).toBe(ZH_TW_LOCALE);
    expect(normalizeLocale("zh-HK")).toBe(ZH_HK_LOCALE);
    expect(normalizeLocale("pt-PT")).toBe(PT_PT_LOCALE);
    expect(normalizeLocale("ja")).toBe(JA_LOCALE);
    expect(normalizeLocale("ja-JP")).toBe(JA_LOCALE);
    expect(normalizeLocale("ko")).toBe(KO_LOCALE);
    expect(normalizeLocale("ko-KR")).toBe(KO_LOCALE);
    expect(normalizeLocale("fr")).toBe(FR_LOCALE);
    expect(normalizeLocale("fr-FR")).toBe(FR_LOCALE);
    expect(normalizeLocale("fr-CA")).toBe(FR_LOCALE);
    expect(normalizeLocale("fr-CH")).toBe(FR_LOCALE);
    expect(normalizeLocale("  RU-KZ  ")).toBe(RU_LOCALE);
    expect(normalizeLocale("de")).toBe(DEFAULT_LOCALE);
    expect(normalizeLocale("pseudo")).toBe("pseudo");
    expect(normalizeLocale("nope")).toBe(DEFAULT_LOCALE);
    expect(normalizeLocale(undefined)).toBe(DEFAULT_LOCALE);
  });

  it("exposes en as the default and lists every shipped locale", () => {
    expect(DEFAULT_LOCALE).toBe("en");
    expect([...SUPPORTED_LOCALES]).toEqual([
      "en",
      "pt-pt",
      "zh-cn",
      "zh-tw",
      "zh-hk",
      "ja",
      "ko",
      "fr",
      "ru",
      "pseudo",
    ]);
    expect(LOCALE_LABELS.ru).toBe("Русский");
  });

  // Only the `isProd` half of the contract. `selectableLocales` also requires
  // `PSEUDO_LOCALE_BUNDLED`, and that half cannot be exercised here: the constant
  // is fixed to `true` for the whole vitest run (config resolves in serve mode).
  // `bundling.test.ts` covers the decision that produces it, in both directions.
  it("hides the pseudo locale from production builds", () => {
    expect(selectableLocales(false)).toEqual([
      "en",
      "pt-pt",
      "zh-cn",
      "zh-tw",
      "zh-hk",
      "ja",
      "ko",
      "fr",
      "ru",
      "pseudo",
    ]);
    expect(selectableLocales(true)).toEqual([
      "en",
      "pt-pt",
      "zh-cn",
      "zh-tw",
      "zh-hk",
      "ja",
      "ko",
      "fr",
      "ru",
    ]);
  });

  /**
   * The include half of the bundling switch, asserted end to end.
   *
   * `shouldBundlePseudoLocale` is unit-tested in `bundling.test.ts`, but that
   * only covers the decision — not that `vite.config.ts` actually defines
   * `__KANDEV_PSEUDO_LOCALE_BUNDLED__` and that the constant reaches this module.
   * If that wiring breaks in the "exclude" direction, dev and e2e lose the
   * pseudo oracle silently: every screen simply falls back to `en` and reads as
   * un-externalized. This pins it, and "resolves real catalog messages for the
   * active locale" below is what proves the catalog itself came with it.
   */
  it("bundles the pseudo catalog outside a production build", () => {
    expect(PSEUDO_LOCALE_BUNDLED).toBe(true);
    expect(selectableLocales(false)).toContain("pseudo");
  });
});

describe("activateLocale", () => {
  it("activates the locale, sets <html lang>, and writes the cookie", async () => {
    const result = await activateLocale("pseudo");
    expect(result).toBe("pseudo");
    expect(i18n.language).toBe("pseudo");
    expect(document.documentElement.lang).toBe("pseudo");
    expect(readLocaleCookie()).toBe("pseudo");
  });

  it("coerces an invalid locale to en", async () => {
    const result = await activateLocale("klingon");
    expect(result).toBe("en");
    expect(i18n.language).toBe("en");
    expect(document.documentElement.lang).toBe("en");
  });

  it("resolves real catalog messages for the active locale", async () => {
    await activateLocale("en");
    expect(i18n.t(DISPLAY_LANGUAGE_KEY)).toBe("Display language");
    // The pseudo catalog is generated from `en`, so the same key is accented —
    // this is the completeness oracle the QA locale exists for.
    await activateLocale("pseudo");
    expect(i18n.t(DISPLAY_LANGUAGE_KEY)).not.toBe("Display language");
    expect(i18n.t(DISPLAY_LANGUAGE_KEY)).toMatch(/[À-ɏ]/);
  });

  // `task:deleteTasksCount` shipped with a plural noun in its `_one` form
  // ("Delete {{count}} tasks"). The only call site is behind a `length > 1`
  // guard, so English never selected `_one` and no gate could see it — but the
  // form is not dead for translators: Russian routes 21/31/101 through the
  // `one` category, so every locale generated from this source needs it right.
  it("resolves French many plurals for whole millions", async () => {
    await activateLocale(FR_LOCALE);
    expect(
      i18n.t("plugins:managedChatTokenTotal", {
        count: 1_000_000,
        formattedCount: "1 000 000",
      }),
    ).toBe("1 000 000 jetons");
    expect(i18n.t("task:tokenCount", { count: 1_000_000, formatted: "1 000 000" })).toBe(
      "1 000 000 jetons",
    );
  });

  it("inflects the singular of a count-driven label", async () => {
    await activateLocale("en");
    expect(i18n.t("task:deleteTasksCount", { count: 1 })).toBe("Delete 1 task");
    expect(i18n.t("task:deleteTasksCount", { count: 2 })).toBe("Delete 2 tasks");
  });

  // `cliModeYourPromptWillBe` was keyed in both `common` and `task` and had
  // already drifted by one character (em dash vs hyphen). `common` is the only
  // home; a reintroduced `task:` twin would start the drift over.
  it("keeps the CLI-mode hint in a single namespace", async () => {
    await activateLocale("en");
    expect(i18n.t("common:cliModeYourPromptWillBe")).toBe(
      "CLI mode; your prompt will be auto-injected into the terminal",
    );
    expect(i18n.getResource("en", "task", "cliModeYourPromptWillBe")).toBeUndefined();
  });

  it.each([
    ["Simplified Chinese", ZH_CN_LOCALE, ZH_CN_LOCALE, "显示语言"],
    ["European Portuguese", "pt-PT", PT_PT_LOCALE, "Idioma de apresentação"],
    ["Traditional Chinese (Taiwan)", ZH_TW_LOCALE, ZH_TW_LOCALE, "顯示語言"],
    ["Traditional Chinese (Hong Kong)", "zh-HK", ZH_HK_LOCALE, "顯示語言"],
    ["Japanese", "ja", JA_LOCALE, "表示言語"],
    ["Korean", "ko-KR", KO_LOCALE, "표시 언어"],
    ["French", "fr-FR", FR_LOCALE, "Langue d'affichage"],
    ["Russian", "ru-RU", RU_LOCALE, "Язык интерфейса"],
  ])(
    "activates %s and resolves its real catalog",
    async (_name, requested, canonical, displayLanguage) => {
      await expectLocaleActivation(requested, canonical, displayLanguage);
    },
  );

  it("resolves reviewed product vocabulary for each Traditional Chinese region", async () => {
    await activateLocale(ZH_TW_LOCALE);
    expect(i18n.t("settings:addEditor")).toBe("新增編輯器");
    expect(i18n.t("task:pullRequest")).toBe("提取要求");

    await activateLocale(ZH_HK_LOCALE);
    expect(i18n.t("settings:addEditor")).toBe("新增編輯器");
    expect(i18n.t("task:pullRequest")).toBe("拉取要求");
  });
});

describe("Russian counts", () => {
  // @covers AC-PLATFORM-I18N-001.15
  it("inflects grouped updates in Russian browser notices", async () => {
    await activateLocale(RU_LOCALE);
    for (const [count, update] of [
      [2, "обновления"],
      [11, "обновлений"],
      [21, "обновление"],
    ] as const) {
      expect(i18n.t("agents:runtimeSummaryTitle", { count })).toBe(
        `Доступно ${count} ${update} для сред выполнения агентов`,
      );
    }
    expect(i18n.t("agents:runtimeSummaryBody")).toBe(
      "Посмотрите новые версии в разделе «Настройки → Агенты».",
    );
  });

  // @covers AC-PLATFORM-I18N-001.13
  it("keeps the number in Russian task labels even for singular endings such as 21", async () => {
    await activateLocale(RU_LOCALE);
    for (const [counts, moved, task, running, command] of [
      [[1, 21, 101], "перемещена", "задача", "выполняется", "команда"],
      [[2, 3, 4, 22, -22, 1.5], "перемещены", "задачи", "выполняются", "команды"],
      [[0, 5, 11, 12, 13, 14, 25, 111], "перемещено", "задач", "выполняется", "команд"],
    ] as const) {
      for (const count of counts) {
        expect(i18n.t("task:subscriptions.notifiedCount", { count })).toBe(`Уведомлений: ${count}`);
        expect(i18n.t("task:movedTasksToStep", { count })).toBe(
          `На этап ${moved} ${count} ${task}`,
        );
        expect(i18n.t("task:movedTasksToWorkflow", { count })).toBe(
          `В рабочий процесс ${moved} ${count} ${task}`,
        );
        expect(i18n.t("task:commandWaitCheckBeforeSending", { count })).toBe(
          `Возможно, ещё ${running} ${count} ${command}. Перед отправкой сообщения проверьте, завершилась ли работа.`,
        );
      }
    }
  });
});
