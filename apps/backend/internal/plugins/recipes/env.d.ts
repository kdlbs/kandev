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

  interface TextElementProps {
    key?: string | number;
    children?: React.ReactNode;
    className?: string;
  }

  interface VoidElementProps {
    key?: string | number;
    className?: string;
  }

  interface TimeElementProps extends TextElementProps {
    dateTime?: string;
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
    strong: TextElementProps;
    em: TextElementProps;
    small: TextElementProps;
    code: TextElementProps;
    br: VoidElementProps;
    hr: VoidElementProps;
    ul: TextElementProps;
    ol: TextElementProps;
    li: TextElementProps;
    h3: TextElementProps;
    h4: TextElementProps;
    time: TimeElementProps;
  }
}
