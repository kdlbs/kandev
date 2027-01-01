"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";

import { setNavigationBlocker, type NavigationIntent } from "@/lib/routing/navigation-guard";
import {
  type SettingsSaveErrorKind,
  type SettingsSavePlacement,
  type SettingsSaveStatus,
} from "./settings-floating-save";
import { SettingsSaveProviderBody } from "./settings-save-provider-view";
import {
  errorMessageFromUnknown,
  saveCompletionStatus,
  settlePendingNavigation,
  useSettingsBeforeUnloadGuard,
} from "./settings-save-provider-helpers";

export type SettingsSaveRevision = string | number;

export type SettingsInvalidField = {
  elementId: string;
  message: string;
};

// i18n-exempt: control-flow signal. The save coordinator matches this error by
// type to abandon a save silently; the message is never rendered.
export class SettingsSaveCancelledError extends Error {
  constructor(message = "Save cancelled") {
    super(message);
    this.name = "SettingsSaveCancelledError";
  }
}

/** Keeps a draft pending without cancelling saves for independent contributors. */
export class SettingsSaveDeferredError extends SettingsSaveCancelledError {}

export type SettingsSaveContributor = {
  id: string;
  order?: number;
  revision: SettingsSaveRevision;
  isDirty: boolean;
  /** True when a background autosave already persisted the exact revision. */
  autoSaved?: boolean;
  canSave?: boolean;
  invalidReason?: string;
  invalidFields?: SettingsInvalidField[];
  onInvalid?: () => void;
  /** The page shows this contributor's save error itself, so the save bar omits the cause. */
  ownsSaveError?: boolean;
  save: (revision: SettingsSaveRevision) => Promise<void> | void;
  discard: (revision?: SettingsSaveRevision) => Promise<void> | void;
};

type RegisteredContributor = {
  contributor: SettingsSaveContributor;
  registrationOrder: number;
};

export type Registry = {
  upsert: (contributor: SettingsSaveContributor) => void;
  unregister: (id: string) => void;
};

type DirtyScopeRegistry = {
  upsert: (id: string, isDirty: boolean) => void;
  unregister: (id: string) => void;
};

type SaveResult = {
  canLeave: boolean;
  failedIds: Set<string>;
};

const SettingsSaveRegistryContext = createContext<Registry | null>(null);
const SettingsDirtyScopeContext = createContext<DirtyScopeRegistry | null>(null);

export type SettingsContributorState = {
  id: string;
  isDirty: boolean;
  invalid: boolean;
  saveFailed: boolean;
};

export type SettingsSaveCoordinator = {
  contributorStates: readonly SettingsContributorState[];
  /** Save every dirty contributor. Respects each contributor's canSave;
   * returns canLeave=false when any contributor is invalid or fails. */
  saveAll: () => Promise<SaveResult>;
  status: SettingsSaveStatus;
  errorKind: SettingsSaveErrorKind | null;
  hasDirty: boolean;
  /** Reason why the first invalid dirty contributor cannot be saved, if any. */
  invalidReason: string | undefined;
  /** Cancel a navigation intent blocked by the dirty guard (the caller is
   * superseding it with its own navigation). */
  cancelPendingNavigation: () => void;
  clearSavedStatus: () => void;
  /** True while a runExclusive operation is in flight; saveAll refuses to start meanwhile. */
  exclusiveBusy: boolean;
  /** Runs fn only when no save and no other exclusive operation is in flight; null when refused. */
  runExclusive: <T>(fn: () => Promise<T>) => Promise<{ value: T } | null>;
};

const SettingsSaveCoordinatorContext = createContext<SettingsSaveCoordinator | null>(null);

export function SettingsSaveProvider({
  children,
  placement = "viewport",
}: {
  children: ReactNode;
  placement?: SettingsSavePlacement;
}) {
  const { t } = useTranslation();
  const { contributors, registry, dirtyContributors, refreshRegistry } = useContributorRegistry();
  const {
    status,
    errorKind,
    errorMessage,
    saveAll,
    clearSavedStatus,
    markError,
    failedContributorIds,
    exclusiveBusy,
    runExclusive,
  } = useSaveCoordinator(contributors, refreshRegistry);
  const hasDirty = dirtyContributors.length > 0;
  const hasNavigationRisk = dirtyContributors.some(({ contributor }) => !contributor.autoSaved);
  const invalidFieldCount = dirtyContributors.reduce(
    (count, { contributor }) => count + (contributor.invalidFields?.length ?? 0),
    0,
  );
  const firstInvalid = dirtyContributors.find(({ contributor }) =>
    isInvalidContributor(contributor),
  );
  const invalidReason = invalidFieldCount
    ? t("settings:invalidFieldsNeedAttention", { count: invalidFieldCount })
    : firstInvalid?.contributor.invalidReason;
  const hasInvalid = Boolean(firstInvalid);
  const firstRevealableInvalid = dirtyContributors.find(
    ({ contributor }) => contributor.invalidFields?.length || contributor.onInvalid,
  );
  const canRevealInvalid = Boolean(firstRevealableInvalid);
  const revealInvalid = () => {
    if (firstRevealableInvalid) revealInvalidContributor(firstRevealableInvalid.contributor);
  };
  const displayStatus = status === "saved" && hasDirty ? "dirty" : status;

  useEffect(() => {
    if (status !== "saved") return;
    const timeout = window.setTimeout(clearSavedStatus, 1500);
    return () => window.clearTimeout(timeout);
  }, [clearSavedStatus, status]);

  const {
    pendingNavigation,
    isDiscarding,
    handleSave,
    discardDirtyContributors,
    discardAndLeave,
    continueEditing,
  } = useSaveNavigationFlow({
    saveAll,
    contributors,
    markError,
    clearSavedStatus,
    refreshRegistry,
    hasDirty: hasNavigationRisk,
  });

  useSettingsBeforeUnloadGuard(hasNavigationRisk);

  return (
    <SettingsSaveProviderBody
      registryContext={SettingsSaveRegistryContext}
      coordinatorContext={SettingsSaveCoordinatorContext}
      registry={registry}
      coordinator={createCoordinatorSnapshot({
        contributors,
        failedContributorIds,
        saveAll,
        status,
        hasDirty,
        errorKind,
        invalidReason,
        continueEditing,
        clearSavedStatus,
        exclusiveBusy,
        runExclusive,
      })}
      placement={placement}
      hasInvalid={hasInvalid}
      canRevealInvalid={canRevealInvalid}
      displayStatus={displayStatus}
      errorKind={errorKind}
      errorMessage={errorMessage}
      dirtyContributorIds={dirtyContributors.map(({ contributor }) => contributor.id).join(",")}
      invalidReason={invalidReason}
      onRevealInvalid={revealInvalid}
      pendingNavigation={pendingNavigation}
      isDiscarding={isDiscarding}
      onSave={handleSave}
      onReset={discardDirtyContributors}
      onDiscardAndLeave={discardAndLeave}
      onContinueEditing={continueEditing}
    >
      {children}
    </SettingsSaveProviderBody>
  );
}

function createCoordinatorSnapshot({
  contributors,
  failedContributorIds,
  saveAll,
  status,
  hasDirty,
  errorKind,
  invalidReason,
  continueEditing,
  clearSavedStatus,
  exclusiveBusy,
  runExclusive,
}: {
  contributors: Map<string, RegisteredContributor>;
  failedContributorIds: ReadonlySet<string>;
  saveAll: () => Promise<SaveResult>;
  status: SettingsSaveStatus;
  hasDirty: boolean;
  errorKind: SettingsSaveErrorKind | null;
  invalidReason: string | undefined;
  continueEditing: () => void;
  clearSavedStatus: () => void;
  exclusiveBusy: boolean;
  runExclusive: SettingsSaveCoordinator["runExclusive"];
}): SettingsSaveCoordinator {
  return {
    contributorStates: [...contributors.values()].map(({ contributor }) => ({
      id: contributor.id,
      isDirty: contributor.isDirty,
      invalid: contributor.isDirty && isInvalidContributor(contributor),
      saveFailed: contributor.isDirty && failedContributorIds.has(contributor.id),
    })),
    saveAll,
    status,
    errorKind,
    hasDirty,
    invalidReason,
    cancelPendingNavigation: continueEditing,
    clearSavedStatus,
    exclusiveBusy,
    runExclusive,
  };
}

/**
 * Imperative handle on the shared settings save coordinator: save every dirty
 * contributor (across pages that register multiple contributors, e.g. the
 * profile editor and its MCP card) and learn whether the page can be left.
 * Requires SettingsSaveProvider.
 */
export function useSettingsSaveCoordinator(): SettingsSaveCoordinator {
  const coordinator = useContext(SettingsSaveCoordinatorContext);
  if (!coordinator) throw new Error("useSettingsSaveCoordinator requires SettingsSaveProvider");
  return coordinator;
}

/**
 * Owns the save/discard/continue actions and the dirty-navigation blocker:
 * registers the blocker while anything is dirty, saves and settles a pending
 * navigation intent, or discards the dirty contributors and leaves.
 */
function useSaveNavigationFlow({
  clearSavedStatus,
  saveAll,
  contributors,
  markError,
  refreshRegistry,
  hasDirty,
}: {
  clearSavedStatus: () => void;
  saveAll: () => Promise<SaveResult>;
  contributors: Map<string, RegisteredContributor>;
  markError: (kind: SettingsSaveErrorKind, message?: string) => void;
  refreshRegistry: () => void;
  hasDirty: boolean;
}) {
  const pendingNavigationRef = useRef<NavigationIntent | null>(null);
  const discardingRef = useRef(false);
  const [pendingNavigation, setPendingNavigation] = useState<NavigationIntent | null>(null);
  const [isDiscarding, setIsDiscarding] = useState(false);

  useEffect(() => {
    if (!hasDirty) return;
    return setNavigationBlocker((intent) => {
      pendingNavigationRef.current?.cancel();
      pendingNavigationRef.current = intent;
      setPendingNavigation(intent);
    });
  }, [hasDirty]);

  const handleSave = useCallback(async (): Promise<boolean> => {
    const result = await saveAll();
    if (!result.canLeave) return false;
    settlePendingNavigation(pendingNavigationRef, setPendingNavigation);
    return true;
  }, [saveAll]);

  const discardDirtyContributors = useCallback(async (): Promise<boolean> => {
    if (discardingRef.current) return false;
    discardingRef.current = true;
    setIsDiscarding(true);
    const submitted = snapshotDirtyContributors(contributors);
    let hasNewerChanges = false;
    try {
      for (const { contributor } of submitted) {
        if (!isCurrentRevision(contributors, contributor)) {
          hasNewerChanges = true;
          continue;
        }
        await contributor.discard(contributor.revision);
        hasNewerChanges ||= hasNewerRevision(contributors, contributor);
      }
      refreshRegistry();
      if (hasNewerChanges) return false;
      clearSavedStatus();
      settlePendingNavigation(pendingNavigationRef, setPendingNavigation);
      return true;
    } catch (error) {
      markError("reset", errorMessageFromUnknown(error));
      return false;
    } finally {
      discardingRef.current = false;
      setIsDiscarding(false);
    }
  }, [contributors, markError, refreshRegistry, clearSavedStatus]);

  const discardAndLeave = useCallback(async () => {
    await discardDirtyContributors();
  }, [discardDirtyContributors]);

  const continueEditing = useCallback(() => {
    const intent = pendingNavigationRef.current;
    pendingNavigationRef.current = null;
    setPendingNavigation(null);
    intent?.cancel();
  }, []);

  return {
    pendingNavigation,
    isDiscarding,
    handleSave,
    discardDirtyContributors,
    discardAndLeave,
    continueEditing,
  };
}

export function SettingsSaveDirtyScope({
  children,
}: {
  children: (isDirty: boolean) => ReactNode;
}) {
  const dirtyIdsRef = useRef(new Set<string>());
  const [, setVersion] = useState(0);
  const registry = useMemo<DirtyScopeRegistry>(
    () => ({
      upsert: (id, isDirty) => {
        const changed = isDirty ? !dirtyIdsRef.current.has(id) : dirtyIdsRef.current.has(id);
        if (!changed) return;
        if (isDirty) dirtyIdsRef.current.add(id);
        else dirtyIdsRef.current.delete(id);
        setVersion((version) => version + 1);
      },
      unregister: (id) => {
        if (dirtyIdsRef.current.delete(id)) setVersion((version) => version + 1);
      },
    }),
    [],
  );

  return (
    <SettingsDirtyScopeContext.Provider value={registry}>
      {children(dirtyIdsRef.current.size > 0)}
    </SettingsDirtyScopeContext.Provider>
  );
}

function useContributorRegistry() {
  const contributorsRef = useRef(new Map<string, RegisteredContributor>());
  const registrationOrderRef = useRef(0);
  const [, setRegistryVersion] = useState(0);
  const refreshRegistry = useCallback(() => setRegistryVersion((version) => version + 1), []);
  const registry = useMemo<Registry>(
    () => ({
      upsert: (contributor) => {
        const existing = contributorsRef.current.get(contributor.id);
        if (!existing) {
          registrationOrderRef.current += 1;
          contributorsRef.current.set(contributor.id, {
            contributor,
            registrationOrder: registrationOrderRef.current,
          });
          refreshRegistry();
          return;
        }
        const changed = hasObservableChange(existing.contributor, contributor);
        existing.contributor = contributor;
        if (changed) refreshRegistry();
      },
      unregister: (id) => {
        if (contributorsRef.current.delete(id)) refreshRegistry();
      },
    }),
    [refreshRegistry],
  );

  return {
    contributors: contributorsRef.current,
    registry,
    dirtyContributors: getDirtyContributors(contributorsRef.current),
    refreshRegistry,
  };
}

function useSaveCoordinator(
  contributors: Map<string, RegisteredContributor>,
  refreshRegistry: () => void,
) {
  const savingRef = useRef(false);
  const exclusiveRef = useRef(false);
  const [exclusiveBusy, setExclusiveBusy] = useState(false);
  const [failedContributorIds, setFailedContributorIds] = useState<ReadonlySet<string>>(new Set());
  const [status, setStatus] = useState<SettingsSaveStatus>("dirty");
  const [errorKind, setErrorKind] = useState<SettingsSaveErrorKind | null>(null);
  const [errorMessage, setErrorMessage] = useState<string>();
  const clearSavedStatus = useCallback(() => {
    setErrorKind(null);
    setErrorMessage(undefined);
    setStatus("dirty");
    setFailedContributorIds(new Set());
  }, []);
  const markError = useCallback((kind: SettingsSaveErrorKind, message?: string) => {
    setErrorKind(kind);
    setErrorMessage(message);
    setStatus("error");
  }, []);
  const saveAll = useCallback(async (): Promise<SaveResult> => {
    if (savingRef.current || exclusiveRef.current) {
      return { canLeave: false, failedIds: new Set() };
    }
    const submitted = snapshotDirtyContributors(contributors);
    const invalid = submitted.filter(({ contributor }) => isInvalidContributor(contributor));
    if (invalid.length > 0) {
      revealInvalidContributor(invalid[0].contributor);
      return { canLeave: false, failedIds: new Set() };
    }

    savingRef.current = true;
    setErrorKind(null);
    setErrorMessage(undefined);
    setStatus("saving");
    setFailedContributorIds(new Set());
    const { failedIds, firstErrorMessage, hasNewerChanges } = await saveSubmittedContributors(
      submitted,
      contributors,
    );

    savingRef.current = false;
    // Revalidate the whole registry before reporting canLeave: a contributor
    // that became dirty while the saves were in flight (e.g. the MCP card
    // edited during the profile save) is absent from the submitted snapshot
    // and would otherwise be skipped while the caller proceeds on stale data.
    // Compare by id: the registry replaces the contributor object on every
    // upsert, so an identity check would report submitted contributors as
    // newly dirty after any re-render and block save-and-leave.
    const submittedIds = new Set(submitted.map(({ contributor }) => contributor.id));
    const newlyDirty = getDirtyContributors(contributors).filter(
      ({ contributor }) => !submittedIds.has(contributor.id),
    );
    const completionStatus = saveCompletionStatus(failedIds, hasNewerChanges);
    setErrorKind(completionStatus === "error" ? "save" : null);
    setErrorMessage(completionStatus === "error" ? firstErrorMessage : undefined);
    setStatus(completionStatus);
    setFailedContributorIds(failedIds);
    refreshRegistry();
    return {
      canLeave: failedIds.size === 0 && !hasNewerChanges && newlyDirty.length === 0,
      failedIds,
    };
  }, [contributors, refreshRegistry]);

  const runExclusive = useCallback(async <T,>(fn: () => Promise<T>) => {
    if (savingRef.current || exclusiveRef.current) return null;
    exclusiveRef.current = true;
    setExclusiveBusy(true);
    try {
      return { value: await fn() };
    } finally {
      exclusiveRef.current = false;
      setExclusiveBusy(false);
    }
  }, []);

  return {
    status,
    errorKind,
    errorMessage,
    saveAll,
    clearSavedStatus,
    markError,
    failedContributorIds,
    exclusiveBusy,
    runExclusive,
  };
}

async function saveSubmittedContributors(
  submitted: RegisteredContributor[],
  contributors: Map<string, RegisteredContributor>,
) {
  const failedIds = new Set<string>();
  let firstErrorMessage: string | undefined;
  let hasNewerChanges = false;
  for (const { contributor } of submitted) {
    const currentContributor = contributors.get(contributor.id)?.contributor;
    if (currentContributor && isInvalidContributor(currentContributor)) {
      hasNewerChanges = true;
      revealInvalidContributor(currentContributor);
      continue;
    }
    try {
      await contributor.save(contributor.revision);
      hasNewerChanges ||= hasNewerRevision(contributors, contributor);
    } catch (error) {
      if (error instanceof SettingsSaveCancelledError) {
        hasNewerChanges = true;
        if (error instanceof SettingsSaveDeferredError) continue;
        break;
      }
      failedIds.add(contributor.id);
      if (!contributor.ownsSaveError) firstErrorMessage ??= errorMessageFromUnknown(error);
    }
  }
  return { failedIds, firstErrorMessage, hasNewerChanges };
}

export function useSettingsSaveContributor(contributor: SettingsSaveContributor): void {
  const registry = useContext(SettingsSaveRegistryContext);
  const dirtyScope = useContext(SettingsDirtyScopeContext);
  if (!registry) throw new Error("useSettingsSaveContributor requires SettingsSaveProvider");

  useLayoutEffect(() => {
    registry.upsert(contributor);
    dirtyScope?.upsert(contributor.id, contributor.isDirty);
  });

  useEffect(() => {
    return () => {
      registry.unregister(contributor.id);
      dirtyScope?.unregister(contributor.id);
    };
  }, [contributor.id, dirtyScope, registry]);
}

function getDirtyContributors(
  contributors: Map<string, RegisteredContributor>,
): RegisteredContributor[] {
  return [...contributors.values()]
    .filter(({ contributor }) => contributor.isDirty)
    .sort(compareContributors);
}

function snapshotDirtyContributors(
  contributors: Map<string, RegisteredContributor>,
): RegisteredContributor[] {
  return getDirtyContributors(contributors).map((entry) => ({ ...entry }));
}

function hasNewerRevision(
  contributors: Map<string, RegisteredContributor>,
  submitted: SettingsSaveContributor,
): boolean {
  const current = contributors.get(submitted.id)?.contributor;
  return Boolean(current && current.isDirty && !Object.is(current.revision, submitted.revision));
}

function isCurrentRevision(
  contributors: Map<string, RegisteredContributor>,
  submitted: SettingsSaveContributor,
): boolean {
  const current = contributors.get(submitted.id)?.contributor;
  return Boolean(current && Object.is(current.revision, submitted.revision));
}

function compareContributors(left: RegisteredContributor, right: RegisteredContributor): number {
  const orderDifference =
    (left.contributor.order ?? Number.MAX_SAFE_INTEGER) -
    (right.contributor.order ?? Number.MAX_SAFE_INTEGER);
  return orderDifference || left.registrationOrder - right.registrationOrder;
}

function hasObservableChange(
  previous: SettingsSaveContributor,
  current: SettingsSaveContributor,
): boolean {
  return (
    previous.isDirty !== current.isDirty ||
    previous.autoSaved !== current.autoSaved ||
    previous.canSave !== current.canSave ||
    previous.invalidReason !== current.invalidReason ||
    !sameInvalidFields(previous.invalidFields, current.invalidFields) ||
    previous.order !== current.order ||
    !Object.is(previous.revision, current.revision)
  );
}

function isInvalidContributor(contributor: SettingsSaveContributor): boolean {
  return contributor.canSave === false || Boolean(contributor.invalidFields?.length);
}

function sameInvalidFields(
  left: SettingsInvalidField[] | undefined,
  right: SettingsInvalidField[] | undefined,
): boolean {
  if (left === right) return true;
  if (!left || !right || left.length !== right.length) return false;
  return left.every(
    (field, index) =>
      field.elementId === right[index]?.elementId && field.message === right[index]?.message,
  );
}

const MAX_INVALID_FIELD_REVEAL_WAIT_MS = 1000;

function revealInvalidContributor(contributor: SettingsSaveContributor): void {
  contributor.onInvalid?.();
  const firstField = contributor.invalidFields?.[0];
  if (!firstField) return;
  if (focusInvalidField(firstField.elementId)) return;

  const observer = new MutationObserver(() => {
    if (!focusInvalidField(firstField.elementId)) return;
    observer.disconnect();
    window.clearTimeout(timeout);
  });
  const timeout = window.setTimeout(() => observer.disconnect(), MAX_INVALID_FIELD_REVEAL_WAIT_MS);
  observer.observe(document.documentElement, { attributes: true, childList: true, subtree: true });
}

function focusInvalidField(elementId: string): boolean {
  const element = document.getElementById(elementId);
  if (!(element instanceof HTMLElement) || !isSettingsTargetVisible(element)) return false;
  element.focus();
  element.scrollIntoView?.({ block: "center", inline: "nearest" });
  return true;
}

function isSettingsTargetVisible(element: HTMLElement): boolean {
  if (
    !element.isConnected ||
    element.closest('[hidden], [aria-hidden="true"], details:not([open])')
  ) {
    return false;
  }
  for (let ancestor: HTMLElement | null = element; ancestor; ancestor = ancestor.parentElement) {
    const style = window.getComputedStyle(ancestor);
    if (style.display === "none" || style.visibility === "hidden") return false;
  }
  return true;
}
