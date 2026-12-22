// Re-export client utilities
export { fetchJson, type ApiRequestOptions } from "./client";

// Re-export domain APIs
export * from "./domains/kanban-api";
export * from "./domains/task-bulk-move-api";
export * from "./domains/task-management-claims-api";
export * from "./domains/task-completion-gates-api";
export * from "./domains/session-api";
export * from "./domains/turn-changes-api";
export * from "./domains/conversation-usage-api";
export * from "./domains/workspace-api";
export * from "./domains/settings-api";
export * from "./domains/push-api";
export * from "./domains/quick-terminal-api";
export * from "./domains/agent-update-api";
export * from "./domains/antigravity-auth-api";
export * from "./domains/process-api";
export * from "./domains/workflow-api";
export * from "./domains/workflow-sync-api";
export * from "./domains/github-api";
export * from "./domains/runtime-flags-api";
export * from "./domains/agent-projects-api";
export * from "./domains/background-work-api";
export * from "./domains/mcp-api";
export * from "./domains/conversation-search-api";
