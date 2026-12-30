"use client";

import { useId, useState, type ReactNode } from "react";
import {
  IconAlertTriangle,
  IconDots,
  IconFolder,
  IconInfoCircle,
  IconKey,
  IconPlayerPlay,
  IconPlus,
  type Icon,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { readLastAgentError } from "@/lib/session-last-agent-error";
import { resolveAuthenticationRecovery } from "@/lib/session-authentication-recovery";
import {
  isActiveStartupRecovery,
  readStartupRecovery,
  startupRecoveryCause,
  usesStartupRecoveryBar,
  type StartupRecovery,
} from "@/lib/startup-recovery";
import { cancelStartupRecovery } from "@/lib/services/session-recovery-service";
import { causeLabel, operationLabel } from "./session-bootstrap-cause-labels";
import { useSessionProfileExists } from "./session-stopped-banner";
import { RecoveryAuthenticationGuidance } from "./recovery-authentication-guidance";

export function useStartupRecoveryBar(
  sessionId: string | null,
  metadata?: Record<string, unknown> | null,
) {
  return useAppStore((state) => {
    const session = sessionId ? state.taskSessions?.items[sessionId] : null;
    const saved = session?.metadata ?? metadata;
    if (!usesStartupRecoveryBar(saved)) return false;
    if (isActiveStartupRecovery(readStartupRecovery(saved))) return true;
    // A deleted profile keeps its own guidance. An empty list is still loading.
    const profiles = state.agentProfiles?.items ?? [];
    return (
      !session?.agent_profile_id ||
      profiles.length === 0 ||
      profiles.some((profile) => profile.id === session.agent_profile_id)
    );
  });
}

/** A retry shows Cancel, which replaces the composer's Stop. */
export function useStopOutsideStartupRetry(sessionId: string | null, showCancelAgent?: boolean) {
  const retrying = useAppStore((state) => {
    const metadata = sessionId ? state.taskSessions?.items[sessionId]?.metadata : null;
    return readStartupRecovery(metadata)?.phase === "retrying";
  });
  return retrying ? false : showCancelAgent;
}

type Props = {
  taskId: string;
  sessionId: string;
  canResume: boolean;
  onResume: () => void;
  onFresh: () => void;
  onRestore: () => void;
  focusEditor: () => void;
};

export function StartupRecoveryBar(props: Props) {
  const metadata = useAppStore((state) => state.taskSessions.items[props.sessionId]?.metadata);
  const round = readStartupRecovery(metadata);
  if (!round) return null;
  return <StartupRecoveryContent key={`${round.id}:${round.phase}`} {...props} />;
}

type Disclosure = "details" | "auth" | null;

function stepLabel(operation: string | undefined, t: ReturnType<typeof useTranslation>["t"]) {
  if (!operation || operation === "resume") return t("task:startupRecoveryStepConnecting");
  return operationLabel(operation, t);
}

/** Resolves the title, summary and mode for the current round. */
function describeRound(
  round: StartupRecovery,
  code: string | undefined,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (round.phase === "resuming") {
    return { active: true, auth: false, title: t("task:startupRecoveryResuming"), summary: "" };
  }
  if (round.phase === "retrying") {
    const summary = t("task:startupRecoveryTry", { current: round.try, total: round.total });
    return { active: true, auth: false, title: t("task:startupRecoveryRetrying"), summary };
  }
  const title = t("task:startupRecoveryFailed");
  if (round.phase === "cancelled") {
    return { active: false, auth: false, title, summary: t("task:startupRecoveryCancelled") };
  }
  if (code === "authentication_required") {
    const summary = t("task:startupRecoverySignInBody");
    return { active: false, auth: true, title: t("task:startupRecoverySignInTitle"), summary };
  }
  if (code !== "timeout") {
    return { active: false, auth: false, title, summary: causeLabel(code, t) };
  }
  const timeout = t("task:startupRecoveryTimeout");
  const summary = round.retained ? `${timeout} ${t("task:startupRecoveryRetained")}` : timeout;
  return { active: false, auth: false, title, summary };
}

function RoundIcon({ active, auth }: { active: boolean; auth: boolean }) {
  if (active) return <Spinner aria-hidden="true" className="size-4 shrink-0 text-primary" />;
  const StateIcon = auth ? IconKey : IconAlertTriangle;
  return <StateIcon aria-hidden="true" className="size-4 shrink-0 text-amber-500" />;
}

function RecoveryMenuItem({
  icon: ItemIcon,
  label,
  description,
  ...props
}: {
  icon: Icon;
  label: string;
  description?: string;
  onSelect: () => void;
  "aria-controls"?: string;
}) {
  return (
    <DropdownMenuItem
      {...props}
      className="min-h-11 cursor-pointer items-start gap-2.5 py-2 sm:min-h-10"
    >
      <ItemIcon aria-hidden="true" className="mt-0.5 size-4 text-muted-foreground" />
      <div className="min-w-0">
        <div>{label}</div>
        {description && <div className="text-muted-foreground">{description}</div>}
      </div>
    </DropdownMenuItem>
  );
}

function RecoveryDetails({ id, children }: { id: string; children: [string, ReactNode][] }) {
  return (
    <dl
      id={id}
      className="grid grid-cols-[auto_1fr] gap-x-3.5 gap-y-0.5 border-t px-3 py-2.5 text-xs"
    >
      {children.map(([term, value]) => (
        <div key={term} className="contents">
          <dt className="text-muted-foreground">{term}</dt>
          <dd className="min-w-0 break-words">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

function RecoveryMenu({
  panelId,
  onFresh,
  onRestore,
  onDetails,
}: {
  panelId: string;
  onFresh: () => void;
  onRestore: () => void;
  onDetails: () => void;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button
          size="icon"
          variant="ghost"
          className="phone-action cursor-pointer [@media(pointer:coarse)]:md:size-11"
          aria-label={t("task:startupRecoveryMore")}
        >
          <IconDots aria-hidden="true" className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-80 max-w-[calc(100vw-2rem)]">
        <RecoveryMenuItem
          icon={IconPlus}
          label={t("task:startFreshSession")}
          description={t("task:startupRecoveryFreshDescription")}
          onSelect={onFresh}
        />
        <RecoveryMenuItem
          icon={IconFolder}
          label={t("task:startupRecoveryReadOnly")}
          description={t("task:startupRecoveryReadOnlyDescription")}
          onSelect={onRestore}
        />
        <RecoveryMenuItem
          icon={IconInfoCircle}
          label={t("task:technicalDetails")}
          aria-controls={panelId}
          onSelect={onDetails}
        />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

const SETTLED_BUTTON_CLASS = "phone-action cursor-pointer [@media(pointer:coarse)]:md:min-h-11";

function SettledActions({
  bar,
  auth,
  panelId,
  disclosure,
  toggle,
}: {
  bar: Props;
  auth: boolean;
  panelId: string;
  disclosure: Disclosure;
  toggle: (panel: "details" | "auth") => void;
}) {
  const { t } = useTranslation();
  const profileExists = useSessionProfileExists(bar.sessionId);
  const resume = () => {
    bar.focusEditor();
    bar.onResume();
  };
  return (
    <div className="flex w-full justify-end gap-1 @lg:w-auto">
      {auth && (
        <Button
          size="sm"
          className={SETTLED_BUTTON_CLASS}
          data-testid="recovery-sign-in-button"
          aria-expanded={disclosure === "auth"}
          onClick={() => toggle("auth")}
        >
          {t("task:startupRecoverySignIn")}
        </Button>
      )}
      <Button
        size="sm"
        variant={auth ? "outline" : "default"}
        className={SETTLED_BUTTON_CLASS}
        disabled={!bar.canResume || !profileExists}
        data-testid="recovery-resume-button"
        onClick={resume}
      >
        <IconPlayerPlay aria-hidden="true" className="size-4" />
        {t("task:resume")}
      </Button>
      <RecoveryMenu
        panelId={panelId}
        onFresh={bar.onFresh}
        onRestore={bar.onRestore}
        onDetails={() => toggle("details")}
      />
    </div>
  );
}

function StartupRecoveryContent(props: Props) {
  const { t } = useTranslation();
  const panelId = useId();
  const [disclosure, setDisclosure] = useState<Disclosure>(null);
  const metadata = useAppStore((state) => state.taskSessions.items[props.sessionId]?.metadata);
  const round = readStartupRecovery(metadata);
  if (!round) return null;
  const error = readLastAgentError(metadata);
  const code = startupRecoveryCause(round, metadata);
  const { active, auth, title, summary } = describeRound(round, code, t);
  const causeText = round.phase === "cancelled" ? summary : causeLabel(code, t);
  const toggle = (panel: "details" | "auth") => setDisclosure(disclosure === panel ? null : panel);
  return (
    <div data-testid="startup-recovery-bar" className="@container shrink-0 border-b">
      <div
        className={`flex min-h-11 min-w-0 items-center gap-2 px-3 py-1.5 ${active ? "" : "flex-wrap @lg:flex-nowrap"}`}
      >
        <div
          role="status"
          aria-live="polite"
          aria-atomic="true"
          className="flex min-w-0 flex-1 items-center gap-2 text-sm"
        >
          <RoundIcon active={active} auth={auth} />
          <div className="min-w-0 break-words">
            <span className="font-medium">{title}</span>
            {summary && <span className="ms-2 text-muted-foreground">{summary}</span>}
          </div>
        </div>
        {round.phase === "retrying" && (
          <Button
            size="sm"
            variant="ghost"
            className="phone-action shrink-0 cursor-pointer [@media(pointer:coarse)]:md:min-h-11"
            onClick={() => {
              props.focusEditor();
              void cancelStartupRecovery(props.taskId, props.sessionId, round.id);
            }}
          >
            {t("common:cancel")}
          </Button>
        )}
        {!active && (
          <SettledActions
            bar={props}
            auth={auth}
            panelId={panelId}
            disclosure={disclosure}
            toggle={toggle}
          />
        )}
      </div>
      {disclosure === "auth" && auth && (
        <div className="px-3 pb-2">
          <RecoveryAuthenticationGuidance
            required
            methods={resolveAuthenticationRecovery(error?.causes, undefined).methods}
            sessionId={props.sessionId}
            metadata={undefined}
            error={error ?? undefined}
            environmentLabel=""
          />
        </div>
      )}
      {disclosure === "details" && (
        <RecoveryDetails id={panelId}>
          {[
            [t("task:startupRecoveryStepLabel"), stepLabel(error?.causes?.[0]?.operation, t)],
            [t("task:startupRecoveryCauseLabel"), causeText],
            [
              t("task:startupRecoveryTriesLabel"),
              t("task:startupRecoveryTries", { current: round.try, total: round.total }),
            ],
          ]}
        </RecoveryDetails>
      )}
    </div>
  );
}
