import { createContext } from "react";

export type RecipeButtonScopeName = "list-item" | "task-row";

export const RecipeButtonScope = createContext<RecipeButtonScopeName | null>(null);
