"use client";

import { createContext, useContext, useId, useLayoutEffect } from "react";

export type ModalToastOutletContextValue = {
  activeOutletId: string | null;
  announcement: string;
  registerOutlet: (id: string) => () => void;
};

export const ModalToastOutletContext = createContext<ModalToastOutletContextValue | null>(null);

export function ToastAnnouncementRegion({ announcement }: { announcement: string }) {
  return (
    <div
      data-slot="toast-announcer"
      data-testid="toast-announcer"
      aria-live="polite"
      aria-atomic="true"
      className="sr-only"
    >
      {announcement}
    </div>
  );
}

export function ModalToastOutlet() {
  const context = useContext(ModalToastOutletContext);
  const id = useId();
  const registerOutlet = context?.registerOutlet;

  useLayoutEffect(() => registerOutlet?.(id), [id, registerOutlet]);

  if (!context || context.activeOutletId !== id) return null;
  return <ToastAnnouncementRegion announcement={context.announcement} />;
}
