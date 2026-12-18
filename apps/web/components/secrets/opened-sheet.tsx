"use client";

import { useEffect, useState } from "react";
import { Check, Copy } from "lucide-react";
import { toast } from "@/components/app";
import { useCopied } from "@/hooks/use-copied";
import type { SecretTypeSpec } from "@/lib/secrets/types";

/**
 * OpenedSheet - decrypted values under the pastel dawn
 *
 * The one authored motion moment in the product (DESIGN.md): the values
 * fade in while a translucent sage wash sweeps across them once. While
 * open, a thin sage line drains toward the re-seal — the parent owns the
 * timer; this sheet only draws it — and the open itself is already
 * recorded in the audit log, so the sheet says so. `note` is the quiet
 * line under the values. Surfaces without a re-seal timer (version
 * history, public shares) pass no deadline and get no countdown.
 */
export function OpenedSheet({
  spec,
  values,
  note,
  sealDeadline,
  sealTotalMs,
}: {
  spec: SecretTypeSpec;
  values: Record<string, string>;
  note: string;
  /** Epoch ms when the parent re-seals the values; omit if it doesn't. */
  sealDeadline?: number;
  /** Full open window, for the countdown line's scale. */
  sealTotalMs?: number;
}) {
  const remaining = useCountdown(sealDeadline);
  // One polite word when the window is nearly spent — not a chatter of
  // per-second announcements. Screen readers otherwise learn of the
  // re-seal only when the values are already gone. The message is
  // constant ("ten seconds"), so the live region speaks once, on mount;
  // the ticking numeral above stays visual.
  const sealWarning =
    sealDeadline != null && remaining > 0 && remaining <= 10 ? "Values seal in ten seconds" : "";

  return (
    <div className="reveal-dawn">
      <dl className="border-sage-line dawn-sweep bg-panel divide-border-subtle relative overflow-hidden rounded-lg border">
        {spec.fields.map((field) => (
          <OpenedValue
            key={field.name}
            label={field.label}
            value={values[field.name] ?? ""}
            multiline={!!field.multiline}
          />
        ))}
        {/* The countdown line: quiet sage, draining to the re-seal. The
            timer is queryable (role=timer) but not live; the one-time
            warning below speaks. */}
        {sealDeadline != null && (
          <div className="border-border-subtle flex items-center gap-3 border-t px-4 py-2.5">
            <span
              role="timer"
              aria-live="off"
              className="text-faint font-mono text-[11px] tabular-nums"
            >
              {remaining > 0 ? `seals in ${remaining} s` : "sealing…"}
            </span>
            <span
              aria-hidden="true"
              className="bg-border h-[3px] flex-1 overflow-hidden rounded-full"
            >
              <span
                className="bg-sage block h-full rounded-full transition-[width] duration-1000 ease-linear"
                style={{
                  width: `${
                    sealTotalMs ? Math.max(0, Math.min(100, (remaining * 1000) / sealTotalMs)) : 100
                  }%`,
                }}
              />
            </span>
            <span className="text-lav microcap">
              open recorded
              <span className="sr-only"> — every reveal lands in the audit log</span>
            </span>
          </div>
        )}
      </dl>
      <p className="text-muted-foreground mt-2 px-1 font-mono text-[12px] tabular-nums">{note}</p>
      {sealWarning && (
        <p role="status" className="sr-only">
          {sealWarning}
        </p>
      )}
    </div>
  );
}

/** Ticks once a second; returns whole seconds left (never below 0). */
function useCountdown(deadline: number | undefined) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (deadline == null) return;
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [deadline]);
  return deadline == null ? 0 : Math.max(0, Math.ceil((deadline - now) / 1000));
}

function OpenedValue({
  label,
  value,
  multiline,
}: {
  label: string;
  value: string;
  multiline: boolean;
}) {
  const { copied, markCopied } = useCopied(1500);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      markCopied();
    } catch {
      toast.error("Couldn't copy", "Your browser blocked clipboard access.");
    }
  };

  return (
    <div className="grid gap-1 px-4 py-3 sm:grid-cols-[160px_minmax(0,1fr)_auto] sm:items-start sm:gap-4">
      <dt className="microcap text-[11px] sm:pt-1">{label}</dt>
      <dd
        className={`text-foreground min-w-0 font-mono text-[13px] break-all tabular-nums ${multiline ? "whitespace-pre-wrap" : ""}`}
      >
        {value === "" ? <span className="text-faint">—</span> : value}
      </dd>
      {value !== "" && (
        <button
          type="button"
          onClick={() => void copy()}
          aria-label={`Copy ${label}`}
          className="text-muted-foreground hover:text-foreground hover:bg-muted -my-1 flex size-8 items-center justify-center justify-self-start rounded-lg transition-colors"
        >
          {copied ? <Check size={14} strokeWidth={2} /> : <Copy size={14} strokeWidth={1.75} />}
        </button>
      )}
    </div>
  );
}
