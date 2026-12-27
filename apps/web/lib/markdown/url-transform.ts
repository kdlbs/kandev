import { defaultUrlTransform } from "react-markdown";
import { setMarkdownSandboxCandidate } from "@/lib/rich-output/sandbox-uri";

type SandboxCandidateNode = {
  tagName?: string;
  data?: unknown;
};

/**
 * Captures sandbox destinations on link and image nodes before the default
 * browser URL policy removes the unsupported scheme. The candidate stays in
 * internal hast data and is never written to DOM attributes.
 */
export function markdownUrlTransform(
  url: string,
  key: string,
  node: Readonly<SandboxCandidateNode>,
): string {
  const capturesLink = key === "href" && node.tagName === "a";
  const capturesImage = key === "src" && node.tagName === "img";
  if ((capturesLink || capturesImage) && /^sandbox:/i.test(url)) {
    setMarkdownSandboxCandidate(node, url);
  }
  return defaultUrlTransform(url);
}
