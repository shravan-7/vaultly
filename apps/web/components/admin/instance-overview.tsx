"use client";

import { useQuery } from "@tanstack/react-query";
import { scheduleText } from "@/lib/schedule";
import { formatDateTime } from "@/lib/format";
import { adminService, type InstanceSettings, type JobHealth } from "@/services/admin";
import { AdminLoadError } from "./admin-frame";
import { Loading } from "@/components/app/loading";

/**
 * InstanceOverview - the settings in effect and the worker's health
 * (Slice 9.3). Read-only: settings come from the environment, so they're
 * changed there. Nothing secret is sent by the API: no key, password or
 * connection string.
 */
export function InstanceOverview() {
  const { data, isPending, isError, error, refetch } = useQuery({
    queryKey: ["admin", "settings"],
    queryFn: () => adminService.settings(),
    refetchInterval: 30_000,
  });

  if (isError)
    return (
      <AdminLoadError error={error} what="the instance settings" onRetry={() => void refetch()} />
    );
  if (isPending) return <Loading className="bg-muted h-60 rounded-sm" />;

  return (
    <div className="space-y-6">
      <Settings settings={data} />
      <Jobs jobs={data.jobs} />
    </div>
  );
}

function Panel({
  id,
  title,
  note,
  children,
}: {
  id: string;
  title: string;
  note: string;
  children: React.ReactNode;
}) {
  return (
    <section aria-labelledby={id} className="border-border bg-card rounded-xl border">
      <header className="border-border border-b px-5 py-4">
        <h2 id={id} className="text-foreground text-[15px] font-semibold">
          {title}
        </h2>
        <p className="text-muted-foreground mt-1 text-[13px]">{note}</p>
      </header>
      {children}
    </section>
  );
}

const AUDIT_STREAM = { off: "no", http: "as JSON lines over HTTP", syslog: "to syslog over TLS" };

function Settings({ settings: s }: { settings: InstanceSettings }) {
  const rows: [string, string][] = [
    ["Version", s.version],
    ["Web address", s.webUrl],
    [
      "Sign-up",
      s.signupMode + (s.signupDomains.length > 0 ? ` (${s.signupDomains.join(", ")})` : ""),
    ],
    ["Sign-in", s.signInProviders.join(", ")],
    ["Share links", s.shareLinksEnabled ? "on" : "off: none can be created or opened"],
    ...(s.oidc
      ? ([
          [
            "Single sign-on",
            `${s.oidc.displayName}: ${s.oidc.issuer} (client ${s.oidc.clientId})${s.oidc.trustEmail ? ", email trusted without email_verified" : ""}`,
          ],
          [
            "Single sign-on required",
            s.oidc.ssoRequired
              ? "Yes: new accounts come through it, and linked accounts sign in only through it. Instance admins keep their password."
              : "No",
          ],
        ] as [string, string][])
      : []),
    [
      "Email",
      `${s.mail.driver}${s.mail.smtpServer ? ` via ${s.mail.smtpServer}` : ""}, from ${s.mail.fromName ? `${s.mail.fromName} <${s.mail.fromAddress}>` : s.mail.fromAddress}`,
    ],
    ["Export storage", s.exportStorage + (s.exportBucket ? ` (bucket ${s.exportBucket})` : "")],
    ["Trash kept for", `${s.trashRetentionDays} days`],
    ["Audit log kept", s.auditRetentionDays > 0 ? `for ${s.auditRetentionDays} days` : "forever"],
    ["Audit log streamed", AUDIT_STREAM[s.auditStream]],
    ["Active master key", `#${s.masterKeyId}`],
  ];
  return (
    <Panel
      id="instance-settings-heading"
      title="Settings"
      note="What this instance runs with. They're set in its environment, so they're changed there."
    >
      <dl className="divide-border divide-y">
        {rows.map(([label, value]) => (
          <div
            key={label}
            className="grid gap-1 px-5 py-3 text-[13px] sm:grid-cols-[180px_minmax(0,1fr)]"
          >
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="text-foreground font-mono break-words">{value}</dd>
          </div>
        ))}
      </dl>
    </Panel>
  );
}

/** What each scheduled job does. */
const JOBS: Record<string, string> = {
  "maintenance:purge_expired_tokens": "Delete sign-in tokens that have expired",
  "maintenance:expire_secrets": "Expire secrets and warn of those that will",
  "maintenance:purge_ended_share_links": "Delete share links that ended long ago",
  "vault_access:expire": "End access whose time is up",
  "maintenance:purge_trashed_secrets": "Empty the trash of what's past its time",
  "maintenance:purge_vault_exports": "Delete export files that have expired",
  "maintenance:purge_notifications": "Delete old notifications",
  "maintenance:purge_webhook_deliveries": "Delete old webhook deliveries",
  "maintenance:purge_audit_logs": "Delete audit entries past their time",
};

function Jobs({ jobs }: { jobs: JobHealth }) {
  if (jobs.error) {
    return (
      <Panel
        id="jobs-heading"
        title="Background jobs"
        note="Emails, exports and the daily clean-ups run in the worker."
      >
        <p role="alert" className="text-error px-5 py-4 text-[13px]">
          {jobs.error}.
        </p>
      </Panel>
    );
  }
  const failed = jobs.queues.reduce((n, q) => n + q.archived, 0);
  return (
    <Panel
      id="jobs-heading"
      title="Background jobs"
      note="Emails, exports and the daily clean-ups run in the worker."
    >
      <div className="space-y-5 px-5 py-4 text-[13px]">
        <p role="status" className={jobs.workers.length === 0 ? "text-error" : "text-foreground"}>
          {jobs.workers.length === 0
            ? "No worker is running: emails and exports are waiting."
            : `${jobs.workers.length} worker${jobs.workers.length === 1 ? "" : "s"} running, since ${formatDateTime(jobs.workers[0]?.startedAt ?? "")}.`}
          {failed > 0 && ` ${failed} job${failed === 1 ? "" : "s"} failed every retry.`}
        </p>
        <div
          role="region"
          aria-label="Queues, scrolls sideways"
          tabIndex={0}
          className="overflow-x-auto"
        >
          <table className="w-full text-left font-mono text-[13px] tabular-nums">
            <caption className="sr-only">Queues</caption>
            <thead className="text-faint">
              <tr>
                <th scope="col" className="py-1.5 pr-4 font-medium">
                  Queue
                </th>
                <th scope="col" className="py-1.5 pr-4 font-medium">
                  Waiting
                </th>
                <th scope="col" className="py-1.5 pr-4 font-medium">
                  Running
                </th>
                <th scope="col" className="py-1.5 pr-4 font-medium">
                  Retrying
                </th>
                <th scope="col" className="py-1.5 pr-4 font-medium">
                  Failed
                </th>
                <th scope="col" className="py-1.5 pr-4 font-medium">
                  Done today
                </th>
              </tr>
            </thead>
            <tbody className="text-foreground">
              {jobs.queues.map((q) => (
                <tr key={q.name} className="border-border border-t">
                  <th scope="row" className="py-1.5 pr-4 font-medium">
                    {q.name}
                    {q.paused && " (paused)"}
                  </th>
                  <td className="py-1.5 pr-4">{q.pending + q.scheduled}</td>
                  <td className="py-1.5 pr-4">{q.active}</td>
                  <td className="py-1.5 pr-4">{q.retry}</td>
                  <td className={`py-1.5 pr-4 ${q.archived > 0 ? "text-error" : ""}`}>
                    {q.archived}
                  </td>
                  <td className="py-1.5 pr-4">{q.processedToday}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {jobs.schedules.length > 0 && (
          <ul className="space-y-1" aria-label="Scheduled jobs">
            {jobs.schedules.map((s) => (
              <li key={s.task} className="text-muted-foreground text-[13px]" title={s.task}>
                <span className="text-foreground">{JOBS[s.task] ?? s.task}</span>{" "}
                {scheduleText(s.spec)} · last {s.prevAt ? formatDateTime(s.prevAt) : "not yet"} ·
                next {formatDateTime(s.nextAt)}
              </li>
            ))}
          </ul>
        )}
      </div>
    </Panel>
  );
}
