import { Chart } from "./recipe-chart";
import { CopyButton } from "./recipe-copy-button";
import { Table, Tabs } from "./recipe-data-views";
import { FilePicker } from "./recipe-file-picker";
import { Markdown } from "./recipe-markdown";
import { RecipeStatusFrame } from "./recipe-status-frame";
import { TasksFrame } from "./recipe-tasks-frame";
import { Column, Columns, TaskList, TaskRow } from "./recipe-tasks-layout";
import {
  Checkbox,
  ConfirmButton,
  Badge,
  Button,
  EmptyState,
  Form,
  Input,
  ListItem,
  Progress,
  Select,
  Stack,
  Switch,
  Textarea,
} from "./recipe-controls";

export const RECIPE_UI = {
  StatusFrame: RecipeStatusFrame,
  TasksFrame,
  TaskList,
  TaskRow,
  Columns,
  Column,
};

export const RECIPE_CONTROLS_UI = {
  Badge,
  Button,
  Chart,
  Checkbox,
  ConfirmButton,
  CopyButton,
  EmptyState,
  FilePicker,
  Form,
  Input,
  ListItem,
  Markdown,
  Progress,
  Select,
  Stack,
  Switch,
  Table,
  Tabs,
  Textarea,
};
