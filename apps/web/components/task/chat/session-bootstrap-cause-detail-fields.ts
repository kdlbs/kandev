import type { TFunction } from "i18next";
import type { SessionErrorDetailsField } from "@/lib/session-error-details";
import type { AgentErrorCause } from "@/lib/types/task-status-summary";
import { operationLabel } from "./session-bootstrap-cause-labels";
import { appendProcessExitDetail } from "./session-process-exit-recovery";
import {
  appendDetailField,
  appendSelectorDetail,
  appendThinkingDetails,
} from "./session-bootstrap-detail-fields";
import {
  spriteControllerDetailMessage,
  spriteControllerReasonKey,
} from "./session-bootstrap-sprite-recovery";
import {
  openCodeCredentialDetailMessage,
  openCodeCredentialReasonKey,
} from "./session-bootstrap-opencode-recovery";

export function appendCauseDetailFields(
  fields: SessionErrorDetailsField[],
  cause: AgentErrorCause,
  translate: TFunction,
) {
  appendDetailField(
    fields,
    translate("task:sessionErrorDetailOperation"),
    operationLabel(cause.operation, translate),
  );
  if (cause.code === "plugin_preparation_failed") {
    appendSelectorDetail(
      fields,
      "task:sessionErrorDetailRuntime",
      cause.runtime_version,
      translate,
    );
    return;
  }
  const spriteReasonKey = spriteControllerReasonKey(cause.reason);
  const openCodeReasonKey = openCodeCredentialReasonKey(cause.reason);
  if (cause.code && !openCodeReasonKey) {
    appendDetailField(fields, translate("task:sessionErrorDetailCause"), cause.code);
  }
  if (cause.reason && !spriteReasonKey && !openCodeReasonKey) {
    appendDetailField(fields, translate("task:sessionErrorDetailReason"), cause.reason);
  }
  appendProcessExitDetail(fields, cause, translate);
  appendThinkingDetails(fields, cause, translate);
  for (const [key, value] of [
    ["task:sessionErrorDetailRequestedModel", cause.requested_model],
    ["task:sessionErrorDetailAttemptedModel", cause.attempted_model],
    ["task:sessionErrorDetailEffectiveModel", cause.effective_model],
    ["task:sessionErrorDetailRequestedMode", cause.requested_mode],
    ["task:sessionErrorDetailEffectiveMode", cause.effective_mode],
  ] as const) {
    appendSelectorDetail(fields, key, value, translate);
  }
  if (typeof cause.prompt_not_sent === "boolean") {
    appendDetailField(
      fields,
      translate("task:sessionErrorDetailPromptSent"),
      translate(
        cause.prompt_not_sent ? "task:sessionErrorPromptNotSent" : "task:sessionErrorPromptSent",
      ),
    );
  }
  let message = cause.detail || undefined;
  if (spriteReasonKey) {
    message = spriteControllerDetailMessage(cause.reason, cause.detail, translate);
  } else if (openCodeReasonKey) {
    message = openCodeCredentialDetailMessage(cause.reason, cause.detail, translate);
  }
  if (message) {
    appendDetailField(fields, translate("task:sessionErrorDetailMessage"), message);
  }
}
