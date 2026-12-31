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
declare function Badge(props: BadgeProps): React.ReactElement;
declare function Action(props: ActionProps): React.ReactElement;
declare function Button(props: ButtonProps): React.ReactElement;
declare function Row(props: RowProps): React.ReactElement;
declare function StatusFrame(props: {
  children: (status: AgentStatus) => React.ReactElement | null;
}): React.ReactElement;
