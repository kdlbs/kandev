export type GitHubOrg = {
  login: string;
  avatar_url: string;
};

export type GitHubRepoInfo = {
  github_host?: string;
  full_name: string;
  owner: string;
  name: string;
  private: boolean;
  default_branch: string;
};
