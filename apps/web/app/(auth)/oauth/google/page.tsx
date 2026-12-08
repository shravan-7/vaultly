"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { completeGoogleSignIn } from "@/lib/auth";
import { getErrorMessage } from "@/lib/api-errors";
import { sameSitePath } from "@/lib/use-location";
import { Logo } from "@/components/logo";
import { TwoFactorStep } from "@/components/auth/two-factor-step";

type Phase =
  | { kind: "working" }
  | { kind: "two-factor"; mfaToken: string; methods: string[] }
  | { kind: "failed"; message: string };

/**
 * Back from Google (Slice 4.6, API ADR-053)
 *
 * The API checked Google's answer and sent the browser here with a
 * single-use hand-off code in the URL fragment, which no server ever sees.
 * This page drops it from the address bar and history, and spends it once:
 * signed in, or (two-factor on) the second step, as after a password.
 */
export default function GoogleSignInPage() {
  const router = useRouter();
  const [phase, setPhase] = useState<Phase>({ kind: "working" });
  const [next, setNext] = useState<string | null>(null);
  // Strict Mode runs effects twice; the code works once.
  const spent = useRef(false);

  useEffect(() => {
    if (spent.current) return;
    spent.current = true;
    const params = new URLSearchParams(window.location.hash.slice(1));
    const code = params.get("code");
    const target = sameSitePath(params.get("next"), window.location.origin);
    window.history.replaceState(null, "", window.location.pathname);
    (code
      ? completeGoogleSignIn(code)
      : Promise.reject(new Error("This sign-in link is incomplete."))
    )
      .then((outcome) => {
        if ("mfaToken" in outcome) {
          setNext(target);
          setPhase({ kind: "two-factor", mfaToken: outcome.mfaToken, methods: outcome.methods });
          return;
        }
        router.replace(target ?? "/dashboard");
      })
      .catch((err: unknown) => setPhase({ kind: "failed", message: getErrorMessage(err) }));
  }, [router]);

  return (
    <div className="env-cream-field env-shadow-paper env-reveal rounded-sm p-1.5">
      <div className="border-env-cream-line rounded-sm border px-6 py-8 sm:px-8">
        <div className="mb-8">
          <Link
            href="/"
            className="inline-flex transition-opacity hover:opacity-90"
            aria-label="Vaultly home"
          >
            <Logo size={36} />
          </Link>
          <p className="env-label text-env-ink-mid mt-8">Sign in</p>
          <h1 className="text-env-ink mt-2 text-2xl font-semibold tracking-[-0.02em]">
            Continue with Google
          </h1>
        </div>

        <div aria-live="polite">
          {phase.kind === "working" && (
            <p className="env-num text-env-ink-mid text-[12.5px]" aria-busy="true">
              Signing you in…
            </p>
          )}
          {phase.kind === "two-factor" && (
            <TwoFactorStep
              mfaToken={phase.mfaToken}
              methods={phase.methods}
              onSignedIn={() => router.replace(next ?? "/dashboard")}
              onExpired={(message) => setPhase({ kind: "failed", message })}
            />
          )}
          {phase.kind === "failed" && (
            <>
              <p role="alert" className="env-num text-env-red-print text-[12px] leading-relaxed">
                {phase.message}
              </p>
              <Link
                href="/signin"
                className="env-num bg-env-indigo text-env-cream hover:bg-env-indigo-bright mt-6 inline-flex h-11 w-full items-center justify-center rounded-sm px-6 text-[13px] font-semibold tracking-wide transition-colors"
              >
                Back to sign in
              </Link>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
