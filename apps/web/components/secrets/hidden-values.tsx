"use client";

import { useEffect, useState } from "react";
import { Eye, EyeOff } from "lucide-react";
import { toast } from "@/components/app";
import { CopyButton } from "@/components/app/copy-button";
import { useRevealField } from "@/lib/secrets/hooks";
import type { SecretTypeSpec } from "@/lib/secrets/types";
import type { OutlineField } from "@/types";
import { fieldError } from "./field-error";
import { CopyCode, OneTimeCode } from "./one-time-code";
import { ONE_TIME_CODE, OpenWebsite } from "./opened-sheet";
import { valueName, valueRow } from "./values-panel";

/**
 * HiddenValues - a secret's fields before Reveal opens them all
 *
 * With an outline (ADR-103) only the fields it has are listed, and what isn't
 * secret can be read: whose login it is, which host. Each hidden one can be
 * copied without ever being drawn, or shown alone. The server decrypts and
 * sends that one field, and the audit log names it.
 */
export function HiddenValues({
  vaultId,
  secretId,
  spec,
  outline,
  canOpen,
  hideAfterMs,
}: {
  vaultId: string;
  secretId: string;
  spec: SecretTypeSpec;
  /** Absent for someone who may not open it, or when it couldn't be had. */
  outline?: OutlineField[] | undefined;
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

  const rows: { name: string; label: string; value: string | null; oneTime: boolean }[] = outline
    ? outline.map(({ name, custom, value }) => {
        const own = custom ? undefined : spec.fields.find((f) => f.name === name);
        return { name, label: own?.label ?? name, value, oneTime: !!own?.oneTime };
      })
    : spec.fields.map((f) => ({ ...f, value: null, oneTime: !!f.oneTime }));

  return (
    <dl className="divide-border divide-y">
      {rows.map((field) => {
        if (field.value !== null) {
          return (
            <PlainValue
              key={field.name}
              label={field.label}
              value={field.value}
              link={field.name === "url"}
            />
          );
        }
        const open = shown?.field === field.name;
        const label = field.oneTime ? ONE_TIME_CODE : field.label;
        const value = open ? shown.value : () => revealField(field.name);
        return (
          <div key={field.name} className={valueRow}>
            <dt className={valueName}>{label}</dt>
            {open ? (
              <dd className="text-foreground font-mono text-base break-all whitespace-pre-wrap">
                {field.oneTime && shown.value ? <OneTimeCode value={shown.value} /> : shown.value}
              </dd>
            ) : (
              <dd className="text-faint font-mono text-base tracking-[0.2em]" aria-label="hidden">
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
                  className="text-muted-foreground hover:text-foreground hover:bg-muted flex size-10 items-center justify-center rounded-lg transition-colors"
                >
                  {open ? (
                    <EyeOff size={17} strokeWidth={1.75} />
                  ) : (
                    <Eye size={17} strokeWidth={1.75} />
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

/** A field that isn't secret: there to read, and to copy without a record. */
function PlainValue({ label, value, link }: { label: string; value: string; link: boolean }) {
  return (
    <div className={valueRow}>
      <dt className={valueName}>{label}</dt>
      <dd className="text-foreground min-w-0 font-mono text-base break-all whitespace-pre-wrap">
        {value}
      </dd>
      <dd className="flex items-center">
        {link && <OpenWebsite address={value} />}
        <CopyButton value={value} what={label} />
      </dd>
    </div>
  );
}
