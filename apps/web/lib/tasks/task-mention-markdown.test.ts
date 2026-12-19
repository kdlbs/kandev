import { describe, expect, it } from "vitest";
import { splitMarkdownPromptMentionSegments } from "@/components/task/chat/messages/prompt-mention-components";
import { protectTaskMentionMarkdown } from "./task-mention-markdown";

const task = { title: "Fix **retry** loop", taskId: "task-1" };
const mention = `@${task.title}`;
const reviewTask = { title: "Review estimate", taskId: "task-3" };

function prepare(source: string) {
  return protectTaskMentionMarkdown(
    source,
    splitMarkdownPromptMentionSegments(source, [task.title]),
    [task],
  );
}

describe("render-only task mention protection", () => {
  it("protects the full title without changing surrounding Markdown or entities", () => {
    const prepared = prepare(`before &amp; ${mention} after`);
    const [token, reference] = [...prepared.tokens][0] ?? [];
    expect(reference).toEqual(task);
    expect(prepared.content).toBe(`before &amp; @${token} after`);
  });

  it("keeps authored code and links intact while protecting a separate mention", () => {
    const unchanged = `🙂 &amp; \`${mention}\` [${mention}](/docs) ![${mention}](/image.png)`;
    const prepared = prepare(`${unchanged} and ${mention}`);
    const [token] = prepared.tokens.keys();
    expect(prepared.content).toBe(`${unchanged} and @${token}`);
    expect([...prepared.tokens.values()]).toEqual([task]);
  });

  it("does not reuse a placeholder that occurs in the original message", () => {
    const first = prepare(mention);
    const [token] = first.tokens.keys();
    expect(token).toBeDefined();
    const next = prepare(`keep @${token} and ${mention}`);
    expect(next.content).toContain(`keep @${token} and `);
    expect(next.tokens.has(token)).toBe(false);
    expect([...next.tokens.values()]).toEqual([task]);
  });

  it("reuses a task token for repeated references and preserves outer formatting", () => {
    const prepared = prepare(`**${mention}** and ${mention}`);
    const [token] = prepared.tokens.keys();
    expect(prepared.content).toBe(`**@${token}** and @${token}`);
    expect(prepared.tokens.size).toBe(1);
  });

  it.each([`$x + ${mention} + y$`, `$$\n${mention}\n$$`])(
    "does not put render tokens inside mathematical source",
    (math) => {
      const prepared = prepare(`${math}\n\nand ${mention}`);
      const [token] = prepared.tokens.keys();
      expect(prepared.content).toBe(`${math}\n\nand @${token}`);
      expect([...prepared.tokens.values()]).toEqual([task]);
    },
  );

  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2
  it("keeps task mentions inside a formula after a currency range protected", () => {
    const source = `Cost: $100 and $200. Rate ($x + ${mention}$) is measured.`;
    const prepared = prepare(source);

    expect(prepared.content).toBe(source);
    expect(prepared.tokens.size).toBe(0);
  });

  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2
  it.each([
    `Cost: $ 100 and $200. Rate ($x + ${mention}$) is measured.`,
    `Cost: $-10.00 and $200. Rate ($x + ${mention}$) is measured.`,
    `Literal $ padded $word and ($x + ${mention}$).`,
    `Estimates: **$15** and **$25** and **$35** ($x + ${mention}$ in the model).`,
    `Cost: $100 and $200. Rate *$x + ${mention}$* is measured.`,
    `Cost: $100 and $200. Rate _$x + ${mention}$_ is measured.`,
    `Cost: $100 and $200. Rate ~~$x + ${mention}$~~ is measured.`,
    `Cost: $100 and $200. Rate ~$x + ${mention}$~ is measured.`,
    `Cost: $100 and $200. Check $2[${mention}]$ for the rate.`,
    `Cost: $100 and $200. Check $2\\% + ${mention}$ for the rate.`,
    `Cost: $100 and $200. Open https://example.test/$item and check $x + ${mention}$.`,
    `Cost: $100 and $200. Rate “$x + ${mention}$” is measured.`,
    `Cost: $ 100 and $200. Rate “$x + ${mention}$” is measured.`,
  ])("protects task mentions in formulas after ambiguous dollar prose", (source) => {
    const prepared = prepare(source);

    expect(prepared.content).toBe(source);
    expect(prepared.tokens.size).toBe(0);
  });

  it("preserves the renderer's literal-dollar prose semantics", () => {
    const prepared = prepare(`$ ${mention} $ and ${mention}`);
    const [token] = prepared.tokens.keys();
    expect(prepared.content).toBe(`$ @${token} $ and @${token}`);
  });

  it("allows mention substitution between formatted currency prices", () => {
    const prepared = prepare(`**$123.45**, ${mention} **$67/day**`);
    const [token] = prepared.tokens.keys();

    expect(prepared.content).toBe(`**$123.45**, @${token} **$67/day**`);
    expect([...prepared.tokens.values()]).toEqual([task]);
  });

  it("keeps code and link constructs intact after currency while substituting prose mentions", () => {
    const source = `Cost: $100 and $200. Read \`export V=$HOME\`, see [the guide](/docs/$item), <https://example.test/$item>, then ${mention}.`;
    const prepared = prepare(source);
    const [token] = prepared.tokens.keys();

    expect(prepared.content).toBe(
      `Cost: $100 and $200. Read \`export V=$HOME\`, see [the guide](/docs/$item), <https://example.test/$item>, then @${token}.`,
    );
    expect([...prepared.tokens.values()]).toEqual([task]);
  });

  it("substitutes a task mention after a priced link following three currency amounts", () => {
    const source = `Compare ($100 and $200, or $300 [pricing](/reports/$item)). See @Review estimate.`;
    const prepared = protectTaskMentionMarkdown(
      source,
      splitMarkdownPromptMentionSegments(source, [reviewTask.title]),
      [reviewTask],
    );
    const [token] = prepared.tokens.keys();

    expect(prepared.content).toBe(
      `Compare ($100 and $200, or $300 [pricing](/reports/$item)). See @${token}.`,
    );
    expect([...prepared.tokens.values()]).toEqual([reviewTask]);
  });
});

describe("relative priced link mentions", () => {
  it("substitutes a task mention after an escaped-path priced link", () => {
    const source = `Compare ($100 and $200 [pricing](2025,archive\\(draft\\)/prices]$)). See @Review estimate.`;
    const prepared = protectTaskMentionMarkdown(
      source,
      splitMarkdownPromptMentionSegments(source, [reviewTask.title]),
      [reviewTask],
    );
    const [token] = prepared.tokens.keys();

    expect(prepared.content).toBe(
      `Compare ($100 and $200 [pricing](2025,archive\\(draft\\)/prices]$)). See @${token}.`,
    );
    expect([...prepared.tokens.values()]).toEqual([reviewTask]);
  });

  it("substitutes a task mention after a short-label relative report link", () => {
    const source = `Compare ($100 and $200 [1](reports/2025,archive]$)). See @Review estimate.`;
    const prepared = protectTaskMentionMarkdown(
      source,
      splitMarkdownPromptMentionSegments(source, [reviewTask.title]),
      [reviewTask],
    );
    const [token] = prepared.tokens.keys();

    expect(prepared.content).toBe(
      `Compare ($100 and $200 [1](reports/2025,archive]$)). See @${token}.`,
    );
    expect([...prepared.tokens.values()]).toEqual([reviewTask]);
  });

  it("substitutes a task mention after a three-price relative report link", () => {
    const source = `Compare ($100 and $200, or $300 [pricing](25,report/summary]$)). See @Review estimate.`;
    const prepared = protectTaskMentionMarkdown(
      source,
      splitMarkdownPromptMentionSegments(source, [reviewTask.title]),
      [reviewTask],
    );
    const [token] = prepared.tokens.keys();

    expect(prepared.content).toBe(
      `Compare ($100 and $200, or $300 [pricing](25,report/summary]$)). See @${token}.`,
    );
    expect([...prepared.tokens.values()]).toEqual([reviewTask]);
  });
});

describe("numeric task mention protection after currency", () => {
  it.each([
    `Cost: $100 and $200. Check $2[x + @Review estimate]$ for the rate.`,
    `Cost: $100 and $200. The coefficient is about $2[x + @Review estimate]$.`,
    `Cost: $100 and $200. The ratio tends to $2[x + @Review estimate]$.`,
    `Cost: $100 and $200, and $2[x + @Review estimate]$ is the multiplier.`,
    `Cost: $100 and $200, and $2 [x + @Review estimate]$ is the multiplier.`,
    `Cost: $100 and $200, and $2.5 [x + @Review estimate]$ is the multiplier.`,
    `Cost: $100 and $200, and $2 [f](x) + @Review estimate$ is the multiplier.`,
    `Cost: $100 and $200, and $2 [f](0, @Review estimate]$ is the scaled value.`,
    `Cost: ($100 and $200, and $2 [f](0, @Review estimate]$).`,
    `Cost: ($100 and $200, and $2 [f](0, @Review estimate]$ ).`,
    `Cost: \\($100 and $200, and $2 [f](0, @Review estimate]$ ).`,
    `Cost: &#40;$100 and $200, and $2 [f](0, @Review estimate]$ ).`,
    `Cost: ($100 and $200, and $2 [f](0,1]$ ). Compare $[0, @Review estimate)$ for details.`,
    `Cost: $100 and $200, and $2\\left[x + @Review estimate\\right]$ is the multiplier.`,
    `Cost: $100 and $200, and $2[x + @Review estimate](y)$ is the multiplier.`,
    `Cost: $100 and $200, and $2[0, @Review estimate)$ is a scaled interval.`,
    `Cost: $100 and $200, and $2\\left[0, @Review estimate\\right)$ is a scaled interval.`,
    `Compare [plan @Review estimate costs $100 and $200](/reports/$item).`,
    `Compare [plan @Review estimate costs $100 and $200](/reports/plain "Plan$version").`,
    `Cost: $100 and $200. **Rate (%)**:$x^2 + @Review estimate$.`,
    `Cost: $100 and $200. Rate (%):$x^2 + @Review estimate$.`,
    `Cost: $100 and $200. **Rate %**:$x^2 + @Review estimate$.`,
    `Cost: $100 and $200. **Rate \\%**:$x^2 + @Review estimate$.`,
    `Cost: $100 and $200. **Rate &#37;**:$x^2 + @Review estimate$.`,
    `Cost: $100 and $200. **r\\%**:$x^2 + @Review estimate$.`,
    `Cost: $100 and $200. **r%**:$x^2 + @Review estimate$.`,
    `Compare ($100 and $200, or $300 [@Review estimate pricing](/reports/$item)).`,
    `Compare ($100 and $200 [@Review estimate pricing](2025,1]$ "Rate sheet")).`,
    `Compare ($100 and $200 [@Review estimate pricing](2025,archive\\(draft\\)/prices]$)).`,
    `Cost: $100 and $200, or $ab + @Review estimate$.`,
    `Cost: ($100 and $200, and $2 [f](0,x/y + @Review estimate]$).`,
    `Cost: ($100 and $200, and $2 [f + g](0, @Review estimate]$).`,
    `Compare ($100 and $200 [@Review estimate](reports/2025,archive]$)).`,
    `Compare ($100 and $200 [@Review estimate](資料/2025,料金]$)).`,
    `Compare ($100 and $200, or $300 [@Review estimate pricing](25,report/summary]$)).`,
  ])("keeps a plain task mention inside bracketed numeric TeX protected", (source) => {
    const prepared = protectTaskMentionMarkdown(
      source,
      splitMarkdownPromptMentionSegments(source, [reviewTask.title]),
      [reviewTask],
    );

    expect(prepared.content).toBe(source);
    expect(prepared.tokens.size).toBe(0);
  });
});
