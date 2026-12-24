"use client";

import { Fragment, useEffect, useState } from "react";
import { Eye, EyeOff } from "lucide-react";
import { CopyButton } from "@/components/app/copy-button";
import { isOneTimeAddress } from "@/lib/secrets/one-time";
import type { SecretTypeSpec } from "@/lib/secrets/types";
import type { CustomField } from "@/types";
import { CopyCode, OneTimeCode } from "./one-time-code";

export const ONE_TIME_CODE = "One-time code";

/** A secret's (or version's) values, once opened. */
export interface OpenedValues {
  fields: Record<string, string>;
  customFields: CustomField[];
}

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
 *
 * Custom fields (Slice 9.2) follow the type's own, under their own names;
 * hidden ones stay masked until shown, one at a time, and copy either way.
 */
export function OpenedSheet({
  spec,
  values,
  customFields = [],
  note,
  sealDeadline,
  sealTotalMs,
}: {
  spec: SecretTypeSpec;
  values: Record<string, string>;
  customFields?: CustomField[] | null | undefined;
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
    sealDeadline != null && remaining > 0 && remaining <= 10 ? "Values hide in ten seconds" : "";

  return (
    <div className="reveal-dawn">
      <dl className="border-sage-line dawn-sweep bg-panel divide-border-subtle relative overflow-hidden rounded-lg border">
        {spec.fields.map((field) => {
          const value = values[field.name] ?? "";
          return (
            <Fragment key={field.name}>
              {field.oneTime && value && <CodeRow label={ONE_TIME_CODE} value={value} />}
              <OpenedValue
                label={field.label}
                value={value}
                multiline={!!field.multiline}
                hidden={!!field.oneTime}
              />
            </Fragment>
          );
        })}
        {(customFields ?? []).map((field) => (
          <Fragment key={`custom:${field.name}`}>
            {isOneTimeAddress(field.value) && (
              <CodeRow label={`${field.name} code`} value={field.value} />
            )}
            <OpenedValue
              label={field.name}
              value={field.value}
              multiline={field.value.includes("\n")}
              hidden={field.hidden}
            />
          </Fragment>
        ))}
        {/* The countdown line: quiet sage, draining to the re-seal. The
            timer is queryable (role=timer) but not live; the one-time
            warning below speaks. */}
        {sealDeadline != null && (
          <div className="border-border-subtle flex items-center gap-3 border-t px-4 py-2.5">
            <span
              role="timer"
              aria-live="off"
              className="text-faint font-mono text-[13px] tabular-nums"
            >
              {remaining > 0 ? `hides in ${remaining} s` : "hiding…"}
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
            <span className="text-lav microcap">Logged in the audit log</span>
          </div>
        )}
      </dl>
      <p className="text-muted-foreground mt-2 px-1 font-mono text-[13px] tabular-nums">{note}</p>
      {sealWarning && (
        <p role="status" className="sr-only">
          {sealWarning}
        </p>
      )}
    </div>
  );
}

/** The code a one-time key gives now, above the key itself. */
function CodeRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="grid gap-1 px-4 py-3 sm:grid-cols-[160px_minmax(0,1fr)_auto] sm:items-start sm:gap-4">
      <dt className="microcap break-words sm:pt-1">{label}</dt>
      <dd className="min-w-0 font-mono text-[13px] tabular-nums">
        <OneTimeCode value={value} />
      </dd>
      <span className="justify-self-start">
        <CopyCode value={value} what={label} className="-my-1" />
      </span>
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
  hidden = false,
}: {
  label: string;
  value: string;
  multiline: boolean;
  /** A hidden custom field: masked until shown. */
  hidden?: boolean;
}) {
  const [shown, setShown] = useState(!hidden);

  return (
    <div className="grid gap-1 px-4 py-3 sm:grid-cols-[160px_minmax(0,1fr)_auto] sm:items-start sm:gap-4">
      <dt className="microcap break-words sm:pt-1">{label}</dt>
      <dd
        className={`text-foreground min-w-0 font-mono text-[13px] break-all tabular-nums ${multiline ? "whitespace-pre-wrap" : ""}`}
      >
        {value === "" ? (
          <span className="text-faint">—</span>
        ) : shown ? (
          value
        ) : (
          <span className="text-faint tracking-[0.2em]" aria-label="hidden">
            ••••••••••••
          </span>
        )}
      </dd>
      {value !== "" && (
        <span className="flex items-center gap-1 justify-self-start">
          {hidden && (
            <button
              type="button"
              onClick={() => setShown(!shown)}
              aria-label={shown ? `Hide ${label}` : `Show ${label}`}
              className="text-muted-foreground hover:text-foreground hover:bg-muted -my-1 flex size-8 items-center justify-center rounded-lg transition-colors"
            >
              {shown ? (
                <EyeOff size={14} strokeWidth={1.75} />
              ) : (
                <Eye size={14} strokeWidth={1.75} />
              )}
            </button>
          )}
          <CopyButton secret value={value} what={label} className="-my-1" />
        </span>
      )}
    </div>
  );
}
