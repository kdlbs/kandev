"use client";

import type { ReactNode } from "react";
import { IconUserPlus } from "@tabler/icons-react";
import { Avatar, AvatarFallback } from "@kandev/ui/avatar";
import type { ComboboxOption } from "@/components/combobox";
import type { Person } from "@/hooks/domains/users/use-assignable-people";
import { initialsFor } from "@/lib/user-initials";

// i18n-exempt: sentinel compared with ===, never displayed.
export const HUMAN_ASSIGNEE_UNASSIGNED = "__unassigned__";

export type HumanAssigneeVariant = "topbar" | "office";

export type HumanAssigneeViewer = {
  id: string;
  name: string;
};

type BuildOptionsInput = {
  variant: HumanAssigneeVariant;
  people: Person[];
  ready: boolean;
  assignee: string;
  viewer: HumanAssigneeViewer | null;
  nameFor: (userId: string) => string;
  labels: { unassigned: string; assignToMe: string };
};

export function shouldShowHumanAssignee(input: {
  assignee: string;
  ready: boolean;
  people: Person[];
  viewerId?: string;
}): boolean {
  if (input.assignee) return true;
  if (!input.ready) return false;
  return input.people.some((person) => person.id !== input.viewerId);
}

export function resolveHumanAssigneeName(input: {
  assignee: string;
  viewer: HumanAssigneeViewer | null;
  nameFor: (userId: string) => string;
}): string {
  const { assignee, viewer, nameFor } = input;
  if (!assignee) return "";
  const resolved = nameFor(assignee);
  if (viewer && assignee === viewer.id) {
    const viewerFallback = viewer.name || viewer.id;
    return resolved && resolved !== assignee ? resolved : viewerFallback;
  }
  return resolved || assignee;
}

function avatarLabel(name: string): ReactNode {
  return (
    <span className="flex min-w-0 items-center gap-1.5">
      <Avatar className="h-4 w-4 shrink-0" aria-hidden="true">
        <AvatarFallback className="text-[9px]">{initialsFor(name)}</AvatarFallback>
      </Avatar>
      <span className="truncate">{name}</span>
    </span>
  );
}

function PersonOption({
  value,
  label,
  keywords,
  avatarName,
  variant,
  renderMenu,
}: {
  value: string;
  label: string;
  keywords: string[];
  avatarName?: string;
  variant: HumanAssigneeVariant;
  renderMenu?: () => ReactNode;
}): ComboboxOption {
  if (variant === "office") {
    return { value, label, keywords };
  }
  const displayName = avatarName ?? label;
  return {
    value,
    label,
    keywords,
    renderLabel: renderMenu ?? (() => avatarLabel(displayName)),
    renderTriggerLabel: () => (
      <span data-testid="task-assignee-avatar" className="inline-flex items-center">
        <Avatar className="h-5 w-5 shrink-0" aria-hidden="true">
          <AvatarFallback className="text-[9px]">{initialsFor(displayName)}</AvatarFallback>
        </Avatar>
      </span>
    ),
  };
}

function unassignedOption(variant: HumanAssigneeVariant, label: string): ComboboxOption {
  const option: ComboboxOption = {
    value: HUMAN_ASSIGNEE_UNASSIGNED,
    label,
    keywords: ["none", "unassigned"],
  };
  if (variant === "office") {
    return {
      ...option,
      renderLabel: () => <span className="text-muted-foreground">{label}</span>,
    };
  }
  return {
    ...option,
    renderLabel: () => (
      <span className="flex items-center gap-1.5 text-muted-foreground">
        <IconUserPlus className="h-4 w-4 shrink-0 opacity-70" aria-hidden="true" />
        <span className="truncate">{label}</span>
      </span>
    ),
    renderTriggerLabel: () => (
      <span data-testid="task-assignee-add-icon" className="inline-flex items-center">
        <IconUserPlus className="h-4 w-4 shrink-0" aria-hidden="true" />
      </span>
    ),
  };
}

function selfOption(input: {
  variant: HumanAssigneeVariant;
  viewer: HumanAssigneeViewer;
  assignedToSelf: boolean;
  labels: { assignToMe: string };
  viewerName: string;
}): ComboboxOption {
  const { variant, viewer, assignedToSelf, labels, viewerName } = input;
  const label = assignedToSelf ? viewerName : labels.assignToMe;
  const keywords = assignedToSelf
    ? [viewerName, viewer.id]
    : [labels.assignToMe, viewerName, viewer.id, "me", "self"];
  if (assignedToSelf) {
    return PersonOption({
      value: viewer.id,
      label,
      keywords,
      avatarName: viewerName,
      variant,
    });
  }
  if (variant === "office") {
    return {
      value: viewer.id,
      label,
      keywords,
      renderLabel: () => <span className="font-medium">{label}</span>,
    };
  }
  return {
    value: viewer.id,
    label,
    keywords,
    renderLabel: () => <span className="font-medium">{label}</span>,
  };
}

export function buildHumanAssigneeOptions(input: BuildOptionsInput): ComboboxOption[] {
  const { variant, people, ready, assignee, viewer, nameFor, labels } = input;
  const options: ComboboxOption[] = [unassignedOption(variant, labels.unassigned)];
  const known = new Set<string>();

  if (ready && viewer) {
    known.add(viewer.id);
    const matching = people.find((person) => person.id === viewer.id);
    const viewerName = matching?.name || viewer.name || viewer.id;
    options.push(
      selfOption({
        variant,
        viewer,
        assignedToSelf: assignee === viewer.id,
        labels,
        viewerName,
      }),
    );
  }

  if (ready) {
    for (const person of people) {
      if (known.has(person.id)) continue;
      known.add(person.id);
      options.push(
        PersonOption({
          value: person.id,
          label: person.name,
          keywords: [person.name, person.id],
          variant,
        }),
      );
    }
  }

  if (assignee && !known.has(assignee)) {
    const savedName = resolveHumanAssigneeName({ assignee, viewer, nameFor });
    const savedOption = PersonOption({
      value: assignee,
      label: savedName,
      keywords: [savedName, assignee],
      avatarName: savedName,
      variant,
    });
    options.push(savedOption);
  }
  return options;
}
