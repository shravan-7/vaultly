"use client";

import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSession } from "@/lib/auth";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { accountService } from "@/services/account";
import { authService, ResendCooldownError } from "@/services/auth";
import { twoFactorService } from "@/services/two-factor";

/**
 * Account hooks: the live view of the signed-in user, and email
 * verification (Slice 2.1). The session store's user is a snapshot from
 * sign-in; `useMe` is what the API says now, so a verification in another
 * tab shows up here.
 */

export const ME_QUERY_KEY = ["me"] as const;

export function useMe() {
  const { isAuthenticated } = useSession();
  return useQuery({
    queryKey: ME_QUERY_KEY,
    queryFn: () => authService.me(),
    enabled: isAuthenticated,
    // While unverified, look again now and then: the link is usually
    // opened in another tab or the mail app (Slice 4.1).
    refetchInterval: (query) =>
      query.state.data && !query.state.data.emailVerified ? 10_000 : false,
  });
}

export const TWO_FACTOR_KEY = ["two-factor"] as const;

export function useTwoFactorStatus() {
  return useQuery({ queryKey: TWO_FACTOR_KEY, queryFn: () => twoFactorService.status() });
}

export const SESSIONS_KEY = ["me", "sessions"] as const;

/** The account's live sessions, newest use first. */
export function useActiveSessions() {
  return useQuery({ queryKey: SESSIONS_KEY, queryFn: () => accountService.listSessions() });
}

/**
 * Resend the verification email, with the API's one-a-minute pace shown as
 * a countdown. `secondsLeft` > 0 means the button should wait.
 */
export function useResendVerification() {
  const queryClient = useQueryClient();
  const [secondsLeft, startCountdown] = useCountdown();

  const mutation = useMutation({
    mutationFn: () => authService.resendVerification(),
    onSuccess: () => startCountdown(60),
    onError: (err) => {
      if (err instanceof ResendCooldownError) startCountdown(err.seconds);
      // Verified elsewhere in the meantime: refresh so the prompt goes away.
      if (getErrorCode(err) === "conflict")
        void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
    },
  });

  const error =
    mutation.error &&
    !(mutation.error instanceof ResendCooldownError) &&
    getErrorCode(mutation.error) !== "conflict"
      ? getErrorMessage(mutation.error)
      : null;

  return {
    resend: () => mutation.mutate(),
    sending: mutation.isPending,
    sent: mutation.isSuccess,
    secondsLeft,
    error,
  };
}

/** A whole-second countdown: `start(n)` counts down from n to 0. */
function useCountdown(): [number, (seconds: number) => void] {
  const [left, setLeft] = useState(0);
  useEffect(() => {
    if (left <= 0) return;
    const id = window.setTimeout(() => setLeft((s) => s - 1), 1000);
    return () => window.clearTimeout(id);
  }, [left]);
  return [left, setLeft];
}
