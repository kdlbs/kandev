"use client";

import { useEffect, useState } from "react";
import type { useTranslation } from "react-i18next";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRevisionInput,
} from "@/lib/api/domains/environment-setup-api";
import type { Repository } from "@/lib/types/http";
import { environmentSetupErrorMessage } from "@/lib/settings/environment-setup-errors";
import {
  repositoryBranch,
  useEnvironmentSetupWorkspaces,
  useWorkspaceRepositories,
} from "./environment-setup-options";
import type { RepositoryRow, SecretRow } from "./setup-script-editor-fields";

type SetupTranslator = ReturnType<typeof useTranslation>["t"];

function initialRows(revision?: EnvironmentSetupRevision | null): RepositoryRow[] {
  return (revision?.repositories ?? [])
    .filter((repository) => !repository.removed)
    .map((repository) => ({
      repository_id: repository.repository_id,
      base_branch: repository.base_branch ?? "",
      script: repository.script ?? "",
      check_command: repository.check_command ?? "",
      name: repository.repository_name,
    }));
}

export function useScriptEditorWorkspace(open: boolean, initialId: string | undefined) {
  const workspaces = useEnvironmentSetupWorkspaces(open);
  const [workspaceId, setWorkspaceId] = useState("");
  const [repositoryToAdd, setRepositoryToAdd] = useState("");
  const { repositories: availableRepositories } = useWorkspaceRepositories(
    workspaceId || null,
    open,
  );
  useEffect(() => {
    if (!open) return;
    setWorkspaceId(workspaces[0]?.id ?? "");
    setRepositoryToAdd("");
    // Reset the editor only when it opens or switches revision.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, initialId]);
  useEffect(() => {
    if (!open || workspaceId) return;
    if (workspaces[0]?.id) setWorkspaceId(workspaces[0].id);
  }, [open, workspaceId, workspaces]);
  const changeWorkspace = (value: string) => {
    setWorkspaceId(value);
    setRepositoryToAdd("");
  };
  return {
    workspaces,
    workspaceId,
    changeWorkspace,
    availableRepositories,
    repositoryToAdd,
    setRepositoryToAdd,
  };
}

export function useScriptEditorContent({
  open,
  initial,
  onSave,
  onOpenChange,
  t,
}: {
  open: boolean;
  initial?: EnvironmentSetupRevision | null;
  onSave: (input: EnvironmentSetupRevisionInput) => Promise<void>;
  onOpenChange: (open: boolean) => void;
  t: SetupTranslator;
}) {
  const [sharedScript, setSharedScript] = useState("");
  const [repositories, setRepositories] = useState<RepositoryRow[]>([]);
  const [requiredSecrets, setRequiredSecrets] = useState<SecretRow[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!open) return;
    setSharedScript(initial?.shared_script ?? "");
    setRepositories(initialRows(initial));
    setRequiredSecrets(
      (initial?.required_secrets ?? []).map((secret) => ({
        key: secret.key,
        purpose: secret.purpose,
      })),
    );
    setBusy(false);
    setError(null);
    // Reset the editor only when it opens; catalogue refresh must not overwrite edits.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, initial?.id]);
  const canSave =
    sharedScript.trim() !== "" || repositories.some((row) => row.script.trim() !== "");
  const addRepository = (repository: Repository) => {
    setRepositories((prev) => [
      ...prev,
      {
        repository_id: repository.id,
        base_branch: repositoryBranch(repository),
        script: "",
        check_command: "",
        name: repository.name,
      },
    ]);
  };
  const updateRepository = (index: number, patch: Partial<RepositoryRow>) => {
    setRepositories((prev) =>
      prev.map((row, rowIndex) => (rowIndex === index ? { ...row, ...patch } : row)),
    );
  };
  const removeRepository = (index: number) => {
    setRepositories((prev) => prev.filter((_, rowIndex) => rowIndex !== index));
  };
  const submit = async () => {
    if (!canSave) return;
    setBusy(true);
    setError(null);
    try {
      await onSave({
        shared_script: sharedScript,
        repositories: repositories.map((row) => ({
          repository_id: row.repository_id,
          base_branch: row.base_branch,
          script: row.script,
          check_command: row.check_command,
        })),
        required_secrets: requiredSecrets
          .filter((row) => row.key.trim() !== "" || row.purpose.trim() !== "")
          .map((row) => ({ key: row.key.trim(), purpose: row.purpose.trim() })),
        summary: "",
      });
      onOpenChange(false);
    } catch (err) {
      setError(environmentSetupErrorMessage(err, t));
    } finally {
      setBusy(false);
    }
  };
  return {
    sharedScript,
    setSharedScript,
    repositories,
    addRepository,
    updateRepository,
    removeRepository,
    requiredSecrets,
    setRequiredSecrets,
    busy,
    error,
    canSave,
    submit,
  };
}
