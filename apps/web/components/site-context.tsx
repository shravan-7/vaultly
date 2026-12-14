"use client";

import { createContext, useContext } from "react";
import { DEFAULT_SOURCE_URL } from "@/lib/site";

/**
 * The instance's source URL, read on the server (lib/site-server.ts) and
 * handed to client components below the app shell.
 */
const SourceUrlContext = createContext<string>(DEFAULT_SOURCE_URL);

export function SourceUrlProvider({
  sourceUrl,
  children,
}: {
  sourceUrl: string;
  children: React.ReactNode;
}) {
  return <SourceUrlContext.Provider value={sourceUrl}>{children}</SourceUrlContext.Provider>;
}

export function useSourceUrl(): string {
  return useContext(SourceUrlContext);
}
