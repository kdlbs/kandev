"use client";

import { Component, type ComponentType, type ReactNode } from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { PluginActionSurfaceProvider } from "@/components/plugins/plugin-action-surface";

type BoundaryProps = { children?: ReactNode; onError: (error: Error) => void };
type BoundaryState = { failed: boolean };

class PreviewBoundary extends Component<BoundaryProps, BoundaryState> {
  state: BoundaryState = { failed: false };

  static getDerivedStateFromError(): BoundaryState {
    return { failed: true };
  }

  componentDidCatch(error: Error): void {
    this.props.onError(error);
  }

  render(): ReactNode {
    return this.state.failed ? null : this.props.children;
  }
}

/** Renders a candidate view once, offscreen, and throws when its first render fails. */
export async function renderOffscreenOnce(Candidate: ComponentType): Promise<void> {
  const container = document.createElement("div");
  container.setAttribute("aria-hidden", "true");
  container.dataset.chatCardPreview = "";
  Object.assign(container.style, {
    position: "fixed",
    left: "-10000px",
    top: "0",
    width: "320px",
    visibility: "hidden",
    pointerEvents: "none",
  });
  document.body.appendChild(container);
  const root = createRoot(container);
  let failure: Error | null = null;
  try {
    flushSync(() => {
      root.render(
        <PreviewBoundary
          onError={(error) => {
            failure = error;
          }}
        >
          <PluginActionSurfaceProvider value={{ surface: "composer", presentation: "desktop" }}>
            <Candidate />
          </PluginActionSurfaceProvider>
        </PreviewBoundary>,
      );
    });
    await Promise.resolve();
    if (!failure) await new Promise((resolve) => setTimeout(resolve, 0));
  } catch (error) {
    failure = error instanceof Error ? error : new Error(String(error));
  } finally {
    try {
      root.unmount();
    } catch {
      // React may already have unmounted after a failed render.
    }
    container.remove();
  }
  if (failure) throw failure;
}
