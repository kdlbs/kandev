/** Event bursts from one backend action, such as a multi-run poll, share one refresh. */
export const AUTOMATION_EVENT_DEBOUNCE_MS = 300;

/**
 * Upper bound on how long a continuous burst can postpone its shared refresh. It
 * leaves the rest of the two-second visibility budget for the read and render.
 */
export const AUTOMATION_EVENT_MAX_WAIT_MS = 1_000;
