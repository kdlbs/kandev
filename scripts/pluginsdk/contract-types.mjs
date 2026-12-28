import { createRequire } from "node:module";

const requireSDK = createRequire(
  new URL("../../apps/packages/plugin-sdk/package.json", import.meta.url),
);
const ts = requireSDK("typescript");
const printer = ts.createPrinter({ removeComments: true });

function shape(statement) {
  let members;
  const print = (node) =>
    printer.printNode(ts.EmitHint.Unspecified, node, statement.getSourceFile());
  function collect(nodes) {
    const result = new Map();
    for (const member of nodes) {
      const key =
        member.name?.text ??
        (ts.isCallSignatureDeclaration(member) ? "()" : null);
      if (!key || result.has(key))
        throw new Error("Ambiguous member in " + statement.name.text);
      const inline =
        ts.isPropertySignature(member) &&
        member.type &&
        ts.isTypeLiteralNode(member.type);
      const header = inline
        ? ts.factory.updatePropertySignature(
            member,
            member.modifiers,
            member.name,
            member.questionToken,
            ts.factory.createTypeLiteralNode([]),
          )
        : member;
      result.set(key, {
        text: print(header),
        optional: Boolean(member.questionToken),
        members: inline ? collect(member.type.members) : undefined,
      });
    }
    return result;
  }

  let header;
  if (ts.isInterfaceDeclaration(statement)) {
    members = collect(statement.members);
    header = ts.factory.updateInterfaceDeclaration(
      statement,
      statement.modifiers,
      statement.name,
      statement.typeParameters,
      statement.heritageClauses,
      [],
    );
  } else {
    let type = statement.type;
    // The UI kit extends its mapped component type with optional controls.
    if (
      ts.isIntersectionTypeNode(type) &&
      type.types.length === 2 &&
      ts.isMappedTypeNode(type.types[0]) &&
      ts.isTypeLiteralNode(type.types[1])
    ) {
      members = collect(type.types[1].members);
      type = type.types[0];
    } else if (ts.isTypeLiteralNode(type)) {
      members = collect(type.members);
      type = ts.factory.createTypeLiteralNode([]);
    }
    header = ts.factory.updateTypeAliasDeclaration(
      statement,
      statement.modifiers,
      statement.name,
      statement.typeParameters,
      type,
    );
  }
  return { header: print(header), members: members ?? new Map() };
}

function declarations(source) {
  const file = ts.createSourceFile(
    "index.ts",
    source,
    ts.ScriptTarget.Latest,
    true,
  );
  if (file.parseDiagnostics.length || !file.statements.length)
    throw new Error("Invalid SDK index.ts");
  const result = new Map();
  for (const statement of file.statements) {
    if (
      !ts.isInterfaceDeclaration(statement) &&
      !ts.isTypeAliasDeclaration(statement)
    )
      throw new Error(
        "Unsupported declaration in index.ts: " + ts.SyntaxKind[statement.kind],
      );
    const name = statement.name.text;
    if (result.has(name)) throw new Error("Merged declaration: " + name);
    result.set(name, shape(statement));
  }
  return result;
}

function compareMembers(name, previous, current, report) {
  for (const [key, member] of previous) {
    const replacement = current.get(key);
    if (!replacement) report.breaks.push("Removed " + name + "." + key);
    else if (replacement.text !== member.text)
      report.breaks.push("Changed " + name + "." + key);
    else if (member.members && replacement.members)
      compareMembers(
        name + "." + key,
        member.members,
        replacement.members,
        report,
      );
  }
  for (const [key, member] of current) {
    if (previous.has(key)) continue;
    const findings = member.optional ? report.additions : report.breaks;
    findings.push(
      (member.optional ? "Optional " : "Required ") + name + "." + key,
    );
  }
}

export function compareTypes(before, after, report) {
  const previous = declarations(before);
  const current = declarations(after);
  for (const [name, old] of previous) {
    const next = current.get(name);
    if (!next) {
      report.breaks.push("Removed " + name);
      continue;
    }
    if (old.header !== next.header)
      report.breaks.push("Changed declaration " + name);
    compareMembers(name, old.members, next.members, report);
  }
  for (const name of current.keys())
    if (!previous.has(name)) report.additions.push("Added " + name);
}
