"use client";

import { CopyButton } from "@/components/app/copy-button";
import { buttonStyles } from "@/components/app";

/** A signing secret, shown the one time it can be. */
export function WebhookSecret({ secret, onDone }: { secret: string; onDone: () => void }) {
  return (
    <div className="space-y-5">
      <div className="border-border-subtle flex items-center gap-2 rounded-sm border px-3 py-2.5">
        <code
          className="text-foreground min-w-0 flex-1 font-mono text-[13px] break-all"
          aria-label="Signing secret"
        >
          {secret}
        </code>
        <CopyButton value={secret} what="signing secret" />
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
