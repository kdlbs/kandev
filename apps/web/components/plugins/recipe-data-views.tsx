"use client";

import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Empty, EmptyHeader, EmptyTitle } from "@kandev/ui/empty";
import {
  Table as TablePrimitive,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@kandev/ui/table";
import { Tabs as TabsPrimitive, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { cn } from "@kandev/ui/utils";
import { useTouchTargets } from "./use-touch-targets";

export type TableColumn = {
  readonly key: string;
  readonly label: string;
  readonly align?: "left" | "right";
};

export type TableProps = {
  columns: readonly TableColumn[];
  rows: readonly Record<string, ReactNode>[];
  emptyText?: string;
};

function EmptyMessage({ text }: { text: string }) {
  return (
    <div data-testid="recipe-table-empty" className="min-w-0 max-w-full">
      <Empty className="min-w-0 px-3 py-6 text-left">
        <EmptyHeader>
          <EmptyTitle className="text-sm">{text}</EmptyTitle>
        </EmptyHeader>
      </Empty>
    </div>
  );
}

type ScrollEdges = { left: boolean; right: boolean };

const NO_SCROLL_EDGES: ScrollEdges = { left: false, right: false };

function readScrollEdges(element: HTMLElement | null): ScrollEdges {
  if (!element) return NO_SCROLL_EDGES;
  return {
    left: element.scrollLeft > 1,
    right: element.scrollWidth - element.clientWidth - element.scrollLeft > 1,
  };
}

function TableScrollArea({ children }: { children: ReactNode }) {
  const scrollerRef = useRef<HTMLDivElement>(null);
  const [edges, setEdges] = useState<ScrollEdges>(NO_SCROLL_EDGES);

  const syncEdges = useCallback(() => {
    const next = readScrollEdges(scrollerRef.current);
    setEdges((previous) =>
      previous.left === next.left && previous.right === next.right ? previous : next,
    );
  }, []);

  useEffect(() => {
    syncEdges();
  }, [syncEdges, children]);

  useEffect(() => {
    const element = scrollerRef.current;
    if (!element) return;
    let observer: ResizeObserver | undefined;
    if (typeof ResizeObserver !== "undefined") {
      observer = new ResizeObserver(syncEdges);
      observer.observe(element);
      const table = element.querySelector("table");
      if (table) observer.observe(table);
    }
    window.addEventListener("resize", syncEdges);
    return () => {
      observer?.disconnect();
      window.removeEventListener("resize", syncEdges);
    };
  }, [syncEdges]);

  return (
    <div data-testid="recipe-table-frame" className="relative min-w-0 max-w-full">
      <div
        ref={scrollerRef}
        data-testid="recipe-table-scroll"
        onScroll={syncEdges}
        className="min-w-0 max-w-full overflow-x-auto [scrollbar-width:thin] [&>[data-slot=table-container]]:overflow-visible"
      >
        {children}
      </div>
      {edges.left ? (
        <div
          aria-hidden="true"
          data-testid="recipe-table-fade-left"
          className="pointer-events-none absolute inset-y-0 left-0 w-6 bg-gradient-to-r from-card to-transparent"
        />
      ) : null}
      {edges.right ? (
        <div
          aria-hidden="true"
          data-testid="recipe-table-fade-right"
          className="pointer-events-none absolute inset-y-0 right-0 w-6 bg-gradient-to-l from-card to-transparent"
        />
      ) : null}
    </div>
  );
}

export function Table({ columns, rows, emptyText }: TableProps) {
  const { t } = useTranslation();
  if (columns.length === 0 || rows.length === 0) {
    return <EmptyMessage text={emptyText ?? t("plugins:chatCardTableEmpty")} />;
  }
  return (
    <TableScrollArea>
      <TablePrimitive aria-label={t("plugins:chatCardTableLabel")}>
        <TableHeader>
          <TableRow>
            {columns.map((column) => (
              <TableHead
                key={column.key}
                scope="col"
                className={cn(column.align === "right" && "text-right tabular-nums")}
              >
                {column.label}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row, rowIndex) => (
            <TableRow key={rowIndex}>
              {columns.map((column) => (
                <TableCell
                  key={column.key}
                  className={cn(column.align === "right" && "text-right tabular-nums")}
                >
                  {row[column.key] ?? null}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </TablePrimitive>
    </TableScrollArea>
  );
}

export type TabItem = {
  readonly value: string;
  readonly label: string;
  readonly content: ReactNode;
};

export type TabsProps = {
  items: readonly TabItem[];
  value?: string;
  defaultValue?: string;
  onValueChange?: (value: string) => void;
};

function hasItem(items: readonly TabItem[], value: string | undefined): value is string {
  return value !== undefined && items.some((item) => item.value === value);
}

export function Tabs({ items, value, defaultValue, onValueChange }: TabsProps) {
  const { t } = useTranslation();
  const touchTargets = useTouchTargets();
  const isControlled = value !== undefined;
  const [internalValue, setInternalValue] = useState<string | undefined>(() =>
    hasItem(items, defaultValue) ? defaultValue : items[0]?.value,
  );

  if (items.length === 0) return null;

  const firstValue = items[0].value;
  const preferredValue = isControlled ? value : internalValue;
  const activeValue = hasItem(items, preferredValue) ? preferredValue : firstValue;

  function handleValueChange(next: string) {
    if (!isControlled) setInternalValue(next);
    onValueChange?.(next);
  }

  return (
    <TabsPrimitive value={activeValue} onValueChange={handleValueChange} className="min-w-0">
      <TabsList
        aria-label={t("plugins:chatCardTabsLabel")}
        className={cn(
          "w-full min-w-0 max-w-full justify-start overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden",
          touchTargets && "group-data-horizontal/tabs:h-11 p-0",
        )}
      >
        {items.map((item) => (
          <TabsTrigger
            key={item.value}
            value={item.value}
            className={cn(
              "cursor-pointer",
              touchTargets &&
                "h-11 rounded-lg px-2 data-[state=active]:ring-1 data-[state=active]:ring-border data-[state=active]:ring-inset",
            )}
          >
            {item.label}
          </TabsTrigger>
        ))}
      </TabsList>
      {items.map((item) => (
        <TabsContent key={item.value} value={item.value} className="min-w-0">
          {item.content}
        </TabsContent>
      ))}
    </TabsPrimitive>
  );
}
