"use client";

import { forwardRef, useState, type InputHTMLAttributes, type ReactNode } from "react";
import Link from "next/link";
import { Eye, EyeOff } from "lucide-react";
import { Logo } from "@/components/logo";
import { buttonStyles, fieldStyles, labelStyles } from "@/components/app/styles";
import type { PasswordStrength } from "@/lib/auth/password-policy";

/**
 * The auth pages' building blocks: the page with its brand
 * header, a labelled field, a password input with a show/hide toggle, the
 * strength meter, and the primary submit. Same materials as sign-in and
 * sign-up, so the account-recovery pages read as part of one flow.
 */

export const authInputClass = `${fieldStyles} mt-2`;

export const authLinkClass = "text-brand font-semibold underline-offset-4 hover:underline";

export const authPrimaryClass = `${buttonStyles.primary} w-full`;

export const authSecondaryClass = `${buttonStyles.outline} w-full`;

/** What went wrong, or what to know, above a form. */
export const authErrorClass =
  "bg-error-wash text-error mb-6 rounded-lg px-4 py-3 text-base leading-relaxed";
export const authNoteClass =
  "bg-brand-wash text-foreground mb-6 rounded-lg px-4 py-3 text-base leading-relaxed";

/** The show or hide button inside a password field. */
export const authToggleClass =
  "text-muted-foreground hover:text-foreground absolute top-0 right-0.5 flex size-11 items-center justify-center transition-colors disabled:cursor-not-allowed disabled:opacity-50";

interface AuthSheetProps {
  title: string;
  subtitle?: string;
  /** Something that can be tried again. */
  error?: string | null;
  children: ReactNode;
  footer?: ReactNode;
}

export function AuthSheet({ title, subtitle, error, children, footer }: AuthSheetProps) {
  return (
    <div>
      <div className="mb-8">
        <Link
          href="/"
          className="inline-flex transition-opacity hover:opacity-90"
          aria-label="Vaultly home"
        >
          <Logo size={36} />
        </Link>
        <h1 className="mt-8 text-3xl">{title}</h1>
        {subtitle && <p className="text-muted-foreground mt-2.5 text-base">{subtitle}</p>}
      </div>
      {error && (
        <p role="alert" className={authErrorClass}>
          {error}
        </p>
      )}
      {children}
      {footer && (
        <div className="text-muted-foreground border-border mt-8 border-t pt-6 text-center text-base">
          {footer}
        </div>
      )}
    </div>
  );
}

/** A field's label, error line, and the input itself. */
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
        <span className={labelStyles}>{label}</span>
      </label>
      {children}
      {error && (
        <p id={`${id}-error`} className="text-error mt-1.5 text-sm">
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
    <div className="relative mt-2">
      <input
        ref={ref}
        type={shown ? "text" : "password"}
        className={`${fieldStyles} pr-14`}
        {...props}
      />
      <button
        type="button"
        onClick={() => setShown(!shown)}
        disabled={props.disabled}
        className={authToggleClass}
        aria-label={shown ? "Hide password" : "Show password"}
      >
        {shown ? <EyeOff size={18} strokeWidth={1.75} /> : <Eye size={18} strokeWidth={1.75} />}
      </button>
    </div>
  );
});

/** The four-segment strength meter under a new password. */
export function StrengthMeter({ strength }: { strength: PasswordStrength }) {
  return (
    <div className="text-muted-foreground mt-2.5 flex items-center gap-2 text-sm">
      <span className="flex gap-1" aria-hidden>
        {[1, 2, 3, 4].map((seg) => (
          <span
            key={seg}
            className={`h-1.5 w-6 rounded-sm ${seg <= strength.met ? "bg-primary" : "bg-border"}`}
          />
        ))}
      </span>
      <span>{strength.label}</span>
    </div>
  );
}
