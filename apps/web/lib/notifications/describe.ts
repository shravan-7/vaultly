import { formatDateTime } from "@/lib/format";
import type { AppNotification } from "@/services/notifications";

/** What a notification says, and where it leads. */
export interface NotificationText {
  title: string;
  detail: string;
  href: string;
}

const vaultPath = (id: string | undefined) => (id ? `/vaults/${id}` : "/vaults");

/**
 * Plain language for a notification, from the facts the API stored with it.
 * An invitation's href is the invite page; which invite is handed over
 * separately (lib/workspace/pending-invite).
 */
export function describeNotification(n: AppNotification): NotificationText {
  const d = n.data;
  const who = d.personName || d.personEmail || "Someone";
  const vault = d.vaultName || "a vault";
  const workspace = n.workspace?.name || "a workspace";

  switch (n.kind) {
    case "access_requested":
      return { title: `${who} asked for access to ${vault}`, detail: "", href: "/access-requests" };
    case "access_decided":
      return d.decision === "approved"
        ? {
            title: `Your request for ${vault} was approved`,
            detail: d.expiresAt ? `Until ${formatDateTime(d.expiresAt)}` : "",
            href: vaultPath(d.vaultId),
          }
        : {
            title: `Your request for ${vault} was declined`,
            detail: d.reason ?? "",
            href: "/access-requests",
          };
    case "access_expiring":
      return {
        title: d.ended ? `Your access to ${vault} has ended` : `Your access to ${vault} ends soon`,
        detail: d.expiresAt ? `${d.ended ? "Ended" : "Ends"} ${formatDateTime(d.expiresAt)}` : "",
        href: vaultPath(d.vaultId),
      };
    case "secret_expiring":
      return {
        title: `A secret in ${vault} expires soon`,
        detail: d.expiresAt ? `Expires ${formatDateTime(d.expiresAt)}` : "",
        href: d.secretId ? `${vaultPath(d.vaultId)}/secrets/${d.secretId}` : vaultPath(d.vaultId),
      };
    case "secret_rotation_due":
      return {
        title: `A secret in ${vault} is due to change`,
        detail: d.expiresAt ? `Since ${formatDateTime(d.expiresAt)}` : "",
        href: d.secretId ? `${vaultPath(d.vaultId)}/secrets/${d.secretId}` : vaultPath(d.vaultId),
      };
    case "secret_received":
      return {
        title: "The secret you asked for is here",
        detail: `Someone sent it to ${vault}`,
        href: d.secretId ? `${vaultPath(d.vaultId)}/secrets/${d.secretId}` : vaultPath(d.vaultId),
      };
    case "workspace_invited":
      return {
        title: `${who} invited you to ${workspace}`,
        detail: [
          d.role && `Role: ${d.role}`,
          d.expiresAt &&
            `${new Date(d.expiresAt) < new Date() ? "expired" : "expires"} ${formatDateTime(d.expiresAt)}`,
        ]
          .filter(Boolean)
          .join(" · "),
        href: "/invite",
      };
    case "role_changed":
      return {
        title: `Your role in ${workspace} is now ${d.role}`,
        detail: `It was ${d.previousRole} · changed by ${who}`,
        href: "/dashboard",
      };
    case "webhook_disabled":
      return {
        title: `The webhook ${d.webhookName} was turned off`,
        detail: "It stopped accepting deliveries.",
        href: d.webhookId ? `/settings/webhooks/${d.webhookId}` : "/settings/webhooks",
      };
    case "two_factor_reset":
      return {
        title: "Your two-factor authentication was reset",
        detail: "Set it up again in your security settings.",
        href: "/settings/security",
      };
    default:
      // A kind added by a newer API than this page was built for.
      return { title: "Something changed", detail: "", href: "/dashboard" };
  }
}
