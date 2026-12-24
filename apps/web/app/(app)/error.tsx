"use client";

import { useEffect } from "react";
import { RotateCcw, TriangleAlert } from "lucide-react";
import { PageHeader } from "@/components/app";

/**
 * App Error - a page that failed, inside the shell
 *
 * The shell and session survive the failure; the page itself offers a
 * plain recovery. Errors are corrections, not irreversible facts - no
 * red stamp here, just the way back.
 */
export default function AppError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    console.error(error);
  }, [error]);

  return (
    <div className="mx-auto max-w-3xl">
      <PageHeader
        title="This page failed to load"
        description="Something went wrong. You're still signed in, and nothing you stored was changed."
      />

      <div className="bg-panel border-border mt-8 rounded-sm border p-6 sm:p-8">
        <div className="flex items-start gap-4">
          <span
            aria-hidden="true"
            className="border-border bg-muted text-muted-foreground flex size-10 shrink-0 items-center justify-center rounded-sm border"
          >
            <TriangleAlert size={18} strokeWidth={1.75} />
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-muted-foreground text-[13px] leading-relaxed">
              Try again. If it keeps failing, tell whoever runs this Vaultly
              {error.digest ? ", with this reference:" : "."}
            </p>
            {error.digest && (
              <p className="text-faint mt-2 font-mono text-[13px] tabular-nums">{error.digest}</p>
            )}
            <button
              type="button"
              onClick={reset}
              className="text-foreground border-border hover:bg-muted mt-5 inline-flex h-10 items-center gap-2 rounded-sm border px-4 text-[13px] font-medium transition-colors"
            >
              <RotateCcw size={15} strokeWidth={1.75} aria-hidden="true" />
              Try again
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
