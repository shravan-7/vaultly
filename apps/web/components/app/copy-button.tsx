"use client";

import { Check, Copy } from "lucide-react";
import { useCopied } from "@/hooks/use-copied";
import { toast } from "./toast";

/** Copies a value, and says so: a tick to see, a word to hear. */
export function CopyButton({
  value,
  what,
  className = "",
}: {
  value: string;
  /** What it copies, as in "Copy link". */
  what: string;
  className?: string;
}) {
  const { copied, markCopied } = useCopied(2000);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      markCopied();
    } catch {
      toast.error("Couldn't copy", "Your browser blocked it. Select the text and copy it by hand.");
    }
  };
  return (
    <>
      <button
        type="button"
        onClick={() => void copy()}
        aria-label={`Copy ${what}`}
        className={`text-muted-foreground hover:text-foreground hover:bg-muted flex size-8 shrink-0 items-center justify-center rounded-lg transition-colors ${className}`}
      >
        {copied ? <Check size={14} strokeWidth={2} /> : <Copy size={14} strokeWidth={1.75} />}
      </button>
      <span role="status" className="sr-only">
        {copied ? "Copied" : ""}
      </span>
    </>
  );
}
