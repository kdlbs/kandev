"use client";

import * as React from "react";
import { SettingsRow } from "@/components/settings/settings-group";
import type { PluginSettingsRowProps } from "./types";

/**
 * Public plugin row adapter. Draft and discovery-target registration props
 * stay private; plugins receive only the layout, control, and accessibility
 * surface.
 */
export function PluginSettingsRowAdapter({
  label,
  description,
  descriptionId,
  control,
  controlId,
  touchTarget,
}: PluginSettingsRowProps) {
  return React.createElement(SettingsRow, {
    label: label as React.ReactNode,
    description: description as React.ReactNode,
    descriptionId,
    control: control as React.ReactNode,
    controlId,
    touchTarget,
  });
}
