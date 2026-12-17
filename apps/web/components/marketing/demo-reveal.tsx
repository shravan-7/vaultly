"use client";

import { useEffect, useState } from "react";
import { Eye } from "lucide-react";

/**
 * DemoReveal - the hero's working demonstration of the reveal
 *
 * The product's one authored moment, running on synthetic data so the
 * landing page can show it: pull the lever, the value fades in behind the
 * pastel dawn wash, a quiet sage line counts down, and the value re-seals
 * itself. The real console behaves the same way on real secrets — with the
 * open recorded in the audit log before the value ever returns. The
 * "demonstration data" label is not decoration; it's the truth (PRODUCT.md).
 */

/** How long the demo value stays open — the console uses a full minute. */
const DEMO_SECONDS = 30;

export function DemoReveal() {
  const [open, setOpen] = useState(false);
  const [left, setLeft] = useState(DEMO_SECONDS);

  useEffect(() => {
    if (!open) return;
    const id = setInterval(() => {
      setLeft((s) => {
        if (s <= 1) {
          setOpen(false);
          return DEMO_SECONDS;
        }
        return s - 1;
      });
    }, 1000);
    return () => clearInterval(id);
  }, [open]);

  const lever = () => {
    setLeft(DEMO_SECONDS);
    setOpen((o) => !o);
  };

  return (
    <div className="border-border bg-card shadow-card overflow-hidden rounded-xl border">
      <div className="border-border-subtle flex items-center gap-3 border-b px-5 py-3.5">
        <span className="text-foreground text-[13.5px] font-semibold">
          Vault · AWS root &amp; IAM
        </span>
        <span className="text-faint ml-auto font-mono text-[11px] tabular-nums">
          vaultly.yourco.dev
        </span>
      </div>

      <div className="px-5 py-4">
        <div className="flex items-center gap-3.5">
          <div className="min-w-0 flex-1">
            <p className="text-foreground truncate text-[14px] font-medium">DATABASE_URL</p>
            <p className="text-faint mt-0.5 truncate font-mono text-[11px] tabular-nums">
              registry · prod-db · v41 · grant #4108
            </p>
          </div>
          <button
            type="button"
            onClick={lever}
            aria-expanded={open}
            className="border-border text-muted-foreground hover:border-sage-line hover:text-foreground inline-flex h-8 shrink-0 items-center gap-2 rounded-lg border px-3.5 text-[12.5px] font-medium transition-colors"
          >
            <Eye size={13} strokeWidth={1.75} aria-hidden="true" />
            {open ? "Seal" : "Reveal"}
          </button>
        </div>

        {/* The one moment: values fade in behind the pastel dawn wash. */}
        {open && (
          <div className="reveal-dawn mt-4">
            <div className="border-sage-line dawn-sweep bg-panel relative overflow-hidden rounded-lg border">
              <p className="text-foreground px-4 pt-3.5 pb-1 font-mono text-[12.5px] break-all tabular-nums">
                postgres://vault:SYN-DEMO-PW@db-prod-3.internal:5432/app
              </p>
              <div className="border-border-subtle flex items-center gap-3 border-t px-4 py-2.5">
                <span className="text-faint font-mono text-[10.5px] tabular-nums">
                  seals in {left} s
                </span>
                <span
                  aria-hidden="true"
                  className="bg-border h-[3px] flex-1 overflow-hidden rounded-full"
                >
                  <span
                    className="bg-sage block h-full rounded-full transition-[width] duration-1000 ease-linear"
                    style={{ width: `${(left / DEMO_SECONDS) * 100}%` }}
                  />
                </span>
                <span
                  className="text-lav microcap"
                  title="In the real console, every reveal lands in the audit log first"
                >
                  open recorded
                </span>
              </div>
            </div>
            <p className="text-muted-foreground mt-2 px-1 font-mono text-[10.5px] tabular-nums">
              in the console: re-seals after a minute, logged before it returns
            </p>
          </div>
        )}
      </div>

      <div className="border-border-subtle flex items-center gap-4 border-t px-5 py-3">
        <span className="text-faint font-mono text-[10.5px] tabular-nums">
          sealed 09:41 · opened 09:52 · 1 view
        </span>
        <span className="microcap ml-auto text-[9px]">demonstration data</span>
      </div>
    </div>
  );
}
