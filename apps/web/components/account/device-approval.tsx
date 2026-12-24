"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Check, TerminalSquare, TriangleAlert, X } from "lucide-react";
import {
  PageHeader,
  buttonStyles,
  fieldErrorStyles,
  codeFieldStyles,
  labelStyles,
} from "@/components/app";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { formatDateTime } from "@/lib/format";
import { deviceLoginService } from "@/services/device-login";
import { Loading } from "@/components/app/loading";

/** XXXX-XXXX from what was typed, or null while it can't be a code yet. */
function normalizeCode(raw: string): string | null {
  const letters = raw.toUpperCase().replace(/[\s-]/g, "");
  if (!/^[BCDFGHJKLMNPQRSTVWXZ]{8}$/.test(letters)) return null;
  return `${letters.slice(0, 4)}-${letters.slice(4)}`;
}

/**
 * DeviceApproval - sign in the command-line client (Slice 8.2, API ADR-066)
 *
 * `vaultly login` shows a short code and opens this page. The person types
 * the code from their own terminal: a link never carries it, so a link
 * someone else sends can't get their approval for a sign-in someone else
 * started (RFC 8628 §5.4). They check the request (what the terminal says
 * it is, where it came from, when), then approve it, which signs that
 * terminal in like a new browser and needs "Confirm it's you", or deny it.
 */
export function DeviceApproval() {
  const [code, setCode] = useState<string | null>(null);

  return (
    <div className="mx-auto max-w-xl">
      <PageHeader
        title="Sign in the CLI"
        description="Approve the sign-in your terminal started with vaultly login. It gets an ordinary session, listed and signed out from Settings → Security."
      />
      <div className="mt-8">
        {code ? (
          <Request code={code} onOther={() => setCode(null)} />
        ) : (
          <CodeForm onCode={setCode} />
        )}
      </div>
    </div>
  );
}

function CodeForm({ onCode }: { onCode: (code: string) => void }) {
  const [value, setValue] = useState("");
  const [error, setError] = useState<string | null>(null);
  return (
    <form
      noValidate
      className="border-border bg-card space-y-4 rounded-xl border p-5"
      onSubmit={(e) => {
        e.preventDefault();
        const code = normalizeCode(value);
        if (code) onCode(code);
        else setError("Enter the 8-letter code your terminal shows, like BCDF-GHJK.");
      }}
    >
      <div>
        <label htmlFor="device-code" className={labelStyles}>
          Code from your terminal
        </label>
        <input
          id="device-code"
          autoFocus
          autoComplete="off"
          spellCheck={false}
          maxLength={12}
          placeholder="BCDF-GHJK"
          value={value}
          onChange={(e) => {
            setValue(e.target.value);
            setError(null);
          }}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? "device-code-error" : undefined}
          className={`${codeFieldStyles} mt-2 tracking-[0.2em] uppercase`}
        />
        {error && (
          <p id="device-code-error" role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
      </div>
      <div className="flex justify-end">
        <button type="submit" className={buttonStyles.primary}>
          Continue
        </button>
      </div>
    </form>
  );
}

function Request({ code, onOther }: { code: string; onOther: () => void }) {
  const router = useRouter();
  const request = useQuery({
    queryKey: ["device-login", code],
    queryFn: () => deviceLoginService.lookup(code),
    retry: false,
    // A decision ends the request; nothing to refetch.
    staleTime: Infinity,
  });
  const [outcome, setOutcome] = useState<"approved" | "denied" | null>(null);
  const approve = useMutation({
    mutationFn: () => deviceLoginService.approve(code),
    onSuccess: () => setOutcome("approved"),
  });
  const deny = useMutation({
    mutationFn: () => deviceLoginService.deny(code),
    onSuccess: () => setOutcome("denied"),
  });
  const busy = approve.isPending || deny.isPending;
  const failure = approve.error ?? deny.error;

  if (outcome) {
    return (
      <div role="status" className="border-border bg-card space-y-3 rounded-xl border p-5">
        <p className="text-foreground flex items-center gap-2 text-[15px] font-semibold">
          {outcome === "approved" ? (
            <Check size={16} strokeWidth={2} aria-hidden="true" />
          ) : (
            <X size={16} strokeWidth={2} aria-hidden="true" />
          )}
          {outcome === "approved" ? "The CLI is signed in" : "Sign-in denied"}
        </p>
        <p className="text-muted-foreground text-[13.5px] leading-relaxed">
          {outcome === "approved"
            ? "Return to your terminal. You can sign it out any time from Settings → Security."
            : "That terminal won't be signed in. If you didn't start it, nothing else is needed."}
        </p>
        <button
          type="button"
          className={buttonStyles.outline}
          onClick={() => router.push("/dashboard")}
        >
          Go to the dashboard
        </button>
      </div>
    );
  }

  if (request.isPending) {
    return <Loading className="bg-muted h-48 rounded-sm" />;
  }

  if (request.isError) {
    const gone = getErrorCode(request.error) === "not_found";
    return (
      <div className="border-border bg-card space-y-3 rounded-xl border p-5">
        <p role="alert" className="text-foreground text-[15px] font-semibold">
          {gone ? `No sign-in is waiting for ${code}` : "Couldn't load the sign-in"}
        </p>
        <p className="text-muted-foreground text-[13.5px] leading-relaxed">
          {gone
            ? "It may have expired (codes last ten minutes) or been decided already. Run vaultly login again for a new code."
            : getErrorMessage(request.error)}
        </p>
        <button type="button" className={buttonStyles.outline} onClick={onOther}>
          Enter another code
        </button>
      </div>
    );
  }

  const r = request.data;
  return (
    <section aria-labelledby="device-request" className="border-border bg-card rounded-xl border">
      <header className="border-border flex items-center gap-3 border-b px-5 py-4">
        <TerminalSquare size={18} strokeWidth={1.75} aria-hidden="true" />
        <h2 id="device-request" className="text-foreground text-[15px] font-semibold">
          <span className="sr-only">Sign-in request from a client that reports itself as </span>
          {r.client}
        </h2>
        <code className="text-muted-foreground ml-auto font-mono text-[13px] tracking-[0.15em]">
          {r.userCode}
        </code>
      </header>
      <dl className="grid grid-cols-2 gap-4 px-5 py-4 font-mono text-[13px] tabular-nums">
        <div>
          <dt className={labelStyles}>From</dt>
          <dd className="text-foreground mt-1">{r.ipAddress || "unknown"}</dd>
        </div>
        <div>
          <dt className={labelStyles}>Requested</dt>
          <dd className="text-foreground mt-1">{formatDateTime(r.createdAt)}</dd>
        </div>
      </dl>
      <div className="border-border space-y-4 border-t px-5 py-4">
        {!r.sameIp && (
          <p
            role="note"
            className="text-foreground flex items-start gap-2 text-[13.5px] leading-relaxed"
          >
            <TriangleAlert
              size={15}
              strokeWidth={1.75}
              aria-hidden="true"
              className="mt-0.5 shrink-0"
            />
            This sign-in started from a different IP address than this browser. If your terminal is
            on another machine or network, that&apos;s expected; if not, deny it.
          </p>
        )}
        <p className="text-muted-foreground text-[13.5px] leading-relaxed">
          The client name is what the terminal says it is. Approve only if you ran{" "}
          <code className="font-mono">vaultly login</code> just now and your terminal shows{" "}
          <span className="font-mono">{r.userCode}</span>. Approving lets that terminal use your
          account as you do here.
        </p>
        {failure && (
          <p role="alert" className={fieldErrorStyles}>
            {getErrorMessage(failure)}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <button
            type="button"
            className={buttonStyles.ghost}
            disabled={busy}
            onClick={() => deny.mutate()}
          >
            Deny
          </button>
          <button
            type="button"
            className={buttonStyles.primary}
            disabled={busy}
            onClick={() => approve.mutate()}
          >
            {approve.isPending ? "Approving…" : "Approve"}
          </button>
        </div>
      </div>
    </section>
  );
}
