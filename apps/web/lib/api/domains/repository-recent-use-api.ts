import { fetchJsonWithRetry, type ApiRequestOptions } from "../client";
import type { RepositoryRecentUseApiRecord } from "@/lib/types/http-repository-recent-use";

const REPOSITORY_RECENT_USE_PATH = "/api/v1/user/repository-recent-use";

export function fetchRepositoryRecentUse(options?: ApiRequestOptions) {
  return fetchJsonWithRetry<RepositoryRecentUseApiRecord[]>(REPOSITORY_RECENT_USE_PATH, options);
}
