import { sanitizeSessionErrorDetails } from "@/lib/session-error-details";

export function safeProviderLabel(value: unknown): string {
  if (
    typeof value !== "string" ||
    value === "" ||
    value.length > 256 ||
    value.trim() !== value ||
    /[<>]/.test(value) ||
    sanitizeSessionErrorDetails(value, 256) !== value
  ) {
    return "";
  }
  return value;
}

export function safeProviderModelId(value: unknown): string {
  if (typeof value !== "string" || !/^[A-Za-z0-9][A-Za-z0-9._:/+\-\x5b\x5d]{0,255}$/u.test(value)) {
    return "";
  }
  return safeProviderLabel(value);
}
