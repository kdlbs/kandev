import { execFileSync } from "node:child_process";
import { readFileSync, readdirSync, unlinkSync } from "node:fs";
import { join } from "node:path";
import { isDeepStrictEqual } from "node:util";
import { checkGeneration } from "./check-proto-generation.mjs";

function run(cwd, tool, args) {
  return execFileSync(tool, args, {
    cwd,
    encoding: "utf8",
    stdio: "pipe",
    maxBuffer: 8 * 1024 * 1024,
    env: { ...process.env, GOWORK: "off" },
  });
}

function descriptors(cwd, buf) {
  return JSON.parse(
    run(cwd, "go", [
      ...buf,
      "build",
      "--exclude-source-info",
      "--as-file-descriptor-set",
      "-o",
      "-#format=json",
    ]),
  );
}

function additions(before, after, breaking) {
  const added = [];
  for (const file of after.file) {
    const oldFile = before.file.find((f) => f.name === file.name);
    if (!oldFile) continue;
    // Remove only fresh names before checking the remaining descriptors.
    for (const service of file.service ?? []) {
      const previous = oldFile.service?.find((s) => s.name === service.name);
      if (!previous || !service.method) continue;
      service.method = service.method.filter((method) => {
        if (previous.method?.some((m) => m.name === method.name)) return true;
        added.push(service.name + "." + method.name);
        return false;
      });
      if (!service.method.length) delete service.method;
    }
    if (!file.messageType) continue;
    file.messageType = file.messageType.filter((message) => {
      const old = oldFile.messageType?.find((m) => m.name === message.name);
      if (!old) {
        added.push("Added message " + message.name);
        return false;
      }
      if (!message.field) return true;
      const addedOptionalOneofs = new Set();
      message.field = message.field.filter((field) => {
        if (
          field.label === "LABEL_REQUIRED" ||
          old.field?.some((f) => f.number === field.number || f.name === field.name)
        ) return true;
        if (field.proto3Optional === true && field.oneofIndex !== undefined) {
          const synthetic = message.oneofDecl?.[field.oneofIndex];
          if (synthetic?.name === "_" + field.name) addedOptionalOneofs.add(field.oneofIndex);
          added.push(message.name + "." + field.name);
          return false;
        }
        if (field.oneofIndex !== undefined) return true;
        added.push(message.name + "." + field.name);
        return false;
      });
      if (!message.field.length) delete message.field;
      if (addedOptionalOneofs.size && message.oneofDecl) {
        message.oneofDecl = message.oneofDecl.filter((_, index) => !addedOptionalOneofs.has(index));
        if (!message.oneofDecl.length) delete message.oneofDecl;
        for (const field of message.field ?? []) {
          if (field.oneofIndex === undefined) continue;
          const oneofIndex = field.oneofIndex;
          field.oneofIndex -= [...addedOptionalOneofs].filter((index) => index < oneofIndex).length;
        }
      }
      return true;
    });
    if (!file.messageType.length) delete file.messageType;
  }
  if (!breaking && !isDeepStrictEqual(before, after))
    throw new Error("Unclassified protobuf descriptor change requires review");
  return added;
}

export async function compareProto(base, candidate, report) {
  const sdk = join(candidate, "pluginsdk");
  const proto = join(sdk, "proto");
  const previous = join(base, "pluginsdk/proto");
  const version = readFileSync(join(sdk, "Makefile"), "utf8").match(
    /^BUF_VERSION := (v\d+\.\d+\.\d+)$/m,
  )?.[1];
  if (!version) throw new Error("Missing pinned Buf version");
  const buf = ["run", "github.com/bufbuild/buf/cmd/buf@" + version];
  const before = descriptors(previous, buf);
  const after = descriptors(proto, buf);
  try {
    run(proto, "go", [
      ...buf,
      "breaking",
      "--against",
      previous,
      "--error-format",
      "json",
      "--config",
      '{"version":"v2","breaking":{"use":["FILE"]}}',
    ]);
  } catch (error) {
    // go run forwards Buf's findings status through stderr.
    if (!/^exit status 100$/m.test(error.stderr) || !error.stdout) throw error;
    for (const line of error.stdout.trim().split("\n")) {
      const { path, type, message } = JSON.parse(line);
      if (!type || !message) throw error;
      report.breaks.push([path, type, message].join(" "));
    }
  }
  report.additions.push(...additions(before, after, report.breaks.length > 0));
  await checkGeneration(sdk, () => {
    // Generate from an empty output set so orphaned checked-in files also fail.
    for (const path of readdirSync(proto, { recursive: true })) {
      if (path.endsWith(".pb.go")) unlinkSync(join(proto, path));
    }
    run(sdk, "make", ["proto"]);
  });
}
