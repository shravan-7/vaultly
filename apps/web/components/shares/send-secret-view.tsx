"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useForm } from "react-hook-form";
import { buttonStyles, fieldErrorStyles } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { Logo } from "@/components/logo";
import { COVER_AFTER_MS, ValueField, valueProblem } from "@/components/secrets/secret-form";
import { useIdle } from "@/hooks/use-idle";
import { formatDateTime } from "@/lib/format";
import { secretTypeSpec } from "@/lib/secrets/types";
import { publicSecretRequestService } from "@/services/secret-requests";
import { ShareError } from "@/services/shares";
import type { PublicSecretRequest } from "@/types";

type Phase =
  | { kind: "loading" }
  | { kind: "sent" }
  | { kind: "gone"; title: string; message: string }
  | { kind: "asking"; request: PublicSecretRequest };

function goneFrom(err: unknown): Phase {
  const code = err instanceof ShareError ? err.code : "";
  if (code === "share_link_expired") {
    return {
      kind: "gone",
      title: "This link doesn't work any more",
      message: "It has been used, has expired or was withdrawn. Ask for a new one.",
    };
  }
  if (code === "not_found") {
    return {
      kind: "gone",
      title: "Link not found",
      message: "Check that you copied the whole link.",
    };
  }
  return {
    kind: "gone",
    title: "Something went wrong",
    message: err instanceof Error ? err.message : "Try again in a moment.",
  };
}

/** SendSecretView - someone without an account sends a secret they were asked for (ADR-092). */
export function SendSecretView({ token }: { token: string }) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });

  useEffect(() => {
    let live = true;
    publicSecretRequestService
      .inspect(token)
      .then((request) => live && setPhase({ kind: "asking", request }))
      .catch((err: unknown) => live && setPhase(goneFrom(err)));
    return () => {
      live = false;
    };
  }, [token]);

  return (
    <div className="w-full max-w-xl">
      <div className="mb-8 flex items-center justify-between">
        <Link href="/" aria-label="Vaultly home">
          <Logo size={30} />
        </Link>
        <span className="text-muted-foreground text-[13px]">Send a secret</span>
      </div>
      {phase.kind === "loading" && (
        <Loading className="bg-card border-border h-48 rounded-xl border" />
      )}
      {phase.kind === "asking" && (
        <SendForm
          token={token}
          request={phase.request}
          onSent={() => setPhase({ kind: "sent" })}
          onGone={(err) => setPhase(goneFrom(err))}
        />
      )}
      {(phase.kind === "gone" || phase.kind === "sent") && (
        <div role="status" className="border-border bg-card rounded-xl border p-8 text-center">
          <h1 className="text-foreground text-xl font-semibold">
            {phase.kind === "sent" ? "Sent" : phase.title}
          </h1>
          <p className="text-muted-foreground mt-2 text-[14px]">
            {phase.kind === "sent"
              ? "It's in their vault, and they've been told. You can close this page."
              : phase.message}
          </p>
        </div>
      )}
    </div>
  );
}

function SendForm({
  token,
  request,
  onSent,
  onGone,
}: {
  token: string;
  request: PublicSecretRequest;
  onSent: () => void;
  onGone: (err: unknown) => void;
}) {
  const spec = secretTypeSpec(request.type);
  const idle = useIdle(COVER_AFTER_MS);
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<{ fields: Record<string, string> }>({
    defaultValues: { fields: Object.fromEntries(spec.fields.map((f) => [f.name, ""])) },
  });

  const onSubmit = async ({ fields }: { fields: Record<string, string> }) => {
    try {
      await publicSecretRequestService.answer(token, fields);
      onSent();
    } catch (err) {
      // The link is over; anything else can be tried again with what's typed.
      if (err instanceof ShareError && (err.status === 410 || err.status === 404)) onGone(err);
      else
        setError("root.server", {
          message: err instanceof Error ? err.message : "Couldn't send it. Try again.",
        });
    }
  };

  return (
    <section aria-labelledby="send-title">
      <p className="text-foreground text-[13.5px]">
        {request.askedBy} from {request.workspaceName} asks you for
      </p>
      <h1
        id="send-title"
        className="text-foreground mt-1 text-2xl font-semibold tracking-[-0.02em] break-words"
      >
        {request.label}
      </h1>
      {request.message && (
        <p className="text-foreground border-border mt-4 border-l-2 pl-4 text-[14px] break-words whitespace-pre-wrap">
          {request.message}
        </p>
      )}
      <p className="text-muted-foreground mt-3 text-[13px]">
        This link works once, until {formatDateTime(request.expiresAt)}. Only send it if you know
        who&apos;s asking.
      </p>
      <form
        className="border-border bg-card mt-6 space-y-5 rounded-xl border p-6"
        noValidate
        onSubmit={handleSubmit(onSubmit)}
      >
        {spec.fields.map((field) => (
          <ValueField
            key={field.name}
            field={field}
            idle={idle}
            filled={false}
            disabled={isSubmitting}
            error={errors.fields?.[field.name]?.message}
            registration={register(`fields.${field.name}`, {
              validate: (v) => valueProblem(field, v) ?? true,
            })}
          />
        ))}
        {errors.root?.server && (
          <p role="alert" className={fieldErrorStyles}>
            {errors.root.server.message}
          </p>
        )}
        <button
          type="submit"
          disabled={isSubmitting}
          className={`${buttonStyles.primary} w-full justify-center`}
        >
          {isSubmitting ? "Sending…" : "Send"}
        </button>
        <p className="text-faint text-[13px]">
          It&apos;s stored encrypted in their vault. You can&apos;t open or change it afterwards.
        </p>
      </form>
    </section>
  );
}
