import type { TFunction } from "i18next";
import type { SessionErrorDetailsField } from "@/lib/session-error-details";
import type { AgentErrorCause } from "@/lib/types/task-status-summary";

export function appendSelectorDetail(
  fields: SessionErrorDetailsField[],
  key: string,
  value: string | undefined,
  translate: TFunction,
) {
  if (value) appendDetailField(fields, translate(key), value);
}

export function appendDetailField(
  fields: SessionErrorDetailsField[],
  label: string,
  value: string,
) {
  fields.push({ label, value });
}

export function appendThinkingDetails(
  fields: SessionErrorDetailsField[],
  cause: AgentErrorCause,
  translate: TFunction,
) {
  appendSelectorDetail(
    fields,
    "task:sessionErrorDetailThinkingLevel",
    cause.requested_setting,
    translate,
  );
  appendSelectorDetail(
    fields,
    "task:sessionErrorDetailEffectiveThinkingLevel",
    cause.effective_setting,
    translate,
  );
}
