"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";

/**
 * CopyCommand - a quiet per-line copy affordance for install commands
 *
 * The one place on the marketing page where a value is meant to be pasted
 * into a terminal, so it gets the mono treatment and an icon-only copy
 * button with an accessible name; "copied" is a check for two seconds.
 */
export function CopyCommand({ command }: { command: string }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(command);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard unavailable (permissions, http): the text is still selectable.
    }
  };
  return (
    <button
      type="button"
      onClick={() => void copy()}
      aria-label={`Copy command: ${command}`}
      className="text-faint hover:text-foreground hover:bg-muted ml-2 inline-flex size-8 shrink-0 items-center justify-center rounded-md transition-colors"
    >
      {copied ? (
        <Check size={13} strokeWidth={2} aria-hidden="true" />
      ) : (
        <Copy size={13} strokeWidth={1.75} aria-hidden="true" />
      )}
    </button>
  );
}
