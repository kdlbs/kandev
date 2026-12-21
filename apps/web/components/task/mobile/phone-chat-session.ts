"use client";

import { createContext } from "react";

// Only a managed phone chat with a matching header can move its actions.
export const PhoneChatSession = createContext<string | null>(null);
