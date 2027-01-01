import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import {
  ARCHIVED_DATA_TARGETS,
  type ArchivedDataAge,
  type ArchivedDataBackupChoice,
  type ArchivedDataPolicy,
  type ArchivedDataTargetName,
} from "@/lib/types/archived-data-retention";
import type { useArchivedDataRetention } from "./use-archived-data-retention";

export const maxArchivedDays = 3650;
export function validArchivedDays(age: ArchivedDataAge) {
  return Number.isInteger(age.days) && age.days >= 1 && age.days <= maxArchivedDays;
}
const serialize = (value: unknown) => JSON.stringify(value);

// needsArchivedBackupReview mirrors the server rule: a draft that enables any
// target needs a backup choice unless the saved policy is armed and the draft
// removes nothing sooner (no newly enabled target, no shorter enabled window).
export function needsArchivedBackupReview(
  draft: ArchivedDataPolicy | null,
  saved: ArchivedDataPolicy | undefined,
  armed: boolean,
) {
  if (!draft || !saved) return false;
  const enabled = ARCHIVED_DATA_TARGETS.filter((name) => draft[name].enabled);
  if (enabled.length === 0) return false;
  if (!armed) return true;
  return enabled.some(
    (name) => !saved[name].enabled || draft[name].age.days < saved[name].age.days,
  );
}

function invalidDraft(draft: ArchivedDataPolicy | null) {
  if (!draft) return true;
  return ARCHIVED_DATA_TARGETS.some((name) => !validArchivedDays(draft[name].age));
}

function acceptSavedDraft(
  current: ArchivedDataPolicy | null,
  submitted: ArchivedDataPolicy,
  saved: ArchivedDataPolicy,
) {
  if (!current || serialize(current) === serialize(submitted)) return saved;
  return { ...current, revision: saved.revision };
}

function validationKey(canEdit: boolean, invalid: boolean, needsChoice: boolean, choice: string) {
  if (!canEdit) return "system:archivedData.adminOnly";
  if (invalid) return "system:archivedData.invalidDays";
  if (needsChoice && !choice) return "system:archivedData.chooseBackup";
  return null;
}

function withTarget(
  current: ArchivedDataPolicy | null,
  name: ArchivedDataTargetName,
  patch: Partial<ArchivedDataPolicy[ArchivedDataTargetName]>,
  saved?: ArchivedDataPolicy,
) {
  if (!current) return current;
  const next = { ...current[name], ...patch };
  // Turning a target off must not be blocked by an unfinished window edit.
  if (patch.enabled === false && !validArchivedDays(next.age) && saved) next.age = saved[name].age;
  return { ...current, [name]: next };
}

export function useArchivedDataRetentionDraft(
  remote: ReturnType<typeof useArchivedDataRetention>,
  admin: boolean,
) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<ArchivedDataPolicy | null>(null);
  const [choice, setChoice] = useState<ArchivedDataBackupChoice | "">("");
  const saved = remote.status?.policy;
  const armed = Boolean(remote.status?.active);
  const baseline = useRef<ArchivedDataPolicy | null>(null);
  const scope = remote.captureScope();
  const scopeKey = JSON.stringify([scope.identityKey, scope.generation]);
  useLayoutEffect(() => {
    baseline.current = null;
    setDraft(null);
    setChoice("");
  }, [scopeKey]);
  useEffect(() => {
    if (!saved) return;
    setDraft((current) =>
      !current || serialize(current) === serialize(baseline.current) ? saved : current,
    );
    baseline.current = saved;
  }, [saved]);
  const changed = Boolean(draft && saved && serialize(draft) !== serialize(saved));
  // An unchanged draft whose preparation is still running waits for it instead
  // of asking for a second choice.
  const needsChoice =
    !(remote.preparing && !changed) && needsArchivedBackupReview(draft, saved, armed);
  // Enabled but unarmed targets (a failed or cancelled preparation) can be saved
  // again unchanged to retry with a new choice.
  const dirty = changed || (needsChoice && Boolean(choice));
  const invalid = invalidDraft(draft);
  const canEdit = admin && Boolean(remote.status?.supported);
  const validation = validationKey(canEdit, invalid, needsChoice, choice);
  const invalidReason = validation ? t(validation) : undefined;
  const ready = validation === null;
  const savePolicy = async (
    submitted: ArchivedDataPolicy,
    options?: { backupChoiceAttempt?: boolean; resetDraft?: boolean },
  ) => {
    const { backupChoiceAttempt, resetDraft } = options ?? {};
    const writerScope = remote.captureScope();
    const next = await remote.save(submitted, { backupChoiceAttempt });
    if (!remote.isCurrentScope(writerScope)) return next;
    setDraft((current) =>
      resetDraft ? next.policy : acceptSavedDraft(current, submitted, next.policy),
    );
    setChoice("");
    return next;
  };
  const resetDraft = (policy: ArchivedDataPolicy) => {
    baseline.current = policy;
    setDraft(policy);
    setChoice("");
  };
  useSettingsSaveContributor({
    id: "system:archived-data-retention",
    order: 27,
    revision: serialize({ draft, choice }),
    isDirty: dirty,
    canSave: ready && !remote.pending,
    invalidReason,
    save: async () => {
      if (!draft || !ready) return;
      const submitted = draft;
      await savePolicy(
        { ...submitted, ...(needsChoice && choice ? { backup_choice: choice } : {}) },
        { backupChoiceAttempt: needsChoice && choice === "backup" },
      );
    },
    discard: () => {
      if (saved) setDraft(saved);
      setChoice("");
      void remote.refresh();
    },
  });
  const setTargetEnabled = (name: ArchivedDataTargetName, enabled: boolean) =>
    setDraft((current) => withTarget(current, name, { enabled }, saved));
  const setTargetDays = (name: ArchivedDataTargetName, days: number) =>
    setDraft((current) => withTarget(current, name, { age: { days } }));
  return {
    draft,
    setTargetEnabled,
    setTargetDays,
    choice,
    setChoice,
    needsChoice,
    dirty,
    invalid,
    canEdit,
    invalidReason,
    savePolicy,
    resetDraft,
  };
}
