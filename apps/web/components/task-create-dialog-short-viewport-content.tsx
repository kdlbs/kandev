"use client";

import { useLayoutEffect, useRef } from "react";
import { TaskCreateDialogSupportingNotice } from "@/components/task-create-dialog-supporting-notice";
import type { TaskCreateDialogFooterProps } from "@/components/task-create-dialog-footer";

type SubmitError = { title: string; description: string } | null | undefined;

function TaskCreateDialogSubmitError({ error, compact }: { error: SubmitError; compact: boolean }) {
  const alertRef = useRef<HTMLParagraphElement>(null);
  useLayoutEffect(() => {
    if (compact && error) alertRef.current?.scrollIntoView({ block: "nearest" });
  }, [compact, error]);
  if (!error) return null;
  return (
    <p
      ref={alertRef}
      role="alert"
      data-testid="task-submit-error"
      className={compact ? "text-sm text-destructive" : "shrink-0 text-sm text-destructive"}
    >
      <strong>{error.title}</strong> {error.description}
    </p>
  );
}

export function TaskCreateDialogShortViewportContent({
  footerProps,
  submitError,
}: {
  footerProps: Pick<TaskCreateDialogFooterProps, "executorHint" | "executorSourceNotice">;
  submitError: SubmitError;
}) {
  return (
    <>
      <TaskCreateDialogSupportingNotice
        executorHint={footerProps.executorHint}
        executorSourceNotice={footerProps.executorSourceNotice}
      />
      <TaskCreateDialogSubmitError error={submitError} compact />
    </>
  );
}

export function TaskCreateDialogSubmitErrorInForm({
  error,
  compactPhone,
}: {
  error: SubmitError;
  compactPhone: boolean;
}) {
  if (compactPhone) return null;
  return <TaskCreateDialogSubmitError error={error} compact={false} />;
}
