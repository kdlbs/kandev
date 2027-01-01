"use client";

import { useLayoutEffect, useState } from "react";
import { useShortcutTargets } from "@/lib/keyboard/shortcut-targets";
import { WebAppFrame } from "./web-app-frame";
import type { WebAppStartupFailureReason } from "./web-app-startup";

export type CanvasPageProps = {
  runtimeUrl?: string | null;
  title: string;
  onLoad?: () => void;
  onError?: (reason: WebAppStartupFailureReason) => void;
};

/**
 * Provides the responsive host geometry for a plugin canvas. Runtime state is
 * rendered by WebAppFrame so status content remains in the host document.
 */
export function CanvasPage({ runtimeUrl, title, onLoad, onError }: CanvasPageProps) {
  const [guestDocument, setGuestDocument] = useState<Document | null>(null);
  const targets = useShortcutTargets();
  useLayoutEffect(() => {
    if (guestDocument) return targets.addCanvas(guestDocument);
  }, [guestDocument, targets]);

  return (
    <div
      data-testid="canvas-page"
      className="flex h-full min-h-0 min-w-0 w-full flex-1 flex-col overflow-hidden bg-background"
    >
      <WebAppFrame
        runtimeUrl={runtimeUrl}
        title={title}
        className="h-full w-full"
        onDocumentChange={setGuestDocument}
        onLoad={onLoad}
        onError={onError}
      />
    </div>
  );
}
