type EnvironmentResetDraft = { environmentResetBySessionId?: Record<string, string> };

/**
 * Whether a session may map to environmentId. A reset environment no longer
 * exists, so late events naming it are refused; any other environment is the
 * session's next one and ends the reset.
 */
export function acceptSessionEnvironment(
  draft: EnvironmentResetDraft,
  sessionId: string,
  environmentId: string,
): boolean {
  const reset = draft.environmentResetBySessionId?.[sessionId];
  if (reset === undefined) return true;
  if (reset === environmentId) return false;
  delete draft.environmentResetBySessionId![sessionId];
  return true;
}
