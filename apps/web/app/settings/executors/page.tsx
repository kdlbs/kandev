"use client";

import { useId, useState, useMemo } from "react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useRouter } from "@/lib/routing/client-router";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import Link from "@/components/routing/app-link";
import { SSH_CONNECTIONS_SETTINGS_HREF } from "@/lib/settings/ssh-connection-settings-routes";
import { IconPlus, IconTrash, IconChevronRight, IconChevronDown } from "@tabler/icons-react";
import { useExecutorAvailability } from "@/hooks/domains/system/use-executor-policy";
import { EXECUTOR_POLICY_SETTINGS_HREF } from "@/lib/settings-discovery/catalog/executors";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Separator } from "@kandev/ui/separator";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { useAppStore } from "@/components/state-provider";
import { deleteExecutorProfile } from "@/lib/api/domains/settings-api";
import { EXECUTOR_ICON_MAP, getExecutorLabel } from "@/lib/executor-icons";
import type { Executor, ExecutorProfile } from "@/lib/types/http";
import { KubernetesReadOnlyNotice } from "@/components/settings/kubernetes-read-only-notice";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsGroup } from "@/components/settings/settings-group";
import { SettingsStatusDot } from "@/components/settings/settings-status-dot";
import { executorProfileSummary } from "@/lib/settings/executor-profile-summary";
import { cn } from "@/lib/utils";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { executorProfileSettingsPath } from "@/lib/settings/executor-settings-routes";
import { ExecutorProfilesCard } from "@/components/settings/executor-profiles-card";
import { useEnvironmentSetup } from "@/components/settings/environment-setup/use-environment-setup";
import { executorProfileSetupStatus } from "@/components/settings/executor-profile-setup-status";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";

type ProfileWithExecutor = ExecutorProfile & {
  executor_type: string;
  executor_name: string;
  parent_executor_id: string;
};

function useAllProfiles(): ProfileWithExecutor[] {
  const executors = useAppStore((state) => state.executors.items);
  return useMemo(
    () =>
      executors.flatMap((e: Executor) =>
        (e.profiles ?? []).map((p) => ({
          ...p,
          executor_type: e.type,
          executor_name: e.name,
          parent_executor_id: e.id,
        })),
      ),
    [executors],
  );
}

const DefaultIcon = EXECUTOR_ICON_MAP.local;

// `type` is the persisted executor enum and is also the create route's path
// segment — never copy. `brandLabel` is a brand/protocol name rendered
// verbatim; every other label and description travels as a catalog key and
// resolves at render. These sentences are imperative and deliberately differ
// from the third-person ones the create and edit headers show; they are not
// twins of `executors:description*` and must not be folded into them.
type ExecutorTypeCard = {
  type: string;
  labelKey?: string;
  brandLabel?: string;
  descriptionKey: string;
};

const EXECUTOR_TYPES: readonly ExecutorTypeCard[] = [
  {
    type: "local",
    labelKey: "executors:typeLocal",
    descriptionKey: "executors:hubDescriptionLocal",
  },
  {
    type: "worktree",
    labelKey: "executors:typeWorktree",
    descriptionKey: "executors:hubDescriptionWorktree",
  },
  {
    type: "local_docker",
    brandLabel: "Docker",
    descriptionKey: "executors:hubDescriptionDocker",
  },
  {
    type: "sprites",
    brandLabel: "Sprites.dev",
    descriptionKey: "executors:hubDescriptionSprites",
  },
  {
    type: "remote_docker",
    labelKey: "executors:remoteDocker",
    descriptionKey: "executors:hubDescriptionRemoteDocker",
  },
  { type: "ssh", brandLabel: "SSH", descriptionKey: "executors:hubDescriptionSsh" },
  {
    type: "k8s",
    labelKey: "executors:typeKubernetes",
    descriptionKey: "executors:hubDescriptionKubernetes",
  },
];

function ExecutorIconBadge({ type }: { type: string }) {
  const Icon = EXECUTOR_ICON_MAP[type] ?? DefaultIcon;
  return (
    <div className="rounded-md bg-muted p-2">
      <Icon className="h-4 w-4" />
    </div>
  );
}

const ROW_LINK_CLASS =
  "flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-3 py-3 outline-none focus-visible:ring-2 focus-visible:ring-ring";

function ProfileRow({
  profile,
  onDelete,
  canDelete,
}: {
  profile: ProfileWithExecutor;
  onDelete: (id: string) => void;
  canDelete: boolean;
}) {
  const { t } = useTranslation();
  const summary = executorProfileSummary(
    profile.executor_type,
    profile,
    getExecutorLabel(profile.executor_type),
    t,
  );
  return (
    <div
      className="flex min-w-0 items-center gap-2"
      data-testid={`executor-profile-card-${profile.id}`}
    >
      <Link href={executorProfileSettingsPath(profile.id)} className={cn("group", ROW_LINK_CLASS)}>
        <span className="flex min-w-0 flex-1 flex-col gap-1 md:flex-row md:items-center md:gap-3">
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm font-medium group-hover:underline">
              {profile.name}
            </span>
            <span className="block truncate text-xs text-muted-foreground">{summary}</span>
          </span>
          <ProfileSetupStatus profile={profile} />
        </span>
        <IconChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden />
      </Link>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className={controlSizingClassName("icon", "shrink-0 cursor-pointer text-muted-foreground")}
        disabled={!canDelete}
        aria-label={t("executors:deleteProfile")}
        onClick={() => onDelete(profile.id)}
      >
        <IconTrash className="size-3.5" aria-hidden />
      </Button>
    </div>
  );
}

const REMOTE_TYPES = new Set([
  "local_docker",
  "remote_docker",
  "sprites",
  "ssh",
  "k8s",
  "mock_remote",
]);

const SETUP_STATUS = {
  "needs-attention": { key: "executors:environmentSetupStatusNeedsAttention", tone: "attention" },
  "setting-up": { key: "executors:environmentSetupStatusSettingUp", tone: "progress" },
  "set-up": { key: "executors:profileStatusSetUp", tone: "success" },
} as const;

function ProfileSetupStatus({ profile }: { profile: ProfileWithExecutor }) {
  const { t } = useTranslation();
  const setup = useEnvironmentSetup(profile.id, REMOTE_TYPES.has(profile.executor_type));
  const status = executorProfileSetupStatus(setup.loaded, setup.snapshot);
  if (!status) return null;
  const { key, tone } = SETUP_STATUS[status];
  return (
    <SettingsStatusDot tone={tone} className="shrink-0">
      {t(key)}
    </SettingsStatusDot>
  );
}

function ProfileTypeOption({ execType }: { execType: ExecutorTypeCard }) {
  const { t } = useTranslation();
  return (
    <span className="flex min-w-0 flex-col items-start gap-0.5">
      <span className="font-medium">{execType.brandLabel ?? t(execType.labelKey as string)}</span>
      <span className="text-xs font-normal text-muted-foreground">
        {t(execType.descriptionKey)}
      </span>
    </span>
  );
}

function NewProfileMenu({ canManageKubernetes }: { canManageKubernetes: boolean }) {
  const { t } = useTranslation();
  const router = useRouter();
  const { isMobile } = useResponsiveBreakpoint();
  const [open, setOpen] = useState(false);
  const choose = (type: string) => {
    setOpen(false);
    router.push(`/settings/executors/new/${type}`);
  };
  const trigger = (
    <Button
      type="button"
      variant="default"
      className={settingsActionClassName("cursor-pointer max-md:w-fit")}
      aria-haspopup={isMobile ? "dialog" : "menu"}
      aria-expanded={open}
      data-testid="new-profile-menu-trigger"
      onClick={isMobile ? () => setOpen(true) : undefined}
    >
      <IconPlus className="mr-1 size-4" aria-hidden />
      {t("executors:newProfile")}
      <IconChevronDown className="ml-1 size-4" aria-hidden />
    </Button>
  );
  if (isMobile) {
    return (
      <>
        {trigger}
        <Drawer open={open} onOpenChange={setOpen}>
          <DrawerContent className="max-h-[85vh] overflow-y-auto">
            <DrawerHeader>
              <DrawerTitle>{t("executors:newProfile")}</DrawerTitle>
              <DrawerDescription>{t("executors:chooseAnExecutorTypeToRun")}</DrawerDescription>
            </DrawerHeader>
            <div className="space-y-1 px-4 pb-6">
              {EXECUTOR_TYPES.map((execType) => {
                const disabled = execType.type === "k8s" && !canManageKubernetes;
                return (
                  <Button
                    type="button"
                    variant="ghost"
                    key={execType.type}
                    disabled={disabled}
                    className="h-auto min-h-11 w-full justify-start whitespace-normal py-2 text-left"
                    onClick={() => choose(execType.type)}
                    data-testid={`new-profile-type-${execType.type}`}
                  >
                    <ExecutorIconBadge type={execType.type} />
                    <ProfileTypeOption execType={execType} />
                  </Button>
                );
              })}
            </div>
          </DrawerContent>
        </Drawer>
      </>
    );
  }
  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>{trigger}</DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-80">
        {EXECUTOR_TYPES.map((execType) => (
          <DropdownMenuItem
            key={execType.type}
            disabled={execType.type === "k8s" && !canManageKubernetes}
            className="min-h-11 cursor-pointer"
            onSelect={() => choose(execType.type)}
            data-testid={`new-profile-type-${execType.type}`}
          >
            <ExecutorIconBadge type={execType.type} />
            <ProfileTypeOption execType={execType} />
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function DeleteProfileDialog({
  profileName,
  open,
  onOpenChange,
  onDelete,
  deleting,
}: {
  profileName: string | undefined;
  open: boolean;
  onOpenChange: (v: boolean) => void;
  onDelete: () => void;
  deleting: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("executors:deleteProfile")}</DialogTitle>
          <DialogDescription>
            {t("executors:deleteProfileConfirm", { name: profileName ?? "" })}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("common:cancel")}
          </Button>
          <Button
            variant="destructive"
            onClick={onDelete}
            disabled={deleting}
            className={settingsActionClassName("cursor-pointer")}
          >
            {deleting ? t("executors:deleting") : t("executors:delete")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function ExecutorsHeader({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <SettingsPageHeader
      title={t("common:executors")}
      description={t("executors:hubSummary")}
      actions={children}
    />
  );
}

function SharedSettingsGroup() {
  const { t } = useTranslation();
  const canManagePolicy = useExecutorAvailability()?.can_manage;
  const sshConnections = useFeature("sshConnectionManager");
  const admin = useIsAdmin();
  const showConnections = sshConnections && admin;
  if (!canManagePolicy && !showConnections) return null;
  return (
    <SettingsGroup title={t("executors:sharedSettings")} contentClassName="py-0">
      {showConnections && (
        <SharedSettingsLink
          href={SSH_CONNECTIONS_SETTINGS_HREF}
          title={t("settings:sshManager.title")}
          description={t("executors:sharedSshDescription")}
        />
      )}
      {canManagePolicy && (
        <SharedSettingsLink
          href={EXECUTOR_POLICY_SETTINGS_HREF}
          title={t("system:executorPolicyTitle")}
          description={t("executors:sharedPolicyDescription")}
          testId="executor-policy-link"
        />
      )}
    </SettingsGroup>
  );
}

function SharedSettingsLink({
  href,
  title,
  description,
  testId,
}: {
  href: string;
  title: string;
  description: string;
  testId?: string;
}) {
  const descriptionId = useId();
  return (
    <Link
      href={href}
      aria-label={title}
      aria-describedby={descriptionId}
      data-testid={testId}
      className={cn("group", ROW_LINK_CLASS)}
    >
      <span className="min-w-0 flex-1">
        <span className="block text-sm font-medium group-hover:underline">{title}</span>
        <span id={descriptionId} className="block text-xs text-muted-foreground">
          {description}
        </span>
      </span>
      <IconChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden />
    </Link>
  );
}

export default function ExecutorsHubPage() {
  const { t } = useTranslation();
  const allProfiles = useAllProfiles();
  const executors = useAppStore((state) => state.executors.items);
  const setExecutors = useAppStore((state) => state.setExecutors);
  const role = useAppStore((state) => state.auth.user?.role);
  const canManageKubernetes = role === undefined || role === "admin";
  const pluginExecutors = executors.filter((executor) => executor.type === "plugin_remote");
  const builtInProfiles = allProfiles.filter(
    (profile) => profile.executor_type !== "plugin_remote",
  );
  const [deleteProfileId, setDeleteProfileId] = useState<string | null>(null);
  const [deleting, setDeleting] = useState(false);

  const profileToDelete = deleteProfileId
    ? allProfiles.find((p) => p.id === deleteProfileId)
    : null;

  const handleDelete = async () => {
    if (!profileToDelete) return;
    if (profileToDelete.executor_type === "k8s" && !canManageKubernetes) return;
    setDeleting(true);
    try {
      await deleteExecutorProfile(profileToDelete.parent_executor_id, profileToDelete.id);
      setExecutors(
        executors.map((e: Executor) =>
          e.id === profileToDelete.parent_executor_id
            ? { ...e, profiles: (e.profiles ?? []).filter((p) => p.id !== profileToDelete.id) }
            : e,
        ),
      );
      setDeleteProfileId(null);
    } finally {
      setDeleting(false);
    }
  };

  return (
    <div className="space-y-8">
      <ExecutorsHeader>
        <NewProfileMenu canManageKubernetes={canManageKubernetes} />
      </ExecutorsHeader>
      <Separator />
      {!canManageKubernetes && <KubernetesReadOnlyNotice />}
      {builtInProfiles.length > 0 && (
        <SettingsGroup title={t("executors:profiles")} contentClassName="py-0">
          {builtInProfiles.map((profile) => (
            <ProfileRow
              key={profile.id}
              profile={profile}
              onDelete={setDeleteProfileId}
              canDelete={profile.executor_type !== "k8s" || canManageKubernetes}
            />
          ))}
        </SettingsGroup>
      )}
      {pluginExecutors.length > 0 && (
        <SettingsGroup
          title={t("executors:pluginProviders")}
          contentClassName="space-y-4 divide-y-0"
        >
          <div className="space-y-4">
            {pluginExecutors.map((executor) => (
              <ExecutorProfilesCard
                key={executor.id}
                executorId={executor.id}
                profiles={executor.profiles ?? []}
              />
            ))}
          </div>
        </SettingsGroup>
      )}
      <SharedSettingsGroup />
      <DeleteProfileDialog
        profileName={profileToDelete?.name}
        open={Boolean(deleteProfileId)}
        onOpenChange={() => setDeleteProfileId(null)}
        onDelete={handleDelete}
        deleting={deleting}
      />
    </div>
  );
}
