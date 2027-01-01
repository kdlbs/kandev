import type { NativeMCPDiagnostic } from "@/lib/prepare/native-mcp-diagnostic";

export type PrepareStepInfo = {
  transfer?: { percent: number; bytes?: number };
  sequence?: number;
  name: string;
  kind?: string;
  remotePlatform?: string;
  mcpServerId?: string;
  mcpProvider?: string;
  failureCode?: string;
  environmentSetupKind?: string;
  environmentSetupRepositoryId?: string;
  command?: string;
  status: string;
  output?: string;
  error?: string;
  warning?: string;
  warningDetail?: string;
  mcpDiagnostic?: NativeMCPDiagnostic;
  startedAt?: string;
  endedAt?: string;
};
