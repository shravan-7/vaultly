"use client";

import { useState } from "react";
import { Menu } from "@base-ui/react/menu";
import { ChevronRight, MoreHorizontal, Search, UserRound } from "lucide-react";
import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ConfirmDialog,
  EmptyState,
  Mark,
  buttonStyles,
  fieldStyles,
  toast,
} from "@/components/app";
import { useSession } from "@/lib/auth";
import { formatDate, formatDateTime, relativeDays } from "@/lib/format";
import { providerName } from "@/services/oauth";
import { useProviderInfo } from "@/components/auth/provider-buttons";
import { adminService, type AdminUser } from "@/services/admin";
import { AdminLoadError } from "./admin-frame";
import { Loading } from "@/components/app/loading";

const USERS_KEY = ["admin", "users"] as const;

type Action = "disable" | "enable" | "reset" | "verify" | "promote" | "demote";

/**
 * AdminUsers - every account on the instance (Slice 9.3, API ADR-071)
 *
 * How each signs in, their second factors, when they were last seen and
 * their workspaces; an admin can disable and enable an account, reset its
 * two-factor (typing the address back, as the operator's command asks),
 * resend verification, and make or unmake admins. Another admin can't be
 * disabled or reset, and nobody acts on their own account here.
 */
export function AdminUsers() {
  const queryClient = useQueryClient();
  const { user: me } = useSession();
  const [search, setSearch] = useState("");
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [ssoUnlinked, setSsoUnlinked] = useState(false);
  // Under SSO_REQUIRED, who still has to link it (Slice 9.4).
  const settings = useQuery({
    queryKey: ["admin", "settings"],
    queryFn: () => adminService.settings(),
    staleTime: 60_000,
  });
  useProviderInfo(); // names the instance's own provider in "Signs in with"
  const ssoName = settings.data?.oidc?.ssoRequired ? settings.data.oidc.displayName : null;
  const [pending, setPending] = useState<{ action: Action; user: AdminUser } | null>(null);

  const { data, isPending, isError, error, refetch } = useQuery({
    queryKey: [...USERS_KEY, q, page, ssoUnlinked],
    queryFn: () => adminService.listUsers(q, page, ssoUnlinked),
    placeholderData: keepPreviousData,
  });

  if (isError)
    return <AdminLoadError error={error} what="the accounts" onRetry={() => void refetch()} />;

  const pages = data ? Math.max(1, Math.ceil(data.total / data.pageSize)) : 1;

  const run = async () => {
    if (!pending) return;
    const { action, user } = pending;
    switch (action) {
      case "disable":
      case "enable":
        await adminService.setDisabled(user.id, action === "disable");
        toast.success(
          action === "disable" ? "Account disabled" : "Account enabled",
          action === "disable"
            ? `${user.email} was signed out everywhere and can't sign in.`
            : `${user.email} can sign in again.`,
        );
        break;
      case "promote":
      case "demote":
        await adminService.setAdmin(user.id, action === "promote");
        toast.success(
          action === "promote" ? "Made an instance admin" : "No longer an admin",
          user.email,
        );
        break;
      case "reset": {
        const res = await adminService.resetTwoFactor(user.id);
        toast.success(
          "Two-factor reset",
          res.emailed
            ? `${user.email} was signed out and emailed.`
            : `${user.email} was signed out. The email didn't go out: tell them yourself.`,
        );
        break;
      }
      case "verify":
        await adminService.resendVerification(user.id);
        toast.success("Verification email sent", user.email);
        break;
    }
    await queryClient.invalidateQueries({ queryKey: USERS_KEY });
  };

  return (
    <section aria-labelledby="admin-users-heading" className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 id="admin-users-heading" className="text-foreground text-[15px] font-semibold">
            Users
          </h2>
          <p className="text-muted-foreground mt-1 text-[13px]">
            {data ? `${data.total} ${data.total === 1 ? "account" : "accounts"}` : "Accounts"} on
            this instance. Service accounts belong to their workspaces and aren&apos;t listed.
          </p>
        </div>
        {ssoName && (
          <label className="text-muted-foreground flex items-center gap-2 text-[13px]">
            <input
              type="checkbox"
              checked={ssoUnlinked}
              onChange={(e) => {
                setSsoUnlinked(e.target.checked);
                setPage(1);
              }}
            />
            Not linked to {ssoName} yet
          </label>
        )}
        <form
          role="search"
          className="relative w-full sm:w-72"
          onSubmit={(e) => {
            e.preventDefault();
            setQ(search.trim());
            setPage(1);
          }}
        >
          <Search
            size={14}
            aria-hidden="true"
            className="text-faint pointer-events-none absolute top-1/2 left-3 -translate-y-1/2"
          />
          <input
            type="search"
            aria-label="Search by email or name"
            placeholder="Search by email or name"
            maxLength={200}
            className={`${fieldStyles} pl-8`}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </form>
      </div>

      {isPending && <Loading className="bg-muted h-40 rounded-sm" />}
      {data && data.users.length === 0 && (
        <EmptyState
          icon={UserRound}
          title="No accounts match"
          description={
            ssoUnlinked
              ? "Everyone who has to has linked single sign-on."
              : q
                ? `Nobody's email or name contains “${q}”.`
                : "No accounts yet."
          }
        />
      )}
      {data && data.users.length > 0 && (
        <ul
          className="border-border bg-card divide-border divide-y rounded-xl border"
          aria-label="Accounts"
        >
          {data.users.map((u) => (
            <UserRow
              key={u.id}
              user={u}
              self={u.id === me?.id}
              onAction={(action) => setPending({ action, user: u })}
            />
          ))}
        </ul>
      )}

      {pages > 1 && (
        <div className="flex items-center justify-end gap-2 text-[13px]">
          <button
            type="button"
            className={buttonStyles.ghost}
            disabled={page <= 1}
            onClick={() => setPage(page - 1)}
          >
            Previous
          </button>
          <span className="text-muted-foreground font-mono tabular-nums">
            {page} / {pages}
          </span>
          <button
            type="button"
            className={buttonStyles.ghost}
            disabled={page >= pages}
            onClick={() => setPage(page + 1)}
          >
            Next
          </button>
        </div>
      )}

      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(open) => !open && setPending(null)}
        title={pending ? confirmTitle(pending.action, pending.user) : ""}
        description={
          pending ? confirmDescription(pending.action, pending.user.ownedWorkspaces) : ""
        }
        confirmLabel={pending ? confirmLabel(pending.action) : ""}
        {...(pending?.action === "reset" ? { confirmText: pending.user.email } : {})}
        onConfirm={run}
      />
    </section>
  );
}

function UserRow({
  user,
  self,
  onAction,
}: {
  user: AdminUser;
  self: boolean;
  onAction: (a: Action) => void;
}) {
  const factors = [
    user.totpEnabled && "authenticator",
    user.emailOtpEnabled && "email codes",
    user.passkeysEnabled && "passkeys",
  ].filter(Boolean);
  const actions: { action: Action; label: string }[] = [];
  if (!self) {
    if (user.disabledAt) actions.push({ action: "enable", label: "Enable account" });
    else if (!user.isInstanceAdmin) actions.push({ action: "disable", label: "Disable account" });
    if (!user.isInstanceAdmin && factors.length > 0)
      actions.push({ action: "reset", label: "Reset two-factor" });
    if (!user.emailVerified) actions.push({ action: "verify", label: "Resend verification" });
    if (user.isInstanceAdmin) actions.push({ action: "demote", label: "Remove admin role" });
    else if (!user.disabledAt) actions.push({ action: "promote", label: "Make instance admin" });
  }

  return (
    <li className="flex items-start gap-2 pr-3">
      <details className="group min-w-0 flex-1">
        <summary className="hover:bg-muted flex cursor-pointer list-none flex-wrap items-center gap-x-4 gap-y-1 px-5 py-3 [&::-webkit-details-marker]:hidden">
          <div className="min-w-0 flex-1 basis-56">
            <p className="text-foreground flex flex-wrap items-center gap-2 text-[14px] font-medium">
              <span className="truncate">{user.fullName || user.email}</span>
              {user.isInstanceAdmin && <Mark tone="sage">Admin</Mark>}
              {user.disabledAt && <Mark tone="error">Disabled</Mark>}
              {!user.emailVerified && <Mark tone="warning">Unverified</Mark>}
              {self && <Mark>You</Mark>}
            </p>
            <p className="text-muted-foreground mt-0.5 truncate text-[13px]">{user.email}</p>
          </div>
          <span className="text-muted-foreground text-[13px]">
            {user.lastSeenAt ? `seen ${relativeDays(user.lastSeenAt)}` : "never seen"}
          </span>
          <ChevronRight
            size={15}
            strokeWidth={1.75}
            aria-hidden="true"
            className="text-faint shrink-0 transition-transform group-open:rotate-90"
          />
        </summary>
        <dl className="text-muted-foreground grid grid-cols-1 gap-x-6 gap-y-1.5 px-5 pb-4 text-[13px] sm:grid-cols-2">
          <Fact label="Signs in with">
            {user.signInMethods
              .map((m) => (m === "password" ? "password" : providerName(m)))
              .join(", ") || "nothing yet"}
          </Fact>
          <Fact label="Two-factor">{factors.length > 0 ? factors.join(", ") : "off"}</Fact>
          <Fact label="Last seen">
            {user.lastSeenAt ? formatDateTime(user.lastSeenAt) : "never"}
          </Fact>
          <Fact label="Joined">{formatDate(user.createdAt)}</Fact>
          <Fact label="Workspaces">
            {user.workspaces.length > 0 ? user.workspaces.join(", ") : "none"}
          </Fact>
          {user.ownedWorkspaces.length > 0 && (
            <Fact label="Owns">{user.ownedWorkspaces.join(", ")}</Fact>
          )}
        </dl>
      </details>
      <div className="flex w-10 shrink-0 justify-end pt-2.5">
        {actions.length > 0 && (
          <Menu.Root>
            <Menu.Trigger className={buttonStyles.ghost} aria-label={`Manage ${user.email}`}>
              <MoreHorizontal size={16} aria-hidden="true" />
            </Menu.Trigger>
            <Menu.Portal>
              <Menu.Positioner align="end" sideOffset={6} className="z-50">
                <Menu.Popup className="bg-panel border-border shadow-card w-56 rounded-lg border p-1.5">
                  {actions.map(({ action, label }) => (
                    <Menu.Item
                      key={action}
                      onClick={() => onAction(action)}
                      className={`data-[highlighted]:bg-muted flex h-9 cursor-default items-center rounded-sm px-3 text-[13px] outline-none ${
                        action === "disable" || action === "reset"
                          ? "text-error"
                          : "text-foreground"
                      }`}
                    >
                      {label}
                    </Menu.Item>
                  ))}
                </Menu.Popup>
              </Menu.Positioner>
            </Menu.Portal>
          </Menu.Root>
        )}
      </div>
    </li>
  );
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex min-w-0 gap-2">
      <dt className="text-faint shrink-0">{label}</dt>
      <dd className="min-w-0 break-words">{children}</dd>
    </div>
  );
}

function confirmTitle(action: Action, user: AdminUser): string {
  const who = user.fullName || user.email;
  switch (action) {
    case "disable":
      return `Disable ${who}?`;
    case "enable":
      return `Enable ${who}?`;
    case "reset":
      return `Reset ${who}'s two-factor?`;
    case "verify":
      return `Resend ${who}'s verification email?`;
    case "promote":
      return `Make ${who} an instance admin?`;
    case "demote":
      return `Remove ${who}'s admin role?`;
  }
}

/** Nobody else can hand over a workspace, so it's best done before. */
function ownedWarning(owned: string[]): string {
  if (owned.length === 0) return "";
  const [it, its] = owned.length === 1 ? ["it", "its"] : ["them", "their"];
  return `They own ${owned.join(", ")}. Have them hand ${it} over first if you can: after this, only whoever runs the server can change ${its} owner. `;
}

function confirmDescription(action: Action, owned: string[]): string {
  switch (action) {
    case "disable":
      return `${ownedWarning(owned)}They're signed out everywhere at once and can't sign in, by password, a provider or the CLI, until an admin enables the account. Links they made and invites they sent stop working until then too. Their workspaces and secrets stay as they are.`;
    case "enable":
      return "They can sign in again, and their links and invites that haven't ended work again.";
    case "reset":
      return "Their authenticator, email codes, passkeys and backup codes stop working, every session ends, and they're emailed. Check through a channel you already trust that they asked: whoever has their password gets in. Type their email address to confirm.";
    case "verify":
      return "A new verification link goes to their address.";
    case "promote":
      return "They'll manage every account on this instance: disable people, reset two-factor and make other admins. It opens none of the workspaces they aren't in.";
    case "demote":
      return "They lose the admin area. Their own account and workspaces are unchanged.";
  }
}

function confirmLabel(action: Action): string {
  switch (action) {
    case "disable":
      return "Disable account";
    case "enable":
      return "Enable account";
    case "reset":
      return "Reset two-factor";
    case "verify":
      return "Send email";
    case "promote":
      return "Make admin";
    case "demote":
      return "Remove admin role";
  }
}
