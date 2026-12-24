"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Eye, LockKeyhole } from "lucide-react";
import { Logo } from "@/components/logo";
import { OpenedSheet } from "@/components/secrets/opened-sheet";
import { formatDateTime } from "@/lib/format";
import { secretTypeSpec } from "@/lib/secrets/types";
import { ShareError, publicShareService } from "@/services/shares";
import type { PublicShare } from "@/types";
import { labelStyles } from "@/components/app";
import { Loading } from "@/components/app/loading";

type Phase =
  | { kind: "loading" }
  | { kind: "gone"; title: string; message: string }
  | { kind: "sealed"; share: PublicShare }
  | { kind: "opened"; share: PublicShare };

function goneFrom(err: unknown): Phase {
  const code = err instanceof ShareError ? err.code : "";
  if (code === "share_link_exhausted") {
    return {
      kind: "gone",
      title: "This link has been used up",
      message: "It has been opened as many times as it allows. Ask the sender for a new one.",
    };
  }
  if (code === "share_link_locked") {
    return {
      kind: "gone",
      title: "This link is locked",
      message: "Too many wrong passwords were tried. Ask the sender for a new link.",
    };
  }
  if (code === "share_link_expired") {
    return {
      kind: "gone",
      title: "This link has expired",
      message: "It ran out of time or was revoked by its sender. Ask them for a new one.",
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

/**
 * PublicShareView - what someone without a Vaultly account sees
 *
 * The secret stays sealed until the recipient chooses to open it: each
 * opening spends a view and is logged, so nothing is revealed on page load
 * (link previews and crawlers never burn a view). A password-protected link
 * asks for its password first.
 */
export function PublicShareView({ token }: { token: string }) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    publicShareService
      .inspect(token)
      .then((share) => live && setPhase({ kind: "sealed", share }))
      .catch((err: unknown) => live && setPhase(goneFrom(err)));
    return () => {
      live = false;
    };
  }, [token]);

  const open = async (share: PublicShare) => {
    setBusy(true);
    setError(null);
    try {
      const unlock = share.passwordProtected
        ? await publicShareService.unlock(token, password)
        : undefined;
      const opened = await publicShareService.reveal(token, unlock);
      setPhase({ kind: "opened", share: opened });
      setPassword("");
    } catch (err) {
      const code = err instanceof ShareError ? err.code : "";
      if (code === "invalid_auth") setError("That password isn't right.");
      else if (code === "account_locked")
        setError("Too many wrong passwords. Try again in 15 minutes.");
      else setPhase(goneFrom(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="w-full max-w-xl">
      <div className="mb-8 flex items-center justify-between">
        <Link href="/" aria-label="Vaultly home" className="">
          <Logo size={30} />
        </Link>
        <span className="text-muted-foreground text-[13px]">Shared with you</span>
      </div>

      {phase.kind === "loading" && (
        <Loading className="bg-card border-border h-48 rounded-xl border" />
      )}

      {phase.kind === "gone" && (
        <div className="bg-card border-border rounded-xl border p-8 text-center">
          <h1 className="text-foreground text-xl font-semibold">{phase.title}</h1>
          <p className="text-muted-foreground mt-2 text-[14px]">{phase.message}</p>
        </div>
      )}

      {(phase.kind === "sealed" || phase.kind === "opened") && (
        <ShareBody
          share={phase.share}
          opened={phase.kind === "opened"}
          password={password}
          setPassword={setPassword}
          error={error}
          busy={busy}
          onOpen={() => void open(phase.share)}
        />
      )}

      <p className="text-muted-foreground mt-8 text-center text-[13px]">
        Every opening is recorded.
      </p>
    </div>
  );
}

function ShareBody({
  share,
  opened,
  password,
  setPassword,
  error,
  busy,
  onOpen,
}: {
  share: PublicShare;
  opened: boolean;
  password: string;
  setPassword: (v: string) => void;
  error: string | null;
  busy: boolean;
  onOpen: () => void;
}) {
  // A protected link hides what it holds until it's unlocked.
  const spec = share.secretType ? secretTypeSpec(share.secretType) : null;
  const views =
    share.viewsRemaining === null
      ? null
      : `${share.viewsRemaining} ${share.viewsRemaining === 1 ? "view" : "views"} left`;

  return (
    <section aria-labelledby="share-title">
      {share.sharedBy && share.workspaceName && (
        <p className="text-foreground text-[13.5px]">
          Shared by {share.sharedBy} from {share.workspaceName}
        </p>
      )}
      <p className="text-muted-foreground mt-1 text-[13px]">
        {spec ? spec.label : "Password protected"}
      </p>
      <h1
        id="share-title"
        className="text-foreground mt-1 text-2xl font-semibold tracking-[-0.02em]"
      >
        {share.secretLabel ?? "A protected secret"}
      </h1>
      <p className="text-muted-foreground mt-2 text-[13px]">
        Expires {formatDateTime(share.expiresAt)}
        {views && ` · ${views}`}
      </p>

      <div className="mt-6">
        {opened && share.fields && spec ? (
          <OpenedSheet
            spec={spec}
            values={share.fields}
            customFields={share.customFields}
            note="The sender can see that this was opened."
          />
        ) : (
          <form
            className="border-border bg-card rounded-xl border p-6"
            onSubmit={(event) => {
              event.preventDefault();
              onOpen();
            }}
          >
            <p className="text-foreground text-[14px]">
              The values are hidden.{" "}
              {share.viewsRemaining !== null
                ? "Opening them uses one of this link's views."
                : "Opening them is logged."}
            </p>
            {share.passwordProtected && (
              <div className="mt-5">
                <label htmlFor="share-password" className={labelStyles}>
                  <LockKeyhole
                    size={11}
                    strokeWidth={1.75}
                    aria-hidden="true"
                    className="mr-1 inline"
                  />
                  Password
                </label>
                <input
                  id="share-password"
                  type="password"
                  autoComplete="off"
                  autoFocus
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  aria-invalid={error ? true : undefined}
                  className="bg-background border-border text-foreground focus:border-sage mt-2 w-full rounded-sm border px-3 py-2.5 font-mono text-[13px] tabular-nums focus:outline-none"
                />
              </div>
            )}
            {error && (
              <p role="alert" className="text-error mt-2 font-mono text-[13px] tabular-nums">
                {error}
              </p>
            )}
            <button
              type="submit"
              disabled={busy || (share.passwordProtected && password === "")}
              className="bg-sage-pill text-sage-pill-foreground hover:bg-sage-pill-hover mt-5 inline-flex h-11 w-full items-center justify-center gap-2 rounded-sm px-6 font-mono text-[13px] font-semibold tracking-wide tabular-nums transition-colors disabled:pointer-events-none disabled:opacity-50"
            >
              <Eye size={15} strokeWidth={1.75} aria-hidden="true" />
              {busy ? "Opening…" : "Open the secret"}
            </button>
          </form>
        )}
      </div>
    </section>
  );
}
