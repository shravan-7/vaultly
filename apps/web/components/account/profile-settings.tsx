"use client";

import { useEffect, useState } from "react";
import { BadgeCheck, MailWarning } from "lucide-react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "@/lib/zod";
import { useQueryClient } from "@tanstack/react-query";
import {
  LoadError,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { ME_QUERY_KEY, useMe } from "@/lib/account/hooks";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { accountService } from "@/services/account";
import { ResendCooldownError } from "@/services/auth";
import type { User } from "@/types";
import { Appearance } from "./appearance";
import { DeleteAccount } from "./delete-account";
import { ResendVerification } from "./resend-verification";
import { Loading } from "@/components/app/loading";

/** The API's cap on a display name (Slice 7.2). */
const NAME_MAX = 100;

const nameSchema = z.object({
  fullName: z
    .string()
    .trim()
    .min(1, "Name is required")
    .max(NAME_MAX, `Name must be at most ${NAME_MAX} characters`),
});
type NameValues = z.infer<typeof nameSchema>;

const emailSchema = z.object({
  email: z.string().trim().min(1, "Enter the new address").email("Enter a valid email address"),
});
type EmailValues = z.infer<typeof emailSchema>;

/**
 * ProfileSettings - who you are to Vaultly (Slices 2.1, 7.2)
 *
 * Your name, which you change here; your email, which changes once the new
 * address confirms it; and deleting the account.
 */
export function ProfileSettings() {
  const { data: me, isPending, isLoadingError, refetch } = useMe();

  if (isPending) {
    return <Loading className="bg-muted h-40 rounded-sm" />;
  }
  if (isLoadingError) return <LoadError what="your profile" onRetry={() => void refetch()} />;

  return (
    <div className="space-y-8">
      <section
        aria-labelledby="profile-identity"
        className="border-border bg-card rounded-xl border"
      >
        <header className="border-border border-b px-5 py-4">
          <h2 id="profile-identity" className="text-foreground text-[15px] font-semibold">
            Identity
          </h2>
        </header>
        <NameForm me={me} />
        <EmailSection me={me} />
      </section>
      <Appearance />
      <DeleteAccount />
    </div>
  );
}

function NameForm({ me }: { me: User }) {
  const queryClient = useQueryClient();
  const {
    register,
    handleSubmit,
    reset,
    setError,
    formState: { errors, isDirty, isSubmitting },
  } = useForm<NameValues>({
    resolver: zodResolver(nameSchema),
    defaultValues: { fullName: me.fullName },
  });

  // A saved name comes back as the new baseline.
  useEffect(() => reset({ fullName: me.fullName }), [me.fullName, reset]);

  const onSubmit = async ({ fullName }: NameValues) => {
    try {
      const user = await accountService.updateName(fullName);
      queryClient.setQueryData(ME_QUERY_KEY, user);
      toast.success("Name saved");
    } catch (err) {
      setError("fullName", { message: getErrorMessage(err) });
    }
  };

  return (
    <form onSubmit={handleSubmit(onSubmit)} noValidate className="p-5">
      <label htmlFor="profile-name" className={labelStyles}>
        Name
      </label>
      <div className="mt-2 flex flex-col gap-3 sm:flex-row">
        <input
          id="profile-name"
          autoComplete="name"
          maxLength={NAME_MAX}
          aria-invalid={errors.fullName ? true : undefined}
          aria-describedby={errors.fullName ? "profile-name-error" : undefined}
          disabled={isSubmitting}
          {...register("fullName")}
          className={`${fieldStyles} sm:max-w-sm`}
        />
        <button type="submit" className={buttonStyles.primary} disabled={!isDirty || isSubmitting}>
          {isSubmitting ? "Saving…" : "Save name"}
        </button>
      </div>
      {errors.fullName && (
        <p id="profile-name-error" role="alert" className={fieldErrorStyles}>
          {errors.fullName.message}
        </p>
      )}
    </form>
  );
}

function EmailSection({ me }: { me: User }) {
  const [changing, setChanging] = useState(false);
  const [sentTo, setSentTo] = useState<string | null>(null);

  return (
    <div className="border-border border-t p-5">
      <span className={labelStyles}>Email</span>
      <div className="mt-1.5 flex flex-wrap items-center gap-2">
        <span className="text-foreground font-mono text-[13px] tabular-nums">{me.email}</span>
        {me.emailVerified ? (
          <span className="border-sage-line bg-sage-wash text-sage inline-flex items-center gap-1 rounded-sm border px-1.5 py-0.5 text-[12px] font-semibold">
            <BadgeCheck size={12} strokeWidth={2} aria-hidden="true" />
            Verified
          </span>
        ) : (
          <span className="border-border text-muted-foreground inline-flex items-center gap-1 rounded-sm border px-1.5 py-0.5 text-[12px] font-semibold">
            <MailWarning size={12} strokeWidth={2} aria-hidden="true" />
            Not verified
          </span>
        )}
        {!changing && (
          <button
            type="button"
            className={`${buttonStyles.ghost} sm:ml-auto`}
            onClick={() => {
              setSentTo(null);
              setChanging(true);
            }}
          >
            Change email
          </button>
        )}
      </div>

      {!me.emailVerified && !changing && (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-4">
          <p className="text-muted-foreground max-w-[52ch] text-[14px] leading-relaxed">
            Open the link we emailed you to verify this address. You need a verified email to join
            or invite a team.
          </p>
          <ResendVerification className={buttonStyles.outline} />
        </div>
      )}

      {sentTo && (
        <p role="status" className="text-muted-foreground mt-4 text-[14px] leading-relaxed">
          We sent a link to <span className="text-foreground font-mono">{sentTo}</span>. Your email
          changes once you open it; until then, keep using this one.
        </p>
      )}

      {changing && (
        <ChangeEmailForm
          onSent={(to) => {
            setSentTo(to);
            setChanging(false);
          }}
          onCancel={() => setChanging(false)}
        />
      )}
    </div>
  );
}

function ChangeEmailForm({
  onSent,
  onCancel,
}: {
  onSent: (to: string) => void;
  onCancel: () => void;
}) {
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<EmailValues>({
    resolver: zodResolver(emailSchema),
    defaultValues: { email: "" },
  });

  const onSubmit = async ({ email }: EmailValues) => {
    try {
      await accountService.requestEmailChange(email);
      onSent(email);
    } catch (err) {
      let message = getErrorMessage(err);
      if (err instanceof ResendCooldownError) {
        message = `We just sent a link. Try again in ${err.seconds} seconds.`;
      } else if (getErrorCode(err) === "email_taken") {
        message = "Another account already uses this email.";
      }
      setError("email", { message });
    }
  };

  return (
    <form onSubmit={handleSubmit(onSubmit)} noValidate className="mt-4">
      <label htmlFor="new-email" className={labelStyles}>
        New email
      </label>
      <div className="mt-2 flex flex-col gap-3 sm:flex-row">
        <input
          id="new-email"
          type="email"
          autoComplete="email"
          aria-invalid={errors.email ? true : undefined}
          aria-describedby={errors.email ? "new-email-error" : "new-email-hint"}
          disabled={isSubmitting}
          {...register("email")}
          className={`${fieldStyles} sm:max-w-sm`}
        />
        <button type="submit" className={buttonStyles.primary} disabled={isSubmitting}>
          {isSubmitting ? "Sending…" : "Send link"}
        </button>
        <button type="button" className={buttonStyles.ghost} onClick={onCancel}>
          Cancel
        </button>
      </div>
      {errors.email ? (
        <p id="new-email-error" role="alert" className={fieldErrorStyles}>
          {errors.email.message}
        </p>
      ) : (
        <p id="new-email-hint" className="text-faint mt-2 text-[13px]">
          We email a link to the new address. Your old address is told once it changes.
        </p>
      )}
    </form>
  );
}
