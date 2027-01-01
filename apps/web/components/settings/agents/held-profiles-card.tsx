"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import { useCanManageOrgConfig } from "@/hooks/domains/auth/use-org-config-manage";
import { listAgents, releaseAgentProfileAccountBlock } from "@/lib/api";
import { fetchAuthState } from "@/lib/api/domains/auth-api";
import { ApiError } from "@/lib/api/client";
import type { Agent, AgentProfile } from "@/lib/types/http";

type HeldEntry = { agent: Agent; profile: AgentProfile };
type HoldState = "held" | "clear" | "unknown";
type Result = {
  profileId: string;
  status: "released" | "already" | "failed" | "unknown";
  error?: string;
};

const HELD_RELEASE_FAILED_KEY = "agents:heldProfileReleaseFailed";
const HELD_STATE_UNKNOWN_KEY = "agents:heldProfileStateUnknown";

export function accountBlockHoldState(profile: AgentProfile): HoldState {
  if (profile.accountBlockHeld === true) return "held";
  if (profile.accountBlockHeld === false) return "clear";
  return "unknown";
}

export function heldProfileEntries(agents: Agent[]): HeldEntry[] {
  return agents.flatMap((agent) =>
    agent.profiles
      .filter(
        (profile) =>
          accountBlockHoldState(profile) === "held" &&
          !profile.workspaceId &&
          profile.kind !== "dynamic",
      )
      .map((profile) => ({ agent, profile })),
  );
}

function findProfile(agents: Agent[], profileId: string): AgentProfile | undefined {
  for (const agent of agents) {
    const profile = agent.profiles.find((candidate) => candidate.id === profileId);
    if (profile) return profile;
  }
  return undefined;
}

function HeldProfileStatus({ denied, result }: { denied: boolean; result: Result | undefined }) {
  const { t } = useTranslation();
  if (denied) {
    return (
      <p role="alert" className="text-sm text-destructive">
        {t("agents:heldProfileDenied")}
      </p>
    );
  }
  if (result?.error) {
    return (
      <p role="alert" className="text-sm text-destructive">
        {result.error}
      </p>
    );
  }
  if (result?.status === "released" || result?.status === "already") {
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t(
          result.status === "released"
            ? "agents:heldProfileReleased"
            : "agents:heldProfileAlreadyClear",
        )}
      </p>
    );
  }
  return null;
}

function HeldProfileActions({
  profileId,
  busy,
  canRelease,
  onRelease,
}: {
  profileId: string;
  busy: boolean;
  canRelease: boolean;
  onRelease: (trigger: HTMLButtonElement) => void;
}) {
  const { t } = useTranslation();
  if (!canRelease) return null;
  return (
    <div className="flex shrink-0 flex-col gap-2 sm:flex-row">
      <Button
        type="button"
        variant="outline"
        className="min-h-11 cursor-pointer"
        disabled={busy}
        onClick={(event) => onRelease(event.currentTarget)}
        data-testid={`release-hold-${profileId}`}
      >
        {t("agents:heldProfileRelease")}
      </Button>
    </div>
  );
}

function HeldProfileRow({
  entry,
  result,
  denied,
  canManage,
  busy,
  onRelease,
}: {
  entry: HeldEntry;
  result: Result | undefined;
  denied: boolean;
  canManage: boolean;
  busy: boolean;
  onRelease: (trigger: HTMLButtonElement) => void;
}) {
  const { t } = useTranslation();
  const { profile, agent } = entry;
  return (
    <div
      className="flex flex-col gap-3 rounded-md border p-3 lg:flex-row lg:items-start lg:justify-between"
      data-testid={`held-profile-${profile.id}`}
    >
      <div className="min-w-0 space-y-1">
        <p className="flex flex-wrap items-center gap-2 font-medium">
          <span className="min-w-0 break-words">{profile.name}</span>
          <Badge variant="destructive">{t("agents:heldProfileBadge")}</Badge>
        </p>
        <p className="text-xs text-muted-foreground">{agent.name}</p>
        <p className="text-sm text-muted-foreground">{t("agents:heldProfileRemediation")}</p>
        {!canManage && (
          <p className="text-sm text-muted-foreground">{t("agents:heldProfileContactAdmin")}</p>
        )}
        <HeldProfileStatus denied={denied} result={result} />
      </div>
      <HeldProfileActions
        profileId={profile.id}
        busy={busy}
        canRelease={canManage && !denied}
        onRelease={onRelease}
      />
    </div>
  );
}

function ReleaseHoldDialog({
  confirming,
  busy,
  onClose,
  onConfirm,
}: {
  confirming: HeldEntry | null;
  busy: boolean;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  return (
    <AlertDialog
      open={confirming !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <AlertDialogContent data-testid="release-hold-confirmation">
        <AlertDialogHeader>
          <AlertDialogTitle>{t("agents:heldProfileConfirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("agents:heldProfileConfirmDescription", {
              name: confirming?.profile.name ?? "",
            })}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel onClick={onClose}>{t("common:cancel")}</AlertDialogCancel>
          <Button type="button" className="cursor-pointer" disabled={busy} onClick={onConfirm}>
            {t("agents:heldProfileConfirmRelease")}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function useHeldProfilesRefresh(storeApi: ReturnType<typeof useAppStoreApi>) {
  const requestSeqRef = useRef(0);
  const mountedRef = useRef(false);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      requestSeqRef.current += 1;
    };
  }, []);

  return useCallback(async () => {
    const requestId = ++requestSeqRef.current;
    for (let attempt = 0; attempt < 2; attempt++) {
      const version = storeApi.getState().agentProfiles.version;
      const response = await listAgents({ cache: "no-store" });
      if (requestId !== requestSeqRef.current || !mountedRef.current) return;
      if (storeApi.getState().applyAgentListSnapshot(response.agents, version)) return;
    }
    throw new Error("agent list changed while refreshing");
  }, [storeApi]);
}

function releaseResultForState(
  state: HoldState,
  released: boolean,
  t: ReturnType<typeof useTranslation>["t"],
): Result | null {
  if (state === "clear") {
    return { profileId: "", status: released ? "released" : "already" };
  }
  if (state === "held") {
    return { profileId: "", status: "failed", error: t(HELD_RELEASE_FAILED_KEY) };
  }
  return { profileId: "", status: "unknown", error: t(HELD_STATE_UNKNOWN_KEY) };
}

async function refreshAuthPermissions(storeApi: ReturnType<typeof useAppStoreApi>) {
  try {
    const auth = await fetchAuthState({ cache: "no-store" });
    const state = storeApi.getState() as {
      setAuthState?: (next: typeof auth) => void;
    };
    state.setAuthState?.(auth);
  } catch {
    // The server remains authoritative; the denied action stays hidden.
  }
}

function useHeldProfilesLoader(storeApi: ReturnType<typeof useAppStoreApi>) {
  const [loadError, setLoadError] = useState(false);
  const refresh = useHeldProfilesRefresh(storeApi);
  const refreshLoaded = useCallback(async () => {
    try {
      await refresh();
      setLoadError(false);
      return true;
    } catch {
      setLoadError(true);
      return false;
    }
  }, [refresh]);
  useEffect(() => {
    void refreshLoaded();
  }, [refreshLoaded]);
  return { loadError, refreshLoaded };
}

function useHeldProfileReleaseActions(
  storeApi: ReturnType<typeof useAppStoreApi>,
  t: ReturnType<typeof useTranslation>["t"],
  toast: ReturnType<typeof useToast>["toast"],
  refreshLoaded: () => Promise<boolean>,
) {
  const [confirming, setConfirming] = useState<HeldEntry | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [result, setResult] = useState<Result | null>(null);
  const [deniedIds, setDeniedIds] = useState<Set<string>>(new Set());
  const releaseButtonRef = useRef<HTMLButtonElement | null>(null);
  const busyRef = useRef(false);

  const notifyReleaseFailure = useCallback(
    (profileId: string, errorText: string) => {
      setResult({ profileId, status: "unknown", error: errorText });
      toast({ title: t(HELD_RELEASE_FAILED_KEY), variant: "error" });
    },
    [t, toast],
  );

  const confirmOutcome = useCallback(
    async (profileId: string, released: boolean) => {
      if (!(await refreshLoaded())) {
        notifyReleaseFailure(profileId, t(HELD_STATE_UNKNOWN_KEY));
        return;
      }
      const profile = findProfile(storeApi.getState().settingsAgents.items, profileId);
      const outcome = profile
        ? releaseResultForState(accountBlockHoldState(profile), released, t)
        : null;
      if (!outcome) {
        notifyReleaseFailure(profileId, t(HELD_STATE_UNKNOWN_KEY));
        return;
      }
      outcome.profileId = profileId;
      setResult(outcome);
      if (outcome.status === "released" || outcome.status === "already") {
        toast({
          title: t(
            outcome.status === "released"
              ? "agents:heldProfileReleased"
              : "agents:heldProfileAlreadyClear",
          ),
          variant: "success",
        });
      } else {
        toast({ title: t(HELD_RELEASE_FAILED_KEY), variant: "error" });
      }
    },
    [notifyReleaseFailure, refreshLoaded, storeApi, t, toast],
  );

  const release = async (entry: HeldEntry) => {
    if (busyRef.current) return;
    busyRef.current = true;
    const profileId = entry.profile.id;
    setBusyId(profileId);
    setResult(null);
    try {
      const response = await releaseAgentProfileAccountBlock(profileId);
      await confirmOutcome(profileId, response.released);
    } catch (error) {
      const forbidden = error instanceof ApiError && error.status === 403;
      if (forbidden) {
        setDeniedIds((current) => new Set(current).add(profileId));
        await refreshAuthPermissions(storeApi);
      }
      await refreshLoaded();
      setResult({
        profileId,
        status: forbidden ? "failed" : "unknown",
        error: forbidden ? t("agents:heldProfileDenied") : t(HELD_RELEASE_FAILED_KEY),
      });
      toast({ title: t(HELD_RELEASE_FAILED_KEY), variant: "error" });
    } finally {
      busyRef.current = false;
      setBusyId(null);
      setConfirming(null);
    }
  };
  const closeDialog = () => {
    setConfirming(null);
    requestAnimationFrame(() => releaseButtonRef.current?.focus());
  };
  return {
    confirming,
    setConfirming,
    busyId,
    result,
    deniedIds,
    releaseButtonRef,
    release,
    closeDialog,
  };
}

export function HeldProfilesCard() {
  const { t } = useTranslation();
  const { toast } = useToast();
  const agents = useAppStore((state) => state.settingsAgents.items);
  const storeApi = useAppStoreApi();
  const canManage = useCanManageOrgConfig();
  const { loadError, refreshLoaded } = useHeldProfilesLoader(storeApi);
  const {
    confirming,
    setConfirming,
    busyId,
    result,
    deniedIds,
    releaseButtonRef,
    release,
    closeDialog,
  } = useHeldProfileReleaseActions(storeApi, t, toast, refreshLoaded);
  const held = useMemo(() => heldProfileEntries(agents), [agents]);
  if (held.length === 0 && !loadError && !result) return null;
  return (
    <Card className="min-w-0 gap-0 py-0" data-testid="held-profiles-card">
      <CardHeader className="px-3 py-3">
        <CardTitle className="flex items-center gap-2 text-lg">
          {t("agents:heldProfilesTitle")}
          <Badge variant="outline">{held.length}</Badge>
        </CardTitle>
        <p className="text-sm text-muted-foreground">{t("agents:heldProfilesDescription")}</p>
      </CardHeader>
      <CardContent className="space-y-3 px-3 pb-3">
        {loadError && (
          <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-destructive">
            <span>{t("agents:heldProfilesLoadFailed")}</span>
            <Button type="button" variant="outline" size="sm" onClick={() => void refreshLoaded()}>
              {t("agents:retry")}
            </Button>
          </div>
        )}
        {held.map((entry) => (
          <HeldProfileRow
            key={entry.profile.id}
            entry={entry}
            result={result?.profileId === entry.profile.id ? result : undefined}
            denied={deniedIds.has(entry.profile.id)}
            canManage={canManage}
            busy={busyId === entry.profile.id}
            onRelease={(trigger) => {
              releaseButtonRef.current = trigger;
              setConfirming(entry);
            }}
          />
        ))}
        {result && !held.some((entry) => entry.profile.id === result.profileId) && (
          <HeldProfileStatus denied={false} result={result} />
        )}
      </CardContent>
      <ReleaseHoldDialog
        confirming={confirming}
        busy={busyId !== null}
        onClose={closeDialog}
        onConfirm={() => confirming && void release(confirming)}
      />
    </Card>
  );
}
