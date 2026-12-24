"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useMutation, useQuery } from "@tanstack/react-query";
import { KeyRound } from "lucide-react";
import { toast } from "@/components/app/toast";
import { buttonStyles } from "@/components/app/styles";
import { SIGN_IN_METHODS_KEY } from "@/components/account/sign-in-methods";
import { getErrorMessage } from "@/lib/api-errors";
import { oauthService, providerName } from "@/services/oauth";
import { Loading } from "@/components/app/loading";

/** Pages still open before linking: the account's own settings. */
const OPEN_PATHS = ["/settings/profile", "/settings/security"];

/**
 * SsoLinkGate - link single sign-on before anything else (Slice 9.4)
 *
 * When the instance requires single sign-on (SSO_REQUIRED, ADR-072) and
 * this account isn't linked to it yet, every page shows this instead: link
 * it (after "Confirm it's you"), and from then on sign in through it. The
 * account settings stay open. Instance admins never see it: they keep
 * their password so a broken provider can't lock everyone out.
 */
export function SsoLinkGate({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const methods = useQuery({
    queryKey: SIGN_IN_METHODS_KEY,
    queryFn: () => oauthService.signInMethods(),
  });
  // Names the provider (providerName reads it).
  useQuery({
    queryKey: ["oauth", "providers"],
    queryFn: () => oauthService.providers(),
    staleTime: 5 * 60_000,
  });
  const link = useMutation({
    mutationFn: () => oauthService.link("oidc"),
    onSuccess: (url) => window.location.assign(url),
    onError: (err) => toast.error(`Couldn't link ${providerName("oidc")}`, getErrorMessage(err)),
  });
  // Until it's known, show nothing rather than a page it may hide.
  if (methods.isPending) {
    return <Loading className="bg-muted mt-10 h-40 rounded-sm" />;
  }
  const gated =
    methods.data?.ssoLinkRequired === true &&
    !OPEN_PATHS.some((path) => pathname === path || pathname.startsWith(`${path}/`));
  if (!gated) return <>{children}</>;

  const name = providerName("oidc");
  return (
    <section
      aria-labelledby="sso-link-gate-title"
      className="border-border bg-card mx-auto mt-10 max-w-md rounded-xl border px-6 py-8 text-center"
    >
      <KeyRound size={28} strokeWidth={1.5} className="text-sage mx-auto" aria-hidden="true" />
      <h1 id="sso-link-gate-title" className="text-foreground mt-4 text-[18px] font-semibold">
        Link {name} to continue
      </h1>
      <p className="text-muted-foreground mt-2 text-[13.5px]">
        This instance signs in through {name}. Link your account to it; from then on, sign in with
        &ldquo;Continue with {name}&rdquo; instead of your password.
      </p>
      <div className="mt-6 flex flex-wrap justify-center gap-3">
        <button
          type="button"
          className={buttonStyles.primary}
          disabled={link.isPending}
          onClick={() => link.mutate()}
        >
          Link {name}
        </button>
        <Link href="/settings/security" className={buttonStyles.ghost}>
          Account settings
        </Link>
      </div>
    </section>
  );
}
