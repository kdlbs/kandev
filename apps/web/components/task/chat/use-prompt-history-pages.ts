import { useEffect, useState } from "react";
import { useAppStoreApi } from "@/components/state-provider";
import { listTaskSessionMessages } from "@/lib/api/domains/session-api";
import { MAX_DRAIN_MESSAGES } from "./use-drain-older-messages";
import { toast } from "@/lib/toast/sonner";
import { t } from "@/lib/i18n";

export function usePromptHistoryPages(id: string | null, enabled: boolean) {
  const store = useAppStoreApi();
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    if (!enabled || !id) {
      setLoading(false);
      return;
    }
    const controller = new AbortController();
    const { signal } = controller;
    async function load(session: string) {
      const initial = store.getState().messagePrompts;
      const generation = initial.generationBySession[session];
      const meta = initial.metaBySession[session];
      if (meta?.historyInitialized && !meta.hasMore) return;
      let before = meta?.oldestCursor ?? undefined;
      for (let count = 0; count < MAX_DRAIN_MESSAGES; ) {
        const page = await listTaskSessionMessages(
          session,
          { author_type: "user", sort: "desc", before, limit: 50 },
          { init: { signal } },
        );
        if (
          signal.aborted ||
          store.getState().messagePrompts.generationBySession[session] !== generation
        )
          return;
        const rows = [...page.messages].reverse();
        store.getState().prependPromptMessages(session, rows, {
          oldestCursor: page.cursor,
          hasMore: page.has_more,
        });
        if (!rows.length || !page.has_more || !page.cursor || before === page.cursor) break;
        before = page.cursor;
        count += rows.length;
      }
    }
    setLoading(true);
    void load(id)
      .catch(() => {
        if (!signal.aborted) toast.error(t("task:sessionHistoryUnavailable"));
      })
      .finally(() => {
        if (!signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [id, enabled, store]);
  return loading;
}
