"use client";

import { useCallback, useEffect, useState } from "react";
import { ApiError } from "@/lib/api/client";
import {
  checkSsoRecovery,
  clearSsoLinkGrants,
  createSsoDraft,
  listSsoBindings,
  listSsoLinks,
  reapproveSsoBinding,
  recoverSsoBindingWrite,
  retireSsoBinding,
  revokeSsoLink,
  updateSsoPolicy,
  type SsoBinding,
  type SsoControlLink,
  type SsoDraftPayload,
  type SsoPolicyPayload,
} from "@/lib/api/domains/auth-api";

export function ssoApiErrorStatus(error: unknown): number | null {
  return error instanceof ApiError ? error.status : null;
}

export function ssoApiErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof ApiError && error.message) return error.message;
  return fallback;
}

export function useSsoSettings() {
  const [bindings, setBindings] = useState<SsoBinding[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const reload = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const response = await listSsoBindings();
      setBindings(response.bindings ?? []);
    } catch (error) {
      setLoadError(ssoApiErrorMessage(error, "load"));
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    void reload();
  }, [reload]);
  const replaceBinding = useCallback((updated: SsoBinding) => {
    setBindings((current) => {
      if (!current.some((binding) => binding.id === updated.id)) {
        return [...current, updated].sort((a, b) => a.id.localeCompare(b.id));
      }
      return current.map((binding) => (binding.id === updated.id ? updated : binding));
    });
  }, []);
  const actions = useSsoBindingActions(replaceBinding);
  const linkActions = useSsoLinkActions();
  return { bindings, loading, loadError, reload, replaceBinding, ...actions, ...linkActions };
}

function useSsoBindingActions(replaceBinding: (binding: SsoBinding) => void) {
  const [busy, setBusy] = useState(false);
  const run = useCallback(async <T>(action: () => Promise<T>) => {
    setBusy(true);
    try {
      return { ok: true as const, value: await action() };
    } catch (error) {
      return { ok: false as const, error };
    } finally {
      setBusy(false);
    }
  }, []);
  const savePolicy = useCallback(
    async (bindingId: string, payload: SsoPolicyPayload) => {
      const result = await run(() => updateSsoPolicy(bindingId, payload));
      if (result.ok) {
        replaceBinding(result.value.binding);
        return { ok: true as const, binding: result.value.binding };
      }
      return { ok: false as const, error: result.error };
    },
    [replaceBinding, run],
  );
  const reapprove = useCallback(
    async (
      bindingId: string,
      payload: {
        revision: number;
        password: string;
        coverage_sha256: string;
        coverage_confirmed: boolean;
      },
    ) => {
      const result = await run(() => reapproveSsoBinding(bindingId, payload));
      if (result.ok) {
        replaceBinding(result.value.binding);
        return { ok: true as const, binding: result.value.binding };
      }
      return { ok: false as const, error: result.error };
    },
    [replaceBinding, run],
  );
  const createDraft = useCallback(
    async (payload: SsoDraftPayload) => {
      const result = await run(() => createSsoDraft(payload));
      if (result.ok) {
        replaceBinding(result.value.binding);
        return { ok: true as const, binding: result.value.binding };
      }
      return { ok: false as const, error: result.error };
    },
    [replaceBinding, run],
  );
  const checkRecovery = useCallback(
    async (bindingId: string, password: string) => {
      const result = await run(() => checkSsoRecovery(bindingId, password));
      return result.ok ? { ok: true as const, result: result.value } : result;
    },
    [run],
  );
  const retireBinding = useCallback(
    async (bindingId: string, revision: number, password: string) => {
      const result = await run(() => retireSsoBinding(bindingId, revision, password));
      if (result.ok) {
        replaceBinding(result.value.binding);
        return { ok: true as const, binding: result.value.binding };
      }
      return { ok: false as const, error: result.error };
    },
    [replaceBinding, run],
  );
  const recoverWrite = useCallback(
    async (bindingId: string, revision: number, password: string) => {
      const result = await run(() => recoverSsoBindingWrite(bindingId, revision, password));
      if (result.ok) {
        replaceBinding(result.value.binding);
        return { ok: true as const, binding: result.value.binding };
      }
      return { ok: false as const, error: result.error };
    },
    [replaceBinding, run],
  );
  return { busy, savePolicy, reapprove, createDraft, checkRecovery, retireBinding, recoverWrite };
}

function useSsoLinkActions() {
  const [busy, setBusy] = useState(false);
  const loadLinks = useCallback(async (bindingId: string): Promise<SsoControlLink[]> => {
    const response = await listSsoLinks(bindingId);
    return response.links ?? [];
  }, []);
  const mutate = useCallback(async (action: () => Promise<SsoControlLink>) => {
    setBusy(true);
    try {
      const link = await action();
      return { ok: true as const, link };
    } catch (error) {
      return { ok: false as const, error };
    } finally {
      setBusy(false);
    }
  }, []);
  const revokeLink = useCallback(
    (bindingId: string, linkId: string, password: string) =>
      mutate(() => revokeSsoLink(bindingId, linkId, password).then((r) => r.link)),
    [mutate],
  );
  const clearLinkGrants = useCallback(
    (bindingId: string, linkId: string, password: string) =>
      mutate(() => clearSsoLinkGrants(bindingId, linkId, password).then((r) => r.link)),
    [mutate],
  );
  return { linkBusy: busy, loadLinks, revokeLink, clearLinkGrants };
}
