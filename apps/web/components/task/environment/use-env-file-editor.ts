"use client";

import { useState } from "react";
import { getWebSocketClient } from "@/lib/ws/connection";
import { editEnvFile } from "@/lib/ws/task-environment";
import { envFileEntryOps, envFileKeyTaken } from "./env-file-ops";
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
      expected_kind: file.kind,
      ...(file.link_target ? { expected_link_target: file.link_target } : {}),
      ...(file.target_id ? { expected_target_id: file.target_id } : {}),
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
  // Ops awaiting confirmation on a shared file; Confirm sends exactly these.
  const [pendingOps, setPendingOps] = useState<EnvFileOp[] | null>(null);
  const [errorCode, setErrorCode] = useState<EnvFileErrorCode | null>(null);
  const [busy, setBusy] = useState(false);
  const shared = target.file.kind === "shared";

  const send = async (ops: EnvFileOp[]) => {
    setBusy(true);
    setErrorCode(null);
    const code = await submitEnvFileOps(sessionId, target.file, ops);
    setBusy(false);
    setPendingOps(null);
    if (code) {
      setErrorCode(code);
      return;
    }
    onSaved(target.file);
  };

  const submit = (ops: EnvFileOp[]) => {
    if (!shared) return send(ops);
    setPendingOps(ops);
    return undefined;
  };

  const trimmedKey = key.trim();
  const keyValid = POSIX_KEY.test(trimmedKey);
  const previousKey = target.entry?.key;
  const save = () => {
    if (!keyValid) return setErrorCode("invalid_key");
    if (envFileKeyTaken(target.file, previousKey, trimmedKey)) return setErrorCode("key_exists");
    return submit(envFileEntryOps(previousKey, trimmedKey, value));
  };

  return {
    key,
    value,
    confirming: pendingOps !== null,
    errorCode,
    busy,
    keyValid,
    setKey: (next: string) => {
      setKey(next);
      setPendingOps(null);
    },
    setValue: (next: string) => {
      setValue(next);
      setPendingOps(null);
    },
    cancelConfirm: () => setPendingOps(null),
    confirm: () => (pendingOps ? send(pendingOps) : undefined),
    save,
    remove: () => (target.entry ? submit([{ op: "remove", key: target.entry.key }]) : undefined),
  };
}
