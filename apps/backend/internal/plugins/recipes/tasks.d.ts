declare namespace React {
  interface ReactElement {
    readonly __kandevElement?: never;
  }

  type ReactNode =
    | ReactElement
    | string
    | number
    | boolean
    | null
    | undefined
    | readonly ReactNode[];

  function createElement(type: unknown, props?: unknown, ...children: ReactNode[]): ReactElement;
  function Fragment(props: { readonly children?: ReactNode }): ReactElement;
}

declare namespace JSX {
  type Element = React.ReactElement;

  interface ElementChildrenAttribute {
    children: {};
  }

  interface IntrinsicAttributes {
    key?: string | number;
  }

  interface IntrinsicElements {
    div: { key?: string | number; children?: React.ReactNode };
    span: { key?: string | number; children?: React.ReactNode };
    p: { key?: string | number; children?: React.ReactNode };
  }
}

type TaskRowData = {
  readonly id: string;
  readonly title: string;
  readonly stateLabel: string;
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

declare function Card(props: CardProps): React.ReactElement;
declare function CardHeader(props: { children?: React.ReactNode }): React.ReactElement;
declare function CardTitle(props: { children?: React.ReactNode }): React.ReactElement;
declare function CardContent(props: { children?: React.ReactNode }): React.ReactElement;
declare function Badge(props: BadgeProps): React.ReactElement;
declare function Action(props: ActionProps): React.ReactElement;

declare function TasksFrame(props: {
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
}): React.ReactElement;
declare function Columns(props: { children?: React.ReactNode }): React.ReactElement;
declare function Column(props: {
  title: string;
  count?: number;
  children?: React.ReactNode;
}): React.ReactElement;
