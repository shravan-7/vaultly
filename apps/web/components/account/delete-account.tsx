"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { ConfirmDialog, buttonStyles } from "@/components/app";
import { forgetLocalSession } from "@/lib/auth";
import { accountService } from "@/services/account";

/**
 * DeleteAccount - the one account action that can't be taken back
 * (Slice 7.2, API ADR-062)
 *
 * The API asks this session to confirm it's you, and refuses while you own
 * a workspace other people belong to (the dialog shows which). Workspaces
 * you own alone go with the account; what you made in shared ones stays,
 * shown as "Deleted user".
 */
export function DeleteAccount() {
  const router = useRouter();
  const [confirming, setConfirming] = useState(false);

  const onDelete = async () => {
    await accountService.deleteAccount();
    forgetLocalSession();
    router.replace("/");
  };

  return (
    <section aria-labelledby="account-danger" className="border-error/60 rounded-sm border">
      <header className="border-error/40 border-b px-5 py-4">
        <h2 id="account-danger" className="text-foreground text-[15px] font-semibold">
          Delete account
        </h2>
      </header>
      <div className="flex flex-wrap items-center justify-between gap-4 p-5">
        <p className="text-muted-foreground max-w-[56ch] text-[14px] leading-relaxed">
          Workspaces you own alone are deleted with your account. You leave every other one, and
          your share links stop working. What you made there stays, shown as &ldquo;Deleted
          user&rdquo;. If you own a workspace others belong to, transfer it first.
        </p>
        <button type="button" className={buttonStyles.danger} onClick={() => setConfirming(true)}>
          Delete account
        </button>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Delete your account?"
        description="This can't be undone. You're signed out everywhere, and you can sign up again with this address later."
        confirmLabel="Delete account"
        confirmText="delete my account"
        onConfirm={onDelete}
      />
    </section>
  );
}
