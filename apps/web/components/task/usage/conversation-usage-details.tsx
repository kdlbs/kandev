"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import type { useConversationUsage } from "@/hooks/domains/session/use-conversation-usage";
import type { UsageResponse, UsageTokenBreakdown, UsageTurn } from "@/lib/types/conversation-usage";
import { formatUsageTokens } from "@/lib/utils/conversation-usage";

export type ConversationUsage = ReturnType<typeof useConversationUsage>;

function UsageValue({ label, value }: { label: string; value: number }) {
  return (
    <div className="flex items-baseline justify-between gap-3 text-sm">
      <span className="min-w-0 truncate text-muted-foreground">{label}</span>
      <span className="shrink-0 font-medium tabular-nums">{formatUsageTokens(value)}</span>
    </div>
  );
}

export function UsageUnavailable() {
  const { t } = useTranslation();
  return (
    <p className="text-sm text-muted-foreground">{t("task:conversationUsage.notAvailable")}</p>
  );
}

function UsageResponseDetails({ response }: { response?: UsageResponse }) {
  const { t } = useTranslation();
  if (!response) {
    return <UsageUnavailable />;
  }
  return (
    <div className="space-y-1" data-testid="usage-last-response">
      <UsageValue label={t("task:conversationUsage.input")} value={response.input_tokens} />
      {response.cached_read_tokens !== undefined && (
        <UsageValue
          label={t("task:conversationUsage.cachedRead")}
          value={response.cached_read_tokens}
        />
      )}
      {response.reported_cache_write_tokens !== undefined && (
        <UsageValue
          label={t("task:conversationUsage.cachedWrite")}
          value={response.reported_cache_write_tokens}
        />
      )}
      {response.output_tokens !== undefined && (
        <UsageValue label={t("task:conversationUsage.output")} value={response.output_tokens} />
      )}
      {response.reasoning_output_tokens !== undefined && (
        <UsageValue
          label={t("task:conversationUsage.reasoning")}
          value={response.reasoning_output_tokens}
        />
      )}
    </div>
  );
}

function UsageBreakdown({ label, usage }: { label: string; usage: UsageTokenBreakdown }) {
  const { t } = useTranslation();
  return (
    <section className="space-y-1">
      <h3 className="text-xs font-semibold text-muted-foreground">{label}</h3>
      <UsageValue label={t("task:conversationUsage.input")} value={usage.input_tokens} />
      <UsageValue label={t("task:conversationUsage.cachedRead")} value={usage.cached_read_tokens} />
      {usage.cached_write_tokens > 0 && (
        <UsageValue
          label={t("task:conversationUsage.cachedWrite")}
          value={usage.cached_write_tokens}
        />
      )}
      <UsageValue label={t("task:conversationUsage.output")} value={usage.output_tokens} />
      {usage.thought_tokens > 0 && (
        <UsageValue label={t("task:conversationUsage.reasoning")} value={usage.thought_tokens} />
      )}
      <UsageValue label={t("task:conversationUsage.totalTokens")} value={usage.total_tokens} />
      {usage.overflow && (
        <p className="text-xs text-muted-foreground">{t("task:conversationUsage.partial")}</p>
      )}
    </section>
  );
}

function UsageCostSources({ sources }: { sources: string[] }) {
  const { t } = useTranslation();
  const costUnavailable = t("task:conversationUsage.costUnavailable");
  const labelForSource = (source: string) => {
    switch (source) {
      case "models_dev_list":
        return t("task:conversationUsage.estimatedCost");
      case "provider_reported":
        return t("task:conversationUsage.providerReportedCost");
      default:
        return costUnavailable;
    }
  };
  return (
    <section className="space-y-1">
      <h3 className="text-xs font-semibold text-muted-foreground">
        {t("task:conversationUsage.priceSource")}
      </h3>
      {sources.length > 0 ? (
        <p className="text-sm">{sources.map(labelForSource).join(", ")}</p>
      ) : (
        <p className="text-sm text-muted-foreground">{costUnavailable}</p>
      )}
    </section>
  );
}

/** Loads the turn's responses on request when opening did not. */
function UsageResponseLoader({ usage, turn }: { usage: ConversationUsage; turn: UsageTurn }) {
  const { t } = useTranslation();
  const responses = usage.detail?.turn?.responses ?? [];
  return (
    <>
      {!usage.detail?.turn && (
        <Button
          type="button"
          variant="outline"
          className="min-h-11 w-full"
          disabled={usage.detail?.loading}
          onClick={() => void usage.loadTurnDetail(turn.turn_id)}
        >
          {t("task:conversationUsage.viewResponses")}
        </Button>
      )}
      {usage.detail?.loading && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("task:conversationUsage.pending")}
        </p>
      )}
      {responses.length > 0 && (
        <p className="text-xs text-muted-foreground">
          {t("task:conversationUsage.responseCount", { count: responses.length })}
        </p>
      )}
    </>
  );
}

/** Everything recorded for the last turn, from its responses to its price source. */
export function UsageTurnDetails({ usage, turn }: { usage: ConversationUsage; turn: UsageTurn }) {
  const { t } = useTranslation();
  const response = usage.detail?.turn?.last_response ?? turn.last_response;
  const responses = usage.detail?.turn?.responses ?? [];
  return (
    <div className="space-y-4" data-testid="usage-turn-details">
      <section className="space-y-1">
        <h3 className="text-xs font-semibold text-muted-foreground">
          {t("task:conversationUsage.lastResponse")}
        </h3>
        <UsageResponseDetails response={response} />
      </section>
      {responses.length > 1 && (
        <section className="space-y-2 border-b pb-3">
          <h3 className="text-xs font-semibold text-muted-foreground">
            {t("task:conversationUsage.responseDetails")}
          </h3>
          {responses.map((item) => (
            <div key={item.usage_event_id} className="rounded-md border p-2">
              <UsageResponseDetails response={item} />
            </div>
          ))}
        </section>
      )}
      <div className="grid grid-cols-1 gap-3 border-y py-3 sm:grid-cols-2">
        <UsageBreakdown label={t("task:conversationUsage.direct")} usage={turn.direct} />
        <UsageBreakdown label={t("task:conversationUsage.child")} usage={turn.child} />
      </div>
      <UsageCostSources sources={turn.cost_sources} />
      {(usage.totals?.estimated_event_count ?? 0) > 0 && (
        <p className="text-xs text-muted-foreground">
          {t("task:conversationUsage.estimatedCount", {
            count: usage.totals?.estimated_event_count ?? 0,
          })}
        </p>
      )}
      <UsageResponseLoader usage={usage} turn={turn} />
    </div>
  );
}
