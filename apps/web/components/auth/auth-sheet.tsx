"use client";

import { forwardRef, useState, type InputHTMLAttributes, type ReactNode } from "react";
import Link from "next/link";
import { Eye, EyeOff } from "lucide-react";
import { Logo } from "@/components/logo";
import type { PasswordStrength } from "@/lib/auth/password-policy";

/**
 * The auth pages' building blocks: the opened cream sheet with its brand
 * header, a labelled field, a password input with a show/hide toggle, the
 * strength meter, and the primary submit. Same materials as sign-in and
 * sign-up, so the account-recovery pages read as part of one flow.
 */

export const authInputClass =
  "font-mono tabular-nums mt-2 w-full rounded-sm border border-border-subtle bg-card px-3 py-2.5 text-[13px] text-foreground transition-colors placeholder:text-faint focus:border-sage-fill focus:outline-none disabled:cursor-not-allowed disabled:opacity-50";

export const authLinkClass =
  "decoration-sage-wash text-sage hover:text-foreground underline underline-offset-[4px] transition-colors";

export const authPrimaryClass =
  "font-mono tabular-nums bg-sage-fill text-sage-ink hover:bg-sage-fill-hover inline-flex h-11 w-full items-center justify-center gap-2 rounded-sm px-6 text-[13px] font-semibold tracking-wide transition-colors disabled:pointer-events-none disabled:opacity-50";

interface AuthSheetProps {
  eyebrow: string;
  title: string;
  subtitle?: string;
  /** A retryable error: correction ink, never the irreversible stamp. */
  error?: string | null;
  children: ReactNode;
  footer?: ReactNode;
}

export function AuthSheet({ eyebrow, title, subtitle, error, children, footer }: AuthSheetProps) {
  return (
    <div className="bg-card shadow-card reveal-dawn rounded-sm p-1.5">
      <div className="border-border-subtle rounded-sm border px-6 py-8 sm:px-8">
        <div className="mb-8">
          <Link
            href="/"
            className="inline-flex transition-opacity hover:opacity-90"
            aria-label="Vaultly home"
          >
            <Logo size={36} />
          </Link>
          <p className="microcap text-muted-foreground mt-8">{eyebrow}</p>
          <h1 className="text-foreground mt-2 text-2xl font-semibold tracking-[-0.02em]">
            {title}
          </h1>
          {subtitle && (
            <p className="text-muted-foreground mt-2 font-mono text-[12.5px] leading-relaxed tabular-nums">
              {subtitle}
            </p>
          )}
        </div>
        {error && (
          <p
            role="alert"
            className="text-error mb-6 font-mono text-[12px] leading-relaxed tabular-nums"
          >
            {error}
          </p>
        )}
        {children}
        {footer && (
          <div className="text-muted-foreground border-border-subtle mt-6 border-t pt-5 text-center font-mono text-[12.5px] tabular-nums">
            {footer}
          </div>
        )}
      </div>
    </div>
  );
}

/** A field's microcap label, error line, and the input itself. */
export function AuthField({
  id,
  label,
  error,
  children,
}: {
  id: string;
  label: string;
  error?: string | undefined;
  children: ReactNode;
}) {
  return (
    <div>
      <label htmlFor={id}>
        <span className="text-muted-foreground block font-mono text-[10px] tracking-[0.18em] uppercase tabular-nums">
          {label}
        </span>
      </label>
      {children}
      {error && (
        <p id={`${id}-error`} className="text-error mt-1.5 font-mono text-[11.5px] tabular-nums">
          {error}
        </p>
      )}
    </div>
  );
}

/** A password input with a show/hide toggle; forwards react-hook-form's ref. */
export const PasswordInput = forwardRef<
  HTMLInputElement,
  Omit<InputHTMLAttributes<HTMLInputElement>, "type" | "className">
>(function PasswordInput(props, ref) {
  const [shown, setShown] = useState(false);
  return (
    <div className="relative">
      <input
        ref={ref}
        type={shown ? "text" : "password"}
        className={`${authInputClass} pr-14`}
        {...props}
      />
      <button
        type="button"
        onClick={() => setShown(!shown)}
        disabled={props.disabled}
        className="text-muted-foreground hover:text-foreground absolute top-1/2 right-2 flex size-11 -translate-y-1/2 items-center justify-center transition-colors disabled:cursor-not-allowed disabled:opacity-50"
        aria-label={shown ? "Hide password" : "Show password"}
      >
        {shown ? (
          <EyeOff className="size-4" strokeWidth={2} />
        ) : (
          <Eye className="size-4" strokeWidth={2} />
        )}
      </button>
    </div>
  );
});

/** The four-segment strength meter under a new password. */
export function StrengthMeter({ strength }: { strength: PasswordStrength }) {
  return (
    <div className="text-muted-foreground mt-2.5 flex items-center gap-2 font-mono text-[11px] tabular-nums">
      <span className="flex gap-1" aria-hidden>
        {[1, 2, 3, 4].map((seg) => (
          <span
            key={seg}
            className={`h-1.5 w-6 rounded-sm ${seg <= strength.met ? "bg-sage-fill" : "bg-faint"}`}
          />
        ))}
      </span>
      <span>{strength.label}</span>
    </div>
  );
}
