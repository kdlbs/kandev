"use client";

import { Badge } from "@kandev/ui/badge";
import { Checkbox } from "@kandev/ui/checkbox";
import { Switch } from "@kandev/ui/switch";
import { Textarea } from "@kandev/ui/textarea";
import { IconChevronDown, IconExternalLink } from "@tabler/icons-react";
import { readBootPayload } from "@/src/boot-payload";
import { Trans, useTranslation } from "react-i18next";
import { LSP_DEFAULT_CONFIGS } from "@/lib/lsp/lsp-client-config";
import { isDraftEntryDirty } from "./settings-dirty";
import {
  LSP_LANGUAGE_OPTIONS,
  lspAutoInstallConfigurable,
  lspLanguageDisplayLabel,
} from "./lsp-language-options";

// i18n-exempt: shell command the user runs verbatim.
const NPM_INSTALL_COMMAND = "npm install";
// i18n-exempt: LSP method identifier sent to servers.
const LSP_CONFIG_METHOD = "workspace/configuration";

type LspLanguageCardsProps = {
  lspAutoStartLanguages: string[];
  lspAutoInstallLanguages: string[];
  baselineLspAutoStart: string[];
  baselineLspAutoInstall: string[];
  toggleAutoStart: (langId: string, checked: boolean) => void;
  toggleAutoInstall: (langId: string, checked: boolean) => void;
  lspConfigStrings?: Record<string, string>;
  baselineLspConfigStrings?: Record<string, string>;
  lspConfigErrors?: Record<string, string>;
  expandedConfigLang?: string | null;
  setExpandedConfigLang?: (lang: string | null) => void;
  updateLspConfigString?: (langId: string, value: string) => void;
};

type LspLanguageCardProps = LspLanguageCardsProps & {
  language: (typeof LSP_LANGUAGE_OPTIONS)[number];
  preferenceLanguages: readonly string[];
};

const CONFIG_LABEL_KEY = "settings:serverConfiguration";

function LspInstallCell({
  language,
  autoInstallConfigurable,
  autoInstallDirty,
  lspAutoInstallLanguages,
  toggleAutoInstall,
}: {
  language: (typeof LSP_LANGUAGE_OPTIONS)[number];
  autoInstallConfigurable: boolean;
  autoInstallDirty: boolean;
  lspAutoInstallLanguages: string[];
  toggleAutoInstall: (langId: string, checked: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <td className="px-2 py-3">
      <div className="space-y-1.5">
        {autoInstallConfigurable ? (
          <div className="flex items-center gap-2">
            <Checkbox
              id={`lsp-install-${language.id}`}
              checked={lspAutoInstallLanguages.includes(language.id)}
              onCheckedChange={(checked) => toggleAutoInstall(language.id, checked === true)}
              data-settings-dirty={autoInstallDirty}
              data-testid={`lsp-auto-install-${language.id}`}
            />
            <label
              htmlFor={`lsp-install-${language.id}`}
              className="cursor-pointer text-xs text-muted-foreground"
            >
              {t("settings:autoInstallIfNotFound")}
            </label>
          </div>
        ) : (
          <span className="text-xs text-muted-foreground">
            {t("settings:manualInstallRequired")}
          </span>
        )}
        <p
          className="max-w-md text-[11px] leading-relaxed text-muted-foreground"
          data-testid={`lsp-install-guidance-${language.id}`}
        >
          {t(language.installHintKey, language.installHintValues)}
        </p>
      </div>
    </td>
  );
}

function LspConfigCell({
  configurable,
  configStr,
  expanded,
  onToggle,
}: {
  configurable: boolean;
  configStr: string;
  expanded: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  if (!configurable) {
    return (
      <td className="py-3 pl-2">
        <span className="text-xs text-muted-foreground">{t(CONFIG_LABEL_KEY)}</span>
      </td>
    );
  }
  return (
    <td className="py-3 pl-2">
      <button
        type="button"
        className="inline-flex min-h-7 cursor-pointer items-center gap-1 rounded-md border border-input bg-background px-2 text-xs hover:bg-secondary/50"
        aria-expanded={expanded}
        onClick={onToggle}
      >
        {t(CONFIG_LABEL_KEY)}
        {configStr.trim() && (
          <Badge variant="secondary" className="px-1.5 py-0 text-[10px]">
            {t("settings:lspConfigCustomBadge")}
          </Badge>
        )}
        <IconChevronDown
          className={`size-3.5 transition-transform ${expanded ? "rotate-180" : ""}`}
          aria-hidden="true"
        />
      </button>
    </td>
  );
}

function LspConfigEditorRow({
  language,
  configStr,
  configDirty,
  error,
  onConfigChange,
}: {
  language: (typeof LSP_LANGUAGE_OPTIONS)[number];
  configStr: string;
  configDirty: boolean;
  error?: string;
  onConfigChange?: (langId: string, value: string) => void;
}) {
  const { t } = useTranslation();
  const defaultConfig = LSP_DEFAULT_CONFIGS[language.id];
  const hasDefaults = defaultConfig && Object.keys(defaultConfig).length > 0;
  return (
    <tr data-settings-dirty={configDirty}>
      <td colSpan={4} className="border-b border-border/60 bg-muted/20 px-3 py-3">
        <div className="space-y-2">
          {hasDefaults && (
            <div className="text-[11px] text-muted-foreground">
              {t("settings:defaults")}{" "}
              <code className="rounded bg-muted px-1">{JSON.stringify(defaultConfig)}</code>
            </div>
          )}
          <a
            href={language.docsUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-[11px] text-muted-foreground hover:text-foreground"
          >
            {t("settings:viewAvailableSettings")}
            <IconExternalLink className="size-3" aria-hidden="true" />
          </a>
          <Textarea
            value={configStr}
            onChange={(event) => onConfigChange?.(language.id, event.target.value)}
            placeholder={hasDefaults ? JSON.stringify(defaultConfig, null, 2) : "{\n  \n}"}
            className="min-h-20 resize-y font-mono text-xs"
            rows={4}
            aria-label={t(CONFIG_LABEL_KEY)}
            data-settings-dirty={configDirty}
          />
          {error && <div className="text-xs text-destructive">{error}</div>}
        </div>
      </td>
    </tr>
  );
}

function LspLanguageRow({
  language,
  preferenceLanguages,
  lspAutoStartLanguages,
  lspAutoInstallLanguages,
  baselineLspAutoStart,
  baselineLspAutoInstall,
  toggleAutoStart,
  toggleAutoInstall,
  lspConfigStrings,
  baselineLspConfigStrings,
  lspConfigErrors,
  expandedConfigLang,
  setExpandedConfigLang,
  updateLspConfigString,
}: LspLanguageCardProps) {
  const { t } = useTranslation();
  const languageLabel = lspLanguageDisplayLabel(language, (key, options) => t(key, options));
  const autoInstallConfigurable = lspAutoInstallConfigurable(language, preferenceLanguages);
  const autoStartDirty =
    lspAutoStartLanguages.includes(language.id) !== baselineLspAutoStart.includes(language.id);
  const autoInstallDirty =
    autoInstallConfigurable &&
    lspAutoInstallLanguages.includes(language.id) !== baselineLspAutoInstall.includes(language.id);
  const configStr = lspConfigStrings?.[language.id] ?? "";
  const configDirty = isDraftEntryDirty(
    lspConfigStrings ?? {},
    baselineLspConfigStrings ?? {},
    language.id,
  );
  const expanded = expandedConfigLang === language.id;
  const configurable = Boolean(setExpandedConfigLang && updateLspConfigString);
  return (
    <>
      <tr
        className="border-b border-border/60 align-top"
        data-settings-dirty={autoStartDirty || autoInstallDirty || configDirty}
        data-testid={`lsp-language-card-${language.id}`}
      >
        <td className="py-3 pr-3">
          <div className="text-sm font-medium text-foreground">{languageLabel}</div>
          <div className="font-mono text-xs text-muted-foreground">{language.binary}</div>
        </td>
        <td className="px-2 py-3">
          <Switch
            checked={lspAutoStartLanguages.includes(language.id)}
            onCheckedChange={(checked) => toggleAutoStart(language.id, checked === true)}
            data-settings-dirty={autoStartDirty}
            data-testid={`lsp-auto-start-${language.id}`}
            aria-label={t("settings:autoStartLanguageServer", { language: languageLabel })}
          />
        </td>
        <LspInstallCell
          language={language}
          autoInstallConfigurable={autoInstallConfigurable}
          autoInstallDirty={autoInstallDirty}
          lspAutoInstallLanguages={lspAutoInstallLanguages}
          toggleAutoInstall={toggleAutoInstall}
        />
        <LspConfigCell
          configurable={configurable}
          configStr={configStr}
          expanded={expanded}
          onToggle={() => setExpandedConfigLang?.(expanded ? null : language.id)}
        />
      </tr>
      {expanded && (
        <LspConfigEditorRow
          language={language}
          configStr={configStr}
          configDirty={configDirty}
          error={lspConfigErrors?.[language.id]}
          onConfigChange={updateLspConfigString}
        />
      )}
    </>
  );
}

function autoInstallPreferenceLanguages(): readonly string[] {
  if (typeof window === "undefined") return [];
  return readBootPayload(window).runtime?.lspAutoInstallPreferenceLanguages ?? [];
}

export function LspLanguageCards(props: LspLanguageCardsProps) {
  const { t } = useTranslation();
  const preferenceLanguages = autoInstallPreferenceLanguages();
  return (
    <div className="min-w-0 space-y-3">
      <div>
        <div className="text-sm font-medium text-foreground">{t("settings:languageServers")}</div>
        <div className="text-xs text-muted-foreground">
          {t("settings:autoStartLanguageServersWhenOpening")}
          <br />
          <Trans
            i18nKey="settings:whenEnabledInstallYourProjectS"
            values={{ command: NPM_INSTALL_COMMAND }}
          >
            When enabled, install your project&apos;s dependencies (e.g.{" "}
            <code className="rounded bg-muted px-1 text-[11px]">{NPM_INSTALL_COMMAND}</code> via
            repository setup scripts) to avoid missing type errors.
          </Trans>
        </div>
      </div>
      <div className="min-w-0 overflow-x-auto rounded-md border border-border/70">
        <table className="w-full min-w-[640px] border-collapse text-left">
          <thead>
            <tr className="border-b border-border/70 text-xs font-medium text-muted-foreground">
              <th className="py-2 pr-3 pl-3 font-medium">{t("settings:language")}</th>
              <th className="px-2 py-2 font-medium">{t("settings:autoStart")}</th>
              <th className="px-2 py-2 font-medium">{t("settings:installation")}</th>
              <th className="py-2 pl-2 pr-3 font-medium">{t(CONFIG_LABEL_KEY)}</th>
            </tr>
          </thead>
          <tbody>
            {LSP_LANGUAGE_OPTIONS.map((language) => (
              <LspLanguageRow
                key={language.id}
                language={language}
                preferenceLanguages={preferenceLanguages}
                {...props}
              />
            ))}
          </tbody>
        </table>
      </div>
      <p className="text-xs text-muted-foreground">
        <Trans
          i18nKey="settings:overrideSettingsSentToEachLanguage"
          values={{ method: LSP_CONFIG_METHOD }}
        >
          Override settings sent to each language server via{" "}
          <code className="rounded bg-muted px-1 text-[11px]">{LSP_CONFIG_METHOD}</code>. JSON
          format.
        </Trans>
      </p>
    </div>
  );
}
