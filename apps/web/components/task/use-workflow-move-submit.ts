import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { formatShortcut, matchesShortcut } from "@/lib/keyboard/utils";

const MOVE_SHORTCUT = { key: "Enter", modifiers: { ctrlOrCmd: true } } as const;

export function workflowMoveShortcutLabel() {
  return formatShortcut(MOVE_SHORTCUT);
}

/**
 * A local submission boundary shared by the Move button and its options
 * fields. A submit requested before the form is `ready` waits, busy, and runs
 * with the form's latest payload once it is.
 */
export function useWorkflowMoveSubmit(
  isMoving: boolean,
  onSubmit: () => Promise<unknown>,
  ready = true,
) {
  const inFlight = useRef(false);
  const latestSubmit = useRef(onSubmit);
  const [submitting, setSubmitting] = useState(false);
  const [queued, setQueued] = useState(false);
  const busy = isMoving || submitting || queued;
  useEffect(() => {
    latestSubmit.current = onSubmit;
  });
  const run = async () => {
    if (isMoving || inFlight.current) return;
    inFlight.current = true;
    setSubmitting(true);
    try {
      await latestSubmit.current();
    } finally {
      inFlight.current = false;
      setSubmitting(false);
    }
  };
  const submit = async () => {
    if (!ready) {
      setQueued(true);
      return;
    }
    await run();
  };
  useEffect(() => {
    if (!queued || !ready) return;
    setQueued(false);
    void run();
  }, [queued, ready, run]);
  const onKeyDown = (event: KeyboardEvent) => {
    if (
      event.defaultPrevented ||
      event.repeat ||
      event.nativeEvent.isComposing ||
      event.keyCode === 229 ||
      !matchesShortcut(event, MOVE_SHORTCUT)
    )
      return;
    event.preventDefault();
    event.stopPropagation();
    void submit();
  };
  return { busy, submit, onKeyDown };
}
