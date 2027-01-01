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
    p: {
      key?: string | number;
      children?: React.ReactNode;
      className?: string;
      role?: "alert" | "status";
    };
  }
}
