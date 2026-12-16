"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { ExecutorProfile } from "@/lib/types/http";
import {
  cloneLLMProxyBindings,
  llmProxyBindingsEqual,
  parseLLMProxyBindings,
  type LLMProxyBindingDraft,
  type LLMProxyBindingsDraft,
  type ParsedLLMProxyBindings,
} from "./llm-proxy-binding-draft";

export type LLMProxyBindingsWriteState = {
  bindings: LLMProxyBindingsDraft;
  baseline: LLMProxyBindingsDraft;
  storedRaw: string;
  storedPresent: boolean;
  invalid: boolean;
};

export type LLMProxyObservedConflict = {
  status: ParsedLLMProxyBindings["status"];
  bindings: LLMProxyBindingsDraft;
  raw: string;
  present: boolean;
};

function useBindingDocumentState(profile: ExecutorProfile, savingRef: { current: boolean }) {
  const configFingerprint = JSON.stringify(profile.config ?? {});
  const initial = useRef(parseLLMProxyBindings(profile.config));
  const [bindings, setBindingsState] = useState<LLMProxyBindingsDraft>(initial.current.bindings);
  const [baseline, setBaseline] = useState<LLMProxyBindingsDraft>(initial.current.bindings);
  const [storedRaw, setStoredRaw] = useState(initial.current.raw);
  const [storedPresent, setStoredPresent] = useState(initial.current.status !== "absent");
  const [invalid, setInvalid] = useState(initial.current.status === "invalid");
  const [conflict, setConflictState] = useState<LLMProxyObservedConflict | null>(null);
  const conflictRef = useRef<LLMProxyObservedConflict | null>(null);
  const bindingsRef = useRef(bindings);
  const baselineRef = useRef(baseline);
  const storedRawRef = useRef(storedRaw);
  const clearedInvalidRef = useRef(false);

  const replaceBindings = useCallback((next: LLMProxyBindingsDraft) => {
    bindingsRef.current = next;
    setBindingsState(next);
  }, []);
  const setBaselineValue = useCallback((next: LLMProxyBindingsDraft) => {
    baselineRef.current = next;
    setBaseline(next);
  }, []);
  const setStoredRawValue = useCallback((next: string) => {
    storedRawRef.current = next;
    setStoredRaw(next);
  }, []);
  const setConflict = useCallback((next: LLMProxyObservedConflict | null) => {
    conflictRef.current = next;
    setConflictState(next);
  }, []);
  const adoptParsed = useCallback(
    (parsed: ParsedLLMProxyBindings) => {
      setBaselineValue(parsed.bindings);
      replaceBindings(parsed.bindings);
      setStoredRawValue(parsed.raw);
      setStoredPresent(parsed.status !== "absent");
      setInvalid(parsed.status === "invalid");
      setConflict(null);
      clearedInvalidRef.current = false;
    },
    [replaceBindings, setBaselineValue, setStoredRawValue],
  );

  useEffect(() => {
    const next = parseLLMProxyBindings(profile.config);
    if (next.raw === storedRawRef.current) {
      if (conflictRef.current) setConflict(null);
      return;
    }
    const observed = conflictRef.current;
    if (observed && observed.raw !== next.raw) {
      setConflict({
        status: next.status,
        bindings: next.bindings,
        raw: next.raw,
        present: next.status !== "absent",
      });
      return;
    }
    if (observed) return;
    const pristine =
      !clearedInvalidRef.current && llmProxyBindingsEqual(bindingsRef.current, baselineRef.current);
    if (pristine && !savingRef.current) {
      adoptParsed(next);
      return;
    }
    if (llmProxyBindingsEqual(next.bindings, baselineRef.current)) {
      setStoredRawValue(next.raw);
      setStoredPresent(next.status !== "absent");
      return;
    }
    setConflict({
      status: next.status,
      bindings: next.bindings,
      raw: next.raw,
      present: next.status !== "absent",
    });
  }, [configFingerprint, adoptParsed, savingRef, setConflict, setStoredPresent, setStoredRawValue]);

  return {
    bindings,
    baseline,
    storedRaw,
    storedPresent,
    invalid,
    conflict,
    conflictRef,
    bindingsRef,
    baselineRef,
    replaceBindings,
    setBaselineValue,
    setStoredRawValue,
    setStoredPresent,
    setInvalid,
    setConflict,
    adoptParsed,
    storedRawRef,
    clearedInvalidRef,
  };
}

/**
 * Owns the per-agent proxy draft for an existing profile. A successful save
 * advances the acknowledged baseline from the request itself; refreshed server
 * state is adopted only for a pristine draft, and a conflicting observed update
 * is surfaced instead of silently replacing local edits.
 */
export function useLLMProxyBindingsState(profile: ExecutorProfile) {
  const savingRef = useRef(false);
  const doc = useBindingDocumentState(profile, savingRef);
  const beginSave = useCallback(() => {
    savingRef.current = true;
  }, []);
  const endSave = useCallback(() => {
    savingRef.current = false;
  }, []);

  const acknowledgeSave = useCallback(
    (config?: Record<string, string>) => {
      const parsed = parseLLMProxyBindings(config ?? {});
      const editedDuringRequest = !llmProxyBindingsEqual(doc.bindingsRef.current, parsed.bindings);
      doc.setBaselineValue(parsed.bindings);
      doc.setStoredRawValue(parsed.raw);
      doc.setStoredPresent(parsed.status !== "absent");
      doc.setInvalid(!editedDuringRequest && parsed.status === "invalid");
      const observed = doc.conflictRef.current;
      const keepConflict =
        observed !== null && !llmProxyBindingsEqual(observed.bindings, parsed.bindings);
      doc.setConflict(keepConflict ? observed : null);
      doc.clearedInvalidRef.current = false;
      savingRef.current = false;
      if (!editedDuringRequest && !keepConflict) doc.replaceBindings(parsed.bindings);
    },
    [doc],
  );

  const useObservedConflict = useCallback(() => {
    if (!doc.conflict) return;
    doc.setBaselineValue(doc.conflict.bindings);
    doc.replaceBindings(doc.conflict.bindings);
    doc.setStoredRawValue(doc.conflict.raw);
    doc.setStoredPresent(doc.conflict.present);
    doc.setInvalid(doc.conflict.status === "invalid");
    doc.setConflict(null);
    doc.clearedInvalidRef.current = false;
  }, [doc]);

  const keepLocalConflict = useCallback(() => {
    const observed = doc.conflict;
    if (!observed) return;
    doc.setBaselineValue(observed.bindings);
    doc.setStoredRawValue(observed.raw);
    doc.setStoredPresent(observed.present);
    doc.setConflict(null);
    doc.clearedInvalidRef.current = false;
  }, [doc]);

  const setBinding = useCallback(
    (agentId: string, binding: LLMProxyBindingDraft) => {
      const next = cloneLLMProxyBindings(doc.bindingsRef.current);
      next[agentId] = binding;
      doc.replaceBindings(next);
      doc.setInvalid(false);
    },
    [doc],
  );

  const removeBinding = useCallback(
    (agentId: string) => {
      const next = cloneLLMProxyBindings(doc.bindingsRef.current);
      delete next[agentId];
      doc.replaceBindings(next);
      doc.setInvalid(false);
    },
    [doc],
  );

  const clearAll = useCallback(() => {
    if (doc.invalid) doc.clearedInvalidRef.current = true;
    doc.replaceBindings({});
    doc.setInvalid(false);
  }, [doc]);

  const reset = useCallback(() => {
    const parsed = parseLLMProxyBindings(profile.config);
    doc.setBaselineValue(parsed.bindings);
    doc.replaceBindings(parsed.bindings);
    doc.setStoredRawValue(parsed.raw);
    doc.setStoredPresent(parsed.status !== "absent");
    doc.setInvalid(parsed.status === "invalid");
    doc.setConflict(null);
    doc.clearedInvalidRef.current = false;
  }, [doc, profile.config]);

  return {
    bindings: doc.bindings,
    baseline: doc.baseline,
    storedRaw: doc.storedRaw,
    storedPresent: doc.storedPresent,
    invalid: doc.invalid,
    conflict: doc.conflict,
    beginSave,
    endSave,
    acknowledgeSave,
    useObservedConflict,
    keepLocalConflict,
    setBinding,
    removeBinding,
    clearAll,
    reset,
  };
}
