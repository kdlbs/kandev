export type ClarificationFailureCode = "session_resuming" | "session_recovery_required";

export function clarificationResponseErrorTranslationKey(code?: string): string {
  switch (code) {
    case "session_resuming":
      return "task:clarificationSessionResuming";
    case "session_recovery_required":
      return "task:clarificationSessionRecoveryRequired";
    default:
      return "task:clarificationResponseFailed";
  }
}
