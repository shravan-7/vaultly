"use client";

import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { buttonStyles, toast } from "@/components/app";

/** A signing secret, shown the one time it can be. */
export function WebhookSecret({ secret, onDone }: { secret: string; onDone: () => void }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(secret);
      setCopied(true);
    } catch {
      toast.error("Couldn't copy", "Select the secret and copy it by hand.");
    }
  };
  return (
    <div className="space-y-5">
      <div className="border-border-subtle flex items-center gap-2 rounded-sm border px-3 py-2.5">
        <code
          className="text-foreground min-w-0 flex-1 font-mono text-[12.5px] break-all"
          aria-label="Signing secret"
        >
          {secret}
        </code>
        <button
          type="button"
          onClick={() => void copy()}
          aria-label="Copy signing secret"
          className="text-muted-foreground hover:text-foreground hover:bg-card flex size-8 shrink-0 items-center justify-center rounded-sm transition-colors"
        >
          {copied ? <Check size={14} strokeWidth={2} /> : <Copy size={14} strokeWidth={1.75} />}
        </button>
        <span role="status" className="sr-only">
          {copied ? "Signing secret copied" : ""}
        </span>
      </div>
      <p className="text-muted-foreground text-[13px] leading-relaxed">
        The receiver checks each request&apos;s <code>webhook-signature</code> with it. Any{" "}
        <a
          href="https://www.standardwebhooks.com"
          target="_blank"
          rel="noreferrer"
          className="text-sage underline"
        >
          Standard Webhooks
        </a>{" "}
        library does that.
      </p>
      <div className="flex justify-end">
        <button type="button" className={buttonStyles.primary} onClick={onDone}>
          Done
        </button>
      </div>
    </div>
  );
}
