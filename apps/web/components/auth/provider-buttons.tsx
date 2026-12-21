"use client";

import { useQuery } from "@tanstack/react-query";
import { KeyRound } from "lucide-react";
import { PROVIDERS, oauthService, providerName, type Provider } from "@/services/oauth";

/**
 * ProviderButtons - "Continue with Google" / "Continue with GitHub" /
 * "Continue with <the instance's single sign-on>" (Slices 4.6, 4.7, 9.4)
 *
 * Shown only for the providers the API has on. Each is a plain link: the
 * browser goes to the API, on to the provider, and back to /oauth/<provider>
 * signed in (or to the sign-in page with the reason it didn't work).
 * Signing in and signing up are the same step: a new verified email gets a
 * new account.
 */
/**
 * The instance's providers. Subscribing re-renders once they're known, so
 * anything naming the OpenID Connect provider (`providerName("oidc")`)
 * shows the instance's name for it.
 */
export function useProviderInfo() {
  return useQuery({
    queryKey: ["oauth", "providers"],
    queryFn: () => oauthService.providers(),
    staleTime: 5 * 60_000,
    retry: false,
  });
}

export function ProviderButtons({ next, disabled }: { next?: string | null; disabled?: boolean }) {
  const providers = useProviderInfo();
  const on = PROVIDERS.filter((p) => providers.data?.providers.includes(p));
  if (on.length === 0) return null;

  return (
    <div className="mt-6">
      <div className="flex items-center gap-3" aria-hidden="true">
        <span className="bg-border-subtle h-px flex-1" />
        <span className="microcap">or</span>
        <span className="bg-border-subtle h-px flex-1" />
      </div>
      <div className="mt-5 space-y-3">
        {on.map((provider) => (
          <a
            key={provider}
            href={oauthService.signInUrl(provider, next)}
            aria-disabled={disabled || undefined}
            className="border-border-subtle bg-card text-foreground hover:border-sage hover:bg-muted inline-flex h-11 w-full items-center justify-center gap-2.5 rounded-lg border px-6 text-[13px] font-medium transition-colors aria-disabled:pointer-events-none aria-disabled:opacity-50"
          >
            <ProviderMark provider={provider} />
            Continue with {providerName(provider)}
          </a>
        ))}
      </div>
    </div>
  );
}

/** Each provider's mark, as its brand guidelines ask. */
export function ProviderMark({ provider }: { provider: Provider }) {
  if (provider === "oidc") {
    return <KeyRound className="size-4" aria-hidden="true" />;
  }
  if (provider === "github") {
    return (
      <svg viewBox="0 0 16 16" className="size-4" aria-hidden="true" fill="currentColor">
        <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z" />
      </svg>
    );
  }
  return (
    <svg viewBox="0 0 48 48" className="size-4" aria-hidden="true">
      <path
        fill="#EA4335"
        d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z"
      />
      <path
        fill="#4285F4"
        d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z"
      />
      <path
        fill="#FBBC05"
        d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z"
      />
      <path
        fill="#34A853"
        d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z"
      />
    </svg>
  );
}
