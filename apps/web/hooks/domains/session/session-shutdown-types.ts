import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";

export type SessionActionFeedback = "toast" | "inline";

export type ToastAction = { label: string } & ({ href: string } | { onClick: () => void });

export type ToastInput = {
  title?: string;
  description?: string;
  variant?: "default" | "success" | "error" | "loading";
  action?: ToastAction;
  duration?: number;
  onDismiss?: () => void;
};

export type SessionShutdownDeps = {
  store: StoreApi<AppState>;
  t: (key: string, options?: Record<string, unknown>) => string;
  toast: (input: ToastInput) => string;
  updateToast: (id: string, input: Partial<ToastInput>) => void;
  dismissToast?: (id: string) => void;
  onDeleted?: () => void;
  log?: (message: string, error?: unknown) => void;
};

export type ShutdownResult = { confirmed: boolean; changed?: boolean; retryable?: boolean };

export type SessionStatusResponse = {
  session_id?: string;
  state?: string;
  updated_at?: string;
  error?: string;
  shutdown_pending?: boolean;
  shutdown_confirmed?: boolean;
};
