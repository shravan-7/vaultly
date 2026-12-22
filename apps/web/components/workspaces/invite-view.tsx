"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleX, UserPlus } from "lucide-react";
import { buttonStyles, toast } from "@/components/app";
import { ResendVerification } from "@/components/account/resend-verification";
import { Logo } from "@/components/logo";
import { ME_QUERY_KEY, useMe } from "@/lib/account/hooks";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { useSession } from "@/lib/auth";
import { formatDateTime } from "@/lib/format";
import { NOTIFICATIONS_KEY } from "@/lib/notifications/hooks";
import { fragmentParam, useLocationValue } from "@/lib/use-location";
import {
  clearPendingInvite,
  pendingInviteRef,
  readPendingInvite,
  storePendingInvite,
} from "@/lib/workspace/pending-invite";
import { WORKSPACES_QUERY_KEY } from "@/lib/workspace/resolve";
import { useWorkspaceStore } from "@/lib/workspace/store";
import { workspaceService } from "@/services/workspaces";
import type { WorkspaceRole } from "@/types";

const noSubscription = () => () => {};

/**
 * The invite: its token from the link's fragment on arrival, then from this
 * tab's session storage, so it survives a detour through sign-in or sign-up
 * (?next=/invite), or was left there by a notification. It's dropped from the address bar once stored; null
 * until the client has read it.
 */
function useInviteToken(): string | null {
  const fromLink = useLocationValue((location) => fragmentParam(location, "token"));
  useEffect(() => {
    if (!fromLink) return;
    storePendingInvite(fromLink);
    window.history.replaceState(null, "", "/invite");
  }, [fromLink]);
  const stored = useSyncExternalStore(noSubscription, readPendingInvite, () => null);
  if (fromLink === null || stored === null) return null;
  return fromLink || stored;
}

const ROLE_LABEL: Record<WorkspaceRole, string> = {
  owner: "owner",
  admin: "an admin",
  member: "a member",
  viewer: "a viewer",
  reader: "a reader",
};

/**
 * InviteView - where an invitation's link lands (Slice 2.5)
 *
 * Signed out: sign in or create an account with the invited address, then
 * come back here. Signed in: see the workspace, who invited you and as
 * what, and accept. A wrong account, an unverified address, or a link that
 * no longer works each get a plain explanation.
 */
export function InviteView() {
  const token = useInviteToken();
  const { isAuthenticated } = useSession();

  return (
    <div className="w-full max-w-md">
      <div className="mb-8">
        <Link href="/" aria-label="Vaultly home" className="">
          <Logo size={30} />
        </Link>
      </div>
      <div className="bg-panel border-border rounded-sm border p-8" aria-live="polite">
        {token === null ? (
          <p className="text-muted-foreground text-[14px]" aria-busy="true">
            Opening your invitation…
          </p>
        ) : token === "" ? (
          <Dead />
        ) : !isAuthenticated ? (
          <SignedOut />
        ) : (
          <Invitation token={token} />
        )}
      </div>
    </div>
  );
}

function SignedOut() {
  return (
    <>
      <UserPlus size={22} strokeWidth={1.75} className="text-sage" aria-hidden="true" />
      <h1 className="text-foreground mt-4 text-xl font-semibold">You&apos;re invited to Vaultly</h1>
      <p className="text-muted-foreground mt-2 text-[14px]">
        Sign in, or create an account, with the email address the invitation was sent to.
        You&apos;ll come back here to accept it.
      </p>
      <div className="mt-6 flex flex-wrap gap-3">
        <Link href="/signin?next=/invite" className={`${buttonStyles.primary}`}>
          Sign in
        </Link>
        <Link href="/signup?next=/invite" className={`${buttonStyles.outline}`}>
          Create account
        </Link>
      </div>
    </>
  );
}

function Dead({ detail }: { detail?: string }) {
  return (
    <>
      <CircleX size={22} strokeWidth={1.75} className="text-muted-foreground" aria-hidden="true" />
      <h1 className="text-foreground mt-4 text-xl font-semibold">This invite doesn&apos;t work</h1>
      <p className="text-muted-foreground mt-2 text-[14px]">
        {detail ??
          "It was already used, canceled or replaced by a newer one, it expired, or the link was copied incompletely. Ask whoever invited you to send it again."}
      </p>
      <Link href="/dashboard" className={`${buttonStyles.outline} mt-6`}>
        Go to Vaultly
      </Link>
    </>
  );
}

function Invitation({ token }: { token: string }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace);
  const { logout } = useSession();
  const { data: me, refetch: refetchMe } = useMe();
  const [accepting, setAccepting] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const invite = useQuery({
    queryKey: ["invite", token],
    queryFn: () => workspaceService.inspectInvite(pendingInviteRef(token)),
    retry: false,
    // Once this page is left the answer is forgotten: by then the invite
    // may have been accepted, canceled or replaced.
    gcTime: 0,
  });
  // A dead link's token is of no further use: forget it.
  const dead = invite.isError && getErrorCode(invite.error) === "not_found";
  useEffect(() => {
    if (dead) clearPendingInvite();
  }, [dead]);

  if (invite.isPending || !me) {
    return (
      <p className="text-muted-foreground text-[14px]" aria-busy="true">
        Opening your invitation…
      </p>
    );
  }
  if (invite.isError) {
    if (dead) return <Dead />;
    return <Dead detail={getErrorMessage(invite.error)} />;
  }
  const v = invite.data;

  if (!v.forYou) {
    return (
      <>
        <h1 className="text-foreground text-xl font-semibold">This invite is for someone else</h1>
        <p className="text-muted-foreground mt-2 text-[14px]">
          It was sent to{" "}
          <span className="text-foreground font-mono tabular-nums">{v.maskedEmail}</span>, and
          you&apos;re signed in as{" "}
          <span className="text-foreground font-mono tabular-nums">{me.email}</span>. Sign out and
          sign in with the invited address, then open the link again.
        </p>
        <button
          type="button"
          className={`${buttonStyles.outline} mt-6`}
          onClick={() => void logout()}
        >
          Sign out
        </button>
      </>
    );
  }

  const accept = async () => {
    setAccepting(true);
    setProblem(null);
    try {
      const joined = await workspaceService.acceptInvite(pendingInviteRef(token));
      clearPendingInvite();
      void queryClient.invalidateQueries({ queryKey: NOTIFICATIONS_KEY });
      await queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
      setWorkspace(joined.workspaceId);
      toast.success(`Welcome to ${v.workspaceName}`, `You joined as ${ROLE_LABEL[joined.role]}.`);
      router.push("/vaults");
    } catch (err) {
      const code = getErrorCode(err);
      if (code === "email_not_verified") void refetchMe();
      // Already in: the invite is of no further use in this tab.
      if (code === "conflict") clearPendingInvite();
      setProblem(getErrorMessage(err));
      setAccepting(false);
    }
  };

  return (
    <>
      <UserPlus size={22} strokeWidth={1.75} className="text-sage" aria-hidden="true" />
      <h1 className="text-foreground mt-4 text-xl font-semibold">Join {v.workspaceName}</h1>
      <p className="text-muted-foreground mt-2 text-[14px]">
        {v.inviterName} invited you to join as {ROLE_LABEL[v.role]}. The invitation expires{" "}
        {formatDateTime(v.expiresAt)}.
      </p>

      {me.emailVerified ? (
        <button
          type="button"
          className={`${buttonStyles.primary} mt-6`}
          onClick={() => void accept()}
          disabled={accepting}
        >
          {accepting ? "Joining…" : "Accept invitation"}
        </button>
      ) : (
        <div className="border-sage-line bg-sage-wash mt-6 rounded-sm border p-4">
          <p className="text-foreground text-[13px]">
            Verify your email address first: open the link we emailed to{" "}
            <span className="font-mono tabular-nums">{me.email}</span>, then come back.
          </p>
          <div className="mt-3 flex flex-wrap items-center gap-3">
            <button
              type="button"
              className={`${buttonStyles.primary} h-8 px-3 text-[12px]`}
              onClick={() => void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY })}
            >
              I&apos;ve verified
            </button>
            <ResendVerification className={`${buttonStyles.outline} h-8 px-3 text-[12px]`} />
          </div>
        </div>
      )}
      {problem && (
        <p role="alert" className="text-muted-foreground mt-4 text-[13px]">
          {problem}
        </p>
      )}
    </>
  );
}
