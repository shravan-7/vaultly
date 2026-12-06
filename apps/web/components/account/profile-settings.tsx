"use client";

import { BadgeCheck, MailWarning } from "lucide-react";
import { LoadError } from "@/components/app/load-error";
import { buttonStyles, labelStyles } from "@/components/app/styles";
import { useMe } from "@/lib/account/hooks";
import { ResendVerification } from "./resend-verification";

/**
 * ProfileSettings - who you are to Vaultly
 *
 * Name and email as the API has them now, and whether the email is
 * verified, with the way to fix it when it isn't. Editing the name, the
 * avatar and changing the password come later.
 */
export function ProfileSettings() {
  const { data: me, isPending, isError, refetch } = useMe();

  if (isPending) {
    return <div className="bg-env-cream-faint h-40 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (isError) return <LoadError what="your profile" onRetry={() => void refetch()} />;

  return (
    <section aria-labelledby="profile-identity" className="border-env-line rounded-sm border">
      <header className="border-env-line border-b px-5 py-4">
        <h2 id="profile-identity" className="text-env-cream text-[15px] font-semibold">
          Identity
        </h2>
      </header>
      <dl className="grid gap-x-8 gap-y-5 p-5 sm:grid-cols-2">
        <div>
          <dt className={labelStyles}>Name</dt>
          <dd className="text-env-cream-strong mt-1.5 text-[14px]">{me.fullName || "—"}</dd>
        </div>
        <div>
          <dt className={labelStyles}>Email</dt>
          <dd className="mt-1.5 flex flex-wrap items-center gap-2">
            <span className="env-num text-env-cream-strong text-[13px]">{me.email}</span>
            {me.emailVerified ? (
              <span className="border-env-indigo-line bg-env-indigo-wash text-env-indigo-bright inline-flex items-center gap-1 rounded-sm border px-1.5 py-0.5 text-[11px] font-semibold">
                <BadgeCheck size={12} strokeWidth={2} aria-hidden="true" />
                Verified
              </span>
            ) : (
              <span className="border-env-line text-env-cream-mid inline-flex items-center gap-1 rounded-sm border px-1.5 py-0.5 text-[11px] font-semibold">
                <MailWarning size={12} strokeWidth={2} aria-hidden="true" />
                Not verified
              </span>
            )}
          </dd>
        </div>
      </dl>
      {!me.emailVerified && (
        <div className="border-env-line flex flex-wrap items-center justify-between gap-4 border-t p-5">
          <p className="text-env-cream-mid max-w-[52ch] text-[14px] leading-relaxed">
            Open the link we emailed you to verify this address. You need a verified email to join
            or invite a team.
          </p>
          <ResendVerification className={buttonStyles.outline} />
        </div>
      )}
    </section>
  );
}
