import type * as OpenCode from "@opencode/plugin";

import { startCore, type OpenCodePluginContext } from "./core/core.js";
import { productionBehaviors } from "./behaviors/registry.js";

interface ListedModel {
  readonly id?: unknown;
  readonly modelID?: unknown;
  readonly providerID?: unknown;
  readonly limit?: { readonly context?: unknown };
}

interface ModelCatalogContext extends OpenCodePluginContext {
  readonly model?: {
    list(): Promise<{ readonly data?: readonly ListedModel[] } | readonly ListedModel[]>;
  };
}

/**
 * The single Kandev-supplied OpenCode v2 server plugin. The loader resolves the
 * default export and calls setup once per server location. Cleanup aborts the
 * bridge and every behavior.
 */
const plugin: OpenCode.Plugin.Plugin = {
  id: "kandev",
  async setup(context) {
    try {
      const runtimeVersion = context.app?.version ?? "";
      return await startCore(
        context as unknown as OpenCodePluginContext,
        productionBehaviors(runtimeVersion, {
          runtime: context as unknown as import("./behaviors/automatic-control.js").ControlRuntime,
          lookupModelLimit: createModelLimitLookup(context as unknown as ModelCatalogContext),
        }),
      );
    } catch {
      // A failed integration must never make the ACP conversation unusable.
      console.warn("[kandev-opencode-plugin] integration_unavailable");
      return async () => undefined;
    }
  },
};

function createModelLimitLookup(context: ModelCatalogContext) {
  return async (providerId: string, modelId: string): Promise<number | undefined> => {
    if (typeof context.model?.list !== "function") return undefined;
    const result = await context.model.list();
    const entries: readonly ListedModel[] | undefined = Array.isArray(result)
      ? result
      : (result as { readonly data?: readonly ListedModel[] }).data;
    if (!entries) return undefined;
    for (const entry of entries) {
      if (entry.providerID !== providerId) continue;
      if (entry.id !== modelId && entry.modelID !== modelId) continue;
      const limit = entry.limit?.context;
      return typeof limit === "number" && Number.isSafeInteger(limit) && limit > 0
        ? limit
        : undefined;
    }
    return undefined;
  };
}

export default plugin;
