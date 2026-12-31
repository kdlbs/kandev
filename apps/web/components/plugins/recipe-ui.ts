import { RecipeStatusFrame } from "./recipe-status-frame";
import { TasksFrame } from "./recipe-tasks-frame";
import { Column, Columns, TaskList, TaskRow } from "./recipe-tasks-layout";

/** Host UI components owned by the recipe contract. */
export const RECIPE_UI = {
  StatusFrame: RecipeStatusFrame,
  TasksFrame,
  TaskList,
  TaskRow,
  Columns,
  Column,
};
