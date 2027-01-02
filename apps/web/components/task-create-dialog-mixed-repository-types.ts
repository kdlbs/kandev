import type { DialogFormState } from "./task-create-dialog-types";

/** State required by the shared mixed workspace-source chips and picker. */
export type MixedRepositoryChipsState = Pick<
  DialogFormState,
  | "noRepository"
  | "setNoRepository"
  | "repositorySelections"
  | "repositories"
  | "remoteRepos"
  | "remoteProviderReadiness"
  | "setRemoteProviderReadiness"
  | "discoveredRepositories"
  | "currentLocalBranch"
  | "currentLocalBranchLoading"
  | "executorProfileId"
  | "branchesByUrl"
  | "prInfoByUrl"
  | "appendRepositorySelection"
  | "appendFolderSelection"
  | "addRepository"
  | "addRemoteRepo"
  | "removeRepository"
  | "removeRemoteRepo"
  | "updateRepository"
  | "updateRemoteRepo"
  | "setWorkspacePath"
  | "clearRepositorySelections"
  | "setUseRemote"
>;
