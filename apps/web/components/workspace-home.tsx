"use client";

import {
  useCallback,
  useContext,
  useLayoutEffect,
  useRef,
  type CSSProperties,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Skeleton } from "@kandev/ui/skeleton";
import { PageShell } from "@/components/page-shell";
import Link from "@/components/routing/app-link";
import { useAppStore } from "@/components/state-provider";
import { QuickChatHomeTargetContext } from "@/components/quick-chat/quick-chat-home-target";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import { useAgentListResource } from "@/hooks/domains/settings/use-settings-data";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useVisualViewportOffset } from "@/hooks/use-visual-viewport-offset";
import { WorkspaceHomeRecentChats } from "./workspace-home-recent-chats";

const HOME_COMPOSER_SIZE = "min-h-[8.375rem] md:min-h-[7.4375rem]";

function WorkspaceHomeFrame({
  children,
  workspaceId,
}: {
  children?: ReactNode;
  workspaceId?: string;
}) {
  const { isMobile } = useResponsiveBreakpoint();
  const viewport = useVisualViewportOffset();
  const frame = useRef<HTMLDivElement>(null);
  const column = useRef<HTMLDivElement>(null);
  const keyboardOpen = isMobile && viewport.keyboardOpen;
  useLayoutEffect(() => {
    if (keyboardOpen && column.current?.contains(document.activeElement)) {
      column.current.scrollIntoView({ block: "end", inline: "nearest" });
    }
  }, [keyboardOpen, viewport.viewportBottom]);
  const height = keyboardOpen
    ? viewport.viewportBottom - (frame.current?.getBoundingClientRect().top ?? 0)
    : undefined;
  const style = {
    maxHeight: height,
    "--workspace-home-prompt-height": keyboardOpen ? `${viewport.viewportHeight * 0.4}px` : "40dvh",
  } as CSSProperties;

  return (
    <div ref={frame} className="flex min-h-0 min-w-0 flex-1" style={style}>
      <PageShell
        title=""
        contentTestId="workspace-home"
        className="border-b-0"
        showStatusTrigger={false}
      >
        <div
          className={`flex min-h-full min-w-0 flex-col px-4 pt-6 ${keyboardOpen ? "pb-3" : "pb-[max(1.5rem,env(safe-area-inset-bottom))]"}`}
        >
          <div className="grow-[2] basis-0 md:[@media(max-height:560px)]:grow-0" />
          <div
            ref={column}
            data-home-column=""
            className="relative mx-auto w-full max-w-2xl [@media(min-height:561px)]:mt-[max(-16dvh,calc(-1*var(--home-error,0px)))]"
          >
            {workspaceId ? (
              <WorkspaceHomeContent workspaceId={workspaceId} keyboardOpen={keyboardOpen} />
            ) : (
              children
            )}
          </div>
          {!keyboardOpen && (
            <div className="grow basis-0 md:grow-[3] md:[@media(max-height:560px)]:grow-0" />
          )}
        </div>
      </PageShell>
    </div>
  );
}

function WorkspaceHomeHeading({ children }: { children: ReactNode }) {
  return <h1 className="mb-6 text-center text-2xl font-medium wrap-anywhere">{children}</h1>;
}

function WorkspaceHomeNotice({ heading, children }: { heading: string; children: ReactNode }) {
  return (
    <>
      <WorkspaceHomeHeading>{heading}</WorkspaceHomeHeading>
      <div className="flex min-h-32 flex-col items-center gap-4 text-center">{children}</div>
    </>
  );
}

function WorkspaceHomeLoading() {
  const { t } = useTranslation();
  return (
    <>
      <WorkspaceHomeHeading>{t("settings:workspaceHomeHeading")}</WorkspaceHomeHeading>
      <div role="status">
        <span className="sr-only">{t("common:loading")}</span>
        <Skeleton
          className={`${HOME_COMPOSER_SIZE} w-full rounded-md`}
          data-testid="workspace-home-agents-loading"
        />
      </div>
    </>
  );
}

export function WorkspaceHome({ workspaceId }: { workspaceId: string }) {
  return <WorkspaceHomeFrame workspaceId={workspaceId} />;
}
export function WorkspaceHomeWithoutWorkspace() {
  const { t } = useTranslation();
  const canCreate = useAppStore(
    (state) => state.auth.mode !== "enabled" || state.auth.authenticated,
  );
  return (
    <WorkspaceHomeFrame>
      <WorkspaceHomeNotice heading={t("settings:workspaceHomeCreateHeading")}>
        {canCreate ? (
          <Button asChild className="whitespace-normal">
            <Link href="/settings/workspaces?new=1">{t("settings:workspaceHomeCreate")}</Link>
          </Button>
        ) : (
          <p className="text-sm text-muted-foreground">
            {t("settings:workspaceHomeCreateRestricted")}
          </p>
        )}
      </WorkspaceHomeNotice>
    </WorkspaceHomeFrame>
  );
}

function WorkspaceHomeComposer({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const setTarget = useContext(QuickChatHomeTargetContext);
  const register = useCallback(
    (element: HTMLDivElement | null) => {
      if (!element) return;
      const target = { workspaceId, element };
      setTarget(target);
      return () => setTarget((current) => (current === target ? null : current));
    },
    [setTarget, workspaceId],
  );
  return (
    <>
      <WorkspaceHomeHeading>{t("settings:workspaceHomeHeading")}</WorkspaceHomeHeading>
      <div ref={register} className={HOME_COMPOSER_SIZE} data-testid="workspace-home-composer" />
    </>
  );
}

function WorkspaceHomeBody({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const canConnect = useIsAdmin();
  const dynamicRoutingEnabled = useFeature("dynamicAgentRouting");
  const { scope, snapshot } = useAgentListResource(true, true);
  const hasProfile = useAppStore((state) =>
    state.agentProfiles.items.some((profile) =>
      isSelectableAgentProfile(profile, dynamicRoutingEnabled),
    ),
  );

  if (snapshot.error && !snapshot.loading) {
    return (
      <WorkspaceHomeNotice heading={t("settings:workspaceHomeAgentsError")}>
        <Button
          variant="outline"
          className="whitespace-normal"
          onClick={() => void scope?.ensure().catch(() => undefined)}
        >
          {t("coordinator:tryAgain")}
        </Button>
      </WorkspaceHomeNotice>
    );
  }
  if (!snapshot.loaded || (snapshot.loading && !hasProfile)) {
    return <WorkspaceHomeLoading />;
  }
  if (!hasProfile) {
    return (
      <WorkspaceHomeNotice heading={t("settings:workspaceHomeConnectHeading")}>
        <p className="text-sm text-muted-foreground">
          {t(
            canConnect
              ? "settings:workspaceHomeConnectHelp"
              : "settings:workspaceHomeConnectRestricted",
          )}
        </p>
        {canConnect && (
          <Button asChild className="whitespace-normal">
            <Link href="/settings/agents/browse" onClick={() => scope?.requestRefreshAfterSetup()}>
              {t("settings:workspaceHomeConnect")}
            </Link>
          </Button>
        )}
      </WorkspaceHomeNotice>
    );
  }
  return <WorkspaceHomeComposer workspaceId={workspaceId} />;
}

function WorkspaceHomeContent({
  workspaceId,
  keyboardOpen,
}: {
  workspaceId: string;
  keyboardOpen: boolean;
}) {
  return (
    <>
      <WorkspaceHomeBody workspaceId={workspaceId} />
      {!keyboardOpen && (
        <div className="absolute inset-x-0 top-full mt-6 md:[@media(max-height:560px)]:static">
          <WorkspaceHomeRecentChats workspaceId={workspaceId} />
        </div>
      )}
    </>
  );
}
