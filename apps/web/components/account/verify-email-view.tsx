"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { CircleCheck, CircleX } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { Logo } from "@/components/logo";
import { buttonStyles } from "@/components/app/styles";
import { ME_QUERY_KEY } from "@/lib/account/hooks";
import { useSession } from "@/lib/auth";
import { authService } from "@/services/auth";
import { ResendVerification } from "./resend-verification";

type Phase = { kind: "verifying" } | { kind: "verified"; email: string } | { kind: "invalid" };

/** Reads `#token=…` from the URL; emailed links carry it in the fragment. */
function tokenFromHash(): string | null {
  const params = new URLSearchParams(window.location.hash.slice(1));
  return params.get("token");
}

/**
 * VerifyEmailView - where the emailed link lands
 *
 * The token travels in the URL fragment, which browsers never send to a
 * server, so it stays out of every access log; this view reads it, drops it
 * from the address bar and history, and spends it once. Works signed in or
 * out. A used, expired or malformed link offers a fresh one.
 */
export function VerifyEmailView() {
  const { isAuthenticated } = useSession();
  const queryClient = useQueryClient();
  const [phase, setPhase] = useState<Phase>({ kind: "verifying" });
  // Strict Mode runs effects twice; the token is single-use, so spend it once.
  const spent = useRef(false);

  useEffect(() => {
    if (spent.current) return;
    spent.current = true;
    const token = tokenFromHash();
    window.history.replaceState(null, "", window.location.pathname);
    // A link without a token is just another invalid link.
    (token ? authService.verifyEmail(token) : Promise.reject(new Error("no token")))
      .then((user) => {
        setPhase({ kind: "verified", email: user.email });
        void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
      })
      .catch(() => setPhase({ kind: "invalid" }));
  }, [queryClient]);

  return (
    <div className="w-full max-w-md">
      <div className="mb-8">
        <Link href="/" aria-label="Vaultly home" className="env-no-theme">
          <Logo size={30} />
        </Link>
      </div>

      <div className="bg-env-ink-2 border-env-line rounded-sm border p-8" aria-live="polite">
        {phase.kind === "verifying" && (
          <p className="text-env-cream-mid text-[14px]" aria-busy="true">
            Verifying your email…
          </p>
        )}

        {phase.kind === "verified" && (
          <>
            <CircleCheck
              size={22}
              strokeWidth={1.75}
              className="text-env-indigo-bright"
              aria-hidden="true"
            />
            <h1 className="text-env-cream mt-4 text-xl font-semibold">Email verified</h1>
            <p className="text-env-cream-mid mt-2 text-[14px]">
              <span className="env-num text-env-cream">{phase.email}</span> is confirmed. You can
              now join and invite teams.
            </p>
            <Link
              href={isAuthenticated ? "/dashboard" : "/signin"}
              className={`${buttonStyles.primary} mt-6`}
            >
              {isAuthenticated ? "Continue to Vaultly" : "Sign in"}
            </Link>
          </>
        )}

        {phase.kind === "invalid" && (
          <>
            <CircleX
              size={22}
              strokeWidth={1.75}
              className="text-env-cream-mid"
              aria-hidden="true"
            />
            <h1 className="text-env-cream mt-4 text-xl font-semibold">
              This link doesn&apos;t work
            </h1>
            <p className="text-env-cream-mid mt-2 text-[14px]">
              It was already used, it expired (links last 24 hours), or it was copied incompletely.
            </p>
            <div className="mt-6">
              {isAuthenticated ? (
                <ResendVerification className={buttonStyles.primary} />
              ) : (
                <Link href="/signin" className={buttonStyles.primary}>
                  Sign in to get a new link
                </Link>
              )}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
