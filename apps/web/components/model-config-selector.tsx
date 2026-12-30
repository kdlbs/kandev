"use client";

import {
  memo,
  useCallback,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { IconChevronDown } from "@tabler/icons-react";

import { cn } from "@/lib/utils";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { settingsControlClassName } from "@/components/settings/settings-control";
import { ModelConfigSelectorContent } from "@/components/model-config-selector-content";
import type { ModelCatalog } from "@kandev/types/model-catalog";
import { composedPairingLabel } from "@/lib/model-catalog-selection";
import {
  useModelCatalogNavigation,
  type CompletedModelConfiguration,
  type ModelCatalogNavigation,
} from "@/hooks/use-model-catalog-navigation";

export type { CompletedModelConfiguration, ModelCatalogNavigation };
export type { CatalogGroupEntry } from "@/lib/model-catalog-selection";
import { Button } from "@kandev/ui/button";
import { PopoverTrigger } from "@kandev/ui/popover";
import { Spinner } from "@kandev/ui/spinner";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { SelectorPresentation } from "@/components/model-config-selector-presentation";

export type ModelSelectorOption = {
  source?: "static" | "dynamic" | "cli" | "acp";
  id: string;
  name: string;
  description?: string;
  /** Extra command-filter text, e.g. the full group path of a catalog leaf. */
  keywords?: string[];
  usageMultiplier?: string;
  /** Unavailable models are dimmed and non-selectable with a reason tooltip. */
  disabled?: boolean;
  disabledReason?: string;
  requiresRefresh?: boolean;
};

export type DynamicConfigOption = {
  type: string;
  id: string;
  name: string;
  description?: string;
  currentValue: string;
  category?: string;
  options?: { value: string; name: string; description?: string }[];
  /** Bounded provider group structure and verified composition bindings. */
  catalog?: ModelCatalog;
};

export type SelectConfigOption = DynamicConfigOption & {
  options: { value: string; name: string; description?: string }[];
};

type TriggerDetail = {
  id: string;
  name: string;
  value: string;
};

const MODEL_CONFIG_CATEGORY = "model";
const MODE_CONFIG_CATEGORY = "mode";

export function isModelConfigOption(option: Pick<DynamicConfigOption, "id" | "category">): boolean {
  return option.id === MODEL_CONFIG_CATEGORY || option.category === MODEL_CONFIG_CATEGORY;
}

export function isModeConfigOption(option: Pick<DynamicConfigOption, "id" | "category">): boolean {
  return (
    option.category === MODE_CONFIG_CATEGORY ||
    (option.id === MODE_CONFIG_CATEGORY && option.category !== "thought_level")
  );
}

export function usableConfigOptions(
  options: DynamicConfigOption[] | undefined,
): SelectConfigOption[] {
  return (options ?? []).filter(
    (option): option is SelectConfigOption =>
      option.type === "select" &&
      !isModeConfigOption(option) &&
      Array.isArray(option.options) &&
      option.options.length > 0,
  );
}

// Providers such as Copilot send description === name; showing it would
// duplicate the label, so fall back to the id (when it differs) instead.
export function optionDescription(item: { value: string; name: string; description?: string }) {
  if (item.description && item.description !== item.name) return item.description;
  return item.value !== item.name ? item.value : undefined;
}

export function configOptionToModelOptions(
  option: SelectConfigOption | undefined,
): ModelSelectorOption[] {
  if (!option) return [];
  const seen = new Set<string>();
  return option.options.flatMap((item) => {
    if (seen.has(item.value)) return [];
    seen.add(item.value);
    return [
      {
        id: item.value,
        name: item.name,
        description: optionDescription(item),
      },
    ];
  });
}

function currentOptionValue(option: DynamicConfigOption) {
  return option.options?.find((item) => item.value === option.currentValue);
}

function currentOptionName(option: DynamicConfigOption): string {
  return currentOptionValue(option)?.name ?? option.currentValue;
}

export function displayModelName(
  modelOptions: ModelSelectorOption[],
  currentModel: string,
): string {
  return modelOptions.find((m) => m.id === currentModel)?.name ?? currentModel;
}

function chatModelName(name: string, id: string, agentName?: string | null) {
  if (agentName !== "opencode" || name === id) return name;
  const separator = name.indexOf(" / ");
  if (separator < 1 || !name.slice(0, separator).trim()) return name;
  return name.slice(separator + 3).trim() || name;
}

function chatEffort(options: SelectConfigOption[]) {
  const thinking = options.filter((option) => option.category === "thought_level");
  const option = thinking.length === 1 ? thinking[0] : undefined;
  if (!option?.currentValue.trim()) return "";
  return currentOptionName(option).trim() || option.currentValue;
}

export function triggerLabelText(
  modelOptions: ModelSelectorOption[],
  currentModel: string,
  configOptions: DynamicConfigOption[],
  chat?: { agentName?: string | null; currentModelSuffix?: string },
): string {
  if (!currentModel) return "";
  const modelConfig = configOptions.find(isModelConfigOption);
  const pairing = composedPairingLabel(modelConfig?.catalog, currentModel);
  const name = modelConfig
    ? currentOptionName(modelConfig)
    : displayModelName(modelOptions, currentModel);
  const suffix = pairing ? ` (${pairing})` : "";
  const extras = configOptions.filter((option) => !isModelConfigOption(option));
  if (!chat) return [name + suffix, ...extras.map(currentOptionName).filter(Boolean)].join(" / ");
  const model = chatModelName(name, modelConfig?.currentValue ?? currentModel, chat.agentName);
  const effort = chatEffort(usableConfigOptions(extras));
  return [`${model}${suffix}${chat.currentModelSuffix ?? ""}`, effort].filter(Boolean).join(" ");
}

export function triggerLabel(
  modelOptions: ModelSelectorOption[],
  currentModel: string,
  configOptions: DynamicConfigOption[],
  chat?: { agentName?: string | null; currentModelSuffix?: string },
): ReactNode {
  if (!currentModel) return "";
  const modelConfig = configOptions.find(isModelConfigOption);
  const pairing = composedPairingLabel(modelConfig?.catalog, currentModel);
  const name = modelConfig
    ? currentOptionName(modelConfig)
    : displayModelName(modelOptions, currentModel);
  const suffix = pairing ? ` (${pairing})` : "";
  const extras = configOptions.filter((option) => !isModelConfigOption(option));
  if (!chat) return [name + suffix, ...extras.map(currentOptionName).filter(Boolean)].join(" / ");
  const model = chatModelName(name, modelConfig?.currentValue ?? currentModel, chat.agentName);
  const effort = chatEffort(usableConfigOptions(extras));
  return (
    <span className="flex min-w-0 items-center gap-1.5">
      <span className="truncate">
        {model}
        {suffix}
        {chat.currentModelSuffix}
      </span>
      {effort && (
        <>
          {" "}
          <span className="max-w-[calc(100%-0.375rem)] shrink-0 truncate text-muted-foreground">
            {effort}
          </span>
        </>
      )}
    </span>
  );
}

function triggerDetails(
  modelOptions: ModelSelectorOption[],
  currentModel: string | null,
  modelConfig: SelectConfigOption | undefined,
  extraConfigOptions: SelectConfigOption[],
  t: TFunction,
): TriggerDetail[] {
  let modelValue = "";
  if (modelConfig) {
    modelValue = currentOptionName(modelConfig);
  } else if (currentModel) {
    modelValue = displayModelName(modelOptions, currentModel);
  }
  const details = modelValue
    ? [
        {
          id: modelConfig?.id || MODEL_CONFIG_CATEGORY,
          name: modelConfig?.name || t("common:model"),
          value: modelValue,
        },
      ]
    : [];
  return details.concat(
    extraConfigOptions.map((option) => ({
      id: option.id,
      name: option.name || option.id,
      value: currentOptionName(option),
    })),
  );
}

export type ModelConfigSelectorProps = {
  renderPhoneOptions?: (close: () => void) => ReactNode;
  modelOptions: ModelSelectorOption[];
  currentModel: string | null;
  configOptions?: DynamicConfigOption[];
  onModelChange: (modelId: string) => void;
  onConfigChange?: (configId: string, value: string) => void;
  onRefreshRequired?: () => void;
  /**
   * Receives the completed exact model plus the provider option values chosen
   * for it. Without it the selector falls back to the ordinary model change
   * callback and applies no options.
   */
  onConfigurationApply?: (selection: CompletedModelConfiguration) => void;
  /**
   * Resolves a candidate model's authoritative provider options without
   * mutating the owning session or profile. Omit it on surfaces that cannot
   * preview options; the focused view then applies the exact model only.
   */
  resolveConfigurationOptions?: (model: string) => Promise<DynamicConfigOption[] | undefined>;
  disabled?: boolean;
  placeholder?: string;
  ariaLabel?: string;
  pickerTitle?: string;
  variant?: "compact" | "field";
  /** Aligns the picker with the trigger edge for context-specific settings surfaces. */
  popoverAlign?: "start" | "center" | "end";
  popoverSide?: "top" | "bottom";
  triggerClassName?: string;
  triggerRef?: RefObject<HTMLButtonElement | null>;
  confirmation?: ReactNode;
  providerIcon?: ReactNode;
  triggerSummary?: "all" | "chat";
  agentName?: string | null;
  /** Optional suffix appended to the trigger's model label (e.g. "(fallback)"). */
  currentModelSuffix?: string;

  /** Optional controls owned by the caller, outside the searchable model list. */
  modelFooter?: ReactNode;
  onPickerClose?: () => void;
  /** Read-only field presentation while a caller verifies its catalog. */
  fieldPreview?: { busy: boolean; content: ReactNode };

  /** Keeps the picker open while a caller resolves model-dependent options. */
  configOptionsLoading?: boolean;
  /** Keeps the picker open after model selection, even without existing options. */
  keepOpenOnModelChange?: boolean;

  /** Optional title tooltip on the trigger (e.g. explains a live-only note). */
  triggerTitle?: string;

  /** Offers a free-text "use this as a model ID" row (opt-in; see model-config-selector-content). */
  allowCustomModel?: boolean;
};

type ModelConfigSelectorTriggerProps = Pick<
  ModelConfigSelectorProps,
  | "ariaLabel"
  | "disabled"
  | "placeholder"
  | "triggerClassName"
  | "triggerTitle"
  | "variant"
  | "providerIcon"
  | "fieldPreview"
> & {
  label: ReactNode;
  details?: TriggerDetail[];
  expanded?: boolean;
  isLoading?: boolean;
  onOpen?: () => void;
  triggerRef?: Ref<HTMLButtonElement>;
};

function ModelConfigTriggerLoading({ compact }: { compact: boolean }) {
  const { t } = useTranslation();
  if (compact) {
    return (
      <span
        className="inline-flex shrink-0 items-center"
        data-testid="model-config-resolution-loading"
        role="status"
      >
        <Spinner aria-hidden="true" className="size-3.5 shrink-0 text-primary" />
        <span className="sr-only">{t("agents:resolvingModelOptions")}</span>
      </span>
    );
  }
  return (
    <span
      className="ml-auto inline-flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground"
      data-testid="model-config-resolution-loading"
      role="status"
    >
      <Spinner aria-hidden="true" className="size-3.5 shrink-0 text-primary" />
      <span className="hidden sm:inline">{t("agents:loadingModelOptionsShort")}</span>
      <span className="sr-only sm:hidden">{t("agents:resolvingModelOptions")}</span>
    </span>
  );
}

function triggerBaseClassName(compact: boolean): string {
  if (compact) {
    return "h-7 max-w-[min(18rem,70vw)] cursor-pointer gap-1 px-2 text-xs hover:bg-muted/40 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11";
  }
  return settingsControlClassName("w-full justify-between font-normal cursor-pointer");
}

function triggerButtonAppearance(compact: boolean) {
  if (compact) return { variant: "ghost" as const, size: "sm" as const };
  return { variant: "outline" as const, size: "default" as const };
}

function triggerIndicator(compact: boolean, loading: boolean) {
  const chevron = <IconChevronDown className="h-3.5 w-3.5 shrink-0 opacity-70" />;
  if (!loading) return chevron;
  if (compact) return <ModelConfigTriggerLoading compact />;
  return (
    <>
      <ModelConfigTriggerLoading compact={false} />
      {chevron}
    </>
  );
}

function ModelConfigSelectorTrigger({
  fieldPreview,
  ariaLabel,
  details,
  disabled,
  isLoading = false,
  label,
  placeholder,
  triggerClassName,
  triggerTitle,
  providerIcon,
  variant,
  expanded,
  onOpen,
  triggerRef,
}: ModelConfigSelectorTriggerProps) {
  const compact = variant === "compact";
  const busy = (fieldPreview?.busy ?? isLoading) || undefined;
  const appearance = triggerButtonAppearance(compact);
  const button = (
    <Button
      ref={triggerRef}
      type="button"
      variant={appearance.variant}
      size={appearance.size}
      className={cn(
        triggerBaseClassName(compact),
        busy && "border-primary/50 bg-muted/25 dark:bg-primary/10 transition-colors duration-150",
        fieldPreview && "disabled:opacity-100",
        triggerClassName,
      )}
      aria-label={ariaLabel}
      data-loading={busy}
      aria-busy={busy}
      data-testid="model-config-trigger"
      aria-expanded={expanded}
      aria-haspopup={onOpen ? "dialog" : undefined}
      disabled={disabled}
      title={triggerTitle}
      onClick={onOpen}
    >
      {fieldPreview ? (
        fieldPreview.content
      ) : (
        <>
          {providerIcon}
          {typeof label === "string" ? (
            <span className="truncate">{label || placeholder}</span>
          ) : (
            label
          )}
          {triggerIndicator(compact, isLoading)}
        </>
      )}
    </Button>
  );
  const trigger = onOpen ? button : <PopoverTrigger asChild>{button}</PopoverTrigger>;
  if (!details?.length) return trigger;
  return (
    <Tooltip>
      <TooltipTrigger asChild>{trigger}</TooltipTrigger>
      <TooltipContent>
        <div className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 gap-y-1">
          {details.map((detail) => (
            <div key={detail.id} className="contents">
              <span className="font-medium">{detail.name}: </span>
              <span className="min-w-0 break-words">{detail.value}</span>
            </div>
          ))}
        </div>
      </TooltipContent>
    </Tooltip>
  );
}

function useRefreshRequiredModels(modelOptions: ModelSelectorOption[]) {
  return useMemo(() => {
    const ids = new Set<string>();
    for (const model of modelOptions) if (model.requiresRefresh) ids.add(model.id);
    return ids;
  }, [modelOptions]);
}

function useModelConfigSelectorController({
  onPickerClose,
  modelOptions,
  currentModel,
  configOptions = [],
  onModelChange,
  onConfigurationApply,
  triggerSummary = "all",
  agentName,
  currentModelSuffix,
  configOptionsLoading = false,
  keepOpenOnModelChange = false,
  resolveConfigurationOptions,
  triggerRef: suppliedTriggerRef,
  onRefreshRequired,
}: ModelConfigSelectorProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [activeConfigId, setActiveConfigId] = useState<string | null>(null);
  const internalTriggerRef = useRef<HTMLButtonElement>(null);
  const triggerRef = suppliedTriggerRef ?? internalTriggerRef;
  const refreshModels = useRefreshRequiredModels(modelOptions);
  const requiresRefreshModel = useCallback(
    (model: string) => refreshModels.has(model),
    [refreshModels],
  );
  const selectConfigOptions = usableConfigOptions(configOptions);
  const modelConfig = selectConfigOptions.find(isModelConfigOption);
  const extraConfigOptions = selectConfigOptions.filter((option) => !isModelConfigOption(option));
  const activeConfig = extraConfigOptions.find((option) => option.id === activeConfigId);
  const currentModelValue = modelConfig?.currentValue || currentModel || "";
  const catalog = modelConfig?.catalog;
  const hasExtraConfigOptions = extraConfigOptions.length > 0;
  const closeAfterApply = () => {
    if (!keepOpenOnModelChange && !hasExtraConfigOptions && !configOptionsLoading) {
      setOpen(false);
    }
  };
  const navigation = useModelCatalogNavigation({
    catalog,
    currentModelValue,
    onApply: (selection) => {
      if (onConfigurationApply) onConfigurationApply(selection);
      else onModelChange(selection.model);
    },
    onApplied: closeAfterApply,
    resolveConfigurationOptions,
    requiresRefreshModel,
    onRefreshRequired,
  });
  const label = triggerLabel(
    modelOptions,
    currentModelValue,
    configOptions,
    triggerSummary === "chat" ? { agentName, currentModelSuffix } : undefined,
  );
  const details =
    triggerSummary === "chat"
      ? triggerDetails(modelOptions, currentModel, modelConfig, extraConfigOptions, t)
      : undefined;
  // The fallback marker is live-only, so explain when it is active.
  const triggerTitle = currentModelSuffix ? t("settings:fallbackNoteLive") : undefined;

  const onModelSelect = (value: string) => {
    if (!value) return;
    if (refreshModels.has(value)) {
      onRefreshRequired?.();
      return;
    }
    onModelChange(value);
    if (!keepOpenOnModelChange && !hasExtraConfigOptions && !configOptionsLoading) {
      setOpen(false);
    }
  };

  const onOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen);
    if (!nextOpen) {
      setActiveConfigId(null);
      onPickerClose?.();
    }
  };

  return {
    triggerRef,
    open,
    setOpen,
    onOpenChange,
    activeConfig,
    setActiveConfigId,
    modelConfig,
    extraConfigOptions,
    currentModelValue,
    catalog,
    navigation,
    label,
    details,
    triggerTitle,
    onModelSelect,
  };
}

export const ModelConfigSelector = memo(function ModelConfigSelector(
  props: ModelConfigSelectorProps,
) {
  const { t } = useTranslation();
  const viewport = useResponsiveBreakpoint();
  const isMobile = viewport.isMobile || (!!props.confirmation && !viewport.isFinePointer);
  const {
    disabled,
    placeholder,
    ariaLabel,
    pickerTitle,
    variant = "field",
    popoverAlign = "end",
    popoverSide = "bottom",
    triggerClassName: customTriggerClassName,
    providerIcon,
    allowCustomModel,
    configOptionsLoading = false,
    modelOptions,
  } = props;
  const {
    triggerRef,
    open,
    setOpen,
    onOpenChange,
    activeConfig,
    setActiveConfigId,
    extraConfigOptions,
    currentModelValue,
    catalog,
    navigation,
    label,
    details,
    triggerTitle,
    onModelSelect,
  } = useModelConfigSelectorController(props);

  const content = (
    <>
      <ModelConfigSelectorContent
        providerIcon={providerIcon}
        activeConfig={activeConfig}
        modelOptions={modelOptions}
        currentModelValue={currentModelValue}
        extraConfigOptions={extraConfigOptions}
        onModelSelect={onModelSelect}
        onConfigSelect={setActiveConfigId}
        onConfigBack={() => setActiveConfigId(null)}
        onConfigChange={props.onConfigChange}
        configOptionsLoading={configOptionsLoading}
        allowCustomModel={Boolean(allowCustomModel)}
        catalog={catalog}
        catalogNavigation={navigation}
        embedded={isMobile}
      />
      {!activeConfig && props.modelFooter}
    </>
  );

  const trigger = (
    <ModelConfigSelectorTrigger
      fieldPreview={props.fieldPreview}
      ariaLabel={ariaLabel ?? t("agents:modelSettings")}
      details={details}
      disabled={disabled}
      isLoading={configOptionsLoading}
      label={label}
      placeholder={placeholder ?? t("agents:selectModel")}
      triggerClassName={customTriggerClassName}
      triggerTitle={triggerTitle}
      variant={variant}
      providerIcon={providerIcon}
      triggerRef={triggerRef}
      expanded={open}
      onOpen={isMobile ? () => setOpen(true) : undefined}
    />
  );

  return (
    <SelectorPresentation
      hasFooter={Boolean(props.modelFooter)}
      isMobile={isMobile}
      open={open}
      onOpenChange={onOpenChange}
      trigger={trigger}
      content={
        isMobile && props.renderPhoneOptions ? (
          <>
            {props.renderPhoneOptions(() => onOpenChange(false))}
            {content}
          </>
        ) : (
          content
        )
      }
      triggerRef={triggerRef}
      align={popoverAlign}
      side={popoverSide}
      title={pickerTitle ?? t("agents:modelSettings")}
      confirmation={props.confirmation}
    />
  );
});
