import { useCallback, useContext } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { useAppStore } from "@/components/state-provider";
import { QuickChatHomeSetup } from "./quick-chat/quick-chat-home-setup";
import {
  HOME_COMPOSER_SIZE,
  WorkspaceHomeHeading,
  WorkspaceHomeNotice,
  WorkspaceHomeLoading,
} from "./workspace-home";
import { QuickChatHomeTargetContext } from "@/components/quick-chat/quick-chat-home-target";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import { useAgentListResource } from "@/hooks/domains/settings/use-settings-data";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { WorkspaceHomeRecentChats } from "./workspace-home-recent-chats";
function WorkspaceHomeComposer({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const setTarget = useContext(QuickChatHomeTargetContext);
  const register = useCallback(
    (element: HTMLDivElement | null) => {
      if (!element) return;
      const target = { workspaceId, element, Setup: QuickChatHomeSetup };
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

export default function WorkspaceHomeContent({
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
