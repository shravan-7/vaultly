"use client";

import { useEffect } from "react";
import { RotateCcw } from "lucide-react";
import { PageHeader, buttonStyles } from "@/components/app";

/**
 * App Error - a page that failed, inside the shell
 *
 * The shell and session survive the failure; the page itself offers a
 * plain recovery.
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
    <div className="max-w-3xl">
      <PageHeader
        title="This page failed to load"
        description="Something went wrong. You're still signed in, and nothing you stored was changed."
      />

      <p className="text-muted-foreground mt-7 text-base">
        Try again. If it keeps failing, tell whoever runs this Vaultly
        {error.digest ? ", with this reference:" : "."}
      </p>
      {error.digest && <p className="text-foreground mt-2 font-mono text-base">{error.digest}</p>}
      <button type="button" onClick={reset} className={`${buttonStyles.outline} mt-6`}>
        <RotateCcw size={17} strokeWidth={1.75} aria-hidden="true" />
        Try again
      </button>
    </div>
  );
}
