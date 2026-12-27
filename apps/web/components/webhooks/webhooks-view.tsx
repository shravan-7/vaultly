import { useState } from "react";
import { Link } from "@/components/link";
import { useRouter } from "@/lib/navigation";
import { Webhook as WebhookIcon } from "lucide-react";
import { When } from "@/components/app/when";
import { EmptyState, LoadError, Modal, buttonStyles } from "@/components/app";
import { RequirePermission } from "@/components/app/require-permission";
import { WEBHOOK_FORMATS, webhookState } from "@/lib/webhooks/describe";
import { useWebhookActions, useWebhooks } from "@/lib/webhooks/hooks";
import type { Webhook } from "@/services/webhooks";
import { WebhookForm } from "./webhook-form";
import { WebhookSecret } from "./webhook-secret";
import { Loading } from "@/components/app/loading";

/**
 * WebhooksView - where the workspace's events are sent (Slice 10.2)
 *
 * Owners and admins choose which audit events go to which URL. Each
 * webhook's page has its latest deliveries.
 */
export function WebhooksView() {
  return (
    <RequirePermission permission="manage_members" what="Webhooks" who="admins and the owner">
      <Webhooks />
    </RequirePermission>
  );
}

const TONE = { ok: "text-brand", bad: "text-error", quiet: "text-muted-foreground" } as const;

export function WebhookState({ webhook }: { webhook: Webhook }) {
  const { label, tone } = webhookState(webhook);
  return <span className={`text-sm ${TONE[tone]}`}>{label}</span>;
}

function Webhooks() {
  const { data, isPending, isLoadingError, refetch } = useWebhooks();
  const [creating, setCreating] = useState(false);

  return (
    <div className="space-y-12">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <p className="text-muted-foreground max-w-xl text-sm leading-relaxed">
          Events are sent as they happen: who did what, to what. A secret&apos;s value is never
          sent.
        </p>
        <button type="button" className={buttonStyles.primary} onClick={() => setCreating(true)}>
          New webhook
        </button>
      </div>

      {isPending ? (
        <Loading className="bg-muted h-40 rounded-sm" />
      ) : isLoadingError ? (
        <LoadError what="the webhooks" onRetry={() => void refetch()} />
      ) : data.length === 0 ? (
        <EmptyState
          icon={WebhookIcon}
          title="No webhooks"
          description="Create one to hear about events in another system."
        />
      ) : (
        <WebhooksTable webhooks={data} />
      )}

      <NewWebhookDialog open={creating} onOpenChange={setCreating} />
    </div>
  );
}

function WebhooksTable({ webhooks }: { webhooks: Webhook[] }) {
  return (
    <section
      tabIndex={0}
      aria-label="Webhooks"
      className="border-border bg-card relative overflow-x-auto rounded-xl border"
    >
      <table className="w-full min-w-[560px] text-left">
        <thead>
          <tr className="bg-muted border-border border-b">
            {["Name", "Events", "State", "Last event"].map((h) => (
              <th
                key={h}
                scope="col"
                className="text-muted-foreground px-5 py-3 text-sm font-medium"
              >
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {webhooks.map((w) => (
            <tr key={w.id} className="border-border border-b last:border-b-0">
              <td className="px-5 py-3.5">
                <Link
                  href={`/settings/webhooks/${w.id}`}
                  className="text-foreground text-base font-semibold hover:underline"
                >
                  {w.name}
                </Link>
                <span className="text-muted-foreground mt-0.5 block font-mono text-sm">
                  {w.format === "json" ? "" : `${WEBHOOK_FORMATS[w.format]?.label ?? w.format} · `}
                  {w.host}
                </span>
              </td>
              <td className="text-muted-foreground px-5 py-3.5 text-sm tabular-nums">
                {w.events.length}
              </td>
              <td className="px-5 py-3.5">
                <WebhookState webhook={w} />
              </td>
              <td className="text-muted-foreground px-5 py-3.5 text-sm tabular-nums">
                {w.lastDeliveryAt ? <When at={w.lastDeliveryAt} /> : "never"}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

function NewWebhookDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const router = useRouter();
  const { create } = useWebhookActions();
  // Set while its signing secret is shown; a chat webhook has none.
  const created = create.data?.secret ? create.data : null;

  const leave = (id: string) => {
    // The secret is gone for good once the dialog closes.
    create.reset();
    onOpenChange(false);
    router.push(`/settings/webhooks/${id}`);
  };
  const close = (next: boolean) => {
    if (create.isPending) return;
    if (!next && created) leave(created.id);
    else onOpenChange(next);
  };

  return (
    <Modal
      open={open}
      onOpenChange={close}
      holdOpen={created !== null}
      title={created ? "Webhook created" : "New webhook"}
      description={
        created
          ? "Copy its signing secret now: it won't be shown again."
          : "Vaultly posts each event you choose to the URL."
      }
    >
      {created?.secret ? (
        <WebhookSecret secret={created.secret} onDone={() => close(false)} />
      ) : (
        <WebhookForm
          submitLabel="Create webhook"
          onSubmit={async (values) => {
            const made = await create.mutateAsync(values);
            if (!made.secret) leave(made.id);
          }}
          onCancel={() => close(false)}
        />
      )}
    </Modal>
  );
}
