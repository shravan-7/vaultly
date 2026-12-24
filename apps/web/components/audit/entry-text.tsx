"use client";

import Link from "next/link";
import { useNameOf, withEmail } from "@/lib/audit/hooks";
import type { AuditEntry } from "@/types";
import { actionTone, resourceHref } from "./describe";
import { sentence } from "./sentence";

/** An audit log entry as a sentence: who did what, to what. */
export function EntryText({ entry: e }: { entry: AuditEntry }) {
  const nameOf = useNameOf();
  const said = sentence(e);
  const href = resourceHref(e);
  // Someone in the workspace goes by their name here too.
  const thing =
    e.resourceType === "member"
      ? withEmail(nameOf(e.resourceId, e.resourceLabel), e.resourceLabel)
      : e.resourceLabel || "something";
  return (
    <>
      {/* What Vaultly did itself never looks like a person's doing, whatever they call themselves. */}
      <span className={e.actorId ? "text-foreground font-medium" : "text-muted-foreground italic"}>
        {nameOf(e.actorId, e.actorEmail)}
      </span>{" "}
      <span className={actionTone(e.action) === "error" ? "text-error" : "text-muted-foreground"}>
        {said.before}
      </span>{" "}
      {said.names &&
        (href ? (
          <Link
            href={href}
            className="text-foreground relative z-10 font-medium underline underline-offset-4"
          >
            {thing}
          </Link>
        ) : (
          <span className="text-foreground font-medium">{thing}</span>
        ))}
      {said.names && said.after && <span className="text-muted-foreground">{said.after}</span>}
    </>
  );
}
