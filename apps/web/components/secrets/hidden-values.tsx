"use client";

import { useEffect, useState } from "react";
import { Eye, EyeOff } from "lucide-react";
import { toast } from "@/components/app";
import { CopyButton } from "@/components/app/copy-button";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { useRevealField } from "@/lib/secrets/hooks";
import type { SecretTypeSpec } from "@/lib/secrets/types";
import { CopyCode, OneTimeCode } from "./one-time-code";
import { ONE_TIME_CODE } from "./opened-sheet";

/** Why one field couldn't be had, in words. */
export function fieldError(err: unknown): string {
  return getErrorCode(err) === "not_found"
    ? "This secret has no value there."
    : getErrorMessage(err);
}

/**
 * HiddenValues - a secret's fields before Reveal opens them all
 *
 * Each can be copied without ever being drawn, or shown alone. The server
 * decrypts and sends that one field, and the audit log names it.
 */
export function HiddenValues({
  vaultId,
  secretId,
  spec,
  canOpen,
  hideAfterMs,
}: {
  vaultId: string;
  secretId: string;
  spec: SecretTypeSpec;
  canOpen: boolean;
  hideAfterMs: number;
}) {
  const { mutateAsync: revealField, isPending } = useRevealField(vaultId, secretId);
  const [shown, setShown] = useState<{ field: string; value: string } | null>(null);

  useEffect(() => {
    if (!shown) return;
    const timer = setTimeout(() => setShown(null), hideAfterMs);
    return () => clearTimeout(timer);
  }, [shown, hideAfterMs]);

  const show = async (field: string) => {
    try {
      setShown({ field, value: await revealField(field) });
    } catch (err) {
      toast.error("Couldn't show the value", fieldError(err));
    }
  };

  return (
    <dl className="border-border bg-card divide-border-subtle divide-y rounded-xl border">
      {spec.fields.map((field) => {
        const open = shown?.field === field.name;
        const label = field.oneTime ? ONE_TIME_CODE : field.label;
        const value = open ? shown.value : () => revealField(field.name);
        return (
          <div
            key={field.name}
            className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 px-4 py-2 sm:grid-cols-[160px_minmax(0,1fr)_auto]"
          >
            <dt className="microcap col-span-2 sm:col-span-1">{label}</dt>
            {open ? (
              <dd className="text-foreground font-mono text-[13px] break-all whitespace-pre-wrap">
                {field.oneTime && shown.value ? <OneTimeCode value={shown.value} /> : shown.value}
              </dd>
            ) : (
              <dd
                className="text-faint font-mono text-[13px] tracking-[0.2em] tabular-nums"
                aria-label="hidden"
              >
                ••••••••••••
              </dd>
            )}
            {canOpen && (
              <dd className="flex items-center">
                <button
                  type="button"
                  aria-label={`${open ? "Hide" : "Show"} ${label}`}
                  disabled={isPending}
                  onClick={() => (open ? setShown(null) : void show(field.name))}
                  className="text-muted-foreground hover:text-foreground hover:bg-muted flex size-8 items-center justify-center rounded-lg transition-colors"
                >
                  {open ? (
                    <EyeOff size={14} strokeWidth={1.75} />
                  ) : (
                    <Eye size={14} strokeWidth={1.75} />
                  )}
                </button>
                {field.oneTime ? (
                  <CopyCode value={value} what={label} explain={fieldError} />
                ) : (
                  <CopyButton secret value={value} what={label} explain={fieldError} />
                )}
              </dd>
            )}
          </div>
        );
      })}
    </dl>
  );
}
