"use client";

import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { LoadError } from "@/components/app/load-error";
import { toast } from "@/components/app/toast";
import { buttonStyles } from "@/components/app/styles";
import { useMe } from "@/lib/account/hooks";
import { getErrorMessage } from "@/lib/api-errors";
import { authService } from "@/services/auth";
import {
  PROVIDERS,
  oauthErrorMessage,
  oauthService,
  providerName,
  type LinkedAccount,
  type Provider,
} from "@/services/oauth";
import { Loading } from "@/components/app/loading";

/** The sign-in methods' query key, shared with the SSO gate. */
export const SIGN_IN_METHODS_KEY = ["sign-in-methods"] as const;
const METHODS_KEY = SIGN_IN_METHODS_KEY;

/**
 * SignInMethods - how you get in: a password, and connected accounts
 * (Slices 4.6, 4.7, 9.4)
 *
 * Google and GitHub can be linked (it's how "Continue with …" lands in this
 * account) and unlinked, both after "Confirm it's you". An account made
 * with a provider has no password until it sets one, by an emailed link;
 * until then its last connected account can't be unlinked, since it's the
 * only way in.
 */
export function SignInMethods() {
  const queryClient = useQueryClient();
  const me = useMe();
  const methods = useQuery({ queryKey: METHODS_KEY, queryFn: () => oauthService.signInMethods() });
  const providers = useQuery({
    queryKey: ["oauth", "providers"],
    queryFn: () => oauthService.providers(),
    staleTime: 5 * 60_000,
  });
  const [linkSent, setLinkSent] = useState(false);

  // Back from a provider after linking: say how it went, once, when the
  // providers (and so the instance's name for its own) are known.
  const announced = useRef(false);
  const providersSettled = !providers.isPending;
  useEffect(() => {
    if (announced.current || !providersSettled) return;
    announced.current = true;
    const params = new URLSearchParams(window.location.search);
    const linked = params.get("linked");
    const error = params.get("oauth_error");
    if (linked) {
      const name = providerName(linked);
      toast.success(`${name} linked`, `You can now sign in with ${name}.`);
    } else if (error) {
      toast.error("That didn't work", oauthErrorMessage(error, params.get("provider")));
    } else {
      return;
    }
    window.history.replaceState(null, "", window.location.pathname);
  }, [providersSettled]);

  const link = useMutation({
    mutationFn: (provider: Provider) => oauthService.link(provider),
    onSuccess: (url) => window.location.assign(url),
    onError: (err, provider) =>
      toast.error(`Couldn't link ${providerName(provider)}`, getErrorMessage(err)),
  });
  const unlink = useMutation({
    mutationFn: (provider: Provider) => oauthService.unlink(provider),
    onSuccess: (_, provider) => {
      toast.success(`${providerName(provider)} unlinked`);
      void queryClient.invalidateQueries({ queryKey: METHODS_KEY });
    },
    onError: (err, provider) =>
      toast.error(`Couldn't unlink ${providerName(provider)}`, getErrorMessage(err)),
  });
  const setPassword = useMutation({
    mutationFn: (email: string) => authService.requestPasswordReset(email),
    onSuccess: () => setLinkSent(true),
    onError: (err) => toast.error("Couldn't send the link", getErrorMessage(err)),
  });

  if (methods.isPending) {
    return <Loading className="bg-muted h-32 rounded-sm" />;
  }
  if (methods.isError) {
    return <LoadError what="your sign-in methods" onRetry={() => void methods.refetch()} />;
  }
  const { hasPassword, accounts } = methods.data;
  const email = me.data?.email;
  // The last way in: no password, and a single connected account.
  const onlyWayIn = !hasPassword && accounts.length === 1;
  const rows = PROVIDERS.filter(
    (p) => providers.data?.providers.includes(p) || accounts.some((a) => a.provider === p),
  );
  // Under single sign-on, a linked account (not an admin's) keeps it.
  const ssoLocked = (provider: Provider) =>
    provider === "oidc" && !!providers.data?.ssoRequired && !me.data?.isInstanceAdmin;

  return (
    <section aria-labelledby="sign-in-methods" className="border-border bg-card rounded-xl border">
      <header className="border-border border-b px-5 py-4">
        <h2 id="sign-in-methods" className="text-foreground text-[15px] font-semibold">
          Sign-in methods
        </h2>
        <p className="text-muted-foreground mt-0.5 text-[13px]">
          Your password, and the accounts you can sign in with.
        </p>
      </header>
      <ul className="divide-border-subtle divide-y">
        <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4">
          <span className="min-w-0 flex-1">
            <span className="text-foreground block text-[14px]">
              Password{" "}
              <span className="text-faint text-[13px]">· {hasPassword ? "set" : "not set"}</span>
            </span>
            <span className="text-muted-foreground block text-[13px]" aria-live="polite">
              {hasPassword
                ? "Sign in with your email and password."
                : linkSent
                  ? `We emailed ${email ?? "you"} a link to set your password. Setting it signs you out everywhere.`
                  : "You sign in with a connected account. A password is needed for an authenticator app or email codes."}
            </span>
          </span>
          {!hasPassword && !linkSent && (
            <button
              type="button"
              className={buttonStyles.outline}
              disabled={!email || setPassword.isPending}
              onClick={() => email && setPassword.mutate(email)}
            >
              Email me a link to set one
            </button>
          )}
        </li>
        {rows.map((provider) => (
          <ProviderRow
            key={provider}
            provider={provider}
            account={accounts.find((a) => a.provider === provider)}
            onlyWayIn={onlyWayIn}
            ssoLocked={ssoLocked(provider)}
            busy={link.isPending || unlink.isPending}
            onLink={() => link.mutate(provider)}
            onUnlink={() => unlink.mutate(provider)}
          />
        ))}
      </ul>
    </section>
  );
}

function ProviderRow({
  provider,
  account,
  onlyWayIn,
  ssoLocked,
  busy,
  onLink,
  onUnlink,
}: {
  provider: Provider;
  account: LinkedAccount | undefined;
  onlyWayIn: boolean;
  ssoLocked: boolean;
  busy: boolean;
  onLink: () => void;
  onUnlink: () => void;
}) {
  const name = providerName(provider);
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4">
      <span className="min-w-0 flex-1">
        <span className="text-foreground block text-[14px]">
          {name}{" "}
          <span className="text-faint text-[13px]">· {account ? "linked" : "not linked"}</span>
        </span>
        <span className="text-muted-foreground block text-[13px]">
          {account ? (
            <>
              Signs in as{" "}
              <span className="text-foreground font-mono tabular-nums">{account.email}</span>.
              {onlyWayIn &&
                ` It's your only way in: set a password or link another account before unlinking it.`}
              {ssoLocked && ` This instance signs in through it, so it stays linked.`}
            </>
          ) : (
            `Sign in with “Continue with ${name}”.`
          )}
        </span>
      </span>
      {account ? (
        <button
          type="button"
          className={buttonStyles.ghost}
          disabled={onlyWayIn || ssoLocked || busy}
          onClick={onUnlink}
        >
          Unlink {name}
        </button>
      ) : (
        <button type="button" className={buttonStyles.outline} disabled={busy} onClick={onLink}>
          Link {name}
        </button>
      )}
    </li>
  );
}
