"use client";

import { useTranslation } from "react-i18next";
import { IconRoute, IconTrash } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import type { LLMProxyCatalog, LLMProxyAdapter } from "@/lib/api/domains/llm-proxy-api";
import type { LLMProxyCatalogLoadState } from "@/hooks/domains/settings/use-llm-proxy-catalog";
import {
  LLM_PROXY_MODE_A2,
  llmProxyAdapterFor,
  llmProxyAdapterRoutes,
  llmProxyRouteMap,
  type LLMProxyBindingDraft,
} from "./llm-proxy-binding-draft";

type LLMProxyAgentRowProps = {
  agentId: string;
  binding?: LLMProxyBindingDraft;
  catalog: LLMProxyCatalog | null;
  catalogState: LLMProxyCatalogLoadState;
  authMode: "managed" | "executor" | null;
  referenceStatus?: "available" | "unavailable" | "unknown";
  disabled?: boolean;
  onConfigure: (trigger: HTMLButtonElement) => void;
  onRemove: () => void;
  onRetryCatalog: () => void;
};

type Translate = (key: string, options?: Record<string, unknown>) => string;

function bindingSummary(
  binding: LLMProxyBindingDraft,
  catalog: LLMProxyCatalog | null,
  t: Translate,
) {
  const routes = llmProxyRouteMap(catalog);
  const routeIds = binding.credentials.map((credential) => credential.routeId);
  if (catalog && routeIds.some((routeId) => !routes.has(routeId))) {
    return t("executors:llmProxySavedRouteUnavailable");
  }
  const source = binding.credentials[0]?.source;
  return t("executors:llmProxyBindingSummary", {
    mode:
      binding.mode === LLM_PROXY_MODE_A2
        ? t("executors:llmProxyModeA2")
        : t("executors:llmProxyModeA1"),
    routes: routeIds.join(", "),
    source:
      source === "handle"
        ? t("executors:llmProxySourceHandle")
        : t("executors:llmProxySourceSecret"),
  });
}

function savedUnavailableMessage({
  binding,
  adapter,
  catalogState,
  authMode,
  referenceStatus,
  t,
}: {
  binding: LLMProxyBindingDraft | undefined;
  adapter: LLMProxyAdapter | undefined;
  catalogState: LLMProxyCatalogLoadState;
  authMode: "managed" | "executor" | null;
  referenceStatus: "available" | "unavailable" | "unknown";
  t: Translate;
}): string | null {
  if (!binding) return null;
  if (catalogState === "unavailable" || catalogState === "failed") {
    return t("executors:llmProxyCatalogUnavailable");
  }
  if (authMode !== "managed") return t("executors:llmProxyRequiresManaged");
  if (!adapter) return t("executors:llmProxyError_unsupported_agent");
  if (!adapter.qualified) return t("executors:llmProxyUnavailableUnqualified");
  if (referenceStatus === "unavailable") return t("executors:llmProxyReferenceUnavailable");
  return null;
}

function offeringMessage(
  binding: LLMProxyBindingDraft | undefined,
  adapter: LLMProxyAdapter | undefined,
  catalogState: LLMProxyCatalogLoadState,
  t: Translate,
): string | null {
  if (binding || !adapter || catalogState !== "ready") return null;
  if (!adapter.qualified) return t("executors:llmProxyUnavailableUnqualified");
  if (llmProxyAdapterRoutes(adapter).length === 0) {
    return t("executors:llmProxyNoCatalogRoutes");
  }
  return null;
}

function isRowHidden(
  binding: LLMProxyBindingDraft | undefined,
  adapter: LLMProxyAdapter | undefined,
  catalogState: LLMProxyCatalogLoadState,
): boolean {
  if (binding) return false;
  if (catalogState === "loading") return false;
  return catalogState !== "ready" || !adapter;
}

/** Renders one agent's proxy state inside the Remote Credentials accordion. */
export function LLMProxyAgentRow({
  agentId,
  binding,
  catalog,
  catalogState,
  authMode,
  referenceStatus = "unknown",
  disabled = false,
  onConfigure,
  onRemove,
  onRetryCatalog,
}: LLMProxyAgentRowProps) {
  const { t } = useTranslation();
  const adapter = llmProxyAdapterFor(catalog, agentId);
  if (isRowHidden(binding, adapter, catalogState)) return null;
  const checking = !binding && catalogState === "loading";
  const canConfigure =
    !disabled && authMode === "managed" && catalogState === "ready" && Boolean(adapter?.qualified);
  const message =
    savedUnavailableMessage({
      binding,
      adapter,
      catalogState,
      authMode,
      referenceStatus,
      t,
    }) ?? offeringMessage(binding, adapter, catalogState, t);
  const summary = rowSummary(checking, binding, catalog, t);

  return (
    <div
      className="rounded-md border border-border/70 p-3"
      data-testid={`llm-proxy-row-${agentId}`}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 space-y-1">
          <div className="flex items-center gap-2">
            <IconRoute className="size-4 shrink-0 text-muted-foreground" />
            <span className="text-sm font-medium">{t("executors:llmProxyTitle")}</span>
            {binding && (
              <Badge variant="outline" className="text-[10px]">
                {t("executors:llmProxyConfigured")}
              </Badge>
            )}
          </div>
          <p className="break-words text-xs text-muted-foreground">{summary}</p>
          {message && <p className="break-words text-xs text-muted-foreground">{message}</p>}
        </div>
        <AgentRowActions
          binding={binding}
          catalogState={catalogState}
          canConfigure={canConfigure}
          disabled={disabled}
          onConfigure={onConfigure}
          onRemove={onRemove}
          onRetryCatalog={onRetryCatalog}
        />
      </div>
    </div>
  );
}

function rowSummary(
  checking: boolean,
  binding: LLMProxyBindingDraft | undefined,
  catalog: LLMProxyCatalog | null,
  t: Translate,
): string {
  if (checking) return t("executors:llmProxyChecking");
  if (binding) return bindingSummary(binding, catalog, t);
  return t("executors:llmProxyNotConfigured");
}

function AgentRowActions({
  binding,
  catalogState,
  canConfigure,
  disabled,
  onConfigure,
  onRemove,
  onRetryCatalog,
}: {
  binding?: LLMProxyBindingDraft;
  catalogState: LLMProxyCatalogLoadState;
  canConfigure: boolean;
  disabled: boolean;
  onConfigure: (trigger: HTMLButtonElement) => void;
  onRemove: () => void;
  onRetryCatalog: () => void;
}) {
  const { t } = useTranslation();
  const retryable = catalogState === "unavailable" || catalogState === "failed";
  return (
    <div className="flex shrink-0 items-center gap-1">
      {retryable && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={onRetryCatalog}
        >
          {t("executors:llmProxyRetry")}
        </Button>
      )}
      {canConfigure && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={(event) => onConfigure(event.currentTarget)}
        >
          {binding ? t("executors:llmProxyEdit") : t("executors:llmProxyConfigure")}
        </Button>
      )}
      {binding && !disabled && (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-9 max-md:size-11 [@media(pointer:coarse)]:size-11"
          aria-label={t("executors:llmProxyRemove")}
          onClick={onRemove}
        >
          <IconTrash className="size-4" />
        </Button>
      )}
    </div>
  );
}
