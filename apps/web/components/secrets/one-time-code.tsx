"use client";

import { useEffect, useState } from "react";
import { CopyButton } from "@/components/app/copy-button";
import { canMakeCodes, oneTimeCode, parseOneTimeKey } from "@/lib/secrets/one-time";

const NEEDS_HTTPS = "Codes need https://. Ask whoever runs this Vaultly.";
const BAD_KEY = "Codes can't be made from this key.";

/** Why no code could be made, in words. */
export class CodeError extends Error {}

/** The code for a key right now, for copying without showing it. */
export async function currentCode(raw: string): Promise<string> {
  if (!canMakeCodes()) throw new CodeError(NEEDS_HTTPS);
  const key = parseOneTimeKey(raw);
  if (!key) throw new CodeError(BAD_KEY);
  return oneTimeCode(key, Date.now());
}

/** OneTimeCode - the code a stored key gives, and how long it lasts. */
export function OneTimeCode({ value }: { value: string }) {
  const [now, setNow] = useState(() => Date.now());
  const [made, setMade] = useState<{ code: string; step: number } | null>(null);
  const key = parseOneTimeKey(value);
  const usable = !!key && canMakeCodes();
  const step = key ? Math.floor(now / 1000 / key.period) : 0;

  useEffect(() => {
    if (!usable) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [usable]);

  useEffect(() => {
    const parsed = parseOneTimeKey(value);
    if (!parsed || !canMakeCodes()) return;
    let current = true;
    void oneTimeCode(parsed, step * parsed.period * 1000).then((code) => {
      if (current) setMade({ code, step });
    });
    return () => {
      current = false;
    };
  }, [value, step]);

  if (!key || !usable) {
    return <span className="text-muted-foreground">{key ? NEEDS_HTTPS : BAD_KEY}</span>;
  }
  const left = key.period - (Math.floor(now / 1000) % key.period);
  const half = Math.ceil(key.digits / 2);
  return (
    <span className="flex flex-wrap items-baseline gap-x-3">
      <span className="text-foreground text-base font-semibold tracking-wider">
        {made?.step === step ? `${made.code.slice(0, half)} ${made.code.slice(half)}` : "…"}
      </span>
      <span className="text-faint" aria-hidden="true">
        {left} s
      </span>
    </span>
  );
}

/** Copies the code a key gives at the moment it's pressed. */
export function CopyCode({
  value,
  what,
  explain,
  className = "",
}: {
  value: string | (() => Promise<string>);
  what: string;
  explain?: (err: unknown) => string;
  className?: string;
}) {
  return (
    <CopyButton
      secret
      value={async () => currentCode(typeof value === "string" ? value : await value())}
      what={what}
      explain={(err) => (err instanceof CodeError ? err.message : (explain?.(err) ?? BAD_KEY))}
      className={className}
    />
  );
}
