import { unified } from "unified";
import remarkParse from "remark-parse";
import remarkGfm from "remark-gfm";
import { normalizeCached } from "@/lib/markdown/normalize-cache";
import { stripSystemTags } from "@/lib/utils/system-tags";
import { parseChatGitHubPullRequestURL } from "@/components/task/task-github-pr-url";

export type ChatPullRequestLink = {
  /** Canonical lower-cased identity, stable as message text streams. */
  identity: string;
  owner: string;
  repo: string;
  number: number;
  /** Canonical HTTPS GitHub URL. */
  url: string;
};

type MarkdownNode = {
  type: string;
  url?: string;
  identifier?: string;
  children?: MarkdownNode[];
};

const markdownParser = unified().use(remarkParse).use(remarkGfm);

export function chatPullRequestIdentity(owner: string, repo: string, number: number): string {
  return `${owner.toLowerCase()}/${repo.toLowerCase()}#${number}`;
}

function collectDefinitions(node: MarkdownNode, definitions: Map<string, string>): void {
  if (node.type === "definition" && typeof node.identifier === "string" && node.url) {
    const key = node.identifier.toLowerCase();
    if (!definitions.has(key)) definitions.set(key, node.url);
  }
  for (const child of node.children ?? []) collectDefinitions(child, definitions);
}

const SKIPPED_LINK_CONTAINERS = new Set([
  "code",
  "inlineCode",
  "html",
  "definition",
  "math",
  "inlineMath",
]);

function collectProseLinkDestinations(
  node: MarkdownNode,
  definitions: Map<string, string>,
  destinations: string[],
): void {
  if (SKIPPED_LINK_CONTAINERS.has(node.type)) return;
  if (node.type === "link" && typeof node.url === "string") {
    destinations.push(node.url);
  } else if (node.type === "linkReference" && typeof node.identifier === "string") {
    const destination = definitions.get(node.identifier.toLowerCase());
    if (destination) destinations.push(destination);
  }
  for (const child of node.children ?? []) {
    collectProseLinkDestinations(child, definitions, destinations);
  }
}

/**
 * Collects distinct GitHub PR prose link identities from Markdown in message
 * order. Only link destinations that the Markdown renderer exposes as links
 * are considered: code, raw HTML/comment nodes and reference definitions are
 * skipped, while named links, reference links and GFM autolinks are included.
 */
export function extractChatPullRequestLinks(markdown: string): ChatPullRequestLink[] {
  const visibleMarkdown = stripSystemTags(markdown);
  if (!visibleMarkdown.trim() || !visibleMarkdown.toLowerCase().includes("github.com")) return [];
  const tree = markdownParser.parse(normalizeCached(visibleMarkdown)) as unknown as MarkdownNode;
  const definitions = new Map<string, string>();
  collectDefinitions(tree, definitions);
  const destinations: string[] = [];
  collectProseLinkDestinations(tree, definitions, destinations);

  const seen = new Set<string>();
  const links: ChatPullRequestLink[] = [];
  for (const destination of destinations) {
    const parsed = parseChatGitHubPullRequestURL(destination);
    if (!parsed) continue;
    const identity = chatPullRequestIdentity(parsed.owner, parsed.repo, parsed.number);
    if (seen.has(identity)) continue;
    seen.add(identity);
    links.push({
      identity,
      owner: parsed.owner,
      repo: parsed.repo,
      number: parsed.number,
      url: parsed.url,
    });
  }
  return links;
}
