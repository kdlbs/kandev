import { expect, it } from "vitest";
import { createRichOutputToolSchema } from "./schema";
import { createRichOutputDescription } from "./guidance";

// @covers AC-AGENTS-AGENT-RICH-OUTPUT-003.11
it("derives metadata from changed schema fields instead of a fixed recipe", () => {
  const schema = createRichOutputToolSchema();
  const table = schema.properties.spec.properties.elements.additionalProperties.oneOf.find(
    (variant) => variant.properties.type.const === "Table",
  )!;
  const props = table.properties.props as unknown as {
    anyOf: Array<{
      properties: {
        columns: { items: { properties: Record<string, unknown>; required: string[] } };
      };
    }>;
  };
  for (const form of props.anyOf) {
    form.properties.columns.items.properties.unit = { type: "string" };
    form.properties.columns.items.required.push("unit");
  }
  expect(createRichOutputDescription(schema)).toContain("columns:{key,label,unit}[]");
});

// @covers AC-AGENTS-AGENT-RICH-OUTPUT-003.14
it("includes schema-derived StatusList statuses", () => {
  const schema = createRichOutputToolSchema();
  const statusList = schema.properties.spec.properties.elements.additionalProperties.oneOf.find(
    (variant) => variant.properties.type.const === "StatusList",
  )!;
  const props = statusList.properties.props as unknown as {
    properties: { items: { items: { properties: { status: { enum: string[] } } } } };
  };
  const statusEnum = props.properties.items.items.properties.status.enum;

  expect(createRichOutputDescription(schema)).toContain(
    "status:passed|failed|running|pending|skipped",
  );

  statusEnum[0] = "complete";
  expect(createRichOutputDescription(schema)).toContain(
    "status:complete|failed|running|pending|skipped",
  );
});

// @covers AC-AGENTS-AGENT-RICH-OUTPUT-002.12, AC-AGENTS-RICH-OUTPUT-FILES-001.5
it("identifies FilePreview with a workspace-relative image path and repo guidance", () => {
  const description = createRichOutputDescription(createRichOutputToolSchema());

  expect(description).toContain(
    "FilePreview: cwd or .kandev-artifacts/; multi-repo: set repo, except artifacts.",
  );
  expect(description).toContain("Callout{kind,title?,text}.");
  expect(Array.from(description).length).toBeLessThanOrEqual(650);
});

it("fails discovery generation on overflow without truncating shapes", () => {
  const schema = createRichOutputToolSchema();
  schema.properties.spec.properties.elements.additionalProperties.oneOf[0].required.push(
    "field".repeat(150),
  );
  expect(() => createRichOutputDescription(schema)).toThrow("650-rune budget");
});
