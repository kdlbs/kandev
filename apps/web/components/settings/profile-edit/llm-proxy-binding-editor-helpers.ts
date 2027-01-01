import type { LLMProxyRoute, LLMProxySecretHandle } from "@/lib/api/domains/llm-proxy-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import {
  LLM_PROXY_MODE_A2,
  createLLMProxyCredential,
  type LLMProxyBindingDraft,
  type LLMProxyCredentialDraft,
  type LLMProxyCredentialSource,
  type LLMProxyMode,
} from "./llm-proxy-binding-draft";

export const WORKSPACE_GLOBAL = "__global__";

export type EditorRow = LLMProxyCredentialDraft & { groupIndex: number };

export function personalSecrets(items: SecretListItem[]): SecretListItem[] {
  return items.filter((item) => item.owner_kind !== "workspace" && item.has_value);
}

export function selectableRouteGroups(
  adapterRoutes: string[][],
  routes: Map<string, LLMProxyRoute>,
): string[][] {
  return adapterRoutes
    .map((group) => group.filter((routeId) => routes.has(routeId)))
    .filter((group) => group.length > 0);
}

export function initialEditorWorkspace(
  binding: LLMProxyBindingDraft | undefined,
  activeWorkspaceId: string | undefined,
  workspaces: Array<{ id: string }>,
): string {
  if (!binding) return activeWorkspaceId || workspaces[0]?.id || WORKSPACE_GLOBAL;
  const credential = binding.credentials[0];
  if (credential?.source === "handle" || credential?.workspaceId) {
    return credential.workspaceId;
  }
  return WORKSPACE_GLOBAL;
}

export function initialRows(
  binding: LLMProxyBindingDraft | undefined,
  groups: string[][],
  routes: Map<string, LLMProxyRoute>,
): EditorRow[] {
  if (binding) {
    return binding.credentials.map((credential) => ({
      ...credential,
      groupIndex: groups.findIndex((group) => group.includes(credential.routeId)),
    }));
  }
  const firstRoute = groups[0]?.[0] ? routes.get(groups[0][0]) : undefined;
  return firstRoute ? [{ ...createLLMProxyCredential(firstRoute), groupIndex: 0 }] : [];
}

/** Builds the complete binding document from the editor rows. */
export function buildLLMProxyBindingFromRows(
  mode: LLMProxyMode,
  source: LLMProxyCredentialSource,
  workspaceId: string,
  rows: EditorRow[],
): LLMProxyBindingDraft {
  return {
    mode: source === "handle" ? LLM_PROXY_MODE_A2 : mode,
    credentials: rows.map((row) => ({
      routeId: row.routeId,
      authKind: row.authKind,
      source,
      secretId: source === "secret" ? row.secretId : "",
      handleId: source === "handle" ? row.handleId : "",
      workspaceId: workspaceId === WORKSPACE_GLOBAL ? "" : workspaceId,
    })),
  };
}

export function referencedCredentialsAvailable(
  binding: LLMProxyBindingDraft,
  secrets: SecretListItem[],
  handles: LLMProxySecretHandle[],
): boolean {
  const secretIds = new Set(secrets.map((secret) => secret.id));
  return binding.credentials.every((credential) => {
    if (credential.source === "secret") return secretIds.has(credential.secretId);
    return handles.some(
      (handle) =>
        handle.id === credential.handleId &&
        handle.route_id === credential.routeId &&
        handle.auth_kind === credential.authKind &&
        handle.workspace_id === credential.workspaceId,
    );
  });
}

export function availableSecretsFor(
  workspaceId: string,
  globalSecrets: SecretListItem[],
  scopedSecrets: SecretListItem[],
): SecretListItem[] {
  return workspaceId === WORKSPACE_GLOBAL
    ? personalSecrets(globalSecrets)
    : personalSecrets(scopedSecrets);
}

export function nextGroupIndex(groups: string[][], rows: EditorRow[]): number {
  const used = new Set<number>();
  for (const row of rows) {
    const index = groups.findIndex((group) => group.includes(row.routeId));
    if (index >= 0) used.add(index);
  }
  return groups.findIndex((_, index) => !used.has(index));
}

/** Clears workspace-scoped references while keeping Global secret choices. */
export function rowsAfterWorkspaceChange(
  rows: EditorRow[],
  globalSecretIds: Set<string>,
): EditorRow[] {
  return rows.map((row) => ({
    ...row,
    secretId: globalSecretIds.has(row.secretId) ? row.secretId : "",
    handleId: "",
  }));
}

export function routesForGroup(
  groups: string[][],
  routes: Map<string, LLMProxyRoute>,
  row: EditorRow,
): string[] {
  const route = routes.get(row.routeId);
  return groups[row.groupIndex] ?? (route ? [route.route_id] : []);
}
