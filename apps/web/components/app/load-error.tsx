import { RotateCcw } from "lucide-react";
import { buttonStyles } from "./styles";

/** A failed fetch inside a page: say so plainly and offer the retry. */
export function LoadError({ what, onRetry }: { what: string; onRetry: () => void }) {
  return (
    <div
      role="alert"
      className="border-env-line bg-env-ink-2 flex flex-wrap items-center justify-between gap-4 rounded-sm border p-5"
    >
      <p className="text-env-cream-mid text-[14px]">Couldn&apos;t load {what}.</p>
      <button type="button" className={buttonStyles.outline} onClick={onRetry}>
        <RotateCcw size={14} strokeWidth={1.75} aria-hidden="true" />
        Try again
      </button>
    </div>
  );
}
