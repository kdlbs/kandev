import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { mergeCopilotSkillBudgetWarning } from "@/lib/copilot-skill-budget-warning";
import type { WsHandlers } from "@/lib/ws/handlers/types";

export function registerCopilotSkillBudgetWarningHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "session.copilot_skill_budget_warning": (message) => {
      const payload = message.payload;
      if (!payload.session_id || !payload.copilot_skill_budget_warning_at) return;
      const existing = store.getState().taskSessions.items[payload.session_id];
      if (!existing) return;
      const merged = mergeCopilotSkillBudgetWarning(
        {
          at: existing.copilot_skill_budget_warning_at,
          text: existing.copilot_skill_budget_warning_text,
          revision: existing.copilot_skill_budget_warning_revision,
        },
        {
          at: payload.copilot_skill_budget_warning_at,
          text: payload.copilot_skill_budget_warning_text,
          revision: payload.copilot_skill_budget_warning_revision,
        },
      );
      if (
        merged?.at === existing.copilot_skill_budget_warning_at &&
        merged?.text === existing.copilot_skill_budget_warning_text &&
        merged?.revision === existing.copilot_skill_budget_warning_revision
      ) {
        return;
      }
      store.getState().setTaskSession({
        ...existing,
        copilot_skill_budget_warning_at: merged?.at,
        copilot_skill_budget_warning_text: merged?.text,
        copilot_skill_budget_warning_revision: merged?.revision,
      });
    },
  };
}
