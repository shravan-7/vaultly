"use client";

import type { ReactNode } from "react";
import { LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { useActiveSessions, useTwoFactorStatus } from "@/lib/account/hooks";
import { Section, MoreLink } from "@/components/app/section";

/** How well someone's own account is kept. */
export function YourAccount({ className }: { className?: string }) {
  const factors = useTwoFactorStatus();
  const sessions = useActiveSessions();
  const f = factors.data;
  const on = f && (f.totpEnabled || f.emailEnabled || f.passkeysEnabled);
  return (
    <Section title="Your account" {...(className ? { className } : {})}>
      {factors.isLoadingError || sessions.isLoadingError ? (
        <LoadError
          what="your account"
          onRetry={() => {
            void factors.refetch();
            void sessions.refetch();
          }}
        />
      ) : !f || !sessions.data ? (
        <Loading className="bg-muted h-12 rounded-lg" />
      ) : (
        <ul className="border-border grid gap-x-8 gap-y-4 border-t pt-4 sm:grid-cols-2 xl:grid-cols-4">
          <Fact title={on ? "Second factor on" : "No second factor"}>
            <MoreLink href="/settings/security">{on ? "See how" : "Turn one on"}</MoreLink>
          </Fact>
          <Fact title={f.passkeysEnabled ? "Passkey added" : "No passkey yet"}>
            <MoreLink href="/settings/security">
              {f.passkeysEnabled ? "Manage" : "Add one"}
            </MoreLink>
          </Fact>
          {on && (
            <Fact title={`${f.backupCodesLeft} backup codes left`}>
              <MoreLink href="/settings/security">Make new ones</MoreLink>
            </Fact>
          )}
          <Fact
            title={`${sessions.data.length} ${sessions.data.length === 1 ? "browser" : "browsers"} signed in`}
          >
            <MoreLink href="/settings/security">Review</MoreLink>
          </Fact>
        </ul>
      )}
    </Section>
  );
}

function Fact({ title, children }: { title: string; children: ReactNode }) {
  return (
    <li>
      <p className="text-foreground text-base font-semibold">{title}</p>
      {children}
    </li>
  );
}
