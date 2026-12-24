"use client";

import Link from "next/link";
import { Check } from "lucide-react";
import { buttonStyles } from "@/components/app";
import { firstSteps, useHiddenFirstSteps } from "@/lib/workspace/first-steps";
import { useInvites, useMembers } from "@/lib/workspace/hooks";
import type { DashboardSummary, Workspace } from "@/types";

/** FirstSteps - what's left to set up, for whoever runs a new workspace, until it's done or put away. */
export function FirstSteps({
  workspace,
  counts,
}: {
  workspace: Workspace;
  counts: DashboardSummary;
}) {
  const members = useMembers(workspace.id);
  const invites = useInvites(workspace.id, true);
  const { ids, hide } = useHiddenFirstSteps();
  if (!members.data || !invites.data || ids.includes(workspace.id)) return null;
  const steps = firstSteps(counts, members.data.length + invites.data.length);
  if (!steps) return null;
  const next = steps.find((s) => !s.done);

  return (
    <section
      aria-labelledby="first-steps"
      className="border-border bg-card mt-8 rounded-lg border p-5"
    >
      <div className="flex items-center justify-between gap-4">
        <h2 id="first-steps" className="text-foreground text-[15px] font-semibold">
          First steps
        </h2>
        <button type="button" className={buttonStyles.ghost} onClick={() => hide(workspace.id)}>
          Hide
        </button>
      </div>
      <ol className="mt-3 space-y-4">
        {steps.map((step) => (
          <li key={step.title} className="flex items-start gap-3">
            <span
              aria-hidden="true"
              className={`mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full border ${
                step.done
                  ? "bg-sage-pill text-sage-pill-foreground border-transparent"
                  : "border-border"
              }`}
            >
              {step.done && <Check size={12} strokeWidth={2.5} />}
            </span>
            <div className="min-w-0 flex-1">
              {step.done ? (
                <p className="text-muted-foreground text-[14px]">
                  {step.title}
                  <span className="sr-only"> (done)</span>
                </p>
              ) : (
                <>
                  <Link
                    href={step.href}
                    className={`text-foreground text-[14px] underline underline-offset-4 ${
                      step === next ? "font-semibold" : "font-medium"
                    }`}
                  >
                    {step.title}
                  </Link>
                  <p className="text-muted-foreground mt-0.5 text-[13px]">{step.hint}</p>
                </>
              )}
            </div>
          </li>
        ))}
      </ol>
    </section>
  );
}
