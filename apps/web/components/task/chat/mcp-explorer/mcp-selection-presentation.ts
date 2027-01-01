import type { MCPSessionSelectionState } from "@/lib/types/http-mcp";

export type MCPSelectionMarker = "pending" | "deferred" | "failed";
export function mcpSelectionMarker(
  state?: MCPSessionSelectionState | null,
): MCPSelectionMarker | null {
  switch (state?.apply_state) {
    case "pending_idle":
      return "pending";
    case "deferred_restart":
      return "deferred";
    case "failed":
      return "failed";
    default:
      return null;
  }
}
export function mcpSelectionInitialView(
  state?: MCPSessionSelectionState | null,
): "connections" | "customize" {
  return mcpSelectionMarker(state) ? "customize" : "connections";
}
export function mcpSelectionStateLabelKey(state: MCPSessionSelectionState): string {
  switch (state.apply_state) {
    case "pending_idle":
      return "settings:mcpSessionStatePending";
    case "deferred_restart":
      return "settings:mcpSessionStateDeferred";
    case "failed":
      return "settings:mcpSessionStateFailed";
    case "applied":
      return "settings:mcpSessionStateApplied";
  }
}

export function mcpSelectionPresentation(state: MCPSessionSelectionState) {
  const descriptions = {
    applied: "settings:mcpSessionStateAppliedDescription",
    pending_idle: "settings:mcpSessionStatePendingDescription",
    deferred_restart: "settings:mcpSessionStateDeferredDescription",
    failed: "settings:mcpSessionStateFailedDescription",
  };
  return {
    labelKey: mcpSelectionStateLabelKey(state),
    descriptionKey: descriptions[state.apply_state],
    reasonKey:
      state.apply_state === "failed" && state.failure_code === "secret_resolution_failed"
        ? "task:mcpReasonSecretResolution"
        : undefined,
    tone: state.apply_state,
  };
}

/** Reads the bounded safe-context payload for credential failures, never legacy diagnostics. */
export function mcpSecretFailureContext(
  state: MCPSessionSelectionState,
): { runtimeName: string; inputName: string } | null {
  if (
    state.apply_state !== "failed" ||
    state.failure_code !== "secret_resolution_failed" ||
    typeof state.failure_summary !== "string" ||
    state.failure_summary.length > 4096
  )
    return null;
  try {
    const context: unknown = JSON.parse(state.failure_summary);
    if (
      !context ||
      typeof context !== "object" ||
      Array.isArray(context) ||
      Object.keys(context).length !== 2 ||
      !("runtime_name" in context) ||
      !("input_name" in context)
    )
      return null;
    if (!safeContextName(context.runtime_name, 128) || !safeContextName(context.input_name, 256))
      return null;
    return { runtimeName: context.runtime_name, inputName: context.input_name };
  } catch {
    return null;
  }
}

function safeContextName(value: unknown, limit: number): value is string {
  return (
    typeof value === "string" &&
    value.length > 0 &&
    value.trim() === value &&
    Array.from(value).length <= limit &&
    !/[\u0000-\u001f\u007f]/.test(value)
  );
}
