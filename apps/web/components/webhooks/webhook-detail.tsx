"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, Webhook as WebhookIcon } from "lucide-react";
import { ConfirmDialog, EmptyState, LoadError, Modal, buttonStyles, toast } from "@/components/app";
import { RequirePermission } from "@/components/app/require-permission";
import { actionLabel } from "@/components/audit/describe";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { formatDate, formatDateTime } from "@/lib/format";
import { WEBHOOK_FORMATS, deliveryOutcome } from "@/lib/webhooks/describe";
import { useWebhook, useWebhookActions } from "@/lib/webhooks/hooks";
import type { WebhookDelivery, WebhookDetail } from "@/services/webhooks";
import { WebhookForm } from "./webhook-form";
import { WebhookSecret } from "./webhook-secret";
import { WebhookState } from "./webhooks-view";
import { Loading } from "@/components/app/loading";

/**
 * WebhookDetailView - one webhook (Slice 10.2): what it's sent, whether it
 * works, and its latest deliveries with what the receiver answered.
 */
export function WebhookDetailView({ id }: { id: string }) {
  return (
    <RequirePermission permission="manage_members" what="Webhooks" who="admins and the owner">
      <Detail id={id} />
    </RequirePermission>
  );
}

function Detail({ id }: { id: string }) {
  const { data, isPending, isError, error, refetch } = useWebhook(id);
  if (isPending) return <Loading className="bg-muted h-64 rounded-sm" />;
  if (isError && getErrorCode(error) === "not_found") {
    return (
      <EmptyState
        icon={WebhookIcon}
        title="Webhook not found"
        description="It may have been deleted."
        action={
          <Link href="/settings/webhooks" className={buttonStyles.outline}>
            All webhooks
          </Link>
        }
      />
    );
  }
  if (!data) return <LoadError what="the webhook" onRetry={() => void refetch()} />;
  return <WebhookPage webhook={data} />;
}

const WHY_OFF = {
  failing: "It failed for three days, so Vaultly turned it off.",
  gone: "The receiver answered 410 Gone, so Vaultly turned it off.",
} as const;

function WebhookPage({ webhook }: { webhook: WebhookDetail }) {
  const router = useRouter();
  const actions = useWebhookActions();
  const [editing, setEditing] = useState(false);
  const [rotating, setRotating] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const attempt = async (what: string, run: () => Promise<unknown>) => {
    try {
      await run();
    } catch (err) {
      toast.error(what, getErrorMessage(err));
    }
  };
  const toggle = () =>
    attempt("Not changed", async () => {
      await actions.update.mutateAsync({ id: webhook.id, enabled: !webhook.enabled });
      toast.success(webhook.enabled ? "Webhook off" : "Webhook on");
    });
  const test = () =>
    attempt("Test not sent", async () => {
      await actions.test.mutateAsync(webhook.id);
      toast.success("Test on its way", "Its result shows under Deliveries.");
    });

  return (
    <div className="space-y-8">
      <div>
        <Link
          href="/settings/webhooks"
          className="text-muted-foreground hover:text-foreground inline-flex items-center gap-1.5 text-[13px]"
        >
          <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
          Webhooks
        </Link>
        <div className="mt-3 flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <h2 className="text-foreground truncate text-[19px] font-semibold tracking-[-0.01em]">
              {webhook.name}
            </h2>
            <p className="text-faint mt-1 font-mono text-[13px] break-all">
              {WEBHOOK_FORMATS[webhook.format]?.label ?? webhook.format} · {webhook.host}
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <button type="button" className={buttonStyles.outline} onClick={() => setEditing(true)}>
              Edit
            </button>
            <button type="button" className={buttonStyles.ghost} onClick={() => setDeleting(true)}>
              Delete
            </button>
          </div>
        </div>
      </div>

      <section
        aria-labelledby="webhook-state"
        className="border-border bg-card space-y-4 rounded-xl border p-5"
      >
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 id="webhook-state" className="text-foreground text-[15px] font-semibold">
              State
            </h3>
            <p className="mt-1">
              <WebhookState webhook={webhook} />
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className={buttonStyles.outline}
              disabled={actions.test.isPending}
              onClick={() => void test()}
            >
              Send a test
            </button>
            <button
              type="button"
              className={webhook.enabled ? buttonStyles.ghost : buttonStyles.primary}
              disabled={actions.update.isPending}
              onClick={() => void toggle()}
            >
              {webhook.enabled ? "Turn off" : "Turn on"}
            </button>
          </div>
        </div>
        {webhook.disabledReason && (
          <p className="text-muted-foreground text-[13px]">
            {WHY_OFF[webhook.disabledReason]} Fix the receiver, send a test, then turn it on.
          </p>
        )}
        {webhook.enabled && webhook.failingSince && (
          <p className="text-muted-foreground text-[13px]">
            Failing since {formatDateTime(webhook.failingSince)}. After three days Vaultly turns it
            off and tells the owner and admins.
          </p>
        )}
        <div>
          <h4 className="text-foreground text-[13px] font-semibold">Events</h4>
          <ul className="mt-2 flex flex-wrap gap-1.5">
            {webhook.events.map((e) => (
              <li
                key={e}
                className="border-border text-muted-foreground rounded-sm border px-2 py-0.5 text-[13px]"
              >
                {actionLabel(e)}
              </li>
            ))}
          </ul>
        </div>
        {webhook.format === "json" && (
          <p className="text-muted-foreground text-[13px]">
            Requests are signed.{" "}
            <button type="button" className="text-sage underline" onClick={() => setRotating(true)}>
              Replace the signing secret
            </button>
          </p>
        )}
        <p className="text-faint font-mono text-[13px] tabular-nums">
          Created {formatDate(webhook.createdAt)}
          {webhook.createdByName ? ` by ${webhook.createdByName}` : ""}
        </p>
      </section>

      <Deliveries webhook={webhook} />

      <Modal
        open={editing}
        onOpenChange={setEditing}
        title={`Edit ${webhook.name}`}
        description="Changes apply to what's sent from now on."
      >
        <WebhookForm
          initial={webhook}
          submitLabel="Save"
          onSubmit={async ({ name, events, url }) => {
            await actions.update.mutateAsync({
              id: webhook.id,
              name,
              events,
              ...(url ? { url } : {}),
            });
            setEditing(false);
            toast.success("Webhook saved");
          }}
          onCancel={() => setEditing(false)}
        />
      </Modal>
      <RotateDialog webhook={webhook} open={rotating} onOpenChange={setRotating} />
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${webhook.name}?`}
        description="Nothing more is sent to it, not even what's waiting. This can't be undone."
        confirmLabel="Delete"
        onConfirm={async () => {
          await actions.remove.mutateAsync(webhook.id);
          toast.success(`${webhook.name} deleted`);
          router.push("/settings/webhooks");
        }}
      />
    </div>
  );
}

function RotateDialog({
  webhook,
  open,
  onOpenChange,
}: {
  webhook: WebhookDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { rotateSecret } = useWebhookActions();
  const close = () => {
    if (rotateSecret.isPending) return;
    rotateSecret.reset();
    onOpenChange(false);
  };
  return (
    <Modal
      open={open}
      onOpenChange={(next) => {
        if (!next) close();
      }}
      holdOpen={rotateSecret.data !== undefined}
      title={rotateSecret.data ? "New signing secret" : "Replace the signing secret?"}
      description={
        rotateSecret.data
          ? "Copy it now: it won't be shown again."
          : "The old one signs nothing from then on, so the receiver refuses events until it has the new one."
      }
    >
      {rotateSecret.data ? (
        <WebhookSecret secret={rotateSecret.data} onDone={close} />
      ) : (
        <div className="space-y-4">
          {rotateSecret.isError && (
            <p role="alert" className="text-error text-[13px]">
              {getErrorMessage(rotateSecret.error)}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <button type="button" className={buttonStyles.ghost} onClick={close}>
              Cancel
            </button>
            <button
              type="button"
              className={buttonStyles.primary}
              disabled={rotateSecret.isPending}
              onClick={() => rotateSecret.mutate(webhook.id)}
            >
              {rotateSecret.isPending ? "Replacing…" : "Replace"}
            </button>
          </div>
        </div>
      )}
    </Modal>
  );
}

const STATUS = {
  delivered: { label: "Delivered", style: "text-sage" },
  failed: { label: "Failed", style: "text-error" },
  pending: { label: "Pending", style: "text-muted-foreground" },
} as const;

const eventName = (event: string) => (event === "webhook.test" ? "Test" : actionLabel(event));

function Deliveries({ webhook }: { webhook: WebhookDetail }) {
  return (
    <section
      aria-labelledby="webhook-deliveries"
      className="border-border bg-card rounded-xl border"
    >
      <header className="border-border border-b px-5 py-4">
        <h3 id="webhook-deliveries" className="text-foreground text-[15px] font-semibold">
          Deliveries
        </h3>
        <p className="text-muted-foreground mt-1 text-[13px]">
          The latest 50, kept for 30 days. A failed one is tried 8 times over about 11 hours.
        </p>
      </header>
      {webhook.deliveries.length === 0 ? (
        <p className="text-muted-foreground px-5 py-6 text-[13.5px]">
          Nothing sent yet. Send a test to see that it arrives.
        </p>
      ) : (
        <ul className="divide-border-subtle divide-y">
          {webhook.deliveries.map((d) => (
            <DeliveryRow key={d.id} webhook={webhook} delivery={d} />
          ))}
        </ul>
      )}
    </section>
  );
}

function DeliveryRow({
  webhook,
  delivery: d,
}: {
  webhook: WebhookDetail;
  delivery: WebhookDelivery;
}) {
  const { redeliver } = useWebhookActions();
  const again = async () => {
    try {
      await redeliver.mutateAsync({ id: webhook.id, deliveryId: d.id });
    } catch (err) {
      toast.error("Not sent again", getErrorMessage(err));
    }
  };
  const name = eventName(d.event);
  const mayResend = d.status !== "pending" && (webhook.enabled || d.event === "webhook.test");
  return (
    <li className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2 px-5 py-3.5">
      <div className="min-w-0 flex-1">
        <p className="text-foreground text-[14px] font-medium">
          {name}{" "}
          <span className={`ml-1 text-[13px] font-normal ${STATUS[d.status].style}`}>
            {STATUS[d.status].label}
          </span>
        </p>
        <p className="text-faint mt-0.5 font-mono text-[13px] tabular-nums">
          {formatDateTime(d.createdAt)} · {deliveryOutcome(d)}
        </p>
        {d.responseBody && (
          <details className="mt-2">
            <summary className="text-muted-foreground cursor-pointer text-[13px]">Response</summary>
            <pre className="bg-muted text-foreground mt-2 max-h-48 overflow-auto rounded-sm p-3 font-mono text-[13px] break-all whitespace-pre-wrap">
              {d.responseBody}
            </pre>
          </details>
        )}
      </div>
      {mayResend && (
        <button
          type="button"
          className={`${buttonStyles.ghost} h-8 px-3`}
          aria-label={`Send again: ${name}`}
          disabled={redeliver.isPending}
          onClick={() => void again()}
        >
          Send again
        </button>
      )}
    </li>
  );
}
