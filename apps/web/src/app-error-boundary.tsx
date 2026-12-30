import { Component, useState, type ErrorInfo, type ReactNode } from "react";
import { IconAlertTriangle } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { usePathname, useSearchParams } from "@/lib/routing/client-router";
import { useTranslation } from "react-i18next";

type AppErrorBoundaryProps = {
  scope: "root" | "route";
  resetKey?: string;
  children: ReactNode;
};

type AppErrorBoundaryState = {
  error: Error | null;
  componentStack: string;
};

class AppErrorBoundary extends Component<AppErrorBoundaryProps, AppErrorBoundaryState> {
  state: AppErrorBoundaryState = { error: null, componentStack: "" };

  static getDerivedStateFromError(error: Error): Pick<AppErrorBoundaryState, "error"> {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo): void {
    console.error(`[app] ${this.props.scope} render failed`, error, info.componentStack);
    this.setState({ componentStack: info.componentStack ?? "" });
  }

  componentDidUpdate(previousProps: AppErrorBoundaryProps): void {
    if (this.state.error && previousProps.resetKey !== this.props.resetKey) {
      this.setState({ error: null, componentStack: "" });
    }
  }

  render(): ReactNode {
    if (!this.state.error) return this.props.children;
    if (this.props.scope === "root") return <RootErrorFallback />;
    return (
      <RouteErrorFallback error={this.state.error} componentStack={this.state.componentStack} />
    );
  }
}

function FullPageRecovery({ title, description }: { title: string; description: string }) {
  return (
    <div
      role="alert"
      className="flex min-h-dvh w-full items-center justify-center bg-background p-6 text-foreground"
    >
      <ErrorRecoveryContent title={title} description={description} />
    </div>
  );
}

function RootErrorFallback() {
  const { t } = useTranslation();
  return (
    <FullPageRecovery
      title={t("common:kandevCouldNotLoad")}
      description={t("common:reloadTheApplicationToTryAgain")}
    />
  );
}

/** Replaces the application when it fails before the React tree mounts. */
export function BootErrorFallback() {
  const { t } = useTranslation();
  return (
    <FullPageRecovery
      title={t("common:kandevCouldNotStart")}
      description={t("common:kandevCouldNotStartDescription")}
    />
  );
}

function RouteErrorFallback({ error, componentStack }: { error: Error; componentStack: string }) {
  const { t } = useTranslation();
  return (
    <div
      role="alert"
      className="flex h-full min-h-0 w-full items-center justify-center p-6 text-foreground"
    >
      <ErrorRecoveryContent
        title={t("common:thisPageCrashed")}
        description={t("common:restOfKandevStillWorks")}
      >
        <CopyErrorDetails error={error} componentStack={componentStack} />
      </ErrorRecoveryContent>
    </div>
  );
}

function formatErrorDetails(error: Error, componentStack: string): string {
  // The query and fragment can carry tokens, so only the path is copied.
  return [
    `Path: ${window.location.pathname}`,
    `${error.name}: ${error.message}`,
    error.stack,
    // i18n-exempt: diagnostic text for bug reports, never shown in the interface
    componentStack && `Component stack:${componentStack}`,
  ]
    .filter(Boolean)
    .join("\n\n");
}

function CopyErrorDetails({ error, componentStack }: { error: Error; componentStack: string }) {
  const { t } = useTranslation();
  const [result, setResult] = useState<"copied" | "failed" | null>(null);
  const copy = async () => {
    const copied = await copyToClipboard(formatErrorDetails(error, componentStack));
    setResult(copied ? "copied" : "failed");
  };
  return (
    <>
      <Button type="button" variant="outline" onClick={() => void copy()}>
        {t("common:copyErrorDetails")}
      </Button>
      <span role="status" className="order-last w-full text-xs text-muted-foreground">
        {result === "copied" && t("common:errorDetailsCopied")}
        {result === "failed" && t("common:errorDetailsCopyFailed")}
      </span>
    </>
  );
}

function ErrorRecoveryContent({
  title,
  description,
  children,
}: {
  title: string;
  description: string;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex max-w-sm flex-col items-center gap-2 text-center">
      <IconAlertTriangle className="size-6 text-muted-foreground" aria-hidden="true" />
      <p className="text-base font-medium">{title}</p>
      <p className="text-sm text-muted-foreground">{description}</p>
      <div className="mt-2 flex flex-wrap items-center justify-center gap-2">
        {children}
        <Button type="button" onClick={() => window.location.reload()}>
          {t("common:reload")}
        </Button>
      </div>
    </div>
  );
}

export function RootErrorBoundary({ children }: { children: ReactNode }) {
  return <AppErrorBoundary scope="root">{children}</AppErrorBoundary>;
}

export function RouteErrorBoundary({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const search = typeof window === "undefined" ? searchParams.toString() : window.location.search;
  const resetKey = `${pathname}\n${search}`;

  return (
    <AppErrorBoundary scope="route" resetKey={resetKey}>
      {children}
    </AppErrorBoundary>
  );
}
