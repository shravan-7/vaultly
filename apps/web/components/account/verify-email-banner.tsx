"use client";

import { MailWarning } from "lucide-react";
import { buttonStyles } from "@/components/app/styles";
import { useMe } from "@/lib/account/hooks";
import { ResendVerification } from "./resend-verification";

/**
 * VerifyEmailBanner - the shell's standing reminder for an unverified address
 *
 * Shown on every app page until the address is verified, because teams
 * need it: joining or inviting a workspace requires a verified email. It
 * renders nothing while loading or once verified.
 */
export function VerifyEmailBanner() {
  const { data: me } = useMe();
  if (!me || me.emailVerified) return null;

  return (
    <div
      role="region"
      aria-label="Verify your email"
      className="border-env-indigo-line bg-env-indigo-wash border-b px-4 py-3 sm:px-6 lg:px-10"
    >
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <MailWarning
          size={16}
          strokeWidth={1.75}
          className="text-env-indigo-bright shrink-0"
          aria-hidden="true"
        />
        <p className="text-env-cream min-w-0 flex-1 text-[13px]">
          <span className="font-semibold">Verify your email.</span>{" "}
          <span className="text-env-cream-mid">
            We sent a link to <span className="env-num text-env-cream">{me.email}</span>.
            You&apos;ll need it to join or invite a team.
          </span>
        </p>
        <ResendVerification className={`${buttonStyles.outline} h-8 px-3 text-[12px]`} />
      </div>
    </div>
  );
}
