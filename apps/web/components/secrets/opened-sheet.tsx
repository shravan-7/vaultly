"use client";

import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { toast } from "@/components/app";
import type { SecretTypeSpec } from "@/lib/secrets/types";

/**
 * OpenedSheet - decrypted values on the cream "opened" sheet
 *
 * The design's opened material (DESIGN.md): cream ground, ink text, one
 * lifted sheet, with a copy control per value. `note` is the line under the
 * sheet (e.g. when it re-seals).
 */
export function OpenedSheet({
  spec,
  values,
  note,
}: {
  spec: SecretTypeSpec;
  values: Record<string, string>;
  note: string;
}) {
  return (
    <div className="env-cream-field env-shadow-paper env-reveal rounded-sm p-1.5">
      <dl className="border-env-cream-line divide-env-cream-line divide-y rounded-sm border">
        {spec.fields.map((field) => (
          <OpenedValue
            key={field.name}
            label={field.label}
            value={values[field.name] ?? ""}
            multiline={!!field.multiline}
          />
        ))}
      </dl>
      <p className="env-num text-env-ink-mid px-3 pt-2 pb-1 text-[11px]">{note}</p>
    </div>
  );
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
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      toast.error("Couldn't copy", "Your browser blocked clipboard access.");
    }
  };

  return (
    <div className="grid gap-1 px-4 py-3 sm:grid-cols-[160px_minmax(0,1fr)_auto] sm:items-start sm:gap-4">
      <dt className="env-label text-[10px] sm:pt-1">{label}</dt>
      <dd
        className={`env-num text-env-ink min-w-0 text-[13px] break-all ${multiline ? "whitespace-pre-wrap" : ""}`}
      >
        {value === "" ? <span className="text-env-ink-dim">—</span> : value}
      </dd>
      {value !== "" && (
        <button
          type="button"
          onClick={() => void copy()}
          aria-label={`Copy ${label}`}
          className="text-env-ink-mid hover:text-env-ink hover:bg-env-cream-2 -my-1 flex size-8 items-center justify-center justify-self-start rounded-sm transition-colors"
        >
          {copied ? <Check size={14} strokeWidth={2} /> : <Copy size={14} strokeWidth={1.75} />}
        </button>
      )}
    </div>
  );
}
