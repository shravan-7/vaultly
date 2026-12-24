"use client";

import type { ReactNode } from "react";
import { LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { useActiveSessions, useTwoFactorStatus } from "@/lib/account/hooks";
import { Card, CardLink } from "./card";

/** How well someone's own account is kept. */
export function YourAccount({ className }: { className?: string }) {
  const factors = useTwoFactorStatus();
  const sessions = useActiveSessions();
  const f = factors.data;
  const on = f && (f.totpEnabled || f.emailEnabled || f.passkeysEnabled);
  return (
    <Card title="Your account" {...(className ? { className } : {})}>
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
        <ul className="grid gap-x-8 gap-y-4 py-1 sm:grid-cols-2 xl:grid-cols-4">
          <Fact title={on ? "Second factor on" : "No second factor"}>
            <CardLink href="/settings/security">{on ? "See how" : "Turn one on"}</CardLink>
          </Fact>
          <Fact title={f.passkeysEnabled ? "Passkey added" : "No passkey yet"}>
            <CardLink href="/settings/security">
              {f.passkeysEnabled ? "Manage" : "Add one"}
            </CardLink>
          </Fact>
          {on && (
            <Fact title={`${f.backupCodesLeft} backup codes left`}>
              <CardLink href="/settings/security">Make new ones</CardLink>
            </Fact>
          )}
          <Fact
            title={`${sessions.data.length} ${sessions.data.length === 1 ? "browser" : "browsers"} signed in`}
          >
            <CardLink href="/settings/security">Review</CardLink>
          </Fact>
        </ul>
      )}
    </Card>
  );
}

function Fact({ title, children }: { title: string; children: ReactNode }) {
  return (
    <li>
      <p className="text-foreground text-[14px] font-medium">{title}</p>
      {children}
    </li>
  );
}
