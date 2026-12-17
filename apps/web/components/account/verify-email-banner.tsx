"use client";

import { MailWarning } from "lucide-react";
import { buttonStyles } from "@/components/app/styles";
import { useMe } from "@/lib/account/hooks";
import { ResendVerification } from "./resend-verification";

/**
 * VerifyEmailBanner - the shell's standing reminder for an unverified address
 *
 * Shown above account settings until the address is verified (elsewhere
 * the verification wall stands in for the page, Slice 4.1). It renders
 * nothing while loading or once verified.
 */
export function VerifyEmailBanner() {
  const { data: me } = useMe();
  if (!me || me.emailVerified) return null;

  return (
    <div
      role="region"
      aria-label="Verify your email"
      className="border-sage-line bg-sage-wash mb-6 rounded-sm border px-4 py-3"
    >
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <MailWarning
          size={16}
          strokeWidth={1.75}
          className="text-sage shrink-0"
          aria-hidden="true"
        />
        <p className="text-foreground min-w-0 flex-1 text-[13px]">
          <span className="font-semibold">Verify your email.</span>{" "}
          <span className="text-muted-foreground">
            We sent a link to{" "}
            <span className="text-foreground font-mono tabular-nums">{me.email}</span>. You&apos;ll
            need it to use workspaces.
          </span>
        </p>
        <ResendVerification className={`${buttonStyles.outline} h-8 px-3 text-[12px]`} />
      </div>
    </div>
  );
}
