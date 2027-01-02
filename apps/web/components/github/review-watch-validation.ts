export type ReviewWatchErrors = {
  workspace?: string;
  query?: string;
  workflow?: string;
  workflowStep?: string;
  prompt?: string;
};

type ReviewWatchValidationForm = {
  workspaceId: string;
  customQuery: string;
  workflowId: string;
  workflowStepId: string;
  prompt: string;
};

export function reviewWatchErrors(
  form: ReviewWatchValidationForm,
  attempted: boolean,
  t: (key: string) => string,
): ReviewWatchErrors {
  return {
    workspace: attempted && !form.workspaceId ? t("common:watchSelectWorkspace") : undefined,
    query: attempted && !form.customQuery.trim() ? t("github:watchQueryRequired") : undefined,
    workflow: attempted && !form.workflowId ? t("common:watchSelectWorkflow") : undefined,
    workflowStep:
      attempted && !form.workflowStepId ? t("common:watchSelectWorkflowStep") : undefined,
    prompt: attempted && !form.prompt.trim() ? t("common:watchEnterPrompt") : undefined,
  };
}

export function reviewWatchInvalid(form: ReviewWatchValidationForm) {
  return (
    !form.workspaceId ||
    !form.customQuery.trim() ||
    !form.workflowId ||
    !form.workflowStepId ||
    !form.prompt.trim()
  );
}
