"use client";

import { useState } from "react";
import Link from "next/link";
import { ConfirmDialog, LoadError, buttonStyles, toast } from "@/components/app";
import { ShowMore } from "@/components/app/show-more";
import { relativeDays } from "@/lib/format";
import { secretTypeSpec } from "@/lib/secrets/types";
import { useSecretRequests, useWithdrawSecretRequest } from "@/lib/shares/request-hooks";
import type { SecretRequest } from "@/types";

/** SecretRequestList - the secrets asked for that haven't come. Nothing when there are none. */
export function SecretRequestList() {
  const query = useSecretRequests();
  const withdraw = useWithdrawSecretRequest();
  const [ending, setEnding] = useState<SecretRequest | null>(null);
  // One made between pages can repeat across them: show each once.
  const requests = [
    ...new Map((query.data?.pages ?? []).flatMap((p) => p.requests).map((r) => [r.id, r])).values(),
  ];
  if (query.isLoadingError) {
    return (
      <div className="mt-10">
        <LoadError what="the secrets you asked for" onRetry={() => void query.refetch()} />
      </div>
    );
  }
  if (requests.length === 0 && !ending) return null;
  return (
    <section aria-labelledby="asked-for" className="mt-10">
      <h2 id="asked-for" className="text-foreground text-lg font-semibold">
        Asked for
      </h2>
      <p className="text-muted-foreground mt-1 text-[13.5px]">
        Links that let someone send a secret. Each works once.
      </p>
      <ul
        aria-labelledby="asked-for"
        className="border-border bg-card divide-border-subtle mt-4 divide-y rounded-xl border"
      >
        {requests.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center gap-x-5 gap-y-2 px-4 py-3 sm:px-5">
            <div className="min-w-0 flex-1 basis-56">
              <p className="text-foreground truncate text-[14px] font-medium">{r.label}</p>
              <p className="text-muted-foreground mt-0.5 text-[13px]">
                {secretTypeSpec(r.type).label} for{" "}
                <Link href={`/vaults/${r.vaultId}`} className="underline underline-offset-2">
                  {r.vaultName}
                </Link>{" "}
                · asked by {r.askedBy} · expires {relativeDays(r.expiresAt)}
              </p>
            </div>
            <button
              type="button"
              className={buttonStyles.ghost}
              onClick={() => setEnding(r)}
              aria-label={`Withdraw the request for ${r.label}`}
            >
              Withdraw
            </button>
          </li>
        ))}
      </ul>
      <ShowMore query={query} />
      <ConfirmDialog
        open={!!ending}
        onOpenChange={(open) => !open && setEnding(null)}
        title="Withdraw this request?"
        description="Its link stops working immediately. To ask again, make a new one."
        confirmLabel="Withdraw"
        onConfirm={async () => {
          if (!ending) return;
          await withdraw.mutateAsync(ending.id);
          toast.success("Request withdrawn");
        }}
      />
    </section>
  );
}
