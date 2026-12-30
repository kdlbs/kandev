export type HealthSeverity = "warning" | "error" | "info";

export type HealthIssue = {
  id: string;
  category: string;
  title: string;
  message: string;
  severity: HealthSeverity;
  fix_url: string;
  fix_label: string;
};

export type HealthCheckSummary = {
  name: string;
  category: string;
  passing: boolean;
};

export type GitHubAuthenticationState = "available" | "not_configured" | "unusable" | "unknown";

export type SystemHealthResponse = {
  healthy: boolean;
  issues: HealthIssue[];
  checks: HealthCheckSummary[];
  github_authentication?: GitHubAuthenticationState;
};
