"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { CircleCheck, CircleX } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { Logo } from "@/components/logo";
import { buttonStyles } from "@/components/app/styles";
import { ME_QUERY_KEY } from "@/lib/account/hooks";
import { getErrorCode } from "@/lib/api-errors";
import { useSession } from "@/lib/auth";
import { accountService } from "@/services/account";

type Phase =
  | { kind: "confirming" }
  | { kind: "confirmed"; email: string }
  | { kind: "taken" }
  | { kind: "invalid" };

/** Reads `#token=…` from the URL; emailed links carry it in the fragment. */
function tokenFromHash(): string | null {
  return new URLSearchParams(window.location.hash.slice(1)).get("token");
}

/**
 * ConfirmEmailView - where the link sent to a new address lands (Slice 7.2)
 *
 * Like verifying an email: the token is read from the fragment, dropped
 * from the address bar and history, and spent once. Following it moves the
 * account to this address.
 */
export function ConfirmEmailView() {
  const { isAuthenticated } = useSession();
  const queryClient = useQueryClient();
  const [phase, setPhase] = useState<Phase>({ kind: "confirming" });
  // Strict Mode runs effects twice; the token is single-use, so spend it once.
  const spent = useRef(false);

  useEffect(() => {
    if (spent.current) return;
    spent.current = true;
    const token = tokenFromHash();
    window.history.replaceState(null, "", window.location.pathname);
    (token ? accountService.confirmEmailChange(token) : Promise.reject(new Error("no token")))
      .then((email) => {
        setPhase({ kind: "confirmed", email });
        void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
      })
      .catch((err: unknown) =>
        setPhase({ kind: getErrorCode(err) === "email_taken" ? "taken" : "invalid" }),
      );
  }, [queryClient]);

  return (
    <div className="w-full max-w-md">
      <div className="mb-8">
        <Link href="/" aria-label="Vaultly home">
          <Logo size={30} />
        </Link>
      </div>

      <div className="bg-panel border-border rounded-sm border p-8" aria-live="polite">
        {phase.kind === "confirming" && (
          <p className="text-muted-foreground text-[14px]" aria-busy="true">
            Confirming your new email…
          </p>
        )}

        {phase.kind === "confirmed" && (
          <>
            <CircleCheck size={22} strokeWidth={1.75} className="text-sage" aria-hidden="true" />
            <h1 className="text-foreground mt-4 text-xl font-semibold">Email changed</h1>
            <p className="text-muted-foreground mt-2 text-[14px]">
              Your account now uses{" "}
              <span className="text-foreground font-mono tabular-nums">{phase.email}</span>. Sign in
              with it from now on.
            </p>
            <Link
              href={isAuthenticated ? "/settings/profile" : "/signin"}
              className={`${buttonStyles.primary} mt-6`}
            >
              {isAuthenticated ? "Back to your profile" : "Sign in"}
            </Link>
          </>
        )}

        {(phase.kind === "invalid" || phase.kind === "taken") && (
          <>
            <CircleX
              size={22}
              strokeWidth={1.75}
              className="text-muted-foreground"
              aria-hidden="true"
            />
            <h1 className="text-foreground mt-4 text-xl font-semibold">
              {phase.kind === "taken" ? "This email is taken" : "This link doesn't work"}
            </h1>
            <p className="text-muted-foreground mt-2 text-[14px]">
              {phase.kind === "taken"
                ? "Another account started using this address after you asked. Your email didn't change."
                : "It was already used, it expired (links last 24 hours), or it was copied incompletely. Your email didn't change."}
            </p>
            <Link
              href={isAuthenticated ? "/settings/profile" : "/signin"}
              className={`${buttonStyles.primary} mt-6`}
            >
              {isAuthenticated ? "Back to your profile" : "Sign in"}
            </Link>
          </>
        )}
      </div>
    </div>
  );
}
