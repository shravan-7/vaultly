"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { MailCheck } from "lucide-react";
import { buttonStyles } from "@/components/app/styles";
import { useMe } from "@/lib/account/hooks";
import { useSession } from "@/lib/auth";
import { ResendVerification } from "./resend-verification";
import { VerifyEmailBanner } from "./verify-email-banner";

/**
 * VerificationGate - workspaces need a verified email (Slice 4.1)
 *
 * An unverified account sees the wall instead of the page: check your
 * inbox, resend, or sign out. Account settings stay open, under the
 * reminder banner. The wall lifts by itself once the address is verified,
 * in this tab or another (useMe re-checks while it's up).
 */
export function VerificationGate({ children }: { children: React.ReactNode }) {
  const { data: me, isLoading } = useMe();
  const pathname = usePathname();
  // Until the account is known, render neither the page (its requests would
  // fail if unverified) nor the wall (it would flash for verified users).
  if (isLoading) {
    return <div className="bg-env-cream-faint h-28 animate-pulse rounded-sm" aria-busy="true" />;
  }
  // Verified, or /users/me failed: the page (the API still enforces the gate).
  if (!me || me.emailVerified) return <>{children}</>;
  if (pathname.startsWith("/settings")) {
    return (
      <>
        <VerifyEmailBanner />
        {children}
      </>
    );
  }
  return <VerificationWall email={me.email} />;
}

function VerificationWall({ email }: { email: string }) {
  const { logout } = useSession();
  return (
    <section
      aria-labelledby="verify-wall-title"
      className="border-env-line mx-auto mt-10 max-w-md rounded-sm border px-6 py-8 text-center"
    >
      <MailCheck
        size={28}
        strokeWidth={1.5}
        className="text-env-indigo-bright mx-auto"
        aria-hidden="true"
      />
      <h1 id="verify-wall-title" className="text-env-cream mt-4 text-[18px] font-semibold">
        Check your inbox
      </h1>
      <p className="text-env-cream-mid mt-2 text-[13.5px]">
        We sent a verification link to <span className="env-num text-env-cream">{email}</span>.
        Verify your email to use workspaces. This page continues once you have.
      </p>
      <div className="mt-6 flex justify-center">
        <ResendVerification className={buttonStyles.primary} />
      </div>
      <div className="mt-6 flex flex-wrap justify-center gap-3">
        <Link href="/settings/profile" className={`${buttonStyles.ghost} env-no-theme`}>
          Account settings
        </Link>
        <button type="button" className={buttonStyles.ghost} onClick={() => void logout()}>
          Sign out
        </button>
      </div>
    </section>
  );
}
