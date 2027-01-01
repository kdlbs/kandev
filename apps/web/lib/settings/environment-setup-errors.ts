import { ApiError } from "@/lib/api/client";

type Translate = (key: string, options?: Record<string, unknown>) => string;

const CODE_KEYS: Record<string, string> = {
  run_active: "executors:environmentSetupRunAlreadyActive",
  run_active_manual_edit: "executors:environmentSetupStopSetupToEdit",
  check_running: "executors:environmentSetupErrorCheckRunning",
  revision_changed: "executors:environmentSetupErrorRevisionChanged",
  run_inactive: "executors:environmentSetupErrorRunInactive",
  agent_credentials: "executors:environmentSetupErrorAgentCredentials",
  ineligible_profile: "executors:environmentSetupErrorIneligibleProfile",
  invalid_input: "executors:environmentSetupErrorInvalidInput",
  secret_required: "executors:environmentSetupErrorSecretRequired",
  secret_value_included: "executors:environmentSetupErrorSecretValueIncluded",
  forbidden: "executors:environmentSetupErrorForbidden",
};

function bodyCode(body: unknown): string {
  if (!body || typeof body !== "object") return "";
  const record = body as { error_code?: unknown; code?: unknown };
  if (typeof record.error_code === "string" && record.error_code) return record.error_code;
  if (typeof record.code === "string" && record.code) return record.code;
  return "";
}

function fallbackStatusKey(status: number): string {
  if (status === 403) return "executors:environmentSetupErrorForbidden";
  if (status === 404) return "executors:environmentSetupErrorNotFound";
  if (status === 400 || status === 422) return "executors:environmentSetupErrorInvalidInput";
  if (status === 409) return "executors:environmentSetupErrorConflict";
  if (status >= 500) return "executors:environmentSetupErrorServer";
  return "executors:environmentSetupActionFailed";
}

/** Map stable environment setup API errors to plain-language localized copy. */
export function environmentSetupErrorMessage(error: unknown, translate: Translate): string {
  if (error instanceof ApiError) {
    const code = error.errorCode || bodyCode(error.body);
    const key = code ? CODE_KEYS[code] : undefined;
    if (key) return translate(key);
    return translate(fallbackStatusKey(error.status));
  }
  return translate("executors:environmentSetupActionFailed");
}
