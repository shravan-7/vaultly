"use client";

import { Check, Copy } from "lucide-react";
import { useCopied } from "@/hooks/use-copied";
import { copySecret, forgetCopiedSecret } from "@/lib/clipboard";
import { toast } from "./toast";

/** Copies a value, and says so: a tick to see, a word to hear. */
export function CopyButton({
  value,
  what,
  secret = false,
  explain,
  className = "",
}: {
  /** The text, or how to fetch it. */
  value: string | (() => Promise<string>);
  /** What it copies, as in "Copy link". */
  what: string;
  /** A secret's value: cleared from the clipboard a minute later. */
  secret?: boolean;
  /** Words for an error of fetching it. */
  explain?: (err: unknown) => string;
  className?: string;
}) {
  const { copied, markCopied } = useCopied(2000);
  const copy = async () => {
    let text: string | Promise<string> = value as string;
    let refused: unknown = null;
    if (typeof value !== "string") {
      text = value().catch((err: unknown) => {
        refused = err;
        throw err;
      });
    }
    try {
      if (secret) await copySecret(text);
      else {
        forgetCopiedSecret();
        await navigator.clipboard.writeText(await text);
      }
      markCopied();
    } catch {
      toast.error(
        "Couldn't copy",
        refused && explain
          ? explain(refused)
          : "Your browser blocked it. Select the text and copy it by hand.",
      );
    }
  };
  return (
    <>
      <button
        type="button"
        onClick={() => void copy()}
        aria-label={`Copy ${what}`}
        className={`text-muted-foreground hover:text-foreground hover:bg-muted flex size-10 shrink-0 items-center justify-center rounded-lg transition-colors ${className}`}
      >
        {copied ? <Check size={17} strokeWidth={2} /> : <Copy size={17} strokeWidth={1.75} />}
      </button>
      <span role="status" className="sr-only">
        {copied ? (secret ? "Copied. It leaves the clipboard in a minute." : "Copied") : ""}
      </span>
    </>
  );
}
