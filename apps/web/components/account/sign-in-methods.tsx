"use client";

import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { LoadError } from "@/components/app/load-error";
import { toast } from "@/components/app/toast";
import { buttonStyles } from "@/components/app/styles";
import { useMe } from "@/lib/account/hooks";
import { getErrorMessage } from "@/lib/api-errors";
import { authService } from "@/services/auth";
import { oauthErrorMessage, oauthService, type LinkedAccount } from "@/services/oauth";

const METHODS_KEY = ["sign-in-methods"] as const;

/**
 * SignInMethods - how you get in: a password, and connected accounts
 * (Slice 4.6)
 *
 * Google can be linked (it's how a "Continue with Google" lands in this
 * account) and unlinked, both after "Confirm it's you". An account made
 * with Google has no password until it sets one, by an emailed link; until
 * then Google can't be unlinked, since it's the only way in.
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

  // Back from Google after linking: say how it went, once.
  const announced = useRef(false);
  useEffect(() => {
    if (announced.current) return;
    announced.current = true;
    const params = new URLSearchParams(window.location.search);
    const error = params.get("oauth_error");
    if (params.get("linked") === "google") {
      toast.success("Google linked", "You can now sign in with Google.");
    } else if (error) {
      toast.error("Google wasn't linked", oauthErrorMessage(error));
    } else {
      return;
    }
    window.history.replaceState(null, "", window.location.pathname);
  }, []);

  const link = useMutation({
    mutationFn: () => oauthService.linkGoogle(),
    onSuccess: (url) => window.location.assign(url),
    onError: (err) => toast.error("Couldn't link Google", getErrorMessage(err)),
  });
  const unlink = useMutation({
    mutationFn: () => oauthService.unlinkGoogle(),
    onSuccess: () => {
      toast.success("Google unlinked");
      void queryClient.invalidateQueries({ queryKey: METHODS_KEY });
    },
    onError: (err) => toast.error("Couldn't unlink Google", getErrorMessage(err)),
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
  const google: LinkedAccount | undefined = accounts.find((a) => a.provider === "google");
  const googleOn = providers.data?.includes("google") ?? false;
  const email = me.data?.email;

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
                  : "You sign in with Google. A password is needed for two-factor authentication and to unlink Google."}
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
        {(google || googleOn) && (
          <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4">
            <span className="min-w-0 flex-1">
              <span className="text-env-cream block text-[14px]">
                Google{" "}
                <span className="text-env-cream-dim text-[12.5px]">
                  · {google ? "linked" : "not linked"}
                </span>
              </span>
              <span className="text-env-cream-mid block text-[12.5px]">
                {google ? (
                  <>
                    Signs in as <span className="env-num text-env-cream">{google.email}</span>.
                    {!hasPassword && " Set a password before unlinking it."}
                  </>
                ) : (
                  "Sign in with “Continue with Google”."
                )}
              </span>
            </span>
            {google ? (
              <button
                type="button"
                className={buttonStyles.ghost}
                disabled={!hasPassword || unlink.isPending}
                onClick={() => unlink.mutate()}
              >
                Unlink Google
              </button>
            ) : (
              <button
                type="button"
                className={buttonStyles.outline}
                disabled={link.isPending}
                onClick={() => link.mutate()}
              >
                Link Google
              </button>
            )}
          </li>
        )}
      </ul>
    </section>
  );
}
