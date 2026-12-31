import type {
  ButtonHTMLAttributes,
  ChangeEvent,
  ComponentProps,
  AriaAttributes,
  AriaRole,
  ComponentType,
  CSSProperties,
  FocusEvent,
  FormEvent,
  InputHTMLAttributes,
  KeyboardEvent,
  MouseEvent,
  ReactNode,
  Ref,
  TdHTMLAttributes,
} from "react";
import { describe, expect, it } from "vitest";
import type {
  PluginButtonProps,
  PluginToastApi,
  PluginToastOptions,
  PluginUIBaseProps,
  PluginUIApi,
} from "@kdlbs/plugin-sdk";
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
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerOverlay,
  DrawerPortal,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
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
import {
  Pagination,
  PaginationContent,
  PaginationEllipsis,
  PaginationItem,
  PaginationLink,
  PaginationNext,
  PaginationPrevious,
} from "@kandev/ui/pagination";
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
  PopoverDescription,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
} from "@kandev/ui/popover";
import { Progress } from "@kandev/ui/progress";
import { ScrollArea } from "@kandev/ui/scroll-area";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Separator } from "@kandev/ui/separator";
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@kandev/ui/sheet";
import { Skeleton } from "@kandev/ui/skeleton";
import { Spinner } from "@kandev/ui/spinner";
import { Switch } from "@kandev/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kandev/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { Textarea } from "@kandev/ui/textarea";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import { Combobox } from "@/components/combobox";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsSection } from "@/components/settings/settings-section";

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
  Combobox,
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerOverlay,
  DrawerPortal,
  DrawerTitle,
  DrawerTrigger,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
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
  Pagination,
  PaginationContent,
  PaginationEllipsis,
  PaginationItem,
  PaginationLink,
  PaginationNext,
  PaginationPrevious,
  Popover,
  PopoverAnchor,
  PopoverContent,
  PopoverDescription,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
  Progress,
  ScrollArea,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Separator,
  SettingsCard,
  SettingsSection,
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
  Skeleton,
  Spinner,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  Textarea,
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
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

// Every value React allows for a declared ARIA attribute or role must be accepted.
type DeclaredAria = Extract<keyof PluginUIBaseProps, keyof AriaAttributes>;
type ReactSemantics = Pick<AriaAttributes, DeclaredAria> & { role?: AriaRole };
export const reactSemantics: (
  props: ReactSemantics,
) => Pick<PluginUIBaseProps, DeclaredAria | "role"> = (props) => props;

type DeclaredButtonEvents = Extract<keyof PluginUIBaseProps, `on${string}`>;
type SharedButtonEventNames = Extract<
  DeclaredButtonEvents,
  keyof ButtonHTMLAttributes<HTMLButtonElement>
>;
type ReactButtonEvents = Pick<ButtonHTMLAttributes<HTMLButtonElement>, SharedButtonEventNames>;
type SDKButtonEvents = Pick<PluginUIBaseProps, SharedButtonEventNames>;
export const reactButtonEvents: (props: ReactButtonEvents) => SDKButtonEvents = (props) => props;

/** Never rendered: these are type assertions for TSX plugin authors. */
export function typeAssertions(ui: PluginUIApi) {
  return [
    ...buttonAndSelectAssertions(ui),
    ...accordionAndTabsAssertions(ui),
    ...badgeAndProgressAssertions(ui),
    ...formAssertions(ui),
    ...overlayAssertions(ui),
    ...sheetAndDrawerAssertions(ui),
    ...tableAndPaginationAssertions(ui),
    ...appUiAssertions(ui),
  ];
}

function buttonAndSelectAssertions(ui: PluginUIApi) {
  const { Button: PluginButton, SelectItem: PluginSelectItem } = ui;
  return [
    <PluginButton key="ok" variant="outline" size="icon-sm" data-testid="ok" aria-label="ok" />,
    <PluginButton
      key="aria-values"
      role="checkbox"
      aria-checked="true"
      aria-current="false"
      aria-invalid="grammar"
      aria-haspopup="false"
    />,
    // @ts-expect-error wrong Button variant
    <PluginButton key="variant" variant="primary" />,
    // @ts-expect-error misspelled prop
    <PluginButton key="typo" varient="outline" />,
    // @ts-expect-error SelectItem requires value
    <PluginSelectItem key="missing">A</PluginSelectItem>,
  ];
}

function accordionAndTabsAssertions(ui: PluginUIApi) {
  const {
    Accordion: PluginAccordion,
    AccordionItem: PluginAccordionItem,
    Collapsible: PluginCollapsible,
    CollapsibleTrigger: PluginCollapsibleTrigger,
    Tabs: PluginTabs,
    TabsContent: PluginTabsContent,
    TabsList: PluginTabsList,
    TabsTrigger: PluginTabsTrigger,
  } = ui;
  return [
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
  ];
}

function badgeAndProgressAssertions(ui: PluginUIApi) {
  const { Badge: PluginBadge, Progress: PluginProgress } = ui;
  return [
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
  ];
}

function formAssertions(ui: PluginUIApi) {
  const {
    Checkbox: PluginCheckbox,
    Input: PluginInput,
    Switch: PluginSwitch,
    Textarea: PluginTextarea,
  } = ui;
  return [
    <PluginInput
      key="input"
      type="search"
      value="x"
      onChange={(event) => event.currentTarget.value}
    />,
    <PluginInput key="input-custom-type" type="fancy" />,
    <PluginTextarea key="textarea" value="x" rows={3} onInput={() => {}} />,
    <PluginCheckbox
      key="checkbox"
      checked="indeterminate"
      onCheckedChange={(checked) => checked}
    />,
    <PluginSwitch key="switch" size="sm" checked onCheckedChange={(checked) => checked} />,
  ];
}

function overlayAssertions(ui: PluginUIApi) {
  const {
    DropdownMenu: PluginDropdownMenu,
    DropdownMenuContent: PluginDropdownMenuContent,
    DropdownMenuItem: PluginDropdownMenuItem,
    DropdownMenuTrigger: PluginDropdownMenuTrigger,
    Popover: PluginPopover,
    PopoverContent: PluginPopoverContent,
    PopoverTrigger: PluginPopoverTrigger,
    Tooltip: PluginTooltip,
    TooltipContent: PluginTooltipContent,
    TooltipProvider: PluginTooltipProvider,
    TooltipTrigger: PluginTooltipTrigger,
  } = ui;
  return [
    <PluginDropdownMenu key="menu" open onOpenChange={() => {}}>
      <PluginDropdownMenuTrigger key="menu-trigger">Open</PluginDropdownMenuTrigger>
      <PluginDropdownMenuContent key="menu-content" side="bottom" align="end">
        <PluginDropdownMenuItem key="menu-item" onSelect={(event) => event.preventDefault()}>
          A
        </PluginDropdownMenuItem>
      </PluginDropdownMenuContent>
    </PluginDropdownMenu>,
    <PluginPopover key="popover">
      <PluginPopoverTrigger key="popover-trigger">Open</PluginPopoverTrigger>
      <PluginPopoverContent key="popover-content" side="right" align="start" portal={false}>
        A
      </PluginPopoverContent>
    </PluginPopover>,
    <PluginTooltipProvider key="tooltip-provider" delayDuration={200} skipDelayDuration={100}>
      <PluginTooltip key="tooltip">
        <PluginTooltipTrigger key="tooltip-trigger">Hover</PluginTooltipTrigger>
        <PluginTooltipContent key="tooltip-content" side="top">
          Tip
        </PluginTooltipContent>
      </PluginTooltip>
    </PluginTooltipProvider>,
  ];
}

function sheetAndDrawerAssertions(ui: PluginUIApi) {
  const {
    Drawer: PluginDrawer,
    DrawerContent: PluginDrawerContent,
    DrawerTrigger: PluginDrawerTrigger,
    Sheet: PluginSheet,
    SheetContent: PluginSheetContent,
    SheetTrigger: PluginSheetTrigger,
  } = ui;
  return [
    <PluginSheet key="sheet" open onOpenChange={() => {}}>
      <PluginSheetTrigger key="sheet-trigger">Open</PluginSheetTrigger>
      <PluginSheetContent key="sheet-content" side="left" showCloseButton={false}>
        A
      </PluginSheetContent>
    </PluginSheet>,
    <PluginDrawer key="drawer" direction="bottom" open onOpenChange={() => {}}>
      <PluginDrawerTrigger key="drawer-trigger">Open</PluginDrawerTrigger>
      <PluginDrawerContent key="drawer-content">A</PluginDrawerContent>
    </PluginDrawer>,
  ];
}

function tableAndPaginationAssertions(ui: PluginUIApi) {
  const {
    Pagination: PluginPagination,
    PaginationLink: PluginPaginationLink,
    Table: PluginTable,
    TableBody: PluginTableBody,
    TableCell: PluginTableCell,
    TableHead: PluginTableHead,
    TableHeader: PluginTableHeader,
    TableRow: PluginTableRow,
  } = ui;
  return [
    <PluginTable key="table">
      <PluginTableHeader key="table-header">
        <PluginTableRow key="table-head-row">
          <PluginTableHead key="table-head">Name</PluginTableHead>
        </PluginTableRow>
      </PluginTableHeader>
      <PluginTableBody key="table-body">
        <PluginTableRow key="table-body-row">
          <PluginTableCell key="table-cell">A</PluginTableCell>
        </PluginTableRow>
      </PluginTableBody>
    </PluginTable>,
    <PluginPagination key="pagination">
      <PluginPaginationLink key="pagination-link" href="/tasks?page=2" isActive>
        2
      </PluginPaginationLink>
    </PluginPagination>,
  ];
}

function appUiAssertions(ui: PluginUIApi) {
  const {
    Combobox: PluginCombobox,
    SettingsCard: PluginSettingsCard,
    SettingsSection: PluginSettingsSection,
  } = ui;
  return [
    <PluginCombobox
      key="combobox"
      options={[{ value: "a", label: "A" }]}
      value="a"
      onValueChange={() => {}}
      showSearch
      popoverSide="bottom"
    />,
    // @ts-expect-error Combobox requires options
    <PluginCombobox key="combobox-missing-options" value="a" onValueChange={() => {}} />,
    <PluginSettingsSection key="settings-section" title="General" description="Basics" framed>
      <PluginSettingsCard key="settings-card" size="sm" isDirty>
        Body
      </PluginSettingsCard>
    </PluginSettingsSection>,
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
    ui.Input as ComponentType<{
      value: string;
      onChange: (e: ChangeEvent<HTMLInputElement>) => void;
      onInput?: (e: FormEvent<HTMLInputElement>) => void;
    }>,
    ui.Textarea as ComponentType<{
      value: string;
      onChange: (e: ChangeEvent<HTMLTextAreaElement>) => void;
      onInput?: (e: FormEvent<HTMLTextAreaElement>) => void;
    }>,
    ui.TableCell as ComponentType<TdHTMLAttributes<HTMLTableCellElement>>,
    ui.Button as ComponentType<ButtonHTMLAttributes<HTMLButtonElement> & { variant?: string }>,
    ui.Input as ComponentType<InputHTMLAttributes<HTMLInputElement>>,
  ];
}

/** Never called: compile checks for toast options with React event annotations. */
export function toastOptionsAssertions(toast: PluginToastApi) {
  const options = {
    position: "bottom-right",
    action: {
      label: "Undo",
      onClick: (event: MouseEvent) => event.preventDefault(),
    },
  } satisfies PluginToastOptions;
  return toast("Saved", options);
}

describe("host.ui prop contract", () => {
  it("keeps the exported Button props usable as a plain object", () => {
    const props = { variant: "ghost", "data-testid": "x" } satisfies PluginButtonProps;
    expect(props.variant).toBe("ghost");
  });
});
