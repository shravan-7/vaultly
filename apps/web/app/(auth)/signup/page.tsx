"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { buttonStyles, fieldStyles, labelStyles } from "@/components/app/styles";
import { z } from "@/lib/zod";
import { Check, X, Eye, EyeOff } from "lucide-react";
import { authService } from "@/services/auth";
import { instanceService, signupOpenFor } from "@/services/instance";
import { getErrorDetails, getErrorMessage } from "@/lib/api-errors";
import { getPasswordStrength, newPasswordSchema } from "@/lib/auth/password-policy";
import { Logo } from "@/components/logo";
import { ProviderButtons } from "@/components/auth/provider-buttons";
import {
  StrengthMeter,
  authErrorClass,
  authLinkClass,
  authNoteClass,
  authPrimaryClass,
  authToggleClass,
  authInputClass,
} from "@/components/auth/auth-sheet";
import { safeNextPath, useLocationValue } from "@/lib/use-location";

const registerSchema = z
  .object({
    fullName: z
      .string()
      .min(1, "Full name is required")
      .min(2, "Full name must be at least 2 characters"),
    email: z.string().min(1, "Email is required").email("Invalid email address"),
    password: newPasswordSchema,
    confirmPassword: z.string().min(1, "Please confirm your password"),
  })
  .refine((data) => data.password === data.confirmPassword, {
    message: "Passwords do not match",
    path: ["confirmPassword"],
  });

type RegisterForm = z.infer<typeof registerSchema>;

export default function SignupPage() {
  const [error, setError] = useState<string | null>(null);
  const [isSuccess, setIsSuccess] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  // Carried on to sign-in, so an invitee lands back on their invite.
  const next = useLocationValue(safeNextPath);
  const signinHref = next ? `/signin?next=${encodeURIComponent(next)}` : "/signin";

  // Who may sign up here (ADR-056). While it loads, or if it can't be read,
  // the form shows and the API has the last word.
  const instance = useQuery({
    queryKey: ["instance"],
    queryFn: instanceService.get,
    staleTime: 60_000,
  });
  const info = instance.data;

  const methods = useForm<RegisterForm>({
    resolver: zodResolver(registerSchema),
  });

  const { register, handleSubmit, formState, control } = methods;
  const { errors } = formState;

  const password = useWatch({
    control,
    name: "password",
  });

  const confirmPassword = useWatch({
    control,
    name: "confirmPassword",
  });

  const onSubmit = async (data: RegisterForm) => {
    setError(null);
    setIsLoading(true);

    try {
      await authService.register({
        fullName: data.fullName,
        email: data.email,
        password: data.password,
      });

      // Registration successful — the panel below carries its own exit;
      // no auto-redirect cutting the instructions short
      setIsSuccess(true);
    } catch (err) {
      const details = getErrorDetails(err);
      if (details && details.length > 0) {
        // Each server finding lands under the field it concerns.
        let placed = false;
        for (const detail of details) {
          if (["fullName", "email", "password", "confirmPassword"].includes(detail.field)) {
            methods.setError(
              detail.field as "fullName" | "email" | "password" | "confirmPassword",
              {
                message: detail.message,
              },
            );
            placed = true;
          }
        }
        if (!placed) setError(getErrorMessage(err));
      } else {
        setError(getErrorMessage(err));
      }
    } finally {
      setIsLoading(false);
    }
  };

  const passwordStrength = getPasswordStrength(password);

  // Success state
  if (isSuccess) {
    return (
      <div>
        <div>
          <div role="status" className="text-center">
            <h1 className="text-3xl">Check your email</h1>
            <p className="text-muted-foreground mx-auto mt-3 max-w-[38ch] text-base leading-relaxed">
              Your account is ready. We sent a verification link to your address: open it, then sign
              in.
            </p>
            <Link href={signinHref} className={`${buttonStyles.primary} mt-6`}>
              Continue to sign in
            </Link>
          </div>
        </div>
      </div>
    );
  }

  if (!signupOpenFor(info)) {
    return (
      <div>
        <div>
          <div className="text-center">
            <h1 className="text-3xl">Sign-up is closed</h1>
            <p className="text-muted-foreground mx-auto mt-3 max-w-[40ch] text-base">
              This Vaultly instance isn&apos;t taking new accounts. Ask whoever runs it to create
              one for you, or to invite you to a workspace.
            </p>
            <Link href={signinHref} className={`${buttonStyles.primary} mt-6`}>
              Sign in instead
            </Link>
          </div>
        </div>
      </div>
    );
  }

  // An invitee (a ?next=/invite?… link) is here for a reason; say so.
  const invitedHere = next?.startsWith("/invite");

  // What the form should say about this instance's rules, if anything.
  const notice = info?.setupRequired
    ? "This is the first account on this instance: you're setting it up."
    : info?.signupMode === "invite"
      ? "This instance is invite-only: sign up with the address your invitation was sent to."
      : info?.signupDomainsRestricted
        ? "This instance only takes accounts from certain email domains."
        : null;

  return (
    <div>
      <div>
        <div>
          {/* Brand + header */}
          <div className="mb-8">
            <Link
              href="/"
              className="inline-flex transition-opacity hover:opacity-90"
              aria-label="Vaultly home"
            >
              <Logo size={36} />
            </Link>
            <h1 className="mt-8 text-3xl">Create your account</h1>
            <p className="text-muted-foreground mt-2.5 text-base">
              An account of your own on this Vaultly.
            </p>
          </div>

          {(invitedHere || notice) && (
            <p role="note" className={authNoteClass}>
              {invitedHere
                ? "You're here to join a workspace: create the account your invitation was sent to, and the invite continues from here."
                : notice}
            </p>
          )}

          {error && (
            <p role="alert" className={authErrorClass}>
              {error}
            </p>
          )}

          {/* Form */}
          <form method="post" onSubmit={handleSubmit(onSubmit)} className="space-y-5">
            <div>
              <label htmlFor="fullName">
                <span className={labelStyles}>Full name</span>
              </label>
              <input
                id="fullName"
                type="text"
                autoComplete="name"
                disabled={isLoading}
                aria-invalid={errors.fullName ? true : undefined}
                aria-describedby={errors.fullName ? "fullName-error" : undefined}
                {...register("fullName")}
                className={authInputClass}
                placeholder="Jane Doe"
              />
              {errors.fullName && (
                <p id="fullName-error" className="text-error mt-1.5 text-sm">
                  {errors.fullName.message}
                </p>
              )}
            </div>

            <div>
              <label htmlFor="email">
                <span className={labelStyles}>Email</span>
              </label>
              <input
                id="email"
                type="email"
                autoComplete="email"
                disabled={isLoading}
                aria-invalid={errors.email ? true : undefined}
                aria-describedby={errors.email ? "email-error" : undefined}
                {...register("email")}
                className={authInputClass}
                placeholder="you@example.com"
              />
              {errors.email && (
                <p id="email-error" className="text-error mt-1.5 text-sm">
                  {errors.email.message}
                </p>
              )}
            </div>

            <div>
              <label htmlFor="password">
                <span className={labelStyles}>Password</span>
              </label>
              <div className="relative mt-2">
                <input
                  id="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="new-password"
                  disabled={isLoading}
                  aria-invalid={errors.password ? true : undefined}
                  aria-describedby={errors.password ? "password-error" : undefined}
                  {...register("password")}
                  className={`${fieldStyles} pr-14`}
                  placeholder="••••••••"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  disabled={isLoading}
                  className={authToggleClass}
                  aria-label={showPassword ? "Hide password" : "Show password"}
                >
                  {showPassword ? (
                    <EyeOff size={18} strokeWidth={1.75} />
                  ) : (
                    <Eye size={18} strokeWidth={1.75} />
                  )}
                </button>
              </div>
              <p className="text-muted-foreground mt-1.5 text-sm">
                Stored only as a hash: nobody can read it back, admins included.
              </p>
              {errors.password && (
                <p id="password-error" className="text-error mt-1.5 text-sm">
                  {errors.password.message}
                </p>
              )}
              {/* Strength: the five criteria, with length first-class */}
              {password && passwordStrength && (
                <div aria-live="polite" className="mt-2.5 space-y-1.5">
                  <StrengthMeter strength={passwordStrength} />
                  <ul className="text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-sm">
                    {passwordStrength.criteria.map((c) => (
                      <li key={c.hint} className={c.met ? "text-brand" : undefined}>
                        {c.hint}
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>

            <div>
              <label htmlFor="confirmPassword">
                <span className={labelStyles}>Confirm password</span>
              </label>
              <div className="relative mt-2">
                <input
                  id="confirmPassword"
                  type={showConfirmPassword ? "text" : "password"}
                  autoComplete="new-password"
                  disabled={isLoading}
                  aria-invalid={errors.confirmPassword ? true : undefined}
                  aria-describedby={errors.confirmPassword ? "confirmPassword-error" : undefined}
                  {...register("confirmPassword")}
                  className={`${fieldStyles} pr-14`}
                  placeholder="••••••••"
                />
                <button
                  type="button"
                  onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                  disabled={isLoading}
                  className={authToggleClass}
                  aria-label={showConfirmPassword ? "Hide password" : "Show password"}
                >
                  {showConfirmPassword ? (
                    <EyeOff size={18} strokeWidth={1.75} />
                  ) : (
                    <Eye size={18} strokeWidth={1.75} />
                  )}
                </button>
              </div>
              {errors.confirmPassword && (
                <p id="confirmPassword-error" className="text-error mt-1.5 text-sm">
                  {errors.confirmPassword.message}
                </p>
              )}
              {/* Match check */}
              {password && confirmPassword && (
                <div aria-live="polite" className="mt-2.5 flex items-center gap-1.5 text-sm">
                  {password === confirmPassword ? (
                    <>
                      <Check className="text-brand size-3.5" strokeWidth={2.5} />
                      <span className="text-muted-foreground">passwords match</span>
                    </>
                  ) : (
                    <>
                      <X className="text-error size-3.5" strokeWidth={2.5} />
                      <span className="text-muted-foreground">passwords do not match</span>
                    </>
                  )}
                </div>
              )}
            </div>

            <button type="submit" disabled={isLoading} className={authPrimaryClass}>
              {isLoading ? (
                <>
                  <svg className="size-4 animate-spin" fill="none" viewBox="0 0 24 24">
                    <circle
                      className="opacity-25"
                      cx="12"
                      cy="12"
                      r="10"
                      stroke="currentColor"
                      strokeWidth="4"
                    />
                    <path
                      className="opacity-75"
                      fill="currentColor"
                      d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
                    />
                  </svg>
                  Creating account…
                </>
              ) : (
                "Create account"
              )}
            </button>
          </form>
          <ProviderButtons next={next} disabled={isLoading} />

          <div className="text-muted-foreground border-border mt-8 border-t pt-6 text-center text-base">
            Already have an account?{" "}
            <Link href={signinHref} className={authLinkClass}>
              Sign in
            </Link>
          </div>
        </div>
      </div>

      <p className="text-muted-foreground mt-6 text-center text-sm">Open source and self-hosted.</p>
    </div>
  );
}
