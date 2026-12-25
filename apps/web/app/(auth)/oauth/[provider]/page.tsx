"use client";

import { useEffect, useRef, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import { authPrimaryClass } from "@/components/auth/auth-sheet";
import { completeGoogleSignIn } from "@/lib/auth";
import { getErrorMessage } from "@/lib/api-errors";
import { sameSitePath } from "@/lib/use-location";
import { Logo } from "@/components/logo";
import { TwoFactorStep } from "@/components/auth/two-factor-step";
import { providerName } from "@/services/oauth";
import { useProviderInfo } from "@/components/auth/provider-buttons";

type Phase =
  | { kind: "working" }
  | { kind: "two-factor"; mfaToken: string; methods: string[] }
  | { kind: "failed"; message: string };

/**
 * Back from a provider (Slices 4.6, 4.7; API ADR-053, ADR-054)
 *
 * The API checked the provider's answer and sent the browser here with a
 * single-use hand-off code in the URL fragment, which no server ever sees.
 * This page drops it from the address bar and history, and spends it once:
 * signed in, or (two-factor on) the second step, as after a password.
 */
export default function ProviderSignInPage() {
  const router = useRouter();
  const { provider } = useParams<{ provider: string }>();
  useProviderInfo(); // names the instance's own provider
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
    <div>
      <div>
        <div className="mb-8">
          <Link
            href="/"
            className="inline-flex transition-opacity hover:opacity-90"
            aria-label="Vaultly home"
          >
            <Logo size={36} />
          </Link>
          <h1 className="mt-10 text-3xl">Continue with {providerName(provider)}</h1>
        </div>

        <div aria-live="polite">
          {phase.kind === "working" && (
            <p className="text-muted-foreground text-sm" aria-busy="true">
              Signing you in…
            </p>
          )}
          {phase.kind === "two-factor" && (
            <TwoFactorStep
              mfaToken={phase.mfaToken}
              methods={phase.methods}
              onSignedIn={() => router.replace(next ?? "/dashboard")}
              onExpired={(message) => setPhase({ kind: "failed", message })}
              onUseDifferentAccount={() => router.replace("/signin")}
            />
          )}
          {phase.kind === "failed" && (
            <>
              <p role="alert" className="text-error text-sm leading-relaxed">
                {phase.message}
              </p>
              <Link href="/signin" className={`${authPrimaryClass} mt-6`}>
                Back to sign in
              </Link>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
