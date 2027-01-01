export type FileTreeNode = {
  name: string;
  path: string;
  is_dir: boolean;
  size?: number;
  is_symlink?: boolean;
  /** Git ignores this entry. Present only when the read asked for ignored entries. */
  is_ignored?: boolean;
  /** Client marker: Git could not classify this entry in the latest read. */
  ignore_unknown?: boolean;
  children?: FileTreeNode[];
};

export type FileTreeResponse = {
  request_id?: string;
  root: FileTreeNode;
  ignore_status_failed?: string[];
  error?: string;
};

export type FileContentResponse = {
  request_id?: string;
  path: string;
  content: string;
  size: number;
  is_binary?: boolean;
  resolved_path?: string;
  error?: string;
};

export type FileSearchResult = {
  repository_name?: string;
  /** Task-root-relative path accepted by the workspace file APIs. */
  path: string;
};

export type FileSearchResponse = {
  files: string[];
  /** Structured results for repository-aware consumers. */
  results?: FileSearchResult[];
  ignored_truncated?: boolean;
  error?: string;
};

export type ContentSearchMatchRange = {
  /** Inclusive UTF-16 offset into `preview`. */
  start: number;
  /** Exclusive UTF-16 offset into `preview`. */
  end: number;
};

export type WorkspaceContentSearchResult = {
  repository_name: string;
  path: string;
  line: number;
  column: number;
  preview: string;
  match_ranges: ContentSearchMatchRange[];
};

export type WorkspaceContentSearchResponse = {
  results: WorkspaceContentSearchResult[];
  error?: string;
};

export type WorkspaceRootFile = {
  path: string;
  size: number;
  modified_at: string;
};

export type WorkspaceRootDestination = {
  repository_name: string;
  path: string;
};

export type WorkspaceRootFilesResponse = {
  supported: boolean;
  files: WorkspaceRootFile[];
  truncated: boolean;
  destinations: WorkspaceRootDestination[];
  error?: string;
};

export type FileChangeEvent = {
  timestamp: string;
  path: string;
  operation: "create" | "write" | "remove" | "rename" | "chmod" | "refresh";
  session_id: string;
  task_id: string;
  agent_id: string;
  // Set for multi-repo task roots so the frontend can scope refreshes to the right repo branch.
  repository_name?: string;
};

export type FileChangeNotificationPayload = {
  session_id: string;
  changes: FileChangeEvent[];
};

export type OpenFileTab = {
  /** No editor body was loaded; use the host preview admission flow. */
  previewOnly?: boolean;
  /** The file is above the editor read limit; no content was loaded. */
  tooLarge?: { size: number };
  resolvedPath?: string;
  path: string;
  name: string;
  repo?: string;
  content: string;
  originalContent: string;
  originalHash: string;
  isDirty: boolean;
  isBinary?: boolean;
  renderedPreview?: boolean;
};

export const FILE_EXTENSION_COLORS: Record<string, string> = {
  ts: "bg-blue-500",
  tsx: "bg-blue-400",
  js: "bg-yellow-500",
  jsx: "bg-yellow-400",
  go: "bg-cyan-500",
  py: "bg-green-500",
  rs: "bg-orange-500",
  json: "bg-amber-400",
  css: "bg-purple-500",
  html: "bg-red-500",
  md: "bg-gray-400",
};

/** An ignored file or folder. `path` is repository-relative, `tree_path` task-root-relative. */
export type WorkspaceIgnoredEntry = {
  repository_name: string;
  path: string;
  tree_path: string;
  is_dir: boolean;
};

export type WorkspaceIgnoredFilesResponse = {
  entries: WorkspaceIgnoredEntry[];
  truncated_repositories?: string[];
  failed_repositories?: string[];
};

/** The latest ignored listing for an environment. `version` changes on every read. */
export type WorkspaceIgnoredListing = WorkspaceIgnoredFilesResponse & {
  failed?: boolean;
  version: number;
};
