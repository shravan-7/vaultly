import { RotateCcw, WifiOff } from "lucide-react";
import { buttonStyles } from "./styles";

/** A failed fetch inside a page: say so plainly, name the likely cause, and offer the retry. */
export function LoadError({ what, onRetry }: { what: string; onRetry: () => void }) {
  const offline = typeof navigator !== "undefined" && navigator.onLine === false;
  return (
    <div
      role="alert"
      className="border-border bg-panel flex flex-wrap items-center justify-between gap-4 rounded-lg border p-5"
    >
      <p className="text-muted-foreground flex items-center gap-2.5 text-[14px]">
        {offline && (
          <WifiOff size={15} strokeWidth={1.75} aria-hidden="true" className="text-faint" />
        )}
        {offline
          ? `You appear to be offline — ${what} will load once the connection returns.`
          : `Couldn't load ${what}.`}
      </p>
      <button type="button" className={buttonStyles.outline} onClick={onRetry}>
        <RotateCcw size={14} strokeWidth={1.75} aria-hidden="true" />
        Try again
      </button>
    </div>
  );
}
