"use client";

import { useEffect } from "react";
import { RotateCcw, TriangleAlert } from "lucide-react";
import { PageHeader } from "@/components/app";

/**
 * App Error - a surface that failed, inside the shell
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
        title="This surface failed to load"
        description="Something went wrong rendering the page. Your session is intact — try again."
      />

      <div className="bg-env-ink-2 border-env-line mt-8 rounded-sm border p-6 sm:p-8">
        <div className="flex items-start gap-4">
          <span
            aria-hidden="true"
            className="border-env-line bg-env-cream-faint text-env-cream-mid flex size-10 shrink-0 items-center justify-center rounded-sm border"
          >
            <TriangleAlert size={18} strokeWidth={1.75} />
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-env-cream-mid text-[13px] leading-relaxed">
              If it keeps failing, check the browser console — the error is logged there with its
              digest.
            </p>
            {error.digest && (
              <p className="env-num text-env-cream-dim mt-2 text-[11px]">digest: {error.digest}</p>
            )}
            <button
              type="button"
              onClick={reset}
              className="text-env-cream border-env-cream-dim hover:bg-env-cream-faint mt-5 inline-flex h-10 items-center gap-2 rounded-sm border px-4 text-[13px] font-medium transition-colors"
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
