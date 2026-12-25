"use client";

import { useState } from "react";
import { MonitorSmartphone } from "lucide-react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ConfirmDialog, LoadError, buttonStyles, toast } from "@/components/app";
import { ME_QUERY_KEY, SESSIONS_KEY, useActiveSessions, useMe } from "@/lib/account/hooks";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import { accountService, type ActiveSession } from "@/services/account";
import { Loading } from "@/components/app/loading";

/**
 * ActiveSessions - where this account is signed in (Slice 7.3, API ADR-063)
 *
 * One row per sign-in: the browser, where from, when it began and when it
 * was last used. Any other session can be signed out, and its access ends
 * at once; "Sign out everywhere else" keeps this one. A sign-in from a
 * browser the account hasn't used is emailed, unless turned off here.
 */
export function ActiveSessions() {
  const queryClient = useQueryClient();
  const { data: sessions, isPending, isLoadingError, refetch } = useActiveSessions();
  const [confirmingOthers, setConfirmingOthers] = useState(false);

  const signOut = useMutation({
    mutationFn: (id: string) => accountService.signOutSession(id),
    onSuccess: () => {
      toast.success("Session signed out", "That browser has to sign in again.");
      void queryClient.invalidateQueries({ queryKey: SESSIONS_KEY });
    },
    onError: (err) => toast.error("Couldn't sign it out", getErrorMessage(err)),
  });

  const others = (sessions ?? []).filter((s) => !s.current);

  const onSignOutOthers = async () => {
    const n = await accountService.signOutOthers();
    toast.success(
      "Signed out everywhere else",
      n === 1 ? "1 other session ended." : `${n} other sessions ended.`,
    );
    await queryClient.invalidateQueries({ queryKey: SESSIONS_KEY });
  };

  return (
    <section aria-labelledby="sessions-heading" className="border-border bg-card rounded-xl border">
      <header className="border-border flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
        <div>
          <h2 id="sessions-heading" className="text-foreground text-base font-semibold">
            Active sessions
          </h2>
          <p className="text-muted-foreground mt-1 text-sm">
            Where your account is signed in. Signing a session out ends it at once.
          </p>
        </div>
        {others.length > 0 && (
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => setConfirmingOthers(true)}
          >
            Sign out everywhere else
          </button>
        )}
      </header>

      {isPending && <Loading className="bg-muted m-5 h-20 rounded-sm" />}
      {isLoadingError && (
        <div className="p-5">
          <LoadError what="your sessions" onRetry={() => void refetch()} />
        </div>
      )}
      {sessions && (
        <ul className="divide-border divide-y" aria-label="Sessions">
          {sessions.map((s) => (
            <SessionRow
              key={s.id}
              session={s}
              busy={signOut.isPending && signOut.variables === s.id}
              onSignOut={() => signOut.mutate(s.id)}
            />
          ))}
        </ul>
      )}

      <NewSignInEmails />

      <ConfirmDialog
        open={confirmingOthers}
        onOpenChange={setConfirmingOthers}
        title="Sign out everywhere else?"
        description="Every other browser and device has to sign in again. This one stays signed in."
        confirmLabel="Sign out everywhere else"
        onConfirm={onSignOutOthers}
      />
    </section>
  );
}

function SessionRow({
  session,
  busy,
  onSignOut,
}: {
  session: ActiveSession;
  busy: boolean;
  onSignOut: () => void;
}) {
  return (
    <li className="flex flex-wrap items-center gap-4 px-5 py-4">
      <MonitorSmartphone
        size={18}
        strokeWidth={1.75}
        className="text-muted-foreground shrink-0"
        aria-hidden="true"
      />
      <div className="min-w-0 flex-1">
        <p className="text-foreground text-base font-medium">
          {session.browser}
          {session.current && (
            <span className="border-brand-line bg-brand-wash text-brand ml-2 rounded-sm border px-1.5 py-0.5 text-xs font-semibold">
              This session
            </span>
          )}
        </p>
        <p className="text-muted-foreground mt-0.5 text-sm tabular-nums">
          {session.ipAddress || "Unknown address"} · signed in {formatDateTime(session.startedAt)} ·
          last used {formatDateTime(session.lastUsedAt)}
        </p>
      </div>
      {!session.current && (
        <button
          type="button"
          className={buttonStyles.ghost}
          disabled={busy}
          onClick={onSignOut}
          aria-label={`Sign out ${session.browser}, last used ${formatDateTime(session.lastUsedAt)}`}
        >
          {busy ? "Signing out…" : "Sign out"}
        </button>
      )}
    </li>
  );
}

function NewSignInEmails() {
  const { data: me } = useMe();
  const queryClient = useQueryClient();
  const toggle = useMutation({
    mutationFn: (on: boolean) => accountService.setNotifyNewSignIn(on),
    onSuccess: (user) => queryClient.setQueryData(ME_QUERY_KEY, user),
    onError: (err) => toast.error("Couldn't save that", getErrorMessage(err)),
  });
  const on = me?.notifyNewSignIn ?? true;

  return (
    <div className="border-border flex flex-wrap items-center justify-between gap-4 border-t px-5 py-4">
      <label htmlFor="notify-new-sign-in" className="text-muted-foreground max-w-[56ch] text-base">
        Email me when my account signs in from a browser it hasn&apos;t used before
      </label>
      <input
        id="notify-new-sign-in"
        type="checkbox"
        className="accent-brand size-4"
        checked={on}
        disabled={!me || toggle.isPending}
        onChange={(e) => toggle.mutate(e.target.checked)}
      />
    </div>
  );
}
