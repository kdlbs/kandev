import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import {
  IconAlertCircle,
  IconCheck,
  IconInfoCircle,
  IconClock,
  IconLoader2,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useAppStore } from "@/components/state-provider";
import type { BuiltinMCPSessionView } from "@/lib/types/builtin-mcp";
import { builtinApplicationStatus, builtinComposerPhase } from "./builtin-mcp-view-model";
import { useBuiltinRetry } from "./builtin-session-evidence";
import { McpProgressTarget } from "./mcp-progress-slot";

type Phase =
  | NonNullable<ReturnType<typeof builtinComposerPhase>>
  | "saving"
  | "saveFailed"
  | "retrying";
const PhaseContext = createContext<Phase | null>(null);

function ProgressIcon({ phase }: { phase: Phase }) {
  if (phase === "failed" || phase === "saveFailed")
    return <IconAlertCircle className="text-destructive" />;
  if (phase === "unverified") return <IconInfoCircle className="text-muted-foreground" />;
  if (phase === "applied") return <IconCheck className="text-green-600 dark:text-green-400" />;
  if (phase === "waiting" || phase === "deferred" || phase === "unconfirmed")
    return <IconClock className="text-amber-600 dark:text-amber-400" />;
  return <IconLoader2 className="text-blue-600 motion-safe:animate-spin dark:text-blue-400" />;
}

export function McpProgressMarker({ children }: { children?: ReactNode }) {
  const phase = useContext(PhaseContext);
  if (!phase) return children;
  return (
    <span
      aria-hidden
      data-testid="mcp-progress-marker"
      className="absolute right-0 top-0 rounded-full bg-background [&_svg]:size-3"
    >
      <ProgressIcon phase={phase} />
    </span>
  );
}

type ProgressProps = {
  owner: string;
  sessionId?: string | null;
  view?: BuiltinMCPSessionView;
  saving: boolean;
  saveFailed: boolean;
  awaitingReceipt: boolean;
  onOpen: (customize: boolean) => void;
};

function useProgressPhase(props: ProgressProps) {
  const { owner, view, saving, saveFailed, awaitingReceipt } = props;
  const retry = useBuiltinRetry();
  const [following, setFollowing] = useState<string>();
  const phase = builtinComposerPhase(view);
  const settled = phase === "applied" || phase === "unverified";
  useEffect(() => {
    if (saving || awaitingReceipt || (phase && !settled)) {
      setFollowing(owner);
      return;
    }
    if (!settled) {
      setFollowing(undefined);
      return;
    }
    const timer = setTimeout(() => setFollowing(undefined), 3000);
    return () => clearTimeout(timer);
  }, [owner, phase, saving, awaitingReceipt, settled]);
  if (saving) return "saving";
  if (saveFailed) return "saveFailed";
  if (awaitingReceipt) return "waiting";
  if (retry?.pending) return "retrying";
  if (settled && following !== owner) return null;
  return phase;
}

export function McpComposerProgress({
  children,
  ...props
}: ProgressProps & { children: ReactNode }) {
  const target = useContext(McpProgressTarget);
  const phase = useProgressPhase(props);
  const { sessionId } = props;
  const setWarning = useAppStore((state) => state.setMcpApplicationWarning);
  const failed = phase === "failed" || phase === "saveFailed";
  useEffect(() => {
    if (!sessionId || !failed) return;
    setWarning(sessionId, true);
    return () => setWarning(sessionId, false);
  }, [sessionId, failed, setWarning]);
  return (
    <PhaseContext.Provider value={phase}>
      {target &&
        phase &&
        createPortal(
          <ProgressLine phase={phase} view={props.view} onOpen={props.onOpen} />,
          target,
        )}
      {children}
    </PhaseContext.Provider>
  );
}

function ProgressLine({
  phase,
  view,
  onOpen,
}: Pick<ProgressProps, "view" | "onOpen"> & { phase: Phase }) {
  const { t } = useTranslation();
  const retry = useBuiltinRetry();
  const status = builtinApplicationStatus(view);
  let message =
    phase === "deferred" || phase === "unverified"
      ? t(status.messageKey)
      : t(`settings:builtinMcp.progress.${phase}`);
  if (phase === "failed" && retry?.failed)
    message = t("settings:builtinMcp.applicationRetryFailed");
  return (
    <div className="flex items-center gap-1 pb-1">
      <Button
        type="button"
        variant="ghost"
        data-testid="mcp-composer-progress"
        data-phase={phase}
        className="h-auto min-h-7 min-w-0 max-w-full shrink justify-start gap-1.5 whitespace-normal px-1 text-left text-xs font-normal text-muted-foreground max-md:h-auto max-md:min-h-11 [@media(pointer:coarse)]:h-auto [@media(pointer:coarse)]:min-h-11"
        onClick={() => onOpen(phase === "saveFailed")}
      >
        <span aria-hidden className="shrink-0 [&_svg]:size-3.5">
          <ProgressIcon phase={phase} />
        </span>
        <span role="status" aria-atomic="true" className="min-w-0 break-words">
          {message}
        </span>
      </Button>
      {status.retry && retry && (phase === "failed" || phase === "retrying") && (
        <Button
          type="button"
          variant="outline"
          className={controlSizingClassName("standard", "shrink-0")}
          disabled={retry.pending}
          onClick={() => void retry.retry()}
        >
          {t("settings:builtinMcp.applicationRetry")}
        </Button>
      )}
    </div>
  );
}
