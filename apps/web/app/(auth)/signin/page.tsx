"use client";

import { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Eye, EyeOff, Fingerprint } from "lucide-react";
import { useSession } from "@/lib/auth";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { passkeysSupported } from "@/lib/auth/webauthn";
import { Logo } from "@/components/logo";
import { TwoFactorStep } from "@/components/auth/two-factor-step";
import { ProviderButtons, useProviderInfo } from "@/components/auth/provider-buttons";
import { oauthErrorMessage } from "@/services/oauth";
import { safeNextPath, useLocationValue } from "@/lib/use-location";

const loginSchema = z.object({
  email: z.string().min(1, "Email is required").email("Invalid email address"),
  password: z.string().min(1, "Password is required"),
});

type LoginForm = z.infer<typeof loginSchema>;

export default function LoginPage() {
  const router = useRouter();
  const { login, signInWithPasskey } = useSession();
  const [error, setError] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  // Two-factor on (Slice 4.2): the password checked out; a code finishes.
  const [challenge, setChallenge] = useState<{ mfaToken: string; methods: string[] } | null>(null);
  // The account the challenge belongs to (echoed in the step, Slice 4.2)
  // and where focus lands when the step is left behind.
  const [challengeEmail, setChallengeEmail] = useState("");
  const emailRef = useRef<HTMLInputElement | null>(null);
  // Arriving from a password reset (Slice 2.2): every session was signed out.
  // Where to go after signing in: a same-site ?next= (an invite), else the
  // dashboard.
  const next = useLocationValue(safeNextPath);
  const justReset = useLocationValue(
    (location) => new URLSearchParams(location.search).get("reset") === "1",
  );
  // Signed out for not using it (ADR-086).
  const idled = useLocationValue(
    (location) => new URLSearchParams(location.search).get("ended") === "idle",
  );
  // Back from a provider without signing in (Slices 4.6, 4.7): why. Read
  // again once the providers (and the instance's name for its own) load.
  const providerInfo = useProviderInfo();
  const passkeys =
    useLocationValue(() => passkeysSupported()) && Boolean(providerInfo.data?.passkeys);
  const oauthError = useLocationValue((location) => {
    const params = new URLSearchParams(location.search);
    const code = params.get("oauth_error");
    return code ? oauthErrorMessage(code, params.get("provider")) : "";
  });

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<LoginForm>({
    resolver: zodResolver(loginSchema),
    // No defaultValues: they would be written over what was typed, or filled in
    // by a password manager, before this ran.
  });
  const emailField = register("email");

  const onSubmit = async (data: LoginForm) => {
    setError(null);
    setIsLoading(true);

    try {
      // Establishes the session: calls /auth/login and stores the access token
      // (in memory) and user. The refresh token is set by the backend as an
      // HttpOnly cookie. Throws on failure so we can inspect the error code.
      const outcome = await login(data);
      if ("mfaToken" in outcome) {
        setChallengeEmail(data.email);
        setChallenge(outcome);
        return;
      }

      router.push(next ?? "/dashboard");
    } catch (err) {
      const errorCode = getErrorCode(err);
      if (errorCode === "email_not_verified") {
        setError("Please verify your email before signing in.");
      } else if (errorCode === "invalid_credentials") {
        setError("Invalid email or password.");
      } else {
        // account_locked and anything else: the API's message carries the
        // recovery path (lockouts say "or reset your password").
        setError(getErrorMessage(err));
      }
    } finally {
      setIsLoading(false);
    }
  };

  // A passkey is a whole sign-in: no email, password or code (Slice 12.2).
  const onPasskey = async () => {
    setError(null);
    setIsLoading(true);
    try {
      await signInWithPasskey();
      router.push(next ?? "/dashboard");
    } catch (err) {
      setError(getErrorMessage(err));
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <div>
      {/* The opened sheet */}
      <div>
        <div className="bg-card border-border-subtle rounded-lg border px-6 py-8 sm:px-8">
          {/* Brand + header */}
          <div className="mb-8">
            <Link
              href="/"
              className="inline-flex transition-opacity hover:opacity-90"
              aria-label="Vaultly home"
            >
              <Logo size={36} />
            </Link>
            <h1 className="text-foreground mt-8 text-2xl font-semibold tracking-[-0.02em]">
              Open your vault
            </h1>
            <p className="text-muted-foreground mt-2 text-[13px]">
              Every opening is logged · access is revocable.
            </p>
          </div>

          {idled && !error && (
            <p role="status" className="text-foreground mb-6 text-[13px] leading-relaxed">
              You were signed out because nobody was using Vaultly. Sign in to carry on where you
              were.
            </p>
          )}

          {justReset && !error && (
            <p role="status" className="text-foreground mb-6 text-[13px] leading-relaxed">
              Password changed, and every device was signed out. Sign in with your new password.
            </p>
          )}

          {/* Correction ink — a retryable error is a correction, not a
 record; red print on cream, never the irreversible stamp */}
          {error && (
            <p
              role="alert"
              className="text-error mb-6 font-mono text-[13px] leading-relaxed tabular-nums"
            >
              {error}
            </p>
          )}
          {oauthError && !error && (
            <p
              role="alert"
              className="text-error mb-6 font-mono text-[13px] leading-relaxed tabular-nums"
            >
              {oauthError}
            </p>
          )}

          {challenge ? (
            <TwoFactorStep
              mfaToken={challenge.mfaToken}
              email={challengeEmail}
              methods={challenge.methods}
              onSignedIn={() => router.push(next ?? "/dashboard")}
              onExpired={(message) => {
                setChallenge(null);
                setError(message);
              }}
              onUseDifferentAccount={() => {
                setChallenge(null);
                emailRef.current?.focus();
              }}
            />
          ) : (
            /* Form */
            <form
              // Sent before the scripts run, a form's default (get) would put
              // the password in the address, and so in logs.
              method="post"
              onSubmit={handleSubmit(onSubmit)}
              className="space-y-5"
            >
              <div>
                <label htmlFor="email">
                  <span className="microcap block">Email</span>
                </label>
                <input
                  id="email"
                  type="email"
                  autoComplete="email"
                  disabled={isLoading}
                  aria-invalid={errors.email ? true : undefined}
                  aria-describedby={errors.email ? "email-error" : undefined}
                  {...emailField}
                  ref={(el) => {
                    // Compose: react-hook-form's registration and our focus
                    // target are the same input.
                    emailRef.current = el;
                    emailField.ref(el);
                  }}
                  className="placeholder:text-faint border-border-subtle bg-card text-foreground focus:border-sage mt-2 w-full rounded-lg border px-3 py-2.5 font-mono text-[13px] tabular-nums transition-colors disabled:cursor-not-allowed disabled:opacity-50"
                  placeholder="you@example.com"
                />
                {errors.email && (
                  <p
                    id="email-error"
                    className="text-error mt-1.5 font-mono text-[13px] tabular-nums"
                  >
                    {errors.email.message}
                  </p>
                )}
              </div>

              <div>
                <div className="flex items-baseline justify-between">
                  <label htmlFor="password">
                    <span className="microcap block">Password</span>
                  </label>
                  <Link
                    href="/forgot-password"
                    className="decoration-sage-wash text-sage hover:text-foreground text-[13px] underline underline-offset-[4px] transition-colors"
                  >
                    Forgot password?
                  </Link>
                </div>
                <div className="relative mt-2">
                  <input
                    id="password"
                    type={showPassword ? "text" : "password"}
                    autoComplete="current-password"
                    disabled={isLoading}
                    aria-invalid={errors.password ? true : undefined}
                    aria-describedby={errors.password ? "password-error" : undefined}
                    {...register("password")}
                    className="placeholder:text-faint border-border-subtle bg-card text-foreground focus:border-sage w-full rounded-lg border px-3 py-2.5 pr-14 font-mono text-[13px] tabular-nums transition-colors disabled:cursor-not-allowed disabled:opacity-50"
                    placeholder="••••••••"
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword(!showPassword)}
                    disabled={isLoading}
                    className="text-muted-foreground hover:text-foreground absolute top-1/2 right-2 flex size-11 -translate-y-1/2 items-center justify-center transition-colors disabled:cursor-not-allowed disabled:opacity-50"
                    aria-label={showPassword ? "Hide password" : "Show password"}
                  >
                    {showPassword ? (
                      <EyeOff className="size-4" strokeWidth={2} />
                    ) : (
                      <Eye className="size-4" strokeWidth={2} />
                    )}
                  </button>
                </div>
                {errors.password && (
                  <p
                    id="password-error"
                    className="text-error mt-1.5 font-mono text-[13px] tabular-nums"
                  >
                    {errors.password.message}
                  </p>
                )}
              </div>

              <button
                type="submit"
                disabled={isLoading}
                className="bg-sage-pill text-sage-pill-foreground hover:bg-sage-pill-hover inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg px-6 text-[13px] font-medium transition-colors disabled:pointer-events-none disabled:opacity-50"
              >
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
                    Signing in…
                  </>
                ) : (
                  "Sign in"
                )}
              </button>
            </form>
          )}
          {passkeys && !challenge && (
            <button
              type="button"
              onClick={() => void onPasskey()}
              disabled={isLoading}
              className="border-border-subtle bg-card text-foreground hover:border-sage hover:bg-muted mt-3 inline-flex h-11 w-full items-center justify-center gap-2.5 rounded-lg border px-6 text-[13px] font-medium transition-colors disabled:pointer-events-none disabled:opacity-50"
            >
              <Fingerprint className="size-4" aria-hidden="true" />
              Sign in with a passkey
            </button>
          )}
          <ProviderButtons next={next} disabled={isLoading} />

          <div className="text-muted-foreground border-border-subtle mt-6 border-t pt-5 text-center text-[13px]">
            No vault yet?{" "}
            <Link
              href="/signup"
              className="decoration-sage-wash text-sage hover:text-foreground underline underline-offset-[4px] transition-colors"
            >
              Start one
            </Link>
          </div>
        </div>
      </div>

      <p className="microcap mt-6 text-center">
        Open source · self-hosted · audit log from the first secret
      </p>
    </div>
  );
}
