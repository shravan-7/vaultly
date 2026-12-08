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
  PROVIDER_NAMES,
  oauthErrorMessage,
  oauthService,
  providerName,
  type LinkedAccount,
  type Provider,
} from "@/services/oauth";

const METHODS_KEY = ["sign-in-methods"] as const;

/**
 * SignInMethods - how you get in: a password, and connected accounts
 * (Slices 4.6, 4.7)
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

  // Back from a provider after linking: say how it went, once.
  const announced = useRef(false);
  useEffect(() => {
    if (announced.current) return;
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
  }, []);

  const link = useMutation({
    mutationFn: (provider: Provider) => oauthService.link(provider),
    onSuccess: (url) => window.location.assign(url),
    onError: (err, provider) =>
      toast.error(`Couldn't link ${PROVIDER_NAMES[provider]}`, getErrorMessage(err)),
  });
  const unlink = useMutation({
    mutationFn: (provider: Provider) => oauthService.unlink(provider),
    onSuccess: (_, provider) => {
      toast.success(`${PROVIDER_NAMES[provider]} unlinked`);
      void queryClient.invalidateQueries({ queryKey: METHODS_KEY });
    },
    onError: (err, provider) =>
      toast.error(`Couldn't unlink ${PROVIDER_NAMES[provider]}`, getErrorMessage(err)),
  });
  const setPassword = useMutation({
    mutationFn: (email: string) => authService.requestPasswordReset(email),
    onSuccess: () => setLinkSent(true),
    onError: (err) => toast.error("Couldn't send the link", getErrorMessage(err)),
  });

  if (methods.isPending) {
    return <div className="bg-env-cream-faint h-32 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (methods.isError) {
    return <LoadError what="your sign-in methods" onRetry={() => void methods.refetch()} />;
  }
  const { hasPassword, accounts } = methods.data;
  const email = me.data?.email;
  // The last way in: no password, and a single connected account.
  const onlyWayIn = !hasPassword && accounts.length === 1;
  const rows = PROVIDERS.filter(
    (p) => providers.data?.includes(p) || accounts.some((a) => a.provider === p),
  );

  return (
    <section aria-labelledby="sign-in-methods" className="border-env-line rounded-sm border">
      <header className="border-env-line border-b px-5 py-4">
        <h2 id="sign-in-methods" className="text-env-cream text-[15px] font-semibold">
          Sign-in methods
        </h2>
        <p className="text-env-cream-mid mt-0.5 text-[13px]">
          Your password, and the accounts you can sign in with.
        </p>
      </header>
      <ul className="divide-env-line-soft divide-y">
        <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4">
          <span className="min-w-0 flex-1">
            <span className="text-env-cream block text-[14px]">
              Password{" "}
              <span className="text-env-cream-dim text-[12.5px]">
                · {hasPassword ? "set" : "not set"}
              </span>
            </span>
            <span className="text-env-cream-mid block text-[12.5px]" aria-live="polite">
              {hasPassword
                ? "Sign in with your email and password."
                : linkSent
                  ? `We emailed ${email ?? "you"} a link to set your password. Setting it signs you out everywhere.`
                  : "You sign in with a connected account. A password is needed for two-factor authentication."}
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
  busy,
  onLink,
  onUnlink,
}: {
  provider: Provider;
  account: LinkedAccount | undefined;
  onlyWayIn: boolean;
  busy: boolean;
  onLink: () => void;
  onUnlink: () => void;
}) {
  const name = PROVIDER_NAMES[provider];
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4">
      <span className="min-w-0 flex-1">
        <span className="text-env-cream block text-[14px]">
          {name}{" "}
          <span className="text-env-cream-dim text-[12.5px]">
            · {account ? "linked" : "not linked"}
          </span>
        </span>
        <span className="text-env-cream-mid block text-[12.5px]">
          {account ? (
            <>
              Signs in as <span className="env-num text-env-cream">{account.email}</span>.
              {onlyWayIn &&
                ` It's your only way in: set a password or link another account before unlinking it.`}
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
          disabled={onlyWayIn || busy}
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
