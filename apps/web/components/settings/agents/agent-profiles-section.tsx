"use client";

import { useRef, useState, type RefObject, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconCopy, IconGripVertical, IconTrash } from "@tabler/icons-react";
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  pointerWithin,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { profileDragAccessibility } from "@/lib/settings/profile-drag-accessibility";
import { reorderIds } from "@/lib/settings/agent-profile-order";
import { Button } from "@kandev/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import Link from "@/components/routing/app-link";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import {
  AgentProfileDeleteConfirmation,
  AgentProfileDeleteConflictDialog,
} from "@/components/settings/agent-profile-delete-dialog";
import { useAgentProfileDelete } from "@/hooks/domains/settings/use-agent-profile-delete";
import { ProfileDuplicateDialog } from "@/components/settings/profile-duplicate-dialog";
import { useApplyProfileDuplicate } from "@/hooks/domains/settings/use-profile-duplicate";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useConfirmationBoundary } from "@/components/confirmation/mobile-action-confirmation";
import { classifyAgentProfileFallback } from "@/lib/agent-profile-fallback";
import type { Agent, AgentProfile } from "@/lib/types/http";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { CURSOR_AGENT_NAME, grokMigrationHref } from "@/components/settings/grok-profile-migration";

function profileHref(agentName: string, profileId: string): string {
  return `/settings/agents/${encodeURIComponent(agentName)}/profiles/${encodeURIComponent(profileId)}`;
}

/**
 * An agent's profiles inside its group card on the Agents page: one divided
 * row per profile. The group header already names the agent and owns its
 * action, so the rows carry no agent branding. `addAction` is the quiet
 * last line that creates or sets up a profile.
 */
export function AgentProfilesSubList({
  savedAgent,
  agentName,
  canManage,
  onReorder,
  addAction,
}: {
  savedAgent: Agent | undefined;
  agentName: string;
  canManage: boolean;
  onReorder: (agentId: string, profileIds: string[]) => void;
  addAction?: ReactNode;
}) {
  const hasProfiles = Boolean(savedAgent && savedAgent.profiles.length > 0);
  if (!hasProfiles && !addAction) return null;
  return (
    <div className="border-t border-border/70" data-testid={`agent-profiles-${agentName}`}>
      {hasProfiles && savedAgent && (
        <ProfileRows savedAgent={savedAgent} canManage={canManage} onReorder={onReorder} />
      )}
      {addAction && (
        <div className={hasProfiles ? "border-t border-border/70" : undefined}>{addAction}</div>
      )}
    </div>
  );
}

function ProfileRows({
  savedAgent,
  canManage,
  onReorder,
}: {
  savedAgent: Agent;
  canManage: boolean;
  onReorder: (agentId: string, profileIds: string[]) => void;
}) {
  const { t } = useTranslation();
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const canReorder = savedAgent.profiles.length > 1;
  if (!canManage) {
    return (
      <div className="divide-y divide-border/70">
        {savedAgent.profiles.map((profile) => (
          <ProfileRow key={profile.id} agent={savedAgent} profile={profile} />
        ))}
      </div>
    );
  }
  return (
    <DndContext
      accessibility={profileDragAccessibility(savedAgent.profiles, t)}
      sensors={sensors}
      collisionDetection={(args) =>
        args.pointerCoordinates ? pointerWithin(args) : closestCenter(args)
      }
      onDragEnd={(event: DragEndEvent) => {
        if (!canReorder || !event.over || event.active.id === event.over.id) return;
        onReorder(
          savedAgent.id,
          reorderIds(
            savedAgent.profiles.map((profile) => profile.id),
            String(event.active.id),
            String(event.over.id),
          ),
        );
      }}
    >
      <SortableContext
        items={savedAgent.profiles.map((profile) => profile.id)}
        strategy={verticalListSortingStrategy}
      >
        <div className="divide-y divide-border/70">
          {savedAgent.profiles.map((profile) => (
            <SortableProfileRow
              key={profile.id}
              agent={savedAgent}
              profile={profile}
              canReorder={canReorder}
            />
          ))}
        </div>
      </SortableContext>
    </DndContext>
  );
}

function SortableProfileRow({
  agent,
  profile,
  canReorder,
}: {
  agent: Agent;
  profile: AgentProfile;
  canReorder: boolean;
}) {
  const { t } = useTranslation();
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: profile.id, disabled: !canReorder });
  return (
    <div
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={isDragging ? "relative z-20 bg-background opacity-70" : undefined}
    >
      <ProfileRow
        agent={agent}
        profile={profile}
        dragHandle={
          canReorder ? (
            <button
              ref={setActivatorNodeRef}
              type="button"
              className={controlSizingClassName(
                "icon",
                "relative z-10 flex shrink-0 cursor-pointer touch-none items-center justify-center rounded-md text-muted-foreground hover:bg-muted",
              )}
              data-testid="agent-profile-drag-handle"
              {...attributes}
              {...listeners}
              aria-label={t("agents:dragProfile", { name: profile.name })}
              aria-roledescription={t("agents:profileSortable")}
            >
              <IconGripVertical className="h-4 w-4" aria-hidden="true" />
            </button>
          ) : undefined
        }
      />
    </div>
  );
}

/** The per-profile actions (duplicate, delete), inline with touch-sized hitboxes. */
function ProfileRowActions({
  profile,
  deleteAnchorRef,
  onDuplicate,
  onConfirmDelete,
  duplicateDisabled,
}: {
  profile: AgentProfile;
  deleteAnchorRef: RefObject<HTMLButtonElement | null>;
  onDuplicate: () => void;
  onConfirmDelete: () => void;
  duplicateDisabled: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-1" data-testid={`profile-actions-inline-${profile.id}`}>
      {profile.kind !== "dynamic" && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className={settingsActionClassName("cursor-pointer")}
              data-testid={`duplicate-profile-inline-${profile.id}`}
              disabled={duplicateDisabled}
              onClick={onDuplicate}
              aria-label={t("agents:duplicate")}
            >
              <IconCopy className="h-4 w-4" aria-hidden="true" />
            </Button>
          </TooltipTrigger>
          <TooltipContent side="top">{t("agents:duplicate")}</TooltipContent>
        </Tooltip>
      )}
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            ref={deleteAnchorRef}
            type="button"
            variant="ghost"
            size="icon"
            className={settingsActionClassName(
              "cursor-pointer text-destructive hover:text-destructive",
            )}
            data-testid={`delete-profile-inline-${profile.id}`}
            onClick={onConfirmDelete}
            aria-label={t("agents:delete")}
          >
            <IconTrash className="h-4 w-4" aria-hidden="true" />
          </Button>
        </TooltipTrigger>
        <TooltipContent side="top">{t("agents:delete")}</TooltipContent>
      </Tooltip>
    </div>
  );
}

function CreateGrokProfileAction({ profile, href }: { profile: AgentProfile; href: string }) {
  const { t } = useTranslation();
  return (
    <Button
      asChild
      variant="outline"
      className={settingsActionClassName("relative z-10 mt-1 cursor-pointer")}
    >
      <Link href={href} data-testid={`create-grok-profile-${profile.id}`}>
        {t("agents:grokCreateFromCursor")}
      </Link>
    </Button>
  );
}

type Translate = ReturnType<typeof useTranslation>["t"];

/**
 * The quiet one-line summary: model, fallback policy, mode and disabled state,
 * joined in that order and only where the profile has them.
 */
function profileSummary(profile: AgentProfile, t: Translate) {
  const fallbackState = classifyAgentProfileFallback(profile);
  let fallbackLabel = t("agents:fallbackNone");
  if (fallbackState.kind === "exact") {
    fallbackLabel = t("agents:fallbackExact");
  } else if (fallbackState.kind === "next") {
    fallbackLabel = t("agents:fallbackNext");
  } else if (fallbackState.kind === "model") {
    fallbackLabel = t("agents:fallbackModel", { model: fallbackState.model });
  }
  return [
    profile.model,
    fallbackLabel,
    profile.mode,
    profile.enabled === false ? t("sidebar:disabledBadge") : null,
  ]
    .filter(Boolean)
    .join(", ");
}

type ProfileRowCardProps = {
  profile: AgentProfile;
  href: string;
  canManage: boolean;
  deleteAnchorRef: RefObject<HTMLButtonElement | null>;
  onDuplicate: () => void;
  onConfirmDelete: () => void;
  confirmationProps: Parameters<typeof AgentProfileDeleteConfirmation>[0];
  duplicateDisabled: boolean;
  dragHandle?: ReactNode;
  migrationHref?: string;
  summary: string;
};

function ProfileRowCard({
  profile,
  href,
  canManage,
  deleteAnchorRef,
  onDuplicate,
  onConfirmDelete,
  confirmationProps,
  duplicateDisabled,
  dragHandle,
  migrationHref,
  summary,
}: ProfileRowCardProps) {
  return (
    // The row is indented past the agent logo so its name lines up with the agent name.
    <div
      className="relative flex items-center gap-2 py-2.5 pl-9 pr-3"
      data-testid="agent-profile-row"
      data-profile-id={profile.id}
    >
      {/* Whole-row link as an overlay — the action buttons sit above it (z-10). */}
      <Link
        href={href}
        aria-label={profile.name}
        className="absolute inset-0"
        data-testid="agent-profile-row-link"
      />
      <div className="min-w-0 flex-1">
        <span className="block truncate text-sm font-medium">{profile.name}</span>
        {summary && (
          <span
            className="block break-words text-xs text-muted-foreground"
            data-testid="agent-profile-summary"
          >
            {summary}
          </span>
        )}
        {migrationHref && <CreateGrokProfileAction profile={profile} href={migrationHref} />}
      </div>
      <div className="relative z-10 flex shrink-0 items-center gap-1">
        {dragHandle}
        {canManage && (
          <ProfileRowActions
            profile={profile}
            deleteAnchorRef={deleteAnchorRef}
            onDuplicate={onDuplicate}
            onConfirmDelete={onConfirmDelete}
            duplicateDisabled={duplicateDisabled}
          />
        )}
      </div>
      <div className="relative z-10">
        <AgentProfileDeleteConfirmation {...confirmationProps} />
      </div>
    </div>
  );
}

/** The Duplicate dialog of one row; the list stays open and focuses the copy. */
function useRowDuplicate(agent: Agent) {
  const applyDuplicate = useApplyProfileDuplicate();
  const [state, setState] = useState({ session: 0, open: false });
  const copyId = useRef<string | null>(null);
  const open = () => {
    copyId.current = null;
    setState((current) => ({ session: current.session + 1, open: true }));
  };
  const dialog =
    state.session > 0
      ? {
          session: state.session,
          open: state.open,
          agent,
          onOpenChange: (next: boolean) => setState((current) => ({ ...current, open: next })),
          onDuplicated: (created: AgentProfile) => {
            copyId.current = created.id;
            applyDuplicate(agent, created);
          },
          getReturnFocus: () =>
            copyId.current
              ? document.querySelector<HTMLElement>(
                  `[data-profile-id="${copyId.current}"] [data-testid="agent-profile-row-link"]`,
                )
              : null,
        }
      : null;
  return { open, dialog };
}

/** One saved profile as a fully clickable row — shared by the Agents index and the agent page. */
export function ProfileRow({
  agent,
  profile,
  dragHandle,
}: {
  agent: Agent;
  profile: AgentProfile;
  dragHandle?: ReactNode;
}) {
  const canManage = useIsAdmin();
  const { toast } = useToast();
  const { t } = useTranslation();
  const { isFinePointer } = useResponsiveBreakpoint();
  const duplicate = useRowDuplicate(agent);
  const deleteAnchorRef = useRef<HTMLButtonElement>(null);
  const store = useAppStoreApi();
  const setSettingsAgents = useAppStore((state) => state.setSettingsAgents);
  const setAgentProfiles = useAppStore((state) => state.setAgentProfiles);
  const nativeCodexAvailable = useAppStore((state) => state.features?.codexAppServer ?? false);
  const deleteState = useAgentProfileDelete({
    profileId: profile.id,
    onDeleted: () => {
      // Read the store at write time so overlapping deletes cannot resurrect each other.
      const nextAgents = store.getState().settingsAgents.items.map((item) => ({
        ...item,
        profiles: item.profiles.filter((saved) => saved.id !== profile.id),
      }));
      setSettingsAgents(nextAgents);
      // Filtering preserves selector order and profiles absent from Settings agents.
      setAgentProfiles(
        store.getState().agentProfiles.items.filter((item) => item.id !== profile.id),
      );
      store.getState().bumpAgentProfilesVersion();
    },
    toast,
  });
  const confirmOpen = deleteState.showDeleteConfirm;
  const setConfirmOpen = deleteState.setShowDeleteConfirm;
  useConfirmationBoundary(confirmOpen, profile.id, setConfirmOpen);
  const href = profileHref(agent.name, profile.id);
  const closeDeleteConfirmation = () => {
    setConfirmOpen(false);
    queueMicrotask(() => deleteAnchorRef.current?.focus());
  };
  const handleDelete = async () => {
    const outcome = await deleteState.handleDeleteProfile();
    if (outcome !== "conflict") closeDeleteConfirmation();
  };
  const confirmationProps = {
    profileId: profile.id,
    profileName: profile.name,
    open: confirmOpen,
    isFinePointer,
    anchorRef: deleteAnchorRef,
    onOpenChange: setConfirmOpen,
    onCancel: closeDeleteConfirmation,
    onConfirm: () => void handleDelete(),
  };
  return (
    <>
      <ProfileRowCard
        profile={profile}
        href={href}
        canManage={canManage}
        deleteAnchorRef={deleteAnchorRef}
        onDuplicate={duplicate.open}
        onConfirmDelete={deleteState.requestDelete}
        confirmationProps={confirmationProps}
        duplicateDisabled={agent.name === "codex-app-server" && !nativeCodexAvailable}
        dragHandle={dragHandle}
        migrationHref={
          canManage && agent.name === CURSOR_AGENT_NAME ? grokMigrationHref(profile.id) : undefined
        }
        summary={profileSummary(profile, t)}
      />
      {duplicate.dialog && (
        <ProfileDuplicateDialog
          {...duplicate.dialog}
          key={duplicate.dialog.session}
          source={profile}
        />
      )}
      {deleteState.conflict ? (
        <AgentProfileDeleteConflictDialog
          conflict={deleteState.conflict}
          profileName={profile.name}
          onOpenChange={(open) => {
            if (!open) {
              if (deleteState.isBusy) return;
              deleteState.clearConflict();
              closeDeleteConfirmation();
            }
          }}
          onConfirm={deleteState.handleConflictConfirm}
          isBusy={deleteState.isBusy}
          archiveProgress={deleteState.archiveProgress}
          failedTaskIds={deleteState.failedTaskIds}
        />
      ) : null}
    </>
  );
}
