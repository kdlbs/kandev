import type {
  ComponentProps,
  ComponentType,
  CSSProperties,
  FocusEvent,
  KeyboardEvent,
  MouseEvent,
  ReactNode,
  Ref,
} from "react";
import { describe, expect, it } from "vitest";
import type { PluginButtonProps, PluginUIApi } from "@kdlbs/plugin-sdk";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@kandev/ui/accordion";
import { Alert, AlertDescription, AlertTitle } from "@kandev/ui/alert";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@kandev/ui/card";
import { Checkbox } from "@kandev/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@kandev/ui/dialog";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@kandev/ui/empty";
import { Input } from "@kandev/ui/input";
import { Kbd, KbdGroup } from "@kandev/ui/kbd";
import { Label } from "@kandev/ui/label";
import { Progress } from "@kandev/ui/progress";
import { ScrollArea } from "@kandev/ui/scroll-area";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Separator } from "@kandev/ui/separator";
import { Skeleton } from "@kandev/ui/skeleton";
import { Spinner } from "@kandev/ui/spinner";
import { Switch } from "@kandev/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { Textarea } from "@kandev/ui/textarea";

/**
 * Compile-time contract between the SDK `host.ui` prop types and the real host
 * components. `pnpm run typecheck` is what fails on drift.
 *
 * To type another component: declare its props in the SDK, then add the real
 * component here.
 */
const HOST_COMPONENTS = {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
  Alert,
  AlertDescription,
  AlertTitle,
  Badge,
  Button,
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
  Checkbox,
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
  Input,
  Kbd,
  KbdGroup,
  Label,
  Progress,
  ScrollArea,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Separator,
  Skeleton,
  Spinner,
  Switch,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  Textarea,
};

/** Typed in the SDK against a dedicated public props type, checked by their own tests. */
type TypedElsewhere =
  | "Action"
  | "ActionGroup"
  | "ActionMenu"
  | "PromptMentionText"
  | "SettingsRow"
  | "WorkspaceAgentChat"
  | "WorkspaceTaskStatus"
  | "WorkspaceTaskUsage";

type TypedName = {
  [Name in keyof PluginUIApi]-?: unknown extends PluginUIApi[Name] ? never : Name;
}[keyof PluginUIApi];

type SdkProps<Name extends keyof PluginUIApi> =
  NonNullable<PluginUIApi[Name]> extends (props: infer Props) => unknown ? Props : never;

type KeysOfUnion<T> = T extends unknown ? keyof T : never;

/** Declared keys the real component does not have. `data-*` and `key` are always legal. */
type UnknownKeys<Sdk, Real> = Exclude<
  KeysOfUnion<Sdk>,
  KeysOfUnion<Real> | `data-${string}` | "key"
>;

type Mismatch<Sdk, Real> = [UnknownKeys<Sdk, Real>] extends [never]
  ? [Sdk] extends [Real]
    ? never
    : "incompatible prop types"
  : UnknownKeys<Sdk, Real>;

type Mismatches = {
  [Name in keyof typeof HOST_COMPONENTS]: Mismatch<
    SdkProps<Name>,
    ComponentProps<(typeof HOST_COMPONENTS)[Name]>
  >;
};
type Drifted = {
  [Name in keyof Mismatches]: [Mismatches[Name]] extends [never] ? never : Name;
}[keyof Mismatches];

type Expect<T extends true> = T;
type IsNever<T> = [T] extends [never] ? true : false;

// A failure here names the component whose SDK props the host does not accept.
export type NoDrift = Expect<IsNever<Drifted>>;
// A failure here names a typed component that is missing from HOST_COMPONENTS.
export type AllChecked = Expect<
  IsNever<Exclude<TypedName, keyof typeof HOST_COMPONENTS | TypedElsewhere>>
>;

/** Never rendered: these are type assertions for TSX plugin authors. */
export function typeAssertions(ui: PluginUIApi) {
  const {
    Accordion: PluginAccordion,
    AccordionItem: PluginAccordionItem,
    Badge: PluginBadge,
    Button: PluginButton,
    Checkbox: PluginCheckbox,
    Collapsible: PluginCollapsible,
    CollapsibleTrigger: PluginCollapsibleTrigger,
    Input: PluginInput,
    Progress: PluginProgress,
    SelectItem: PluginSelectItem,
    Switch: PluginSwitch,
    Tabs: PluginTabs,
    TabsContent: PluginTabsContent,
    TabsList: PluginTabsList,
    TabsTrigger: PluginTabsTrigger,
    Textarea: PluginTextarea,
  } = ui;
  return [
    <PluginButton key="ok" variant="outline" size="icon-sm" data-testid="ok" aria-label="ok" />,
    // @ts-expect-error wrong Button variant
    <PluginButton key="variant" variant="primary" />,
    // @ts-expect-error misspelled prop
    <PluginButton key="typo" varient="outline" />,
    // @ts-expect-error SelectItem requires value
    <PluginSelectItem key="missing">A</PluginSelectItem>,
    <PluginAccordion key="accordion" type="single" collapsible defaultValue="a">
      <PluginAccordionItem key="item" value="a">
        A
      </PluginAccordionItem>
    </PluginAccordion>,
    <PluginAccordion
      key="accordion-multiple"
      type="multiple"
      value={["a"]}
      onValueChange={() => {}}
    />,
    <PluginCollapsible key="collapsible" open onOpenChange={() => {}}>
      <PluginCollapsibleTrigger key="collapsible-trigger">Toggle</PluginCollapsibleTrigger>
    </PluginCollapsible>,
    <PluginTabs key="tabs" value="a" onValueChange={() => {}}>
      <PluginTabsList key="tabs-list" variant="line">
        <PluginTabsTrigger key="tabs-trigger" value="a">
          A
        </PluginTabsTrigger>
      </PluginTabsList>
      <PluginTabsContent key="tabs-content" value="a">
        A
      </PluginTabsContent>
    </PluginTabs>,
    // @ts-expect-error TabsTrigger requires value
    <PluginTabsTrigger key="tabs-trigger-missing">A</PluginTabsTrigger>,
    <PluginBadge key="badge" variant="outline">
      New
    </PluginBadge>,
    // @ts-expect-error wrong Badge variant
    <PluginBadge key="badge-variant" variant="success">
      New
    </PluginBadge>,
    <PluginProgress key="progress" value={50} max={100} />,
    // @ts-expect-error Progress value must be a number or null
    <PluginProgress key="progress-bad" value="half" />,
    <PluginInput
      key="input"
      type="search"
      value="x"
      onChange={(event) => event.currentTarget.value}
    />,
    // @ts-expect-error Input type must be a valid HTML input type
    <PluginInput key="input-bad" type="fancy" />,
    <PluginTextarea key="textarea" value="x" rows={3} onInput={() => {}} />,
    <PluginCheckbox
      key="checkbox"
      checked="indeterminate"
      onCheckedChange={(checked) => checked}
    />,
    <PluginSwitch key="switch" size="sm" checked onCheckedChange={(checked) => checked} />,
  ];
}

/**
 * Casts existing plugins may already write must keep compiling. A cast that
 * contradicts the host (a numeric Select value) is rejected on purpose.
 */
export function legacyCasts(ui: PluginUIApi) {
  type Own = {
    variant?: string;
    children?: ReactNode;
    style?: CSSProperties;
    ref?: Ref<HTMLButtonElement>;
    onClick?: (event: MouseEvent) => void;
    onKeyDown: (event: KeyboardEvent<HTMLButtonElement>) => void;
    onFocus?: (event: FocusEvent) => void;
    extra: number;
  };
  type Loose = { onClick?: () => void; onKeyDown?: (event: globalThis.KeyboardEvent) => void };
  return [
    ui.Button as ComponentType<Own>,
    ui.Button as ComponentType<Loose>,
    ui.Button as ComponentType<Record<string, unknown>>,
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    ui.Button as ComponentType<any>,
    ui.Button as (props: Own) => unknown,
    ui.SelectItem as ComponentType<{ children: ReactNode }>,
    ui.Select as ComponentType<{ value: "a" | "b"; onValueChange: (value: "a" | "b") => void }>,
    ui.Dialog as ComponentType<{ isOpen: boolean }>,
  ];
}

describe("host.ui prop contract", () => {
  it("keeps the exported Button props usable as a plain object", () => {
    const props = { variant: "ghost", "data-testid": "x" } satisfies PluginButtonProps;
    expect(props.variant).toBe("ghost");
  });
});
