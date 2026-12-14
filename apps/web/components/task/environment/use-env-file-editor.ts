"use client";

import { useState } from "react";
import { getWebSocketClient } from "@/lib/ws/connection";
import { editEnvFile } from "@/lib/ws/task-environment";
import type {
  EnvFile,
  EnvFileEntry,
  EnvFileErrorCode,
  EnvFileOp,
} from "@/lib/types/task-environment";

const POSIX_KEY = /^[A-Za-z_][A-Za-z0-9_]*$/;

export type EnvFileEditorTarget = {
  file: EnvFile;
  /** The edited entry; absent when adding a key. */
  entry?: EnvFileEntry;
};

/** Sends one edit against the listed file hash so a concurrent change is never overwritten. */
export async function submitEnvFileOps(
  sessionId: string,
  file: EnvFile,
  ops: EnvFileOp[],
): Promise<EnvFileErrorCode | null> {
  const client = getWebSocketClient();
  if (!client) return "unavailable";
  try {
    const result = await editEnvFile(client, sessionId, {
      ...(file.repository_name ? { repository_name: file.repository_name } : {}),
      path: file.path,
      expected_sha256: file.sha256 ?? "",
      ops,
    });
    return result.ok ? null : result.code;
  } catch {
    return "unavailable";
  }
}

/** Draft, shared-file confirmation, and save of one env file key. */
export function useEnvFileEditor(
  sessionId: string,
  target: EnvFileEditorTarget,
  onSaved: (file: EnvFile) => void,
) {
  const [key, setKey] = useState(target.entry?.key ?? "");
  const [value, setValue] = useState(target.entry?.value ?? "");
  const [confirming, setConfirming] = useState(false);
  const [errorCode, setErrorCode] = useState<EnvFileErrorCode | null>(null);
  const [busy, setBusy] = useState(false);
  const shared = target.file.kind === "shared";

  const submit = async (ops: EnvFileOp[]) => {
    if (shared && !confirming) {
      setConfirming(true);
      return;
    }
    setBusy(true);
    setErrorCode(null);
    const code = await submitEnvFileOps(sessionId, target.file, ops);
    setBusy(false);
    setConfirming(false);
    if (code) {
      setErrorCode(code);
      return;
    }
    onSaved(target.file);
  };

  const trimmedKey = key.trim();
  const keyValid = POSIX_KEY.test(trimmedKey);
  const ops = (): EnvFileOp[] => {
    const set: EnvFileOp = { op: "set", key: trimmedKey, value };
    const previous = target.entry?.key;
    return previous && previous !== trimmedKey ? [{ op: "remove", key: previous }, set] : [set];
  };

  return {
    key,
    value,
    confirming,
    errorCode,
    busy,
    keyValid,
    setKey: (next: string) => {
      setKey(next);
      setConfirming(false);
    },
    setValue: (next: string) => {
      setValue(next);
      setConfirming(false);
    },
    cancelConfirm: () => setConfirming(false),
    save: () => (keyValid ? submit(ops()) : setErrorCode("invalid_key")),
    remove: () => (target.entry ? submit([{ op: "remove", key: target.entry.key }]) : undefined),
  };
}
