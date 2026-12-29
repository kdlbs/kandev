import {
  createContext,
  useContext,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import { ApiError } from "@/lib/api/client";
import type { MemberQuery } from "@/lib/api/domains/session-api";
import type { ActivitySummary, TimelineRow, TimelineWindow } from "@/lib/types/session-timeline";
import type { Message } from "@/lib/types/http";
import type { SessionTimeline } from "@/hooks/domains/session/use-session-timeline";
import { TranscriptInspectionContext } from "./chat-motion";

type Inspection = { view: SessionTimeline; rows: TimelineRow[]; path?: string[] };
export const TimelineInspection = createContext<Inspection | null>(null);

// Only explicit expansions in the current timeline may reveal a loaded page.
export const PendingReveal = createContext<Map<string, HTMLElement> | null>(null);

export function useInspectedOwner(id: string, open: boolean, toggle: (open: boolean) => void) {
  const context = useContext(TimelineInspection);
  const path = context?.path;
  const lastPath = useRef<string[] | undefined>(undefined);
  useEffect(() => {
    if (!path || path === lastPath.current) return;
    lastPath.current = path;
    if (!open && path.includes(id)) toggle(true);
  }, [id, open, path, toggle]);
  const row = context?.rows.find((item) => item.id === id);
  return row?.type === "activity_group" ? row : row?.children;
}

type PageCursor = { before?: string; after?: string };
type Props = {
  kind: MemberQuery["kind"];
  owner: string;
  summary: ActivitySummary;
  children: (messages: Message[]) => ReactNode;
};

// Rows of the returned page replace cached copies; the other side keeps its place.
function joinPages(first: TimelineWindow, last: TimelineWindow, page: TimelineWindow) {
  const byId = new Map([...first.rows, ...last.rows].map((row) => [row.id, row]));
  for (const row of page.rows) byId.set(row.id, row);
  return Array.from(byId.values());
}

function mergePage(previous: TimelineWindow | undefined, page: TimelineWindow, cursor: PageCursor) {
  if (!previous) return page;
  if (cursor.before)
    return {
      ...page,
      rows: joinPages(page, previous, page),
      before: page.before,
      after: previous.after,
    };
  if (cursor.after)
    return {
      ...page,
      rows: joinPages(previous, page, page),
      before: previous.before,
      after: page.after,
    };
  // A newest-page read keeps the older members already loaded.
  const first = previous.rows.findIndex((row) => row.id === page.rows[0]?.id);
  if (first <= 0) return page;
  return {
    ...page,
    rows: joinPages({ ...previous, rows: previous.rows.slice(0, first) }, page, page),
    before: previous.before,
  };
}

function useMembers(context: Inspection, props: Props) {
  const { view, path } = context;
  const { kind, owner, summary } = props;
  const [page, setPage] = useState<TimelineWindow>();
  const [cursor, setCursor] = useState<PageCursor>({});
  const [error, setError] = useState(false);
  const [loading, setLoading] = useState(true);
  const [refresh, setRefresh] = useState(0);
  const index = path?.indexOf(owner) ?? -1;
  const around = index >= 0 ? path?.[index + 1] : undefined;
  const anchor = useRef<string | undefined>(undefined);
  const repaired = useRef(false);
  const lastRead = useRef<{ epoch: string; revision: string } | undefined>(undefined);
  const startRead = useEffectEvent((query: Omit<MemberQuery, "epoch">) => {
    lastRead.current = { epoch: summary.epoch, revision: summary.revision };
    return view.member({ ...query, epoch: summary.epoch });
  });
  useEffect(() => {
    // Keep the issued prefix in flight. Live changes can refresh it after it settles.
    if (
      !loading &&
      !error &&
      lastRead.current &&
      (lastRead.current.epoch !== summary.epoch || lastRead.current.revision !== summary.revision)
    ) {
      // Live members arrive at the tail, not at the pagination cursor.
      setCursor((current) => (current.before || current.after ? {} : current));
      setRefresh((value) => value + 1);
    }
  }, [loading, error, summary.epoch, summary.revision]);
  useEffect(() => {
    let active = true;
    const query: Omit<MemberQuery, "epoch"> = { kind, owner, ...cursor };
    if (!cursor.before && !cursor.after) query.around = around;
    const request = startRead(query);
    setLoading(true);
    setError(false);
    void request.promise
      .then((result) => {
        if (!active) return;
        anchor.current = around ?? result.rows[0]?.id;
        repaired.current = false;
        setPage((prev) => mergePage(prev, result, cursor));
      })
      .catch(async (reason: unknown) => {
        if (!active) return;
        if (
          !repaired.current &&
          anchor.current &&
          reason instanceof ApiError &&
          [404, 409].includes(reason.status)
        ) {
          repaired.current = true;
          try {
            const next = await view.around(anchor.current, () => active);
            if (active && next) {
              setPage(undefined);
              setCursor({});
              return;
            }
          } catch {
            if (!active || view.controller.signal.aborted) return;
            setError(true);
            return;
          }
        }
        if (active) setError(true);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
      request.release();
    };
  }, [view, kind, owner, around, cursor, refresh]);
  return { page, loading, error, setCursor, cursor };
}

export function TimelineMembers(props: Props) {
  const context = useContext(TimelineInspection);
  if (!context) return null;
  return <MemberList key={`${context.view.id}:${props.owner}`} context={context} {...props} />;
}

function MemberList({ context, ...props }: Props & { context: Inspection }) {
  const { t } = useTranslation();
  const { page, loading, error, setCursor, cursor } = useMembers(context, props);
  const inspect = useContext(TranscriptInspectionContext);
  const requests = useContext(PendingReveal);
  const key = props.kind + ":" + props.owner;
  const { view, path } = context;
  const onTargetPath = Boolean(path?.includes(props.owner));
  useEffect(() => {
    if (page && onTargetPath) view.revealed();
  }, [page, onTargetPath, view]);
  useLayoutEffect(() => {
    const anchor = requests?.get(key);
    if (!anchor || !requests) return;
    const discard = () => {
      requests.delete(key);
    };
    if (page || onTargetPath) {
      discard();
      if (!onTargetPath && anchor.isConnected && anchor.getAttribute("aria-expanded") === "true")
        inspect?.({ anchor, revealGroup: true });
      return;
    }
    const root =
      anchor.closest('[data-testid="session-chat"]') ?? anchor.closest(".chat-message-list");
    const controller = new AbortController();
    for (const event of ["wheel", "touchmove", "pointerdown", "keydown"]) {
      root?.addEventListener(event, discard, { capture: true, signal: controller.signal });
    }
    return () => controller.abort();
  }, [page, inspect, requests, key, onTargetPath]);
  const nested = useMemo(() => ({ ...context, rows: page?.rows ?? [] }), [context, page]);
  const messages = nested.rows.flatMap((row) => (row.type === "message" ? [row.message] : []));
  const button =
    "cursor-pointer px-2 py-1 text-xs text-muted-foreground hover:text-foreground max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";
  return (
    <TimelineInspection.Provider value={nested}>
      {page?.before && (
        <button
          type="button"
          className={button}
          disabled={loading}
          onClick={() => setCursor({ before: page.before })}
        >
          {t("task:loadOlderMessages")}
        </button>
      )}
      {error && (
        <div role="alert">
          {t("common:unavailable")}{" "}
          <button type="button" className={button} onClick={() => setCursor({ ...cursor })}>
            {t("task:retry")}
          </button>
        </div>
      )}
      {loading && !page && (
        <div role="status" className="pl-4 text-xs text-muted-foreground">
          {t("common:loading")}
        </div>
      )}
      {page && props.children(messages)}
      {page?.after && (
        <button
          type="button"
          className={button}
          disabled={loading}
          onClick={() => setCursor({ after: page.after })}
        >
          {t("task:next")}
        </button>
      )}
    </TimelineInspection.Provider>
  );
}
