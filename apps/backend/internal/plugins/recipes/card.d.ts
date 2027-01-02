// Checked with TypeScript --strict: type empty lists (useSaved<Item[]>("items", []),
// useState<string[]>([])), empty object maps (Record<string, number>), and helper parameters
// (e.g. (next: "focus" | "break") => ...). Do not use regex literals or comments; parse text with
// string methods such as split("\n"), replaceAll("$", ""), and trim(). No style or className props.

type AgentState =
  | "CREATED"
  | "STARTING"
  | "RUNNING"
  | "IDLE"
  | "WAITING_FOR_INPUT"
  | "COMPLETED"
  | "FAILED"
  | "CANCELLED"
  | "UNKNOWN";

interface AgentStatus {
  readonly agentLabel: string;
  readonly state: AgentState;
  readonly stateLabel: string;
}

interface ViewProps {
  openChat: () => void;
}

interface CardProps {
  children?: React.ReactNode;
  size?: "default" | "sm";
}

interface BadgeProps {
  children?: React.ReactNode;
  variant?: "default" | "secondary" | "destructive" | "outline" | "ghost" | "link";
}

interface ActionProps {
  label: string;
  text?: string;
  badge?: string;
  tone?: "neutral" | "success" | "warning" | "danger";
  disabled?: boolean;
  busy?: boolean;
  tooltip?: string;
  onClick?: () => void;
}

interface ButtonProps {
  children?: React.ReactNode;
  variant?: "default" | "outline" | "secondary" | "ghost" | "destructive" | "link";
  size?: "default" | "xs" | "sm" | "lg" | "icon";
  type?: "button" | "submit" | "reset";
  disabled?: boolean;
  onClick?: () => void;
}

interface RowProps {
  children?: React.ReactNode;
}

declare function Card(props: CardProps): React.ReactElement;
declare function CardHeader(props: { children?: React.ReactNode }): React.ReactElement;
declare function CardTitle(props: { children?: React.ReactNode }): React.ReactElement;
declare function CardContent(props: { children?: React.ReactNode }): React.ReactElement;
/** Count and status badges default to a neutral secondary style. */
declare function Badge(props: BadgeProps): React.ReactElement;
declare function Action(props: ActionProps): React.ReactElement;
/** Defaults to primary, quiet small inside ListItem, and small outline inside TaskRow. */
declare function Button(props: ButtonProps): React.ReactElement;
declare function Row(props: RowProps): React.ReactElement;

declare function StatusFrame(props: {
  children: (status: AgentStatus) => React.ReactElement | null;
}): React.ReactElement;

type TaskRowData = {
  readonly id: string;
  readonly title: string;
  readonly stateLabel: string;
  readonly workflowName: string;
  readonly stepName: string;
  readonly stepOrder: number;
  readonly activityLabel: string;
  readonly updatedAt: string;
};

type TaskStep = {
  readonly name: string;
  readonly order: number;
  readonly tasks: readonly TaskRowData[];
};

declare function TasksFrame(props: {
  hasAddForm?: boolean;
  renderWhenEmpty?: boolean;
  children: (view: {
    readonly tasks: readonly TaskRowData[];
    readonly steps: readonly TaskStep[];
    openTask: (id: string) => void;
  }) => React.ReactElement | null;
}): React.ReactElement;

declare function TaskList(props: { children?: React.ReactNode }): React.ReactElement;
declare function TaskRow(props: {
  task: TaskRowData;
  onOpen?: (id: string) => void;
  error?: string;
  children?: React.ReactNode;
}): React.ReactElement;
declare function Columns(props: { children?: React.ReactNode }): React.ReactElement;
declare function Column(props: {
  title: string;
  count?: number;
  children?: React.ReactNode;
}): React.ReactElement;

/** Strict TypeScript: give empty lists or nulls a type, e.g. useState<string[]>([]). */
declare function useState<T>(initial: T): [T, (next: T | ((previous: T) => T)) => void];

type SaveState = {
  readonly loading: boolean;
  readonly saving: boolean;
  readonly error: string;
};

/** Use functional updates for lists so edits replay on fresh data after a conflict. Give empty lists a type, e.g. useSaved<Item[]>("items", []). */
declare function useSaved<T>(
  key: string,
  initial: T,
): [T, (next: T | ((previous: T) => T)) => void, SaveState];

/** Calls callback on an interval (minimum 1000 ms). Pass null to pause. Stops on unmount. */
declare function useInterval(callback: () => void, delayMs: number | null): void;

/** Returns Date.now(), refreshed at intervalMs (default 60000, minimum 1000). Pauses when hidden and stops on unmount. */
declare function useNow(intervalMs?: number): number;

/** Downloads card data as a text, CSV, or JSON file when the user clicks. Max 1 MiB. */
declare function useDownload(): TaskAction<{
  filename: string;
  content: string;
  mime?: "text/plain" | "text/csv" | "application/json";
}>;

type TaskAction<I> = {
  run: (input: I) => Promise<boolean>;
  readonly pending: boolean;
  readonly error: string;
  readonly done: boolean;
};

declare function useCreateTask(): TaskAction<{
  title: string;
  prompt?: string;
  workflow?: string;
  step?: string;
}>;
declare function useMoveTask(): TaskAction<{ taskId: string; step: string }>;
/** Sends a message to the chat that made this card when the user clicks a button. Requires approval. */
declare function useSendToChat(): TaskAction<{ text: string }>;
declare function useWorkflows(): {
  readonly loading: boolean;
  readonly error: string;
  readonly workflows: readonly {
    readonly name: string;
    readonly steps: readonly string[];
  }[];
};

declare function Form(props: {
  onSubmit: () => void;
  children?: React.ReactNode;
}): React.ReactElement;
declare function Input(props: {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  type?: "text" | "number" | "date";
  placeholder?: string;
  disabled?: boolean;
}): React.ReactElement;
declare function Textarea(props: {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  placeholder?: string;
  disabled?: boolean;
}): React.ReactElement;
declare function Checkbox(props: {
  label: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
}): React.ReactElement;
/** Renders a toggle switch for instant on/off settings. */
declare function Switch(props: {
  label: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
}): React.ReactElement;
/** Button that asks for confirmation in a dialog before calling onConfirm. Defaults to destructive. */
declare function ConfirmButton(props: {
  label: string;
  title: string;
  description?: string;
  confirmLabel?: string;
  variant?: "default" | "outline" | "secondary" | "ghost" | "destructive" | "link";
  disabled?: boolean;
  onConfirm: () => void;
}): React.ReactElement;
/** Copies plain text to the clipboard after a user click. Max 128 KiB. */
declare function CopyButton(props: {
  label: string;
  text: string;
  copiedLabel?: string;
  variant?: "default" | "outline" | "secondary" | "ghost" | "destructive" | "link";
  disabled?: boolean;
}): React.ReactElement;
declare function Select(props: {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  options: readonly { value: string; label: string }[];
}): React.ReactElement;
/** value is the current amount and max is the total; fill is value / max. */
declare function Progress(props: { label: string; value: number; max: number }): React.ReactElement;
/** Renders a bar or line chart using the active theme colors. */
declare function Chart(props: {
  type: "bar" | "line";
  data: readonly { label: string; value: number }[];
  title?: string;
  valueLabel?: string;
  orientation?: "vertical" | "horizontal";
  emptyText?: string;
}): React.ReactElement;
/** Renders a compact table. Cells accept text or components; wide tables scroll sideways inside the card. */
declare function Table(props: {
  columns: readonly { key: string; label: string; align?: "left" | "right" }[];
  rows: readonly Record<string, React.ReactNode>[];
  emptyText?: string;
}): React.ReactElement;
/** Shows one view at a time. Use value with onValueChange to control it, or defaultValue to start on another tab. Values must be unique. */
declare function Tabs(props: {
  items: readonly { value: string; label: string; content: React.ReactNode }[];
  value?: string;
  defaultValue?: string;
  onValueChange?: (value: string) => void;
}): React.ReactElement;
/** Renders safe formatted Markdown. Raw HTML and images are disabled, and only http/https links are clickable. */
declare function Markdown(props: { content: string; emptyText?: string }): React.ReactElement;
/** Picks a local .csv, .json, .txt, or .md file in the browser after a user click. Max 256 KiB; never uploads to the server. */
declare function FilePicker(props: {
  label: string;
  accept?: readonly (".csv" | ".json" | ".txt" | ".md")[];
  disabled?: boolean;
  onFile: (file: { readonly name: string; readonly text: string; readonly size: number }) => void;
  onError?: (message: string) => void;
}): React.ReactElement;
declare function EmptyState(props: { title: string; description?: string }): React.ReactElement;
declare function ListItem(props: { children?: React.ReactNode }): React.ReactElement;
declare function Stack(props: { children?: React.ReactNode }): React.ReactElement;
