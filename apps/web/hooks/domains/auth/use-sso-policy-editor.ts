"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { SsoBinding, SsoControlLink } from "@/lib/api/domains/auth-api";
import type { SsoRoleRule } from "@/lib/api/domains/auth-api";
import {
  changedGroups,
  draftFromBinding,
  draftRequiredGroups,
  normalizeGroupList,
  policyPayload,
  validatePolicyDraft,
  type SsoPolicyDraft,
  type SsoPolicyDraftErrors,
} from "@/components/settings/sso/sso-policy-utils";

type SaveResult = { ok: true; binding: SsoBinding } | { ok: false; error?: unknown };
type ActionResult = { ok: boolean; error?: unknown };

export type SsoPolicyEditorProps = {
  binding: SsoBinding;
  busy: boolean;
  onSave: (bindingId: string, payload: ReturnType<typeof policyPayload>) => Promise<SaveResult>;
  onReapprove: (
    bindingId: string,
    payload: {
      revision: number;
      password: string;
      coverage_sha256: string;
      coverage_confirmed: boolean;
    },
  ) => Promise<SaveResult>;
  onCheckRecovery: (
    bindingId: string,
    password: string,
  ) => Promise<{ ok: boolean; result?: unknown; error?: unknown }>;
  loadLinks: (bindingId: string) => Promise<SsoControlLink[]>;
  onRevokeLink: (bindingId: string, linkId: string, password: string) => Promise<ActionResult>;
  onClearGrants: (bindingId: string, linkId: string, password: string) => Promise<ActionResult>;
  onRetire: (bindingId: string, revision: number, password: string) => Promise<ActionResult>;
  onReloadBinding: (bindingId: string) => Promise<SsoBinding | null>;
};

function errorStatus(error: unknown): number | null {
  if (error && typeof error === "object" && "status" in error) {
    return Number((error as { status?: unknown }).status);
  }
  return null;
}

function useDraftState(binding: SsoBinding) {
  const [serverBinding, setServerBinding] = useState(binding);
  const [baseRevision, setBaseRevision] = useState(binding.revision);
  const [enabled, setEnabled] = useState(binding.enabled);
  const [draft, setDraft] = useState<SsoPolicyDraft>(() => draftFromBinding(binding));
  const [password, setPassword] = useState("");
  const [errors, setErrors] = useState<SsoPolicyDraftErrors>({});
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  const [conflict, setConflict] = useState<SsoBinding | null>(null);
  const appliedRef = useRef({ id: binding.id, revision: binding.revision });
  const preserveDraftRef = useRef(false);
  const setPreserveDraft = useCallback((value: boolean) => {
    preserveDraftRef.current = value;
  }, []);
  const applyBinding = useCallback((next: SsoBinding, updateDraft: boolean) => {
    setServerBinding(next);
    setBaseRevision(next.revision);
    appliedRef.current = { id: next.id, revision: next.revision };
    if (updateDraft) {
      setEnabled(next.enabled);
      setDraft(draftFromBinding(next));
    }
    setConflict(null);
  }, []);
  useEffect(() => {
    const applied = appliedRef.current;
    const sameRevision = applied.id === binding.id && applied.revision === binding.revision;
    const preserveUpgrade =
      preserveDraftRef.current && applied.id === binding.id && binding.revision > applied.revision;
    preserveDraftRef.current = false;
    applyBinding(binding, !(sameRevision || preserveUpgrade));
  }, [binding, applyBinding]);
  return {
    serverBinding,
    setServerBinding,
    baseRevision,
    setBaseRevision,
    enabled,
    setEnabled,
    draft,
    setDraft,
    password,
    setPassword,
    errors,
    setErrors,
    error,
    setError,
    status,
    setStatus,
    conflict,
    setConflict,
    applyBinding,
    setPreserveDraft,
  };
}

function useDerivedState(serverBinding: SsoBinding, draft: SsoPolicyDraft, binding: SsoBinding) {
  const requiredGroups = useMemo(() => draftRequiredGroups(draft), [draft]);
  const changes = useMemo(
    () => changedGroups(normalizeGroupList(serverBinding.required_groups), requiredGroups),
    [requiredGroups, serverBinding.required_groups],
  );
  const hasGroupChanges = changes.added.length > 0 || changes.removed.length > 0;
  const latestBinding = binding;
  return {
    requiredGroups,
    changes,
    hasGroupChanges,
    isLive: serverBinding.enabled,
    needsCoverage: !latestBinding.coverage_approved || latestBinding.suspended,
  };
}

function useRuleEditing(
  setDraft: React.Dispatch<React.SetStateAction<SsoPolicyDraft>>,
  setErrors: React.Dispatch<React.SetStateAction<SsoPolicyDraftErrors>>,
  setStatus: React.Dispatch<React.SetStateAction<string | null>>,
) {
  const [editing, setEditing] = useState<{ open: boolean; rule: SsoRoleRule | null }>({
    open: false,
    rule: null,
  });
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  const onOpen = useCallback((rule: SsoRoleRule | null, trigger: HTMLButtonElement | null) => {
    triggerRef.current = trigger;
    setEditing({ open: true, rule });
  }, []);
  const onCancel = useCallback(() => {
    setEditing({ open: false, rule: null });
    requestAnimationFrame(() => (triggerRef.current ?? addRef.current)?.focus());
  }, []);
  const onDone = useCallback(
    (rule: SsoRoleRule) => {
      setDraft((current) => {
        const index = current.unitRules.findIndex((candidate) => candidate.id === rule.id);
        const unitRules = [...current.unitRules];
        if (index >= 0) unitRules[index] = rule;
        else unitRules.push(rule);
        return { ...current, unitRules };
      });
      setErrors({});
      setStatus(null);
      setEditing({ open: false, rule: null });
      requestAnimationFrame(() => triggerRef.current?.focus());
    },
    [setDraft, setErrors, setStatus],
  );
  const onRemove = useCallback(
    (id: string) => {
      setDraft((current) => ({
        ...current,
        unitRules: current.unitRules.filter((rule) => rule.id !== id),
      }));
      setStatus(null);
    },
    [setDraft, setStatus],
  );
  return { editing, onOpen, onCancel, onDone, onRemove };
}

type ActionParams = SsoPolicyEditorProps & {
  state: ReturnType<typeof useDraftState>;
  derived: ReturnType<typeof useDerivedState>;
};

type PolicyDraftState = ReturnType<typeof useDraftState>;

function validatePolicyInput(state: PolicyDraftState, t: (key: string) => string): boolean {
  const checked = validatePolicyDraft(state.draft);
  if (checked.firstInvalidId) {
    const { admissionGroups, adminGroups, unitRules } = checked.errors;
    state.setErrors({
      admissionGroups: admissionGroups && t(admissionGroups),
      adminGroups: adminGroups && t(adminGroups),
      unitRules: unitRules && t(unitRules),
    });
    document.getElementById(checked.firstInvalidId)?.focus();
    return false;
  }
  if (!state.password) {
    state.setErrors({ password: t("settings:ssoErrorPasswordRequired") });
    document.getElementById("sso-policy-password")?.focus();
    return false;
  }
  return true;
}

function usePolicyActions({
  binding,
  onSave,
  onReapprove,
  onReloadBinding,
  state,
  derived,
}: ActionParams) {
  const { t } = useTranslation();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const savingRef = useRef(false);
  const validate = useCallback(() => validatePolicyInput(state, t), [state, t]);
  const performSave = useCallback(async () => {
    if (savingRef.current) return;
    savingRef.current = true;
    setConfirmOpen(false);
    const submitted = state.password;
    state.setPassword("");
    const result = await onSave(
      state.serverBinding.id,
      policyPayload(state.draft, state.baseRevision, submitted, state.enabled),
    );
    savingRef.current = false;
    if (result.ok) {
      state.applyBinding(result.binding, true);
      state.setErrors({});
      state.setStatus(t("settings:ssoPolicySaved"));
      return;
    }
    if (errorStatus(result.error) === 409) {
      const latest = await onReloadBinding(state.serverBinding.id);
      state.setConflict(latest);
      state.setError(t("settings:ssoConflictDescription"));
      return;
    }
    if (errorStatus(result.error) === 400) {
      state.setErrors({ policy: t("settings:ssoErrorPolicyInvalid") });
      document.getElementById("sso-admission-domains")?.focus();
      return;
    }
    state.setError(t("settings:ssoActionFailed"));
  }, [onReloadBinding, onSave, state, t]);
  const requestSave = useCallback(() => {
    state.setError(null);
    state.setStatus(null);
    if (!validate()) return;
    if (derived.isLive) setConfirmOpen(true);
    else void performSave();
  }, [derived.isLive, performSave, state, validate]);
  const keepEdits = useCallback(() => {
    if (!state.conflict) return;
    state.applyBinding(state.conflict, false);
    state.setStatus(t("settings:ssoConflictKept"));
    requestAnimationFrame(() => document.getElementById("sso-policy-password")?.focus());
  }, [state, t]);
  const discardEdits = useCallback(() => {
    if (!state.conflict) return;
    state.applyBinding(state.conflict, true);
    state.setPassword("");
    state.setStatus(t("settings:ssoConflictDiscarded"));
  }, [state, t]);
  const approveCoverage = useCallback(
    async (approvalPassword: string) => {
      state.setError(null);
      state.setStatus(null);
      state.setPreserveDraft(true);
      const result = await onReapprove(binding.id, {
        revision: state.baseRevision,
        password: approvalPassword,
        coverage_sha256: state.serverBinding.required_groups_sha256,
        coverage_confirmed: true,
      });
      if (result.ok) {
        state.applyBinding(result.binding, false);
        state.setPreserveDraft(false);
        return { ok: true, binding: result.binding };
      }
      state.setPreserveDraft(false);
      if (errorStatus(result.error) === 409) {
        state.setConflict(await onReloadBinding(binding.id));
        state.setError(t("settings:ssoConflictDescription"));
        return { ok: false };
      }
      state.setError(t("settings:ssoErrorCoverageFailed"));
      return { ok: false };
    },
    [binding.id, onReapprove, onReloadBinding, state, t],
  );
  return {
    confirmOpen,
    setConfirmOpen,
    requestSave,
    performSave,
    keepEdits,
    discardEdits,
    approveCoverage,
  };
}

export function useSsoPolicyEditor(props: SsoPolicyEditorProps) {
  const state = useDraftState(props.binding);
  const viewBinding = state.conflict ?? state.serverBinding;
  const derived = useDerivedState(state.serverBinding, state.draft, viewBinding);
  const rules = useRuleEditing(state.setDraft, state.setErrors, state.setStatus);
  const actions = usePolicyActions({ ...props, state, derived });
  return { ...props, ...state, ...derived, ...rules, ...actions, viewBinding };
}
