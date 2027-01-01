export interface SpritesInstance {
  name: string;
  health_status: string;
  created_at: string;
  uptime_seconds: number;
  in_use: boolean;
}

export interface SpritesStatus {
  connected: boolean;
  token_configured: boolean;
  instance_count: number;
  error?: string;
}

export interface SpritesTestResult {
  success: boolean;
  steps: SpritesTestStep[];
  total_duration_ms: number;
  sprite_name: string;
  error?: string;
}

export interface SpritesTestStep {
  id: string;
  state: "running" | "success" | "failure" | "skipped" | string;
  name: string;
  duration_ms: number;
  success: boolean;
  error?: string;
}

export interface SpriteDestroyResult {
  name: string;
  destroyed: boolean;
  reason?: string;
}
