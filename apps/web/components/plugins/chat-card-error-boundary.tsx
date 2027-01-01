"use client";

import { Component, type ErrorInfo, type ReactNode } from "react";

type ChatCardErrorBoundaryProps = {
  resetKey: string;
  onError?: (error: Error, info: ErrorInfo) => void;
  fallback: (reset: () => void) => ReactNode;
  children: ReactNode;
};

type ChatCardErrorBoundaryState = { failed: boolean; resetKey: string };

/** Keeps a crashing chat card body from breaking Home or chat. */
export class ChatCardErrorBoundary extends Component<
  ChatCardErrorBoundaryProps,
  ChatCardErrorBoundaryState
> {
  state: ChatCardErrorBoundaryState = { failed: false, resetKey: this.props.resetKey };

  static getDerivedStateFromError(): Partial<ChatCardErrorBoundaryState> {
    return { failed: true };
  }

  static getDerivedStateFromProps(
    props: ChatCardErrorBoundaryProps,
    state: ChatCardErrorBoundaryState,
  ): Partial<ChatCardErrorBoundaryState> | null {
    if (props.resetKey !== state.resetKey) return { failed: false, resetKey: props.resetKey };
    return null;
  }

  componentDidCatch(error: Error, info: ErrorInfo): void {
    console.error("[plugins] chat card body failed", error, info.componentStack);
    this.props.onError?.(error, info);
  }

  reset = (): void => {
    this.setState({ failed: false });
  };

  render(): ReactNode {
    return this.state.failed ? this.props.fallback(this.reset) : this.props.children;
  }
}
